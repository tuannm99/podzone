package storefront

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// keyPrefix has the version of the answers of podzone. Raise it when a page needs a field that old answers lack.
	keyPrefix = "storefront:2:"
	// sharedTimeout is short: asking podzone is the other way.
	sharedTimeout = 300 * time.Millisecond
	// sharedPause is how long nobody asks Valkey after it did not answer.
	sharedPause = 2 * time.Second
)

// Valkey holds pages for all copies of the storefront. It may be empty or away at any time.
type Valkey struct {
	client *redis.Client
	// away is until when it gets no questions, in Unix nanoseconds.
	away atomic.Int64
}

// OpenValkey does not connect yet. The url is such as redis://valkey:6379.
func OpenValkey(url string) (*Valkey, error) {
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	options.DialTimeout, options.ReadTimeout, options.WriteTimeout = sharedTimeout, sharedTimeout, sharedTimeout
	options.MaxRetries = -1
	return &Valkey{client: redis.NewClient(options)}, nil
}

// Ping asks whether it answers.
func (v *Valkey) Ping(ctx context.Context) error { return v.client.Ping(ctx).Err() }

// Close ends the connections.
func (v *Valkey) Close() error { return v.client.Close() }

type stored struct {
	Status int             `json:"status"`
	At     time.Time       `json:"at"`
	Body   json.RawMessage `json:"body"`
	// Pages from before there were views have none.
	Workspace string `json:"workspace"`
	Store     string `json:"store"`
}

func (v *Valkey) get(ctx context.Context, key string) (answer, bool) {
	if !v.here() {
		return answer{}, false
	}
	raw, err := v.client.Get(ctx, keyPrefix+key).Bytes()
	if err != nil {
		if !errors.Is(err, redis.Nil) {
			v.failed(err)
		}
		return answer{}, false
	}
	var found stored
	if err := json.Unmarshal(raw, &found); err != nil {
		return answer{}, false
	}
	out := newAnswer(found.Status, jsonType, found.Body, found.At)
	out.Workspace, out.Store = found.Workspace, found.Store
	return out, true
}

func (v *Valkey) put(ctx context.Context, key string, a answer, keep time.Duration) {
	if !v.here() {
		return
	}
	raw, err := json.Marshal(stored{Status: a.Status, At: a.At, Body: a.Body, Workspace: a.Workspace, Store: a.Store})
	if err != nil {
		slog.ErrorContext(ctx, "storefront: an answer is no JSON", "error", err)
		return
	}
	if err := v.client.Set(ctx, keyPrefix+key, raw, keep).Err(); err != nil {
		v.failed(err)
	}
}

func (v *Valkey) here() bool { return v != nil && time.Now().UnixNano() >= v.away.Load() }

func (v *Valkey) failed(err error) {
	v.away.Store(time.Now().Add(sharedPause).UnixNano())
	slog.Warn("storefront: Valkey does not answer, so each copy asks podzone itself", "error", err)
}
