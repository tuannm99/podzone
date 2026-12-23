// Package mockupservice hands finished designs to the Mockup service.
package mockupservice

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/fx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/design/config"
	"github.com/tuannm99/podzone/internal/design/domain"
	pbmockupv1 "github.com/tuannm99/podzone/pkg/api/proto/mockup/v1"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

// It copies the files of the designs, which are large.
const timeout = 30 * time.Second

type Adapter struct {
	client pbmockupv1.MockupServiceClient
	logger pdlog.Logger
}

var _ domain.MockupService = (*Adapter)(nil)

func New(lifecycle fx.Lifecycle, cfg config.Config, logger pdlog.Logger) (*Adapter, error) {
	conn, err := grpc.NewClient(
		cfg.Mockup.Address(), grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("connect mockup grpc: %w", err)
	}
	lifecycle.Append(fx.Hook{OnStop: func(context.Context) error { return conn.Close() }})
	return NewWithClient(pbmockupv1.NewMockupServiceClient(conn), logger), nil
}

func NewWithClient(client pbmockupv1.MockupServiceClient, logger pdlog.Logger) *Adapter {
	return &Adapter{client: client, logger: logger}
}

// CreateRevision acts for the user of the request, whose token it passes on. Its errors are
// gRPC status errors that the user may see.
func (a *Adapter) CreateRevision(ctx context.Context, revision domain.NewRevision) (string, error) {
	request := &pbmockupv1.CreateRevisionRequest{
		TenantId: revision.Scope.TenantID, StoreId: revision.Scope.StoreID,
		ProductId: revision.ProductID, TemplateId: revision.TemplateID,
	}
	for _, placed := range revision.Placed {
		image := placed.Design.Image
		request.Placements = append(request.Placements, &pbmockupv1.Placement{
			Side: placed.Side, DesignId: placed.DesignID,
			CenterXMm: placed.CenterXMM, CenterYMm: placed.CenterYMM,
			WidthMm: placed.WidthMM, RotationDegrees: placed.RotationDegrees,
			Art: &pbmockupv1.Art{
				Name: placed.Design.Name, ImageKey: image.Key, PreviewKey: image.PreviewKey, Sha256: image.SHA256,
				Width: int32(image.Width), Height: int32(image.Height),
				PreviewWidth: int32(image.PreviewWidth), PreviewHeight: int32(image.PreviewHeight),
			},
		})
	}
	ctx, cancel := asUser(ctx)
	defer cancel()
	created, err := a.client.CreateRevision(ctx, request)
	if err != nil {
		return "", a.errorOf(err)
	}
	return created.GetId(), nil
}

func (a *Adapter) GetTemplate(ctx context.Context, id string) (*domain.Template, error) {
	ctx, cancel := asUser(ctx)
	defer cancel()
	found, err := a.client.GetTemplate(ctx, &pbmockupv1.GetTemplateRequest{Id: id})
	if status.Code(err) == codes.NotFound {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, a.errorOf(err)
	}
	template := &domain.Template{MinDPI: found.GetMinDpi(), Places: map[string]domain.PrintPlace{}}
	for _, side := range found.GetSides() {
		template.Places[side.GetName()] = domain.PrintPlace{
			WidthMM: side.GetPrintWidthMm(), HeightMM: side.GetPrintHeightMm(),
		}
	}
	return template, nil
}

// asUser passes the token of the request on.
func asUser(ctx context.Context) (context.Context, context.CancelFunc) {
	incoming, _ := metadata.FromIncomingContext(ctx)
	for _, token := range incoming.Get("authorization") {
		ctx = metadata.AppendToOutgoingContext(ctx, "authorization", token)
	}
	return context.WithTimeout(ctx, timeout)
}

// errorOf leaves out what the user should not see.
func (a *Adapter) errorOf(err error) error {
	switch status.Code(err) {
	case codes.InvalidArgument, codes.NotFound, codes.FailedPrecondition, codes.PermissionDenied,
		codes.Unauthenticated:
		return err
	}
	a.logger.Error("mockup service failed", "err", err)
	return status.Error(codes.Unavailable, "the mockup service does not answer at the moment")
}
