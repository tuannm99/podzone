// Package catalog is the program of the same name: the blank products that designs are printed on, such as a T-shirt.
// They are the same for all workspaces, so it knows none of them. It has no database: a product is a file in the
// storage. See docs/09-pzep/PZEP-0064-catalog.md.
package catalog

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/storage"

	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

const (
	// linkLifetime is that of links to photos. The editor asks again when they end, so this is also how long a guest
	// can go on without us.
	linkLifetime = 30 * time.Minute
	// fresh is how old an answer may be, and how long a new import may take to show up.
	fresh = 30 * time.Second
	// stale is for how long an old answer does when the storage is away. Its links still work for a while then.
	stale = 10 * time.Minute
	// mostAnswers is far more than there are products, as anybody can ask for old versions.
	mostAnswers = 1000
)

// Files is the storage.
type Files interface {
	storage.ObjectStore
	storage.Linker
}

// Service answers browsers.
type Service struct {
	files  Files
	blanks blanks.Reader
	// Stopping is set when no new requests should come.
	Stopping atomic.Bool

	mu   sync.Mutex
	kept map[string]kept

	answered, late, failed atomic.Int64
}

type kept struct {
	body []byte
	at   time.Time
}

// New makes the service.
func New(files Files) *Service {
	return &Service{files: files, blanks: blanks.Reader{Files: files}, kept: map[string]kept{}}
}

// Handler has the public routes, and those for the cluster.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /public/product-templates", func(w http.ResponseWriter, r *http.Request) {
		s.serve(w, r, "", func(ctx context.Context) (any, error) { return s.list(ctx) })
	})
	mux.HandleFunc("GET /public/product-templates/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			refuse(w, http.StatusBadRequest, "invalid_id", "The id is not a UUID.")
			return
		}
		s.serve(w, r, id.String(), func(ctx context.Context) (any, error) { return s.one(ctx, id) })
	})
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, _ *http.Request) {
		if s.Stopping.Load() {
			http.Error(w, "stopping", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("GET /metrics", s.serveMetrics)
	return mux
}

type summary struct {
	ID          uuid.UUID `json:"id"`
	Key         string    `json:"key"`
	Name        string    `json:"name"`
	ProductType string    `json:"productType"`
	// PhotoURL is the photo of the first side.
	PhotoURL string                 `json:"photoUrl"`
	Sides    []design.TemplateSide  `json:"sides"`
	Colors   []design.TemplateColor `json:"colors"`
}

// list has the newest version of each product, by name.
func (s *Service) list(ctx context.Context) ([]summary, error) {
	latest, err := blanks.Latest(ctx, s.files)
	if err != nil {
		return nil, err
	}
	out := make([]summary, 0, len(latest))
	for _, id := range latest {
		template, err := s.blanks.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		one := summary{
			ID: template.ID, Key: template.Key, Name: template.Name, ProductType: template.ProductType,
			Sides: template.Sides, Colors: template.Colors,
		}
		if view, ok := template.View(template.Sides[0].View); ok {
			if one.PhotoURL, err = s.link(ctx, view.Base); err != nil {
				return nil, err
			}
		}
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b summary) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Key, b.Key))
	})
	return out, nil
}

type output struct {
	design.Template
	MinDPI  int `json:"minDpi"`
	WarnDPI int `json:"warnDpi"`
	// ExpiresAt is when the links to its files end.
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *Service) one(ctx context.Context, id uuid.UUID) (output, error) {
	template, err := s.blanks.Get(ctx, id)
	if err != nil {
		return output{}, err
	}
	expires := time.Now().Add(linkLifetime)
	var failure error
	views := make([]design.TemplateView, 0, len(template.Views))
	for _, view := range template.Views {
		views = append(views, view.WithFiles(func(key string, _ bool) string {
			url, err := s.link(ctx, key)
			if err != nil {
				failure = err
			}
			return url
		}))
	}
	template.Views = views
	return output{
		Template: template, MinDPI: design.MinDPI, WarnDPI: design.WarnDPI, ExpiresAt: expires,
	}, failure
}

func (s *Service) link(ctx context.Context, key string) (string, error) {
	return s.files.DownloadURL(ctx, blanks.Owner, key, "", linkLifetime)
}

// serve keeps the answer for the next one who asks, as one product has a hundred links to sign.
func (s *Service) serve(
	w http.ResponseWriter, r *http.Request, key string, find func(ctx context.Context) (any, error),
) {
	s.mu.Lock()
	old, known := s.kept[key]
	s.mu.Unlock()
	if known && time.Since(old.at) < fresh {
		s.answered.Add(1)
		send(w, http.StatusOK, old.body)
		return
	}
	at := time.Now()
	found, err := find(r.Context())
	if errors.Is(err, blanks.ErrNotFound) {
		refuse(w, http.StatusNotFound, "not_found", "The product template does not exist.")
		return
	}
	var body []byte
	if err == nil {
		body, err = json.Marshal(map[string]any{"data": found})
	}
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		slog.Error("catalog", "path", r.URL.Path, "error", err)
		if known && time.Since(old.at) < stale {
			s.late.Add(1)
			send(w, http.StatusOK, old.body)
			return
		}
		s.failed.Add(1)
		refuse(w, http.StatusServiceUnavailable, "unavailable", "The blank products cannot be read now. Try again.")
		return
	}
	s.mu.Lock()
	if len(s.kept) >= mostAnswers {
		clear(s.kept)
	}
	s.kept[key] = kept{body: body, at: at}
	s.mu.Unlock()
	s.answered.Add(1)
	send(w, http.StatusOK, body)
}

func send(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// The links in it end.
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = bytes.NewReader(body).WriteTo(w)
}

func refuse(w http.ResponseWriter, status int, code, message string) {
	body, err := json.Marshal(map[string]any{"error": map[string]string{"code": code, "message": message}})
	if err != nil {
		panic(err) // Texts always work.
	}
	send(w, status, body)
}

func (s *Service) serveMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintln(w, "# HELP catalog_answers_total Answers. Late ones are old, as the storage was away.")
	fmt.Fprintln(w, "# TYPE catalog_answers_total counter")
	fmt.Fprintf(w, "catalog_answers_total{outcome=\"good\"} %d\n", s.answered.Load())
	fmt.Fprintf(w, "catalog_answers_total{outcome=\"late\"} %d\n", s.late.Load())
	fmt.Fprintf(w, "catalog_answers_total{outcome=\"failed\"} %d\n", s.failed.Load())
}
