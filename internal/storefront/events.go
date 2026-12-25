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
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/tuannm99/podzone/internal/stream"
)

// waitingViews is how many views wait here while Kafka is away, in about 10 MB. More of them are lost.
const waitingViews = 20_000

const (
	// check is how often a copy looks whether it has heard of all changes.
	check = 5 * time.Second
	// deaf is how long after the last such look it still counts on that.
	deaf = 3 * check
)

// changes knows when somebody last changed a shop, by workspace. A page from before that is an old one, however
// young it is.
type changes struct {
	mutex sync.Mutex
	last  map[string]time.Time
	// upTo is a time before which there is no change that we did not hear of.
	upTo time.Time
}

func (c *changes) heardAll(upTo time.Time) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.upTo = upTo
}

// lifetime is how long a page is right when we hear of no change. Without Kafka nobody would tell us.
func (c *changes) lifetime() time.Duration {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if time.Since(c.upTo) < deaf {
		return settled
	}
	return fresh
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
			if now.Sub(at) > settled+soonOld {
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
	catalog, err := stream.Open(brokers)
	if err != nil {
		views.Close()
		return nil, err
	}
	s.views, s.viewsTopic = views, stream.In(cell, stream.Views)
	ctx, stop := context.WithCancel(context.Background())
	go func() {
		defer catalog.Close()
		(&listener{
			client: catalog, admin: kadm.NewClient(catalog), topic: stream.In(cell, stream.Catalog),
			// A page in Valkey may be as old as this.
			since: time.Now().Add(-settled), next: map[int32]int64{}, changed: &s.changed,
		}).run(ctx)
	}()
	return func(ctx context.Context) {
		stop()
		if err := views.Flush(ctx); err != nil {
			slog.ErrorContext(ctx, "storefront: views are lost", "error", err)
		}
		views.Close()
	}, nil
}

// listener hears of changes, and knows when it has heard of all.
type listener struct {
	client  *kgo.Client
	admin   *kadm.Client
	topic   string
	since   time.Time
	changed *changes
	// next is the first message of each partition that it did not hear yet.
	next map[int32]int64
}

func (l *listener) run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := l.compare(ctx); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "storefront: listening for changes, so pages stay for a shorter time", "error", err)
		}
		for until := time.Now().Add(check); time.Now().Before(until) && ctx.Err() == nil; {
			l.hear(ctx, until)
		}
	}
}

func (l *listener) hear(ctx context.Context, until time.Time) {
	ctx, stop := context.WithDeadline(ctx, until)
	defer stop()
	fetched := l.client.PollFetches(ctx)
	fetched.EachError(func(_ string, _ int32, err error) {
		if ctx.Err() == nil {
			slog.WarnContext(ctx, "storefront: listening for changes", "error", err)
			time.Sleep(time.Second)
		}
	})
	fetched.EachRecord(func(record *kgo.Record) {
		l.changed.note(string(record.Key))
		l.next[record.Partition] = record.Offset + 1
	})
}

// compare asks Kafka for the end of each partition. When we have heard up to there, no change is on its way. It also
// starts with partitions that are new to us.
func (l *listener) compare(ctx context.Context) error {
	ctx, stop := context.WithTimeout(ctx, check)
	defer stop()
	now := time.Now()
	ends, err := l.offsets(l.admin.ListEndOffsets(ctx, l.topic))
	if err != nil {
		return err
	}
	unknown := map[int32]kgo.Offset{}
	var starts map[int32]int64
	all := true
	for partition, end := range ends {
		if _, known := l.next[partition]; !known {
			if starts == nil {
				if starts, err = l.offsets(l.admin.ListOffsetsAfterMilli(ctx, l.since.UnixMilli(), l.topic)); err != nil {
					return err
				}
			}
			l.next[partition] = starts[partition]
			unknown[partition] = kgo.NewOffset().At(starts[partition])
		}
		all = all && l.next[partition] >= end
	}
	if len(unknown) > 0 {
		l.client.AddConsumePartitions(map[string]map[int32]kgo.Offset{l.topic: unknown})
	}
	if all {
		l.changed.heardAll(now)
	}
	return nil
}

func (l *listener) offsets(listed kadm.ListedOffsets, err error) (map[int32]int64, error) {
	if err == nil {
		err = listed.Error()
	}
	if err == nil && len(listed[l.topic]) == 0 {
		err = kerr.UnknownTopicOrPartition
	}
	if err != nil {
		return nil, err
	}
	out := map[int32]int64{}
	for partition, one := range listed[l.topic] {
		out[partition] = one.Offset
	}
	return out, nil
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
