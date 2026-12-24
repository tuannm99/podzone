package storefront

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/kit/errcode"
	"github.com/metap-org/metap/pkg/kit/httpx"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/tuannm99/podzone/internal/stream"
)

// waitingViews is how many views wait here while Kafka is away, in about 10 MB. More of them are lost.
const waitingViews = 20_000

// changes knows when somebody last changed a shop, by workspace. A page from before that is an old one, however
// young it is. Pages that did not hear of a change get old by time, so a change may be lost.
type changes struct {
	mutex sync.Mutex
	last  map[string]time.Time
}

func (c *changes) note(workspace string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	now := time.Now()
	if c.last == nil {
		c.last = map[string]time.Time{}
	}
	// Pages are never older than this, besides those that stand in for podzone.
	if len(c.last) > 10_000 {
		for one, at := range c.last {
			if now.Sub(at) > soonOld {
				delete(c.last, one)
			}
		}
	}
	c.last[workspace] = now
}

func (c *changes) after(workspace string, page time.Time) bool {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.last[workspace].After(page)
}

// Connect uses Kafka: every copy of the storefront hears of all changes in shops, and views go there. The service
// works without it. cell is whose shops it has, see stream.In. end sends the views that still wait.
func (s *Service) Connect(brokers, cell string) (end func(context.Context), err error) {
	views, err := stream.Open(brokers, kgo.MaxBufferedRecords(waitingViews), kgo.ProducerLinger(50*time.Millisecond))
	if err != nil {
		return nil, err
	}
	catalog, err := stream.Open(brokers,
		kgo.ConsumeTopics(stream.In(cell, stream.Catalog)), kgo.ConsumeResetOffset(kgo.NewOffset().AtEnd()))
	if err != nil {
		views.Close()
		return nil, err
	}
	s.views, s.viewsTopic = views, stream.In(cell, stream.Views)
	ctx, stop := context.WithCancel(context.Background())
	go func() {
		defer catalog.Close()
		for ctx.Err() == nil {
			fetched := catalog.PollFetches(ctx)
			fetched.EachError(func(_ string, _ int32, err error) {
				if ctx.Err() == nil {
					slog.Warn("storefront: listening for changes", "error", err)
					time.Sleep(time.Second)
				}
			})
			fetched.EachRecord(func(record *kgo.Record) { s.changed.note(string(record.Key)) })
		}
	}()
	return func(ctx context.Context) {
		stop()
		if err := views.Flush(ctx); err != nil {
			slog.Error("storefront: views are lost", "error", err)
		}
		views.Close()
	}, nil
}

// serveView notes that somebody opened a product. It counts what the pages of the web app say, so it is a hint for
// the store and no proof.
func (s *Service) serveView(w http.ResponseWriter, r *http.Request) {
	product := (&url.URL{Path: strings.TrimSuffix(r.URL.Path, "/views")}).EscapedPath()
	page, err := s.answer(r.Context(), question{
		kind: kind{shared: true}, host: hostOf(r), path: product, caller: callerOf(r),
	})
	if misdirected(w, err) {
		return
	}
	if err != nil {
		httpx.ServiceErrorResponse(w, http.StatusServiceUnavailable, "unavailable", "Retry later.", nil)
		return
	}
	view := stream.View{At: time.Now()}
	for _, one := range []struct {
		from string
		into *uuid.UUID
	}{{page.Workspace, &view.Workspace}, {page.Store, &view.Store}, {r.PathValue("id"), &view.Product}} {
		if *one.into, err = uuid.Parse(one.from); err != nil {
			break
		}
	}
	if !page.good() || err != nil {
		httpx.ServiceErrorResponse(w, http.StatusNotFound, errcode.NotFound, "There is no such product.", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	if s.views == nil {
		return
	}
	value, err := json.Marshal(view)
	if err != nil {
		return
	}
	s.views.TryProduce(context.WithoutCancel(r.Context()),
		&kgo.Record{Topic: s.viewsTopic, Key: []byte(page.Workspace), Value: value},
		func(_ *kgo.Record, err error) {
			if err != nil {
				s.viewsLost.Add(1)
				return
			}
			s.viewsTaken.Add(1)
		})
}
