package testkit

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/network"
	"github.com/testcontainers/testcontainers-go"
)

var (
	postgresMu  sync.Mutex
	postgresDSN string
	errPostgres error
	postgresC   testcontainers.Container

	redisMu   sync.Mutex
	redisAddr string
	errRedis  error
	redisC    testcontainers.Container

	mongoMu  sync.Mutex
	mongoURI string
	errMongo error
	mongoC   testcontainers.Container

	esMu  sync.Mutex
	esURL string
	errES error
	esC   testcontainers.Container

	seaweedFSMu  sync.Mutex
	seaweedFSURL string
	errSeaweedFS error
	seaweedFSC   testcontainers.Container
)

func reuseEnabled() bool {
	if v := os.Getenv("PODZONE_TC_REUSE"); v != "" {
		return v == "1" || strings.EqualFold(v, "true")
	}
	return strings.EqualFold(os.Getenv("TESTCONTAINERS_REUSE_ENABLE"), "true")
}

func registerCleanup(t *testing.T, c testcontainers.Container) {
	t.Helper()
	// Containers in this package are process-wide singletons, so terminating them
	// in per-test cleanup causes flakiness when later tests reuse the cached DSN/client.
	// We intentionally keep them alive for the whole test process.
	_ = c
}

// Docker may publish a container port on different random host ports for IPv4
// and IPv6, while testcontainers reports only one of them. Dialing "localhost"
// tries ::1 first, so with several containers running it can reach the wrong
// one ("connection reset by peer", "EOF"). Publish and dial on IPv4 only.

func publishOnIPv4(containerPort string) func(*container.HostConfig) {
	return func(hc *container.HostConfig) {
		hc.PortBindings = network.PortMap{
			network.MustParsePort(containerPort): {{HostIP: netip.IPv4Unspecified()}},
		}
	}
}

func ipv4Host(ctx context.Context, c testcontainers.Container) (string, error) {
	host, err := c.Host(ctx)
	return preferIPv4(host), err
}

func preferIPv4(host string) string {
	if host == "localhost" {
		return "127.0.0.1"
	}
	return host
}

func isDockerUnavailable(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "cannot connect to the docker daemon") ||
		strings.Contains(msg, "permission denied while trying to connect to the docker daemon") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "is the docker daemon running") ||
		strings.Contains(msg, "operation not permitted") ||
		strings.Contains(msg, "xdg_runtime_dir") ||
		strings.Contains(msg, "docker not found")
}

func isContainerRunning(c testcontainers.Container) bool {
	if c == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	state, err := c.State(ctx)
	return err == nil && state.Running
}

func captureDockerPanic(target *error) {
	if recovered := recover(); recovered != nil {
		*target = fmt.Errorf("docker unavailable: %v", recovered)
	}
}
