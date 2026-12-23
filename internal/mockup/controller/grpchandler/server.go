package grpchandler

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tuannm99/podzone/internal/mockup/application"
	"github.com/tuannm99/podzone/internal/mockup/config"
	"github.com/tuannm99/podzone/internal/mockup/domain"
	pbcommonv1 "github.com/tuannm99/podzone/pkg/api/proto/common/v1"
	pbmockupv1 "github.com/tuannm99/podzone/pkg/api/proto/mockup/v1"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

const (
	permissionRead      = "store_config:read"
	permissionUpdate    = "store_config:update"
	permissionReadStore = "store:read"
)

type Server struct {
	pbmockupv1.UnimplementedMockupServiceServer
	usecase application.Usecase
	authz   Authorizer
	objects domain.ObjectStore
	cfg     config.Config
	logger  pdlog.Logger
}

func NewServer(
	usecase application.Usecase,
	authz Authorizer,
	objects domain.ObjectStore,
	cfg config.Config,
	logger pdlog.Logger,
) *Server {
	return &Server{usecase: usecase, authz: authz, objects: objects, cfg: cfg, logger: logger}
}

type scoped interface {
	GetTenantId() string
	GetStoreId() string
}

func (s *Server) require(ctx context.Context, req scoped, permission string) (domain.Scope, error) {
	scope := domain.Scope{TenantID: req.GetTenantId(), StoreID: req.GetStoreId()}
	return scope, s.authz.RequireStore(ctx, scope, permission)
}

func (s *Server) ListTemplates(
	ctx context.Context,
	_ *pbmockupv1.ListTemplatesRequest,
) (*pbmockupv1.ListTemplatesResponse, error) {
	if err := s.authz.RequireUser(ctx); err != nil {
		return nil, err
	}
	templates, err := s.usecase.ListTemplates(ctx)
	if err != nil {
		return nil, s.statusOf(err)
	}
	response := &pbmockupv1.ListTemplatesResponse{WarnDpi: s.cfg.WarnDPI, MinDpi: s.cfg.MinDPI}
	for _, template := range templates {
		converted, err := s.template(ctx, template)
		if err != nil {
			return nil, s.statusOf(err)
		}
		response.Templates = append(response.Templates, converted)
	}
	return response, nil
}

func (s *Server) GetTemplate(
	ctx context.Context,
	req *pbmockupv1.GetTemplateRequest,
) (*pbmockupv1.Template, error) {
	if err := s.authz.RequireUser(ctx); err != nil {
		return nil, err
	}
	template, err := s.usecase.GetTemplate(ctx, req.Id)
	if err != nil {
		return nil, s.statusOf(err)
	}
	converted, err := s.template(ctx, *template)
	return converted, s.statusOf(err)
}

func (s *Server) CreateDesignUpload(
	ctx context.Context,
	req *pbmockupv1.CreateDesignUploadRequest,
) (*pbmockupv1.CreateDesignUploadResponse, error) {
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
	return &pbmockupv1.CreateDesignUploadResponse{Design: converted, UploadUrl: url}, nil
}

func (s *Server) CompleteDesignUpload(
	ctx context.Context,
	req *pbmockupv1.CompleteDesignUploadRequest,
) (*pbmockupv1.Design, error) {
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
	req *pbmockupv1.ListDesignsRequest,
) (*pbmockupv1.ListDesignsResponse, error) {
	scope, err := s.require(ctx, req, permissionRead)
	if err != nil {
		return nil, err
	}
	page, err := s.usecase.ListDesigns(ctx, scope, toQuery(req.Collection))
	if err != nil {
		return nil, s.statusOf(err)
	}
	response := &pbmockupv1.ListDesignsResponse{PageInfo: toPageInfo(page)}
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
	req *pbmockupv1.GetDesignRequest,
) (*pbmockupv1.Design, error) {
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
	req *pbmockupv1.CreateRevisionRequest,
) (*pbmockupv1.Revision, error) {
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
	revision, err := s.usecase.CreateRevision(ctx, application.CreateRevisionCmd{
		Scope: scope, ProductID: req.ProductId, TemplateID: req.TemplateId, Placements: placements,
	})
	return s.revision(ctx, revision, err)
}

func (s *Server) ListRevisions(
	ctx context.Context,
	req *pbmockupv1.ListRevisionsRequest,
) (*pbmockupv1.ListRevisionsResponse, error) {
	scope, err := s.require(ctx, req, permissionRead)
	if err != nil {
		return nil, err
	}
	page, err := s.usecase.ListRevisions(ctx, scope, req.ProductId, toQuery(req.Collection))
	if err != nil {
		return nil, s.statusOf(err)
	}
	response := &pbmockupv1.ListRevisionsResponse{PageInfo: toPageInfo(page)}
	for index := range page.Items {
		converted, err := s.revision(ctx, &page.Items[index], nil)
		if err != nil {
			return nil, err
		}
		response.Revisions = append(response.Revisions, converted)
	}
	return response, nil
}

func (s *Server) GetRevision(
	ctx context.Context,
	req *pbmockupv1.GetRevisionRequest,
) (*pbmockupv1.Revision, error) {
	scope, err := s.require(ctx, req, permissionRead)
	if err != nil {
		return nil, err
	}
	revision, err := s.usecase.GetRevision(ctx, scope, req.Id)
	return s.revision(ctx, revision, err)
}

