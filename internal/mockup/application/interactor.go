// Package application holds the use cases of the mockup platform.
package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/tuannm99/podzone/internal/mockup/config"
	"github.com/tuannm99/podzone/internal/mockup/domain"
	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/ddd"
)

const maxColorsPerRequest = 50

type Usecase interface {
	ListTemplates(ctx context.Context) ([]domain.Template, error)
	GetTemplate(ctx context.Context, id string) (*domain.Template, error)

	// CreateUpload returns the design and the URL to which its file goes.
	CreateUpload(ctx context.Context, scope domain.Scope, name string, size int64) (*domain.Design, string, error)
	CompleteUpload(ctx context.Context, scope domain.Scope, id string) (*domain.Design, error)
	ListDesigns(
		ctx context.Context,
		scope domain.Scope,
		query collection.Query,
	) (collection.Page[domain.Design], error)
	GetDesign(ctx context.Context, scope domain.Scope, id string) (*domain.Design, error)

	CreateRevision(ctx context.Context, cmd CreateRevisionCmd) (*RenderedRevision, error)
	ListRevisions(
		ctx context.Context,
		scope domain.Scope,
		productID string,
		query collection.Query,
	) (collection.Page[RenderedRevision], error)
	GetRevision(ctx context.Context, scope domain.Scope, id string) (*RenderedRevision, error)
	RenderRevision(
		ctx context.Context,
		scope domain.Scope,
		id string,
		colors []string,
	) (*RenderedRevision, error)
	PrintFiles(ctx context.Context, scope domain.Scope, id string) ([]domain.Job, error)
	// CheckRevision returns why the revision cannot be approved. When nothing speaks
	// against it, its images are kept.
	CheckRevision(ctx context.Context, cmd CheckRevisionCmd) ([]string, error)
}

type CreateRevisionCmd struct {
	Scope      domain.Scope
	ProductID  string
	TemplateID string
	Placements []domain.Placement
}

type CheckRevisionCmd struct {
	Scope      domain.Scope
	RevisionID string
	ProductID  string
	Colors     []string
}

type RenderedRevision struct {
	domain.Revision
	Renders []domain.Job
}

type Interactor struct {
	repo    domain.Repository
	objects domain.ObjectStore
	ids     ddd.IDGenerator
	clock   ddd.Clock
	cfg     config.Config
}

var _ Usecase = (*Interactor)(nil)

func NewInteractor(
	repo domain.Repository,
	objects domain.ObjectStore,
	ids ddd.IDGenerator,
	clock ddd.Clock,
	cfg config.Config,
) *Interactor {
	return &Interactor{repo: repo, objects: objects, ids: ids, clock: clock, cfg: cfg}
}

func (i *Interactor) ListTemplates(ctx context.Context) ([]domain.Template, error) {
	return i.repo.ListLatestTemplates(ctx)
}

