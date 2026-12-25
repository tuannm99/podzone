// Package storefront answers buyers. It knows no database: it asks podzone for the pages of shops and keeps the
// answers, in its memory and in Valkey for the other copies. PZEP-0049 has the reasons.
package storefront

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/metap-org/metap/pkg/kit/errcode"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/singleflight"

	"github.com/tuannm99/podzone/internal/packed"
	"github.com/tuannm99/podzone/internal/stream"
)

const (
	jsonType = "application/json"

	// fresh is how long nobody asks podzone again, when nobody tells us of changes.
	fresh = 10 * time.Second
	// settled is the same when we hear of each change. It has an end in case that podzone could not tell of one.
	settled = 5 * time.Minute
	// soonOld is how long after that a buyer still gets the page and does not wait for the new one.
	soonOld = 50 * time.Second
	// keep is how long a page can stand in for podzone when that is away.
	keep = 24 * time.Hour
	// look is how long a copy does not look for what another copy put into Valkey.
	look = time.Second
	// pause is how long a page does not ask podzone again after podzone failed.
	pause = 5 * time.Second

	askTimeout = 5 * time.Second
	// maxAsking is how many requests one copy has at podzone at the same time.
	maxAsking = 64
	// maxBody is more than a photo has.
	maxBody = 16 << 20
	// lastPage and longest are limits of podzone. What is over them would only fill the memory.
	lastPage = 1000
	longest  = 512
)

// Service is the storefront.
type Service struct {
	podzone *url.URL
	client  *http.Client
	memory  *memory
	shared  *Valkey
	asking  singleflight.Group
	changed changes
	// views takes the views of products. Without it nobody counts them.
	views      *kgo.Client
	viewsTopic string
	// Stopping makes /ready say no.
	Stopping atomic.Bool

	fromMemory, fromShared, fromPodzone, old, failed atomic.Int64
	viewsTaken, viewsLost                            atomic.Int64
}