func (s *Server) RenderRevision(
	ctx context.Context,
	req *pbmockupv1.RenderRevisionRequest,
) (*pbmockupv1.Revision, error) {
	scope, err := s.require(ctx, req, permissionUpdate)
	if err != nil {
		return nil, err
	}
	revision, err := s.usecase.RenderRevision(ctx, scope, req.Id, req.Colors)
	return s.revision(ctx, revision, err)
}

func (s *Server) GetPrintFiles(
	ctx context.Context,
	req *pbmockupv1.GetPrintFilesRequest,
) (*pbmockupv1.GetPrintFilesResponse, error) {
	scope, err := s.require(ctx, req, permissionReadStore)
	if err != nil {
		return nil, err
	}
	files, err := s.usecase.PrintFiles(ctx, scope, req.Id)
	if err != nil {
		return nil, s.statusOf(err)
	}
	response := &pbmockupv1.GetPrintFilesResponse{}
	for _, file := range files {
		url, err := s.renderURL(ctx, file)
		if err != nil {
			return nil, s.statusOf(err)
		}
		response.Files = append(response.Files, &pbmockupv1.PrintFile{Side: file.Side, Url: url})
	}
	return response, nil
}

// CheckRevision needs the permission to change, because it keeps the images.
func (s *Server) CheckRevision(
	ctx context.Context,
	req *pbmockupv1.CheckRevisionRequest,
) (*pbmockupv1.CheckRevisionResponse, error) {
	scope, err := s.require(ctx, req, permissionUpdate)
	if err != nil {
		return nil, err
	}
	problems, err := s.usecase.CheckRevision(ctx, application.CheckRevisionCmd{
		Scope: scope, RevisionID: req.Id, ProductID: req.ProductId, Colors: req.Colors,
	})
	if err != nil {
		return nil, s.statusOf(err)
	}
	return &pbmockupv1.CheckRevisionResponse{Problems: problems}, nil
}

func (s *Server) template(ctx context.Context, template domain.Template) (*pbmockupv1.Template, error) {
	out := &pbmockupv1.Template{
		Id: template.ID, Key: template.Key, Version: int32(template.Version), Name: template.Name,
		ProductType: template.ProductType,
	}
	for _, side := range template.Sides {
		converted := &pbmockupv1.TemplateSide{
			Name: side.Name, ImageWidth: int32(side.ImageWidth), ImageHeight: int32(side.ImageHeight),
			PrintWidthMm: side.PrintWidthMM, PrintHeightMm: side.PrintHeightMM,
			DisplacementPx: side.DisplacementPx,
		}
		for _, corner := range side.PrintCorners {
			converted.PrintCorners = append(converted.PrintCorners, &pbmockupv1.Point{X: corner.X, Y: corner.Y})
		}
		for _, layer := range []struct {
			key string
			out *string
		}{
			{side.Layers.Base, &converted.BaseUrl},
			{side.Layers.Mask, &converted.MaskUrl},
			{side.Layers.Shading, &converted.ShadingUrl},
			{side.Layers.Displacement, &converted.DisplacementUrl},
		} {
			var err error
			if *layer.out, err = s.objects.DownloadURL(ctx, layer.key, ""); err != nil {
				return nil, err
			}
		}
		out.Sides = append(out.Sides, converted)
	}
	for _, color := range template.Colors {
		converted := &pbmockupv1.TemplateColor{Name: color.Name, Hex: color.Hex, BaseUrls: map[string]string{}}
		for side, key := range color.Bases {
			url, err := s.objects.DownloadURL(ctx, key, "")
			if err != nil {
				return nil, err
			}
			converted.BaseUrls[side] = url
		}
		out.Colors = append(out.Colors, converted)
	}
	return out, nil
}

func (s *Server) design(ctx context.Context, design domain.Design) (*pbmockupv1.Design, error) {
	out := &pbmockupv1.Design{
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

func (s *Server) revision(
	ctx context.Context,
	revision *application.RenderedRevision,
	err error,
) (*pbmockupv1.Revision, error) {
	if err != nil {
		return nil, s.statusOf(err)
	}
	out := &pbmockupv1.Revision{
		Id: revision.ID, ProductId: revision.ProductID, TemplateId: revision.TemplateID,
		CreatedAt: timestamppb.New(revision.CreatedAt),
	}
	for _, placement := range revision.Placements {
		out.Placements = append(out.Placements, &pbmockupv1.Placement{
			Side: placement.Side, DesignId: placement.DesignID,
			CenterXMm: placement.CenterXMM, CenterYMm: placement.CenterYMM, WidthMm: placement.WidthMM,
			RotationDegrees: placement.RotationDegrees, Dpi: placement.DPI,
		})
	}
	for _, job := range revision.Renders {
		converted := &pbmockupv1.Render{
			Kind: job.Kind, Side: job.Side, Color: job.Color, Scene: job.Scene,
			Status: job.Status, Error: job.Error,
		}
		if job.Status == domain.JobDone {
			if converted.Url, err = s.renderURL(ctx, job); err != nil {
				return nil, s.statusOf(err)
			}
		}
		out.Renders = append(out.Renders, converted)
	}
	return out, nil
}

func (s *Server) renderURL(ctx context.Context, job domain.Job) (string, error) {
	if job.Kind == domain.JobPrint {
		return s.objects.DownloadURL(ctx, job.ResultKey, "print-"+job.Side+".png")
	}
	color := strings.ReplaceAll(strings.ToLower(job.Color), " ", "-")
	photo := job.Side
	if job.Scene != "" {
		photo += "-" + job.Scene
	}
	return s.objects.DownloadURL(ctx, job.ResultKey, "mockup-"+photo+"-"+color+".jpg")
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
	s.logger.Error("mockup request failed", "err", err)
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