func (i *Interactor) GetTemplate(ctx context.Context, id string) (*domain.Template, error) {
	return i.repo.GetTemplate(ctx, id)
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
	if _, err := i.objects.Size(ctx, design.UploadKey); errors.Is(err, domain.ErrNotFound) {
		return nil, &domain.PreconditionError{Message: "the file has not been uploaded"}
	} else if err != nil {
		return nil, err
	}
	jobID, err := i.ids.NewID("job")
	if err != nil {
		return nil, err
	}
	job := domain.NewCheckJob(jobID.String(), *design)
	if err := i.repo.StartCheck(ctx, job, i.cfg.MaxWaitingJobs); err != nil {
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

func (i *Interactor) CreateRevision(ctx context.Context, cmd CreateRevisionCmd) (*RenderedRevision, error) {
	template, err := i.repo.GetTemplate(ctx, cmd.TemplateID)
	if err != nil {
		return nil, err
	}
	if len(cmd.Placements) > len(template.Sides) {
		return nil, &domain.InvalidError{Message: "there are more placements than sides"}
	}
	designs, err := i.designsOf(ctx, cmd.Scope, cmd.Placements)
	if err != nil {
		return nil, err
	}
	id, err := i.ids.NewID("revision")
	if err != nil {
		return nil, err
	}
	revision, err := domain.NewRevision(
		id.String(), cmd.Scope, cmd.ProductID, *template, cmd.Placements, designs,
	)
	if err != nil {
		return nil, err
	}
	revision.CreatedAt = i.clock.Now()
	if err := i.repo.CreateRevision(ctx, *revision); err != nil {
		return nil, err
	}
	return &RenderedRevision{Revision: *revision}, nil
}

func (i *Interactor) designsOf(
	ctx context.Context,
	scope domain.Scope,
	placements []domain.Placement,
) (map[string]domain.Design, error) {
	designs := make(map[string]domain.Design, len(placements))
	for _, placement := range placements {
		if _, ok := designs[placement.DesignID]; ok {
			continue
		}
		design, err := i.repo.GetDesign(ctx, scope, placement.DesignID)
		if err != nil {
			return nil, err
		}
		designs[design.ID] = *design
	}
	return designs, nil
}

func (i *Interactor) ListRevisions(
	ctx context.Context,
	scope domain.Scope,
	productID string,
	query collection.Query,
) (collection.Page[RenderedRevision], error) {
	page, err := i.repo.ListRevisions(ctx, scope, productID, query)
	if err != nil {
		return collection.Page[RenderedRevision]{}, err
	}
	items, err := i.withRenders(ctx, page.Items)
	if err != nil {
		return collection.Page[RenderedRevision]{}, err
	}
	return collection.NewPage(items, page.Total, query.Normalize()), nil
}

func (i *Interactor) GetRevision(
	ctx context.Context,
	scope domain.Scope,
	id string,
) (*RenderedRevision, error) {
	revision, err := i.repo.GetRevision(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	rendered, err := i.withRenders(ctx, []domain.Revision{*revision})
	if err != nil {
		return nil, err
	}
	return &rendered[0], nil
}

func (i *Interactor) withRenders(
	ctx context.Context,
	revisions []domain.Revision,
) ([]RenderedRevision, error) {
	ids := make([]string, 0, len(revisions))
	for _, revision := range revisions {
		ids = append(ids, revision.ID)
	}
	renders, err := i.repo.RendersOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]RenderedRevision, 0, len(revisions))
	for _, revision := range revisions {
		out = append(out, RenderedRevision{Revision: revision, Renders: renders[revision.ID]})
	}
	return out, nil
}

func (i *Interactor) RenderRevision(
	ctx context.Context,
	scope domain.Scope,
	id string,
	colors []string,
) (*RenderedRevision, error) {
	revision, err := i.repo.GetRevision(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	template, err := i.repo.GetTemplate(ctx, revision.TemplateID)
	if err != nil {
		return nil, err
	}
	names, unknown := templateColors(*template, colors)
	if len(unknown) > 0 {
		return nil, &domain.PreconditionError{Message: missingColors(unknown)}
	}
	if len(names) == 0 || len(names) > maxColorsPerRequest {
		return nil, &domain.InvalidError{
			Message: fmt.Sprintf("choose between 1 and %d colors", maxColorsPerRequest),
		}
	}
	designs, err := i.designsOf(ctx, scope, revision.Placements)
	if err != nil {
		return nil, err
	}
	jobs := make([]domain.Job, 0, len(revision.Placements)*(len(names)+1))
	add := func(kind string, placement domain.Placement, color string, scene string) error {
		jobID, err := i.ids.NewID("job")
		if err != nil {
			return err
		}
		sha256 := designs[placement.DesignID].Image.SHA256
		jobs = append(jobs, domain.NewRenderJob(jobID.String(), kind, *revision, placement, color, scene, sha256))
		return nil
	}
	for _, placement := range revision.Placements {
		for _, scene := range scenesOf(*template, placement.Side) {
			for _, name := range names {
				if err := add(domain.JobMockup, placement, name, scene); err != nil {
					return nil, err
				}
			}
		}
		if err := add(domain.JobPrint, placement, "", ""); err != nil {
			return nil, err
		}
	}
	if err := i.repo.QueueRenders(ctx, *revision, jobs, i.cfg.MaxWaitingJobs); err != nil {
		return nil, err
	}
	return i.GetRevision(ctx, scope, id)
}

func (i *Interactor) PrintFiles(ctx context.Context, scope domain.Scope, id string) ([]domain.Job, error) {
	revision, err := i.GetRevision(ctx, scope, id)
	if err != nil {
		return nil, err
	}
	files := make([]domain.Job, 0, len(revision.Placements))
	for _, placement := range revision.Placements {
		file, ok := revision.finished(domain.JobPrint, placement.Side, "", "")
		if !ok {
			return nil, &domain.PreconditionError{Message: "the print files are not ready"}
		}
		files = append(files, file)
	}
	return files, nil
}

func (i *Interactor) CheckRevision(ctx context.Context, cmd CheckRevisionCmd) ([]string, error) {
	revision, err := i.GetRevision(ctx, cmd.Scope, cmd.RevisionID)
	if err != nil {
		return nil, err
	}
	if revision.ProductID != cmd.ProductID {
		return nil, domain.ErrNotFound
	}
	template, err := i.repo.GetTemplate(ctx, revision.TemplateID)
	if err != nil {
		return nil, err
	}

	var problems []string
	colors, unknown := templateColors(*template, cmd.Colors)
	if len(unknown) > 0 {
		problems = append(problems, missingColors(unknown))
	}
	images := 0
	for _, placement := range revision.Placements {
		if placement.DPI < i.cfg.MinDPI {
			problems = append(problems, fmt.Sprintf(
				"the design on side %q has %.0f DPI and needs at least %.0f; make it smaller or upload a larger file",
				placement.Side, placement.DPI, i.cfg.MinDPI,
			))
		}
		var missing []string
		scenes := scenesOf(*template, placement.Side)
		for _, color := range colors {
			if slices.ContainsFunc(scenes, func(scene string) bool {
				_, ok := revision.finished(domain.JobMockup, placement.Side, color, scene)
				return !ok
			}) {
				missing = append(missing, color)
			}
		}
		if len(missing) > 0 {
			problems = append(problems, fmt.Sprintf(
				"side %q does not have all mockups yet in %s", placement.Side, strings.Join(missing, ", "),
			))
		}
		if _, ok := revision.finished(domain.JobPrint, placement.Side, "", ""); !ok {
			problems = append(problems, fmt.Sprintf("the print file of side %q is not ready", placement.Side))
		}
		images += len(colors)*len(scenes) + 1
	}
	if len(problems) > 0 {
		return problems, nil
	}
	err = i.repo.KeepRevision(ctx, cmd.Scope, revision.ID, images)
	if errors.Is(err, domain.ErrNotFound) {
		return []string{"the images were too old and are gone; generate them again"}, nil
	}
	return nil, err
}

func (r RenderedRevision) finished(kind, side, color, scene string) (domain.Job, bool) {
	index := slices.IndexFunc(r.Renders, func(job domain.Job) bool {
		return job.Kind == kind && job.Side == side && job.Color == color && job.Scene == scene &&
			job.Status == domain.JobDone
	})
	if index < 0 {
		return domain.Job{}, false
	}
	return r.Renders[index], true
}

// scenesOf returns the names of all photos of a side. The empty one is the side itself.
func scenesOf(template domain.Template, sideName string) []string {
	names := []string{""}
	side, _ := template.Side(sideName)
	for _, scene := range side.Scenes {
		names = append(names, scene.Name)
	}
	return names
}

// templateColors returns the names as the template writes them, each once.
func templateColors(template domain.Template, wanted []string) (names []string, unknown []string) {
	for _, name := range wanted {
		color, ok := template.Color(name)
		if !ok {
			if !slices.Contains(unknown, name) {
				unknown = append(unknown, name)
			}
			continue
		}
		if !slices.Contains(names, color.Name) {
			names = append(names, color.Name)
		}
	}
	return names, unknown
}

func missingColors(names []string) string {
	return "the product template does not have these colors: " + strings.Join(names, ", ")
}
