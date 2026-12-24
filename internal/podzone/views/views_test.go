package views_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
	"github.com/tuannm99/podzone/internal/podzone/views"
	"github.com/tuannm99/podzone/internal/stream"
	"github.com/tuannm99/podzone/pkg/testkit"
)

// databases can take the database of a workspace away.
type databases struct {
	mutex sync.Mutex
	pools map[uuid.UUID]*pgxpool.Pool
	away  map[uuid.UUID]bool
}

func (d *databases) PoolFor(_ context.Context, workspace uuid.UUID) (*pgxpool.Pool, error) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if d.away[workspace] {
		return nil, errors.New("away")
	}
	return d.pools[workspace], nil
}

func (d *databases) set(workspace uuid.UUID, away bool) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.away[workspace] = away
}

func total(t *testing.T, s *shoptest.Shop, product uuid.UUID) (sum int) {
	t.Helper()
	require.NoError(t, s.Pool.QueryRow(t.Context(),
		`SELECT coalesce(sum(count), 0) FROM pod.product_views WHERE product_id = $1`, product).Scan(&sum))
	return sum
}

// This is what step 5 of PZEP-0048 asks for: readers and a database stop in the middle, and each view counts once.
func TestEachViewCountsOnce(t *testing.T) {
	good, bad := shoptest.New(t, "views_good"), shoptest.New(t, "views_bad")
	shirt, _ := good.Product("shirt", "t-shirt", "8", "20", nil)
	mug, _ := bad.Product("mug", "mug", "3", "9", nil)
	brokers, broker := testkit.Kafka(t)
	client, err := stream.Open(brokers)
	require.NoError(t, err)
	defer client.Close()
	stream.MakeTopics(t.Context(), client, "", 1)
	stream.MakeTopics(t.Context(), client, "", 1)

	open := &databases{
		pools: map[uuid.UUID]*pgxpool.Pool{good.Tenant: good.Pool, bad.Tenant: bad.Pool},
		away:  map[uuid.UUID]bool{bad.Tenant: true},
	}
	send := func(count int) {
		var all []*kgo.Record
		for i := range count {
			view := stream.View{Workspace: good.Tenant, Store: good.Store, Product: shirt, At: time.Now()}
			if i%2 == 1 {
				view.Workspace, view.Store, view.Product = bad.Tenant, bad.Store, mug
			}
			record, err := stream.Record(stream.Views, view.Workspace, view)
			require.NoError(t, err)
			all = append(all, record)
		}
		require.NoError(t, client.ProduceSync(t.Context(), all...).FirstErr())
	}
	start := func() (stop func()) {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			(&views.Reader{Brokers: brokers, Databases: open, Pause: 300 * time.Millisecond}).Run(ctx)
		}()
		return func() { cancel(); <-done }
	}
	counted := func(s *shoptest.Shop, product uuid.UUID, want int) {
		t.Helper()
		require.Eventually(t, func() bool { return total(t, s, product) >= want }, 40*time.Second, 50*time.Millisecond)
	}

	// Nobody can read these, or they are about nothing. They hold up nobody.
	gone, err := stream.Record(stream.Views, good.Tenant, stream.View{
		Workspace: good.Tenant, Product: uuid.New(), At: time.Now(),
	})
	require.NoError(t, err)
	old, err := stream.Record(stream.Views, good.Tenant, stream.View{
		Workspace: good.Tenant, Product: shirt, At: time.Now().Add(-8 * 24 * time.Hour),
	})
	require.NoError(t, err)
	require.NoError(t, client.ProduceSync(t.Context(),
		&kgo.Record{Topic: stream.Views, Key: []byte("x"), Value: []byte("no json")}, gone, old).FirstErr())

	_, err = good.Pool.Exec(t.Context(), `
		INSERT INTO pod.product_views SELECT $1, (now() AT TIME ZONE 'UTC')::date - ago, 0
		FROM (VALUES (20), (40), (400)) days (ago)`, shirt)
	require.NoError(t, err)

	send(20_000) // Nobody reads yet.
	stop := start()
	counted(good, shirt, 1)
	stop() // In the middle, or shortly after.
	stop = start()
	other := start() // Two share the work now.
	counted(good, shirt, 10_000)
	require.Zero(t, total(t, bad, mug))
	send(1000)
	counted(good, shirt, 10_500)

	require.NoError(t, broker.Stop(t.Context(), nil))
	require.NoError(t, broker.Start(t.Context()))
	open.set(bad.Tenant, false)
	send(1000)
	counted(good, shirt, 11_000)
	counted(bad, mug, 11_000)
	other()
	time.Sleep(time.Second)
	stop()
	require.Equal(t, 11_000, total(t, good, shirt), "none twice")
	require.Equal(t, 11_000, total(t, bad, mug), "none twice")
	var past int
	require.NoError(t, good.Pool.QueryRow(t.Context(), `
		SELECT count(*) FROM pod.product_views
		WHERE product_id = $1 AND day < (now() AT TIME ZONE 'UTC')::date - 1`, shirt).Scan(&past))
	require.Equal(t, 1, past, "days that nobody reads any more are gone")
}

func TestWhoReadsTheViews(t *testing.T) {
	s := shoptest.New(t, "views_action")
	shirt, _ := s.Product("shirt", "t-shirt", "8", "20", nil)
	_, err := s.Pool.Exec(t.Context(), `
		INSERT INTO pod.product_views SELECT $1, (now() AT TIME ZONE 'UTC')::date - ago, count
		FROM (VALUES (0, 1), (6, 10), (7, 100), (29, 1000), (30, 10000)) days (ago, count)`, shirt)
	require.NoError(t, err)
	got, err := s.Run(s.As(roles.Viewer), entities.Products, entities.ActionViews, shirt, nil)
	require.NoError(t, err)
	require.Equal(t, shoptest.Object{"today": 1.0, "week": 11.0, "month": 1111.0}, got)
	stranger := s.As(roles.Viewer)
	stranger.ScopedRoles[0].ScopeID = uuid.NewString()
	_, err = s.Run(stranger, entities.Products, entities.ActionViews, shirt, nil)
	shoptest.RequireError(t, err, 403, "")
}
