// Package checkoutapi is the gRPC port of podzone for the program checkout. It finds the workspace and leaves the
// rest to ordering.Checkouts.
package checkoutapi

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/kit/errcode"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/metap-org/metap/pkg/kit/logs"
	"github.com/metap-org/metap/pkg/kit/standard"
	"github.com/metap-org/metap/pkg/observe/spans"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/metap/pkg/tenancy/remember"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/checkoutpb"
	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/ordering"
)

const (
	// connectionAge makes checkout look for new copies of podzone: it keeps its connections else.
	connectionAge = 30 * time.Second
	// stopping is how long calls can go on after podzone was told to stop.
	stopping = 5 * time.Second
	// maxRequest is more than 100 lines have.
	maxRequest = 256 << 10
)

// Server answers checkout.
type Server struct {
	checkoutpb.UnimplementedCheckoutsServer
	Checkouts *ordering.Checkouts

	token     string
	publicURL string
	addresses tenancy.WorkspaceLifecycle
	known     remember.Answers[uuid.UUID]
}

// New needs the token that checkout sends. stale is for how long an address keeps its last known workspace while
// the list of workspaces is away. publicURL is PUBLIC_APP_URL: the addresses of the shops have its scheme and port.
func New(
	checkouts *ordering.Checkouts, addresses tenancy.WorkspaceLifecycle, token, publicURL string,
	stale time.Duration,
) (*Server, error) {
	if token == "" {
		return nil, errors.New("the port for checkout needs a token")
	}
	return &Server{
		Checkouts: checkouts, token: token, publicURL: publicURL, addresses: tenancy.LifecycleOrNone(addresses),
		known: remember.Answers[uuid.UUID]{
			TTL: 30 * time.Second, Stale: stale, Keep: func(id uuid.UUID) bool { return id != uuid.Nil },
			Timeout: 3 * time.Second, Max: 4096,
		},
	}, nil
}

// Serve answers until ctx ends, and then lets the calls end that it has.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	server := grpc.NewServer(
		grpc.UnaryInterceptor(s.around),
		grpc.MaxRecvMsgSize(maxRequest),
		grpc.KeepaliveParams(keepalive.ServerParameters{
			MaxConnectionAge: connectionAge, MaxConnectionAgeGrace: stopping,
		}),
	)
	checkoutpb.RegisterCheckoutsServer(server, s)
	defer context.AfterFunc(ctx, func() {
		late := time.AfterFunc(stopping, server.Stop)
		defer late.Stop()
		// It tells the callers to go to another copy.
		server.GracefulStop()
	})()
	return server.Serve(listener)
}

// around lets only checkout in, and gives errors their form.
func (s *Server) around(
	ctx context.Context, in any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler,
) (out any, err error) {
	defer func() {
		if cause := recover(); cause != nil {
			slog.ErrorContext(ctx,
				"a call of checkout panicked",
				"method",
				info.FullMethod,
				"panic",
				cause,
				"stack",
				string(debug.Stack()),
			)
			err = status.Error(codes.Internal, "an internal error occurred")
		}
	}()
	sent, _ := metadata.FromIncomingContext(ctx)
	if token := sent.Get("authorization"); len(token) != 1 || !httpx.SecretEqual(token[0], "Bearer "+s.token) {
		return nil, status.Error(codes.Unauthenticated, "the token is wrong")
	}
	if id := sent.Get(standard.HeaderRequestID); len(id) == 1 {
		ctx = httpx.WithRequestIDs(ctx, httpx.RequestIDs{RequestID: id[0]})
	}
	if from := sent.Get(standard.HeaderTraceparent); len(from) == 1 {
		if trace, ok := httpx.ParseTraceContext(from[0]); ok {
			ctx = httpx.WithTraceContext(ctx, trace)
		}
	}
	ctx, span := spans.Enter(ctx, spans.Server, info.FullMethod)
	ctx, found := logs.Collect(ctx)
	started := time.Now()
	out, err = next(ctx, in)
	err = asStatus(ctx, info.FullMethod, err)
	span.Set(append(slices.Clone(found()), slog.String("rpc.status", status.Code(err).String()))...)
	span.End(checkoutpb.Broken(status.Code(err)))
	slog.LogAttrs(ctx, slog.LevelInfo, "call completed", append([]slog.Attr{
		slog.String("method", info.FullMethod), slog.String("status", status.Code(err).String()),
		slog.Int64(standard.LogLatencyMs, time.Since(started).Milliseconds()),
	}, found()...)...)
	return out, err
}

func asStatus(ctx context.Context, method string, err error) error {
	if err == nil {
		return nil
	}
	refused, ok := action.AsError(err)
	if !ok {
		// The workspace moves, or another cell has it.
		refused, ok = action.RouterUnavailable(err)
	}
	if !ok {
		if ctx.Err() != nil {
			return status.FromContextError(ctx.Err()).Err()
		}
		slog.ErrorContext(ctx, "a call of checkout failed", "method", method, standard.LogError, err)
		return status.Error(codes.Internal, "an internal error occurred")
	}
	problem := &checkoutpb.Problem{
		Status: uint32(refused.Status), Code: refused.Code, Message: refused.Message,
		Fields: map[string]*checkoutpb.Problem_Messages{},
	}
	for field, messages := range refused.FieldErrors {
		problem.Fields[field] = &checkoutpb.Problem_Messages{Messages: messages}
	}
	code := codes.FailedPrecondition
	switch refused.Status {
	case http.StatusNotFound:
		code = codes.NotFound
	case http.StatusUnprocessableEntity, http.StatusBadRequest:
		code = codes.InvalidArgument
	case http.StatusServiceUnavailable:
		code = codes.Unavailable
	}
	with, err := status.New(code, refused.Error()).WithDetails(problem)
	if err != nil {
		return err
	}
	return with.Err()
}

