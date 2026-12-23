// Package application holds the use cases of the Design service.
package application

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/tuannm99/podzone/internal/design/config"
	"github.com/tuannm99/podzone/internal/design/domain"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
)

// More than any product has sides.
const maxPlacements = 20

type Usecase interface {
	// CreateUpload returns the design and the URL to which its file goes.
	CreateUpload(ctx context.Context, scope domain.Scope, name string, size int64) (*domain.Design, string, error)
	CompleteUpload(ctx context.Context, scope domain.Scope, id string) (*domain.Design, error)
	ListDesigns(
		ctx context.Context,
		scope domain.Scope,
		query collection.Query,
	) (collection.Page[domain.Design], error)
	GetDesign(ctx context.Context, scope domain.Scope, id string) (*domain.Design, error)
	// CreateRevision returns the id of the revision in the Mockup service.
	CreateRevision(ctx context.Context, cmd CreateRevisionCmd) (string, error)
}

type CreateRevisionCmd struct {
	Scope      domain.Scope
	ProductID  string
	TemplateID string
	Placements []domain.Placement
}

type Interactor struct {
	repo    domain.Repository
	objects domain.ObjectStore
	mockups domain.MockupService
	ids     ddd.IDGenerator
	clock   ddd.Clock
	cfg     config.Config
}

var _ Usecase = (*Interactor)(nil)

func NewInteractor(
	repo domain.Repository,
	objects domain.ObjectStore,
	mockups domain.MockupService,
	ids ddd.IDGenerator,
	clock ddd.Clock,
	cfg config.Config,
) *Interactor {
	return &Interactor{repo: repo, objects: objects, mockups: mockups, ids: ids, clock: clock, cfg: cfg}
}

func (i *Interactor) CreateUpload(
	ctx context.Context,
	scope domain.Scope,
	name string,
	size int64,
) (*domain.Design, string, error) {
	id, err := i.ids.NewID("design")
	if err != nil {
		return nil, "", err
	}
	design, err := domain.NewDesign(id.String(), scope, name, size)
	if err != nil {
		return nil, "", err
	}
	design.CreatedAt = i.clock.Now()
	url, err := i.objects.UploadURL(ctx, design.UploadKey, size)
	if err != nil {
		return nil, "", err
	}
	if err := i.repo.CreateDesign(ctx, *design); err != nil {
		return nil, "", err
	}
	return design, url, nil
}

func (i *Interactor) CompleteUpload(
	ctx context.Context,
	scope domain.Scope,
	id string,
) (*domain.Design, error) {
	design, err := i.repo.GetDesign(ctx, scope, id)
	if err != nil || design.Status != domain.DesignUploading {
		return design, err
	}
	if _, err := i.objects.Size(ctx, design.UploadKey); errors.Is(err, fs.ErrNotExist) {
		return nil, &domain.PreconditionError{Message: "the file has not been uploaded"}
	} else if err != nil {
		return nil, err
	}
	if err := i.repo.StartCheck(ctx, scope, id, i.cfg.MaxWaitingChecks); err != nil {
		return nil, err
	}
	return i.repo.GetDesign(ctx, scope, id)
}

func (i *Interactor) ListDesigns(
	ctx context.Context,
	scope domain.Scope,
	query collection.Query,
) (collection.Page[domain.Design], error) {
	return i.repo.ListReadyDesigns(ctx, scope, query)
}

func (i *Interactor) GetDesign(ctx context.Context, scope domain.Scope, id string) (*domain.Design, error) {
	return i.repo.GetDesign(ctx, scope, id)
}

func (i *Interactor) CreateRevision(ctx context.Context, cmd CreateRevisionCmd) (string, error) {
	if len(cmd.Placements) == 0 || len(cmd.Placements) > maxPlacements {
		return "", &domain.InvalidError{Message: "place a design on at least one side, and once on each"}
	}
	revision := domain.NewRevision{Scope: cmd.Scope, ProductID: cmd.ProductID, TemplateID: cmd.TemplateID}
	for _, placement := range cmd.Placements {
		design, err := i.repo.GetDesign(ctx, cmd.Scope, placement.DesignID)
		if err != nil {
			return "", err
		}
		if design.Status != domain.DesignReady {
			return "", &domain.PreconditionError{Message: fmt.Sprintf("design %q is not ready", design.Name)}
		}
		revision.Placed = append(revision.Placed, domain.PlacedDesign{Placement: placement, Design: *design})
	}
	return i.mockups.CreateRevision(ctx, revision)
}
