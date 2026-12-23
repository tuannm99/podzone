package grpchandler

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tuannm99/podzone/internal/design/application"
	"github.com/tuannm99/podzone/internal/design/domain"
	pbcommonv1 "github.com/tuannm99/podzone/pkg/api/proto/common/v1"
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
	logger  pdlog.Logger
}

func NewServer(
	usecase application.Usecase,
	authz pdstoreauth.Authorizer,
	objects domain.ObjectStore,
	logger pdlog.Logger,
) *Server {
	return &Server{usecase: usecase, authz: authz, objects: objects, logger: logger}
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
	design, url, err := s.usecase.CreateUpload(ctx, scope, req.Name, req.SizeBytes)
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
	page, err := s.usecase.ListDesigns(ctx, scope, toQuery(req.Collection))
	if err != nil {
		return nil, s.statusOf(err)
	}
	response := &pbdesignv1.ListDesignsResponse{PageInfo: toPageInfo(page)}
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

func (s *Server) CreateRevision(
	ctx context.Context,
	req *pbdesignv1.CreateRevisionRequest,
) (*pbdesignv1.CreateRevisionResponse, error) {
	scope, err := s.require(ctx, req, permissionUpdate)
	if err != nil {
		return nil, err
	}
	placements := make([]domain.Placement, 0, len(req.Placements))
	for _, placement := range req.Placements {
		placements = append(placements, domain.Placement{
			Side:            placement.GetSide(),
			DesignID:        placement.GetDesignId(),
			CenterXMM:       placement.GetCenterXMm(),
			CenterYMM:       placement.GetCenterYMm(),
			WidthMM:         placement.GetWidthMm(),
			RotationDegrees: placement.GetRotationDegrees(),
		})
	}
	id, err := s.usecase.CreateRevision(ctx, application.CreateRevisionCmd{
		Scope: scope, ProductID: req.ProductId, TemplateID: req.TemplateId, Placements: placements,
	})
	if err != nil {
		return nil, s.statusOf(err)
	}
	return &pbdesignv1.CreateRevisionResponse{RevisionId: id}, nil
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
	out.PreviewUrl, err = s.objects.DownloadURL(ctx, design.Image.PreviewKey, "")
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

func toQuery(request *pbcommonv1.CollectionRequest) collection.Query {
	query := collection.Query{
		Page:          int(request.GetPage()),
		PageSize:      int(request.GetPageSize()),
		Search:        request.GetSearch(),
		SortBy:        request.GetSortBy(),
		SortDirection: collection.SortDescending,
	}
	if request.GetSortDirection() == pbcommonv1.SortDirection_SORT_DIRECTION_ASC {
		query.SortDirection = collection.SortAscending
	}
	return query.Normalize()
}

func toPageInfo[T any](page collection.Page[T]) *pbcommonv1.PageInfo {
	return &pbcommonv1.PageInfo{
		Total: page.Total, Page: int32(page.Page), PageSize: int32(page.PageSize),
		TotalPages: int32(page.TotalPages), HasNext: page.HasNext, HasPrevious: page.HasPrevious,
	}
}
