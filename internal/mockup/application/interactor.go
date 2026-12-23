// Package application holds the use cases of the mockup platform.
package application

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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

	// CreateRevision copies the art, whose keys are those of the Design service.
	CreateRevision(ctx context.Context, cmd CreateRevisionCmd) (*RenderedRevision, error)
	ListRevisions(
		ctx context.Context,
		scope domain.Scope,
		productID string,
		query collection.Query,
	) (collection.Page[RenderedRevision], error)
	GetRevision(ctx context.Context, scope domain.Scope, id string) (*RenderedRevision, error)
	// RenderRevision makes the photo of each side that has a design, and the views. Without
	// views it adds one scene.
	RenderRevision(
		ctx context.Context,
		scope domain.Scope,
		id string,
		colors []string,
		views []string,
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
	designs domain.DesignFiles
	ids     ddd.IDGenerator
	clock   ddd.Clock
	cfg     config.Config
}

var _ Usecase = (*Interactor)(nil)

func NewInteractor(
	repo domain.Repository,
	objects domain.ObjectStore,
	designs domain.DesignFiles,
	ids ddd.IDGenerator,
	clock ddd.Clock,
	cfg config.Config,
) *Interactor {
	return &Interactor{repo: repo, objects: objects, designs: designs, ids: ids, clock: clock, cfg: cfg}
}

func (i *Interactor) ListTemplates(ctx context.Context) ([]domain.Template, error) {
	return i.repo.ListLatestTemplates(ctx)
}

func (i *Interactor) GetTemplate(ctx context.Context, id string) (*domain.Template, error) {
	return i.repo.GetTemplate(ctx, id)
}

func (i *Interactor) CreateRevision(ctx context.Context, cmd CreateRevisionCmd) (*RenderedRevision, error) {
	template, err := i.repo.GetTemplate(ctx, cmd.TemplateID)
	if err != nil {
		return nil, err
	}
	if len(cmd.Placements) > len(template.Sides) {
		return nil, &domain.InvalidError{Message: "there are more placements than sides"}
	}
	placements, designKeys := slices.Clone(cmd.Placements), make(map[string]string, 2*len(cmd.Placements))
	for index := range placements {
		design := placements[index].Art
		art, err := design.CopyFor(cmd.Scope)
		if err != nil {
			return nil, err
		}
		designKeys[art.Key], designKeys[art.PreviewKey] = design.Key, design.PreviewKey
		placements[index].Art = art
	}
	id, err := i.ids.NewID("revision")
	if err != nil {
		return nil, err
	}
	revision, err := domain.NewRevision(id.String(), cmd.Scope, cmd.ProductID, *template, placements)
	if err != nil {
		return nil, err
	}
	for key, designKey := range designKeys {
		if err := i.copyDesign(ctx, designKey, key); err != nil {
			return nil, err
		}
	}
	revision.CreatedAt = i.clock.Now()
	if err := i.repo.CreateRevision(ctx, *revision); err != nil {
		return nil, err
	}
	return &RenderedRevision{Revision: *revision}, nil
}

func (i *Interactor) copyDesign(ctx context.Context, designKey string, key string) error {
	_, err := i.objects.Size(ctx, key)
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := i.designs.CopyDesign(ctx, designKey, key); err != nil {
		return fmt.Errorf("copy design: %w", err)
	}
	return nil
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
	views []string,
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
	photos, err := template.ViewsFor(*revision, views)
	if err != nil {
		return nil, err
	}
	jobs := make([]domain.Job, 0, len(photos)*len(names)+len(revision.Placements))
	for _, view := range photos {
		for _, name := range names {
			jobID, err := i.ids.NewID("job")
			if err != nil {
				return nil, err
			}
			jobs = append(jobs, domain.NewMockupJob(jobID.String(), *revision, view, name))
		}
	}
	for _, placement := range revision.Placements {
		jobID, err := i.ids.NewID("job")
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, domain.NewPrintJob(jobID.String(), *revision, placement))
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
		file, ok := revision.printFile(placement.Side)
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
	for _, placement := range revision.Placements {
		if placement.DPI < i.cfg.MinDPI {
			problems = append(problems, fmt.Sprintf(
				"the design on side %q has %.0f DPI and needs at least %.0f; make it smaller or upload a larger file",
				placement.Side, placement.DPI, i.cfg.MinDPI,
			))
		}
		if _, ok := revision.printFile(placement.Side); !ok {
			problems = append(problems, fmt.Sprintf("the print file of side %q is not ready", placement.Side))
		}
	}
	main := template.MainViews(revision.Revision)
	for _, view := range template.Views {
		if missing := revision.unfinished(view.Name, colors, slices.Contains(main, view.Name)); len(missing) > 0 {
			problems = append(problems, fmt.Sprintf(
				"the mockup %q is not ready in %s", view.Name, strings.Join(missing, ", "),
			))
		}
	}
	if len(problems) > 0 {
		return problems, nil
	}
	err = i.repo.KeepRevision(ctx, cmd.Scope, revision.ID, len(revision.Renders))
	if errors.Is(err, domain.ErrNotFound) {
		return []string{"the images were too old and are gone; generate them again"}, nil
	}
	return nil, err
}

func (r RenderedRevision) printFile(side string) (domain.Job, bool) {
	index := slices.IndexFunc(r.Renders, func(job domain.Job) bool {
		return job.Kind == domain.JobPrint && job.Side == side && job.Status == domain.JobDone
	})
	if index < 0 {
		return domain.Job{}, false
	}
	return r.Renders[index], true
}

// unfinished returns the colors in which the photo is not done. A photo that is not needed
// counts only if somebody asked for it.
func (r RenderedRevision) unfinished(view string, colors []string, needed bool) []string {
	var out []string
	for _, color := range colors {
		index := slices.IndexFunc(r.Renders, func(job domain.Job) bool {
			return job.Kind == domain.JobMockup && job.View == view && job.Color == color
		})
		if index < 0 && needed || index >= 0 && r.Renders[index].Status != domain.JobDone {
			out = append(out, color)
		}
	}
	return out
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
