package storefront

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

func openValkey(t *testing.T) (*Valkey, testcontainers.Container) {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)
	container, err := testcontainers.Run(t.Context(), "valkey/valkey:8.1-alpine",
		testcontainers.WithExposedPorts("6379/tcp"), testcontainers.WithWaitStrategy(wait.ForListeningPort("6379/tcp")))
	testcontainers.CleanupContainer(t, container)
	require.NoError(t, err)
	address, err := container.Endpoint(t.Context(), "redis")
	require.NoError(t, err)
	valkey, err := OpenValkey(address)
	require.NoError(t, err)
	t.Cleanup(func() { _ = valkey.Close() })
	return valkey, container
}

func TestCopiesShareTheirPages(t *testing.T) {
	valkey, container := openValkey(t)
	first, one := start(t, valkey, reply(200, `{"v":1}`))
	second, other := start(t, valkey, reply(500, ""))
	get(one, shop)
	get(one, shop+"?search=x")
	require.JSONEq(t, `{"v":1}`, get(other, shop).Body.String())
	require.Zero(t, second.asked.Load(), "the first one asked")
	require.Equal(t, 503, get(other, shop+"?search=x").Code, "guests make up searches")

	// An old page from there stands in as well.
	valkey.put(t.Context(), "acme.localhost/public/shops/old",
		newAnswer(200, jsonType, []byte(`{"v":0}`), time.Now().Add(-time.Hour)), keep)
	require.JSONEq(t, `{"v":0}`, get(other, "http://acme.localhost/public/shops/old").Body.String())

	// A closed shop takes the page away for all.
	first.answer = reply(404, `{}`)
	const closed = "http://acme.localhost/public/shops/closed"
	get(one, closed)
	require.Equal(t, 404, get(other, closed).Code)

	require.NoError(t, container.Stop(t.Context(), nil))
	first.answer = reply(200, `{"v":2}`)
	began := time.Now()
	for _, path := range []string{"/public/shops/a", "/public/shops/b", "/public/shops/c"} {
		require.Equal(t, 200, get(one, "http://acme.localhost"+path).Code)
	}
	require.Less(t, time.Since(began), 2*time.Second, "it does not wait for Valkey each time")
	require.NotZero(t, valkey.away.Load())
}
