package checkout

import (
	"context"
	"log/slog"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// limitTimeout is short, as a buyer waits. Counting alone is the other way.
	limitTimeout = 300 * time.Millisecond
	// limitPause is how long nobody asks Valkey after it did not answer.
	limitPause = 2 * time.Second
	// maxCallers bounds the memory. More callers than that share one count.
	maxCallers = 100_000
)

// Limit counts what each address does in a minute, in Valkey for all copies. Without Valkey each copy counts alone.
type Limit struct {
	client *redis.Client
	// away is until when Valkey gets no questions, in Unix nanoseconds.
	away atomic.Int64
	now  func() time.Time

	mu     sync.Mutex
	minute int64
	counts map[string]int64
}

// NewLimit does not connect yet. The url is such as redis://valkey:6379, or empty.
func NewLimit(url string) (*Limit, error) {
	l := &Limit{now: time.Now, counts: map[string]int64{}}
	if url == "" {
		return l, nil
	}
	options, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	options.DialTimeout, options.ReadTimeout, options.WriteTimeout = limitTimeout, limitTimeout, limitTimeout
	options.MaxRetries = -1
	l.client = redis.NewClient(options)
	return l, nil
}

// Close ends the connections.
func (l *Limit) Close() error {
	if l.client == nil {
		return nil
	}
	return l.client.Close()
}

// Ping asks Valkey whether it answers.
func (l *Limit) Ping(ctx context.Context) error { return l.client.Ping(ctx).Err() }

// allow counts this one, and says whether the address had no more than most in this minute.
func (l *Limit) allow(ctx context.Context, what, address string, most int64) bool {
	minute := l.now().Unix() / 60
	key := what + ":" + networkOf(address)
	if l.client != nil && l.now().UnixNano() >= l.away.Load() {
		name := "checkout:limit:" + key + ":" + strconv.FormatInt(minute, 10)
		pipe := l.client.Pipeline()
		count := pipe.Incr(ctx, name)
		pipe.Expire(ctx, name, 2*time.Minute)
		if _, err := pipe.Exec(ctx); err == nil {
			return count.Val() <= most
		} else if ctx.Err() == nil {
			l.away.Store(l.now().Add(limitPause).UnixNano())
			slog.WarnContext(ctx, "checkout: Valkey does not answer, so each copy counts alone", "error", err)
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.minute != minute {
		l.minute = minute
		clear(l.counts)
	}
	if _, known := l.counts[key]; !known && len(l.counts) >= maxCallers {
		key = what
	}
	l.counts[key]++
	return l.counts[key] <= most
}

// networkOf is the address, and for IPv6 the network that one customer has.
func networkOf(address string) string {
	parsed, err := netip.ParseAddr(address)
	if err != nil || parsed.Unmap().Is4() {
		return address
	}
	network, err := parsed.WithZone("").Prefix(64)
	if err != nil {
		return address
	}
	return network.String()
}
