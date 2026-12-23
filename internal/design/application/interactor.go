// Package application holds the use cases of the Design service.
package application

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"slices"

	"github.com/tuannm99/podzone/internal/design/config"
	"github.com/tuannm99/podzone/internal/design/domain"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
)

type Usecase interface {
	// CreateUpload returns the design and the URL to which its file goes.
	CreateUpload(
		ctx context.Context, scope domain.Scope, name string, size int64, drawn bool,
	) (*domain.Design, string, error)
	CompleteUpload(ctx context.Context, scope domain.Scope, id string) (*domain.Design, error)
	ListDesigns(
		ctx context.Context,
		scope domain.Scope,
		query collection.Query,
	) (collection.Page[domain.Design], error)
	GetDesign(ctx context.Context, scope domain.Scope, id string) (*domain.Design, error)

	// GetDraft returns a draft with the number 0 when the product has none.
	GetDraft(ctx context.Context, scope domain.Scope, productID string) (*OpenDraft, error)
	// SaveDraft returns the new number.
	SaveDraft(ctx context.Context, cmd SaveDraftCmd) (int64, error)
	// PublishDraft returns the id of the revision in the Mockup service.
	PublishDraft(ctx context.Context, cmd PublishDraftCmd) (string, error)
}

// OpenDraft has the designs of its document. Some may be missing.
type OpenDraft struct {
	domain.Draft
	Designs []domain.Design
}

type SaveDraftCmd struct {
	Scope      domain.Scope
	ProductID  string
	TemplateID string
	Document   string
	// Number is that of the draft that was changed.
	Number int64
}

type PublishDraftCmd struct {
	Scope     domain.Scope
	ProductID string
	Number    int64
	// Drawn are the designs that the editor drew, by side.
	Drawn map[string]string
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
	drawn bool,
) (*domain.Design, string, error) {
	id, err := i.ids.NewID("design")
	if err != nil {
		return nil, "", err
	}
	design, err := domain.NewDesign(id.String(), scope, name, size, drawn)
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

func (i *Interactor) GetDraft(ctx context.Context, scope domain.Scope, productID string) (*OpenDraft, error) {
	draft, err := i.repo.GetDraft(ctx, scope, productID)
	if errors.Is(err, domain.ErrNotFound) {
		return &OpenDraft{Draft: domain.Draft{Scope: scope, ProductID: productID}}, nil
	}
	if err != nil {
		return nil, err
	}
	ids := draft.Document.DesignIDs()
	designs, err := i.repo.GetReadyDesigns(ctx, scope, ids)
	if err != nil {
		return nil, err
	}
	open := &OpenDraft{Draft: *draft}
	for _, id := range ids {
		if design, ok := designs[id]; ok {
			open.Designs = append(open.Designs, design)
		}
	}
	return open, nil
}

func (i *Interactor) SaveDraft(ctx context.Context, cmd SaveDraftCmd) (int64, error) {
	document, err := domain.ParseDocument(cmd.Document)
	if err != nil {
		return 0, err
	}
	draft, err := domain.NewDraft(cmd.Scope, cmd.ProductID, cmd.TemplateID, *document, cmd.Number)
	if err != nil {
		return 0, err
	}
	designs, err := i.pictures(ctx, cmd.Scope, document.DesignIDs())
	if err != nil {
		return 0, err
	}
	for _, design := range designs {
		if design.Drawn {
			return 0, &domain.InvalidError{Message: "a layer cannot use a file that was drawn for printing"}
		}
	}
	return i.repo.SaveDraft(ctx, *draft)
}

// pictures returns the designs, which must all belong to the store and be ready.
func (i *Interactor) pictures(
	ctx context.Context,
	scope domain.Scope,
	ids []string,
) (map[string]domain.Design, error) {
	designs, err := i.repo.GetReadyDesigns(ctx, scope, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, ok := designs[id]; !ok {
			return nil, &domain.InvalidError{Message: "a picture of the design does not exist any more; remove its layer"}
		}
	}
	return designs, nil
}

func (i *Interactor) PublishDraft(ctx context.Context, cmd PublishDraftCmd) (string, error) {
	draft, err := i.repo.GetDraft(ctx, cmd.Scope, cmd.ProductID)
	if err != nil {
		return "", err
	}
	if draft.Number != cmd.Number {
		return "", domain.ErrDraftChanged
	}
	designs, err := i.pictures(ctx, cmd.Scope, slices.Concat(
		draft.Document.DesignIDs(), slices.Collect(maps.Values(cmd.Drawn)),
	))
	if err != nil {
		return "", err
	}
	template, err := i.mockups.GetTemplate(ctx, draft.TemplateID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", &domain.InvalidError{Message: "the product template does not exist any more; choose another one"}
	}
	if err != nil {
		return "", err
	}
	placed, err := draft.Document.Placements(*template, designs, cmd.Drawn)
	if err != nil {
		return "", err
	}
	id, err := i.mockups.CreateRevision(ctx, domain.NewRevision{
		Scope: cmd.Scope, ProductID: draft.ProductID, TemplateID: draft.TemplateID, Placed: placed,
	})
	if err != nil {
		return "", err
	}
	return id, i.repo.SaveVersion(ctx, *draft, id)
}
