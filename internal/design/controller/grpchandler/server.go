package grpchandler

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/tuannm99/podzone/pkg/collection/pbcollection"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tuannm99/podzone/internal/design/application"
	"github.com/tuannm99/podzone/internal/design/config"
	"github.com/tuannm99/podzone/internal/design/domain"
	pbdesignv1 "github.com/tuannm99/podzone/pkg/api/proto/design/v1"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/pdlog"
	"github.com/tuannm99/podzone/pkg/pdstoreauth"
)

const (
	permissionRead   = "store_config:read"
	permissionUpdate = "store_config:update"
)

type Server struct {
	pbdesignv1.UnimplementedDesignServiceServer
	usecase application.Usecase
	authz   pdstoreauth.Authorizer
	objects domain.ObjectStore
	guests  *pdstoreauth.Guests
	cfg     config.Config
	logger  pdlog.Logger
}

func NewServer(
	usecase application.Usecase,
	authz pdstoreauth.Authorizer,
	objects domain.ObjectStore,
	guests *pdstoreauth.Guests,
	cfg config.Config,
	logger pdlog.Logger,
) *Server {
	return &Server{usecase: usecase, authz: authz, objects: objects, guests: guests, cfg: cfg, logger: logger}
}

// CreateGuestSession needs no permission. The gateway limits how often an address may ask.
func (s *Server) CreateGuestSession(
	context.Context,
	*pbdesignv1.CreateGuestSessionRequest,
) (*pbdesignv1.GuestSession, error) {
	if s.guests == nil {
		return nil, status.Error(codes.FailedPrecondition, "trying the editor without an account is switched off")
	}
	lifetime := time.Duration(s.cfg.GuestMinutes) * time.Minute
	token, err := s.guests.Issue(time.Now(), lifetime)
	if err != nil {
		return nil, s.statusOf(err)
	}
	s.logger.Info("guest session started")
	return &pbdesignv1.GuestSession{Token: token, LifetimeSeconds: int32(lifetime.Seconds())}, nil
}

type scoped interface {
	GetTenantId() string
	GetStoreId() string
}

func (s *Server) require(ctx context.Context, req scoped, permission string) (domain.Scope, error) {
	scope := domain.Scope{TenantID: req.GetTenantId(), StoreID: req.GetStoreId()}
	return scope, s.authz.RequireStore(ctx, scope.TenantID, scope.StoreID, permission)
}

func (s *Server) CreateDesignUpload(
	ctx context.Context,
	req *pbdesignv1.CreateDesignUploadRequest,
) (*pbdesignv1.CreateDesignUploadResponse, error) {
	scope, err := s.require(ctx, req, permissionUpdate)
	if err != nil {
		return nil, err
	}
	design, url, err := s.usecase.CreateUpload(ctx, scope, req.Name, req.SizeBytes, req.Drawn)
	if err != nil {
		return nil, s.statusOf(err)
	}
	converted, err := s.design(ctx, *design)
	if err != nil {
		return nil, s.statusOf(err)
	}
	return &pbdesignv1.CreateDesignUploadResponse{Design: converted, UploadUrl: url}, nil
}

func (s *Server) CompleteDesignUpload(
	ctx context.Context,
	req *pbdesignv1.CompleteDesignUploadRequest,
) (*pbdesignv1.Design, error) {
	scope, err := s.require(ctx, req, permissionUpdate)
	if err != nil {
		return nil, err
	}
	design, err := s.usecase.CompleteUpload(ctx, scope, req.Id)
	if err != nil {
		return nil, s.statusOf(err)
	}
	converted, err := s.design(ctx, *design)
	return converted, s.statusOf(err)
}

func (s *Server) ListDesigns(
	ctx context.Context,
	req *pbdesignv1.ListDesignsRequest,
) (*pbdesignv1.ListDesignsResponse, error) {
	scope, err := s.require(ctx, req, permissionRead)
	if err != nil {
		return nil, err
	}
	page, err := s.usecase.ListDesigns(ctx, scope, pbcollection.ToQuery(req.Collection))
	if err != nil {
		return nil, s.statusOf(err)
	}
	response := &pbdesignv1.ListDesignsResponse{PageInfo: pbcollection.ToPageInfo(page)}
	for _, design := range page.Items {
		converted, err := s.design(ctx, design)
		if err != nil {
			return nil, s.statusOf(err)
		}
		response.Designs = append(response.Designs, converted)
	}
	return response, nil
}

