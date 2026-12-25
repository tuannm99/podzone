// Package catalog is the program of the same name: the blank products that designs are printed on, such as a T-shirt.
// They are the same for all workspaces, so it knows none of them. It needs no database: a product is a file in the
// storage. Package manage is the page to add one. See docs/09-pzep/PZEP-0064-catalog.md.
package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/observe"
	"github.com/metap-org/metap/pkg/storage"
	"github.com/metap-org/metap/pkg/web/middleware"
	"golang.org/x/sync/singleflight"

	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/packed"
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
	// pause is how long an old answer is given without a question to a storage that just failed.
	pause = 2 * time.Second
	// patience is how long the storage may take. It is that of nobody's request, as others wait for the same answer.
	patience = 10 * time.Second
	// mostSearches is how many unknown ids are looked up at once, as anybody can invent some.
	mostSearches = 16
)

var errBusy = errors.New("too many unknown ids at once")

// Files is the storage.
type Files interface {
	storage.ObjectStore
	storage.Linker
}

// Service answers browsers.
type Service struct {
	files   Files
	blanks  blanks.Reader
	Metrics *middleware.MetricsRegistry
	// Stopping is set when no new requests should come.
	Stopping atomic.Bool

	mu   sync.Mutex
	kept map[string]kept

	// asking has one question for all who ask the same.
	asking    singleflight.Group
	searching chan struct{}

	answered, late, failed atomic.Int64
}

type page struct{ plain, packed []byte }

type kept struct {
	page
	at time.Time
	// failed is when a newer one could not be made.
	failed time.Time
}

// atOnce is how many requests it works on. While the storage hangs they wait here, each with about 60 KB, so without a
// limit they would take all of its memory.
const atOnce = 500

// New makes the service.
func New(files Files) *Service {
	s := &Service{
		Metrics: middleware.NewMetricsRegistry(),
		files:   files, blanks: blanks.Reader{Files: files},
		kept: map[string]kept{}, searching: make(chan struct{}, mostSearches),
	}
	observe.Counts(s.Metrics, "catalog_answers_total", "Answers. Late ones are old, as the storage was away.",
		"outcome", map[string]*atomic.Int64{"good": &s.answered, "late": &s.late, "failed": &s.failed})
	return s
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
			refuse(w, r, http.StatusBadRequest, "invalid_id", "The id is not a UUID.")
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
	return observe.Around(mux, s.Metrics, atOnce)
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
	if !s.blanks.Knows(id) {
		select {
		case s.searching <- struct{}{}:
			defer func() { <-s.searching }()
		default:
			return output{}, errBusy
		}
	}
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

// serve gives everybody who asks within a moment the same answer, as one product has a hundred links to sign.
func (s *Service) serve(
	w http.ResponseWriter, r *http.Request, key string, find func(ctx context.Context) (any, error),
) {
	s.mu.Lock()
	old, known := s.kept[key]
	s.mu.Unlock()
	if known && time.Since(old.at) < fresh {
		s.answered.Add(1)
		send(w, r, http.StatusOK, old.page)
		return
	}
	usable := known && time.Since(old.at) < stale
	if usable && time.Since(old.failed) < pause {
		s.late.Add(1)
		send(w, r, http.StatusOK, old.page)
		return
	}
	// The first one who asks may leave, and the others still want the answer.
	asked := s.asking.DoChan(key, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), patience)
		defer cancel()
		return s.make(ctx, key, find)
	})
	var result singleflight.Result
	select {
	case result = <-asked:
	case <-r.Context().Done():
		return
	}
	switch found, _ := result.Val.(page); {
	case result.Err == nil:
		s.answered.Add(1)
		send(w, r, http.StatusOK, found)
	case errors.Is(result.Err, blanks.ErrNotFound):
		refuse(w, r, http.StatusNotFound, "not_found", "The product template does not exist.")
	case usable:
		s.late.Add(1)
		send(w, r, http.StatusOK, old.page)
	default:
		s.failed.Add(1)
		refuse(w, r, http.StatusServiceUnavailable, "unavailable", "The blank products cannot be read now. Try again.")
	}
}

// make asks for a new answer and keeps it.
func (s *Service) make(ctx context.Context, key string, find func(ctx context.Context) (any, error)) (page, error) {
	at := time.Now()
	found, err := find(ctx)
	var body []byte
	if err == nil {
		body, err = json.Marshal(map[string]any{"data": found})
	}
	out := page{plain: body, packed: packed.JSON(body)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		if old, known := s.kept[key]; known {
			old.failed = time.Now()
			s.kept[key] = old
		}
		if !errors.Is(err, blanks.ErrNotFound) && !errors.Is(err, errBusy) {
			slog.ErrorContext(ctx, "catalog", "template", key, "error", err)
		}
		return page{}, err
	}
	if len(s.kept) >= mostAnswers {
		clear(s.kept)
	}
	s.kept[key] = kept{page: out, at: at}
	return out, nil
}

func send(w http.ResponseWriter, r *http.Request, status int, what page) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// The links in it end.
	w.Header().Set("Cache-Control", "no-store")
	body := packed.Choose(w.Header(), r, what.plain, what.packed)
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func refuse(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	body, err := json.Marshal(map[string]any{"error": map[string]string{"code": code, "message": message}})
	if err != nil {
		panic(err) // Texts always work.
	}
	send(w, r, status, page{plain: body})
}