// workspace finds whose shop answers at host.
func (s *Server) workspace(ctx context.Context, host string) (context.Context, uuid.UUID, error) {
	none := action.NotFound("There is no shop at this address.")
	host, ok := tenancy.NormalizeHostname(host)
	if !ok {
		return ctx, uuid.Nil, none
	}
	id, err := s.known.Get(ctx, host, func(ctx context.Context) (uuid.UUID, error) {
		id, _, err := s.addresses.TenantForHostname(ctx, host)
		return id, err
	})
	if err != nil {
		slog.ErrorContext(ctx, "looking up an address", standard.LogError, err)
		return ctx, uuid.Nil, action.NewError(
			http.StatusServiceUnavailable, errcode.TenantUnavailable, "the list of workspaces cannot be read right now")
	}
	if id == uuid.Nil {
		return ctx, uuid.Nil, none
	}
	ctx = tenantctx.WithOrigin(ctx, id, tenantctx.OriginAt(s.publicURL, host))
	return tenantctx.With(ctx, id), id, nil
}

// Quote implements checkoutpb.CheckoutsServer.
func (s *Server) Quote(ctx context.Context, in *checkoutpb.QuoteRequest) (*checkoutpb.QuoteReply, error) {
	ctx, workspace, err := s.workspace(ctx, in.GetHost())
	if err != nil {
		return nil, err
	}
	quote, err := s.Checkouts.Quote(ctx, workspace, ordering.Basket{
		Shop: in.GetShop(), Country: in.GetCountry(), Lines: lines(in.GetLines()),
	})
	if err != nil {
		return nil, err
	}
	out := &checkoutpb.QuoteReply{
		Currency: quote.Total.Currency(), Subtotal: quote.Subtotal.Amount(), Total: quote.Total.Amount(),
	}
	if quote.Shipping.IsKnown() {
		out.Shipping = quote.Shipping.Amount()
	}
	for _, line := range quote.Lines {
		out.Lines = append(out.Lines, &checkoutpb.QuotedLine{
			VariantId: line.VariantID, ProductId: line.ProductID, Title: line.Title, Color: line.Color, Size: line.Size,
			Quantity: int32(line.Quantity), UnitPrice: line.UnitPrice.Amount(), Total: line.Value().Amount(),
		})
	}
	return out, nil
}

// Start implements checkoutpb.CheckoutsServer.
func (s *Server) Start(ctx context.Context, in *checkoutpb.StartRequest) (*checkoutpb.Checkout, error) {
	ctx, workspace, err := s.workspace(ctx, in.GetBasket().GetHost())
	if err != nil {
		return nil, err
	}
	buyer := in.GetBuyer()
	started, err := s.Checkouts.Start(ctx, workspace, ordering.Start{
		Shop: in.GetBasket().GetShop(), Total: in.GetTotal(),
		Request: orders.Request{
			ID:    in.GetRequestId(),
			Buyer: orders.Buyer{Name: buyer.GetName(), Email: buyer.GetEmail(), Phone: buyer.GetPhone()},
			Address: orders.Address{
				Line1: buyer.GetAddressLine1(), Line2: buyer.GetAddressLine2(), City: buyer.GetCity(),
				Region: buyer.GetRegion(), PostalCode: buyer.GetPostalCode(), Country: in.GetBasket().GetCountry(),
			},
			Lines: lines(in.GetBasket().GetLines()),
		},
	})
	return reply(ctx, started, err)
}

// Get implements checkoutpb.CheckoutsServer.
func (s *Server) Get(ctx context.Context, in *checkoutpb.GetRequest) (*checkoutpb.Checkout, error) {
	ctx, workspace, err := s.workspace(ctx, in.GetHost())
	if err != nil {
		return nil, err
	}
	found, err := s.Checkouts.Get(ctx, workspace, in.GetKey())
	return reply(ctx, found, err)
}

// Paid implements checkoutpb.CheckoutsServer.
func (s *Server) Paid(ctx context.Context, in *checkoutpb.PaidRequest) (*checkoutpb.Checkout, error) {
	ctx, workspace, err := s.workspace(ctx, in.GetHost())
	if err != nil {
		return nil, err
	}
	amount, err := money.ParseAmount(in.GetAmount(), in.GetCurrency())
	if err != nil {
		return nil, action.Invalid("amount", err.Error())
	}
	found, err := s.Checkouts.Paid(ctx, workspace, in.GetKey(), ordering.Payment{
		Provider: in.GetProvider(), ID: in.GetPayment(), Amount: amount,
	})
	return reply(ctx, found, err)
}

func reply(ctx context.Context, found ordering.Checkout, err error) (*checkoutpb.Checkout, error) {
	if err != nil {
		return nil, err
	}
	logs.With(ctx, slog.String("order", found.ID.String()))
	return &checkoutpb.Checkout{
		Id:  found.ID.String(),
		Key: found.Key, Status: found.Status, Shop: found.Shop, Currency: found.Total.Currency(),
		Total: found.Total.Amount(),
	}, nil
}

func lines(in []*checkoutpb.Line) []orders.OrderedVariant {
	out := make([]orders.OrderedVariant, 0, len(in))
	for _, line := range in {
		out = append(out, ordering.Ordered(line.GetVariantId(), int(line.GetQuantity())))
	}
	return out
}