func (s *Server) GetDesign(
	ctx context.Context,
	req *pbdesignv1.GetDesignRequest,
) (*pbdesignv1.Design, error) {
	scope, err := s.require(ctx, req, permissionRead)
	if err != nil {
		return nil, err
	}
	design, err := s.usecase.GetDesign(ctx, scope, req.Id)
	if err != nil {
		return nil, s.statusOf(err)
	}
	converted, err := s.design(ctx, *design)
	return converted, s.statusOf(err)
}

func (s *Server) GetDraft(ctx context.Context, req *pbdesignv1.GetDraftRequest) (*pbdesignv1.Draft, error) {
	scope, err := s.require(ctx, req, permissionRead)
	if err != nil {
		return nil, err
	}
	draft, err := s.usecase.GetDraft(ctx, scope, req.ProductId)
	if err != nil {
		return nil, s.statusOf(err)
	}
	out := &pbdesignv1.Draft{
		ProductId: draft.ProductID, TemplateId: draft.TemplateID, Number: draft.Number, RevisionId: draft.RevisionID,
	}
	if draft.Number == 0 {
		return out, nil
	}
	document, err := json.Marshal(draft.Document)
	if err != nil {
		return nil, s.statusOf(err)
	}
	out.Document, out.UpdatedAt = string(document), timestamppb.New(draft.UpdatedAt)
	for _, design := range draft.Designs {
		converted, err := s.design(ctx, design)
		if err != nil {
			return nil, s.statusOf(err)
		}
		out.Designs = append(out.Designs, converted)
	}
	return out, nil
}

func (s *Server) SaveDraft(
	ctx context.Context,
	req *pbdesignv1.SaveDraftRequest,
) (*pbdesignv1.SaveDraftResponse, error) {
	scope, err := s.require(ctx, req, permissionUpdate)
	if err != nil {
		return nil, err
	}
	number, err := s.usecase.SaveDraft(ctx, application.SaveDraftCmd{
		Scope: scope, ProductID: req.ProductId, TemplateID: req.TemplateId, Document: req.Document, Number: req.Number,
	})
	if err != nil {
		return nil, s.statusOf(err)
	}
	return &pbdesignv1.SaveDraftResponse{Number: number}, nil
}

func (s *Server) PublishDraft(
	ctx context.Context,
	req *pbdesignv1.PublishDraftRequest,
) (*pbdesignv1.PublishDraftResponse, error) {
	scope, err := s.require(ctx, req, permissionUpdate)
	if err != nil {
		return nil, err
	}
	drawn := make(map[string]string, len(req.Drawn))
	for _, side := range req.Drawn {
		drawn[side.GetSide()] = side.GetDesignId()
	}
	id, err := s.usecase.PublishDraft(ctx, application.PublishDraftCmd{
		Scope: scope, ProductID: req.ProductId, Number: req.Number, Drawn: drawn,
	})
	if err != nil {
		return nil, s.statusOf(err)
	}
	return &pbdesignv1.PublishDraftResponse{RevisionId: id}, nil
}

func (s *Server) design(ctx context.Context, design domain.Design) (*pbdesignv1.Design, error) {
	out := &pbdesignv1.Design{
		Id: design.ID, Name: design.Name, Status: design.Status, Error: design.Error,
		Width: int32(design.Image.Width), Height: int32(design.Image.Height),
		CreatedAt: timestamppb.New(design.CreatedAt),
	}
	if design.Image.PreviewKey == "" {
		return out, nil
	}
	var err error
	if out.PreviewUrl, err = s.objects.DownloadURL(ctx, design.Image.PreviewKey, ""); err != nil {
		return nil, err
	}
	out.ImageUrl, err = s.objects.DownloadURL(ctx, design.Image.Key, "")
	return out, err
}

func (s *Server) statusOf(err error) error {
	var (
		invalid      *domain.InvalidError
		precondition *domain.PreconditionError
		exhausted    *domain.ExhaustedError
	)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrNotFound):
		return status.Error(codes.NotFound, "not found")
	case errors.Is(err, domain.ErrDraftChanged):
		return status.Error(codes.Aborted, domain.ErrDraftChanged.Error())
	case errors.As(err, &invalid):
		return status.Error(codes.InvalidArgument, invalid.Message)
	case errors.As(err, &precondition):
		return status.Error(codes.FailedPrecondition, precondition.Message)
	case errors.As(err, &exhausted):
		return status.Error(codes.ResourceExhausted, exhausted.Message)
	case errors.Is(err, collection.ErrInvalidQuery):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "canceled")
	}
	// The Mockup service has answered.
	if _, ok := status.FromError(err); ok {
		return err
	}
	s.logger.Error("design request failed", "err", err)
	return status.Error(codes.Internal, "an internal error occurred")
}
