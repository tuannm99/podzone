package media

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/web"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/media/templates"
)

// templateLifetime is that of the links to photos of a template. The editor asks again when they end, so
// this is also how long a guest can go on without us.
const templateLifetime = 30 * time.Minute

// Mount adds the product templates. They are the same for everybody and hold nothing of a workspace, so
// guests of the editor read them without a login.
func (s *Service) Mount(r *web.Router, state *web.State) {
	public := web.Public(r, state)
	public.Get("/api/public/product-templates", s.listTemplates)
	public.Get("/api/public/product-templates/{id}", s.getTemplate)
}

type templateSummary struct {
	ID          uuid.UUID `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	ProductType string    `json:"productType"`
	// PhotoURL is the photo of the first side.
	PhotoURL string                 `json:"photoUrl"`
	Sides    []design.TemplateSide  `json:"sides"`
	Colors   []design.TemplateColor `json:"colors"`
}

func (s *Service) listTemplates(w http.ResponseWriter, r *http.Request) {
	out, err := s.summaries(r.Context())
	web.Respond(w, http.StatusOK, out, err)
}

func (s *Service) summaries(ctx context.Context) ([]templateSummary, error) {
	latest, err := s.Templates.Latest(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]templateSummary, 0, len(latest))
	for _, template := range latest {
		summary := templateSummary{
			ID: template.ID, Key: template.Key, Name: template.Name, ProductType: template.ProductType,
			Sides: template.Sides, Colors: template.Colors,
		}
		if view, ok := template.View(template.Sides[0].View); ok {
			if summary.PhotoURL, err = s.templateLink(ctx, view.Base); err != nil {
				return nil, err
			}
		}
		out = append(out, summary)
	}
	return out, nil
}

type templateOutput struct {
	design.Template
	MinDPI  int `json:"minDpi"`
	WarnDPI int `json:"warnDpi"`
	// ExpiresAt is when the links to its files end.
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *Service) getTemplate(w http.ResponseWriter, r *http.Request) {
	id, ok := web.RecordID(w, r)
	if !ok {
		return
	}
	template, err := s.Templates.Get(r.Context(), id)
	if errors.Is(err, templates.ErrNotFound) {
		err = action.NotFound("The product template does not exist.")
	}
	if err == nil {
		template, err = s.withLinks(r.Context(), template)
	}
	web.Respond(w, http.StatusOK, templateOutput{
		Template: template, MinDPI: design.MinDPI, WarnDPI: design.WarnDPI, ExpiresAt: time.Now().Add(templateLifetime),
	}, err)
}

func (s *Service) templateLink(ctx context.Context, key string) (string, error) {
	return s.Files.DownloadURL(ctx, templates.Owner, key, "", templateLifetime)
}

// withLinks puts links in the place of storage keys.
func (s *Service) withLinks(ctx context.Context, template design.Template) (design.Template, error) {
	var failure error
	link := func(key string, _ bool) string {
		url, err := s.templateLink(ctx, key)
		if err != nil {
			failure = err
		}
		return url
	}
	views := make([]design.TemplateView, 0, len(template.Views))
	for _, view := range template.Views {
		views = append(views, view.WithFiles(link))
	}
	template.Views = views
	return template, failure
}
