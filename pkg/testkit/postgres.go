// Package testkit gives a test databases in a Postgres that runs in a container. The packages of one test
// binary share it. Without Docker these tests are skipped.
package testkit

import (
	"context"
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib" // The driver for the check that Postgres answers.
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	image        = "postgres:15"
	port         = "5432/tcp"
	startTimeout = 2 * time.Minute
)

// NewDatabase makes an empty database and returns its URL. The name must be new in the test binary.
func NewDatabase(t *testing.T, name string) string {
	t.Helper()
	testcontainers.SkipIfProviderIsNotHealthy(t)
	address, err := start()
	if err != nil {
		t.Fatalf("starting postgres: %v", err)
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, url(address, "postgres"))
	if err != nil {
		t.Fatalf("connecting to postgres: %v", err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("making the database %s: %v", name, err)
	}
	return url(address, name)
}

func url(address, database string) string {
	return fmt.Sprintf("postgres://postgres:postgres@%s/%s?sslmode=disable", address, database)
}

// start runs the container once. Ryuk of testcontainers removes it after the tests.
var start = sync.OnceValues(func() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), startTimeout)
	defer cancel()
	running, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		Started: true,
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        image,
			ExposedPorts: []string{port},
			Env:          map[string]string{"POSTGRES_PASSWORD": "postgres"},
			// Docker can take another host port for IPv6, and "localhost" is IPv6 first.
			HostConfigModifier: func(config *container.HostConfig) {
				config.PortBindings = network.PortMap{
					network.MustParsePort(port): {{HostIP: netip.IPv4Unspecified()}},
				}
			},
			// An open port does not prove that Postgres answers.
			WaitingFor: wait.ForSQL(port, "pgx", func(_ string, port network.Port) string {
				return url("127.0.0.1:"+port.Port(), "postgres")
			}).WithStartupTimeout(startTimeout),
		},
	})
	if err != nil {
		return "", err
	}
	mapped, err := running.MappedPort(ctx, port)
	return "127.0.0.1:" + mapped.Port(), err
})