// New asks podzone at the address. It uses up to memoryBytes for answers. shared may be nil.
func New(podzone string, memoryBytes int, shared *Valkey) (*Service, error) {
	at, err := url.Parse(podzone)
	if err != nil {
		return nil, err
	}
	if at.Host == "" {
		return nil, fmt.Errorf("%q is no address of podzone", podzone)
	}
	return &Service{
		podzone: at,
		client: &http.Client{
			Timeout: askTimeout,
			Transport: &http.Transport{
				MaxConnsPerHost: maxAsking, MaxIdleConnsPerHost: maxAsking, IdleConnTimeout: time.Minute,
			},
			// podzone sends nobody elsewhere. If it did, we would ask a stranger.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		memory: newMemory(memoryBytes),
		shared: shared,
	}, nil
}

// elsewhereHeader is that of metap (web.HeaderTenantElsewhere), which would bring all of metap in here.
const elsewhereHeader = "X-Tenant-Elsewhere"

// elsewhere is a workspace that podzone does not serve, as it is in another cell. cellproxy sends the request there.
type elsewhere string

func (e elsewhere) Error() string { return "the workspace " + string(e) + " is in another cell" }

func misdirected(w http.ResponseWriter, err error) bool {
	var other elsewhere
	if !errors.As(err, &other) {
		return false
	}
	w.Header().Set(elsewhereHeader, string(other))
	w.Header().Set("Cache-Control", "no-store")
	httpx.ServiceErrorResponse(w, http.StatusMisdirectedRequest, errcode.TenantElsewhere,
		"The shop is in another cell.", nil)
	return true
}

// Handler has the routes. They are those of podzone, so the web app does not know who answers.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /public/shops/{shop}", func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		query, search := url.Values{}, strings.TrimSpace(r.URL.Query().Get("search"))
		if page = min(max(page, 1), lastPage); page > 1 {
			query.Set("page", strconv.Itoa(page))
		}
		if search != "" {
			query.Set("search", search)
		}
		// Guests make up words to search for, so those stay out of Valkey.
		s.serve(w, r, query, kind{shared: search == ""})
	})
	mux.HandleFunc("GET /public/shops/{shop}/products/{id}", func(w http.ResponseWriter, r *http.Request) {
		s.serve(w, r, nil, kind{shared: true})
	})
	mux.HandleFunc("POST /public/shops/{shop}/products/{id}/views", s.serveView)
	mux.HandleFunc("GET /public/photos/{store}/{name}", func(w http.ResponseWriter, r *http.Request) {
		s.serve(w, r, nil, kind{forever: true})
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

type kind struct {
	// shared answers go to the other copies too.
	shared bool
	// forever is a file whose name changes with its content.
	forever bool
}

// question is what podzone gets asked. Only what is in here may change the answer, as others get it too: no
// cookie, no login, no workspace from a header.
type question struct {
	kind
	host, path string
	// caller is who asks, for the rate limit of podzone. It is no part of the key.
	caller string
}

func (q question) key() string { return q.host + q.path }

func (s *Service) serve(w http.ResponseWriter, r *http.Request, query url.Values, of kind) {
	q := question{kind: of, host: hostOf(r), path: r.URL.EscapedPath(), caller: callerOf(r)}
	if len(query) > 0 {
		q.path += "?" + query.Encode()
	}
	if len(q.key()) > longest {
		httpx.ServiceErrorResponse(w, http.StatusNotFound, errcode.NotFound, "There is nothing at this address.", nil)
		return
	}
	a, err := s.answer(r.Context(), q)
	if misdirected(w, err) {
		return
	}
	if err != nil {
		s.failed.Add(1)
		slog.Error("storefront: podzone did not answer", "path", r.URL.Path, "error", err)
		w.Header().Set("Retry-After", strconv.Itoa(int(pause/time.Second)))
		w.Header().Set("Cache-Control", "no-store")
		httpx.ServiceErrorResponse(w, http.StatusServiceUnavailable, "unavailable",
			"The shop cannot be read right now. Retry later.", nil)
		return
	}
	header := w.Header()
	header.Set("Content-Type", a.Type)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", cacheControl(q, a))
	tag := a.Tag
	if a.Packed != nil {
		// The same tag for both forms of the page makes it a weak one.
		tag = "W/" + tag
	}
	header.Set("Etag", tag)
	if a.good() && matches(r.Header.Get("If-None-Match"), a.Tag) {
		if a.Packed != nil {
			header.Set("Vary", "Accept-Encoding")
		}
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body := packed.Choose(header, r, a.Body, a.Packed)
	header.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(a.Status)
	_, _ = w.Write(body)
}

// cacheControl is for browsers and a CDN. A browser asks each time whether its page is still right, which a CDN can
// answer for a minute.
func cacheControl(q question, a answer) string {
	switch {
	case a.Status == http.StatusTooManyRequests:
		return "no-store"
	case !a.good():
		return "public, max-age=0, s-maxage=10"
	case q.forever:
		return "public, max-age=31536000, immutable"
	default:
		return "public, max-age=0, s-maxage=60, stale-while-revalidate=60, stale-if-error=86400"
	}
}

func (s *Service) answer(ctx context.Context, q question) (answer, error) {
	key := q.key()
	for {
		if have, ok := s.memory.get(key); ok && time.Now().Before(have.next) {
			s.fromMemory.Add(1)
			return have, nil
		}
		mine := false
		// Whoever comes first asks for all, also when that one goes away.
		got := s.asking.DoChan(key, func() (any, error) {
			mine = true
			return s.find(context.WithoutCancel(ctx), q)
		})
		select {
		case <-ctx.Done():
			return answer{}, ctx.Err()
		case result := <-got:
			if result.Err != nil {
				return answer{}, result.Err
			}
			found := result.Val.(answer)
			// That one asked too often. This says nothing about the others.
			if found.Status == http.StatusTooManyRequests && !mine {
				continue
			}
			return found, nil
		}
	}
}

// find looks in Valkey and then asks podzone.
func (s *Service) find(ctx context.Context, q question) (answer, error) {
	key := q.key()
	have, ok := s.memory.get(key)
	if q.shared && s.shared != nil {
		if other, found := s.shared.get(ctx, key); found && (!ok || other.At.After(have.At)) {
			have, ok = other, true
		}
	}
	age, life := time.Since(have.At), fresh
	if have.good() {
		life = s.changed.lifetime()
	}
	switch {
	case ok && !q.forever && s.changed.after(have.Workspace, have.At):
		return s.ask(ctx, q, have)
	case ok && age < life:
		s.fromShared.Add(1)
		have.next = time.Now().Add(min(look, life-age))
		s.memory.put(key, have)
		return have, nil
	case ok && have.good() && age < life+soonOld:
		s.old.Add(1)
		s.asking.DoChan("new "+key, func() (any, error) { return s.ask(ctx, q, have) })
		return have, nil
	default:
		return s.ask(ctx, q, have)
	}
}

// ask asks podzone. The old answer stands in for a while when podzone fails.
func (s *Service) ask(ctx context.Context, q question, old answer) (answer, error) {
	got, err := s.podzoneSays(ctx, q)
	usable := old.good() && time.Since(old.At) < keep
	if err != nil {
		if !usable {
			return got, err
		}
		s.old.Add(1)
		slog.Warn("storefront: podzone did not answer, so an old page stands in", "path", q.path, "error", err)
		old.next = time.Now().Add(pause)
		s.memory.put(q.key(), old)
		return old, nil
	}
	if got.Status == http.StatusTooManyRequests {
		if usable {
			return old, nil
		}
		return got, nil
	}
	s.fromPodzone.Add(1)
	got.next = got.At.Add(look)
	if q.forever && got.good() {
		got.next = got.At.AddDate(1, 0, 0)
	}
	s.memory.put(q.key(), got)
	if q.shared && s.shared != nil {
		// A shop that is closed takes the place of its page at once.
		lifetime := fresh
		if got.good() {
			lifetime = keep
		}
		s.shared.put(ctx, q.key(), got, lifetime)
	}
	return got, nil
}

func (s *Service) podzoneSays(ctx context.Context, q question) (answer, error) {
	at := time.Now()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, s.podzone.Scheme+"://"+s.podzone.Host+q.path, nil)
	if err != nil {
		return answer{}, err
	}
	r.Host = q.host
	r.Header.Set("X-Forwarded-For", q.caller)
	response, err := s.client.Do(r)
	if err != nil {
		return answer{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody+1))
	if err != nil {
		return answer{}, err
	}
	if len(body) > maxBody {
		return answer{}, errors.New("the answer is too long")
	}
	if response.StatusCode == http.StatusMisdirectedRequest {
		return answer{}, elsewhere(response.Header.Get(elsewhereHeader))
	}
	if response.StatusCode >= http.StatusInternalServerError || response.StatusCode < http.StatusOK ||
		(response.StatusCode >= http.StatusMultipleChoices && response.StatusCode < http.StatusBadRequest) {
		return answer{}, fmt.Errorf("podzone answered %d", response.StatusCode)
	}
	out := newAnswer(
		response.StatusCode, cmp.Or(response.Header.Get("Content-Type"), "application/octet-stream"), body, at)
	out.Workspace, out.Store = response.Header.Get(stream.WorkspaceHeader), response.Header.Get(stream.StoreHeader)
	return out, nil
}

func newAnswer(status int, contentType string, body []byte, at time.Time) answer {
	sum := sha256.Sum256(body)
	out := answer{
		Status: status, Type: contentType, Body: body, Tag: `"` + hex.EncodeToString(sum[:12]) + `"`, At: at,
	}
	if strings.HasPrefix(contentType, jsonType) {
		out.Packed = packed.JSON(body)
	}
	return out
}

func hostOf(r *http.Request) string {
	host := strings.ToLower(r.Host)
	if name, _, err := net.SplitHostPort(host); err == nil {
		return name
	}
	return host
}

// callerOf adds the last one who sent the request to those before, as each proxy does.
func callerOf(r *http.Request) string {
	from, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		from = r.RemoteAddr
	}
	return strings.Join(append(r.Header.Values("X-Forwarded-For"), from), ", ")
}

func matches(ifNoneMatch, tag string) bool {
	for one := range strings.SplitSeq(ifNoneMatch, ",") {
		// A proxy that compresses the page makes the tag a weak one.
		if one = strings.TrimPrefix(strings.TrimSpace(one), "W/"); one == tag || one == "*" {
			return true
		}
	}
	return false
}

func (s *Service) serveMetrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintln(w, "# HELP storefront_views_total Views of products that Kafka has, and that it did not take.")
	fmt.Fprintln(w, "# TYPE storefront_views_total counter")
	fmt.Fprintf(w, "storefront_views_total{outcome=\"kept\"} %d\n", s.viewsTaken.Load())
	fmt.Fprintf(w, "storefront_views_total{outcome=\"lost\"} %d\n", s.viewsLost.Load())
	fmt.Fprintln(w, "# HELP storefront_hears_changes 1 while it hears of all changes, and pages stay longer.")
	fmt.Fprintln(w, "# TYPE storefront_hears_changes gauge")
	hears := 0
	if s.changed.lifetime() == settled {
		hears = 1
	}
	fmt.Fprintf(w, "storefront_hears_changes %d\n", hears)
	fmt.Fprintln(w, "# HELP storefront_answers_total Answers by where they came from. Those of old pages went out late.")
	fmt.Fprintln(w, "# TYPE storefront_answers_total counter")
	for _, one := range []struct {
		from  string
		count *atomic.Int64
	}{
		{"memory", &s.fromMemory}, {"valkey", &s.fromShared}, {"podzone", &s.fromPodzone}, {"old", &s.old},
		{"nowhere", &s.failed},
	} {
		fmt.Fprintf(w, "storefront_answers_total{from=%q} %d\n", one.from, one.count.Load())
	}
}
