package testkit

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// The keys of the storage from ObjectStorageURL.
const (
	ObjectStorageAccessKey = "test-access"
	ObjectStorageSecretKey = "test-secret"
)

// ObjectStorageURL starts an S3 server, the same as in Docker dev.
func ObjectStorageURL(t *testing.T) string {
	t.Helper()
	startSeaweedFS(t)
	if errSeaweedFS != nil {
		if isDockerUnavailable(errSeaweedFS) {
			t.Skipf("docker unavailable: %v", errSeaweedFS)
		}
		t.Fatalf("start seaweedfs container: %v", errSeaweedFS)
	}
	registerCleanup(t, seaweedFSC)
	return seaweedFSURL
}

func startSeaweedFS(t *testing.T) {
	t.Helper()
	seaweedFSMu.Lock()
	defer seaweedFSMu.Unlock()
	defer captureDockerPanic(&errSeaweedFS)

	if isContainerRunning(seaweedFSC) {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	req := testcontainers.ContainerRequest{
		Image:              "chrislusf/seaweedfs:4.59",
		ExposedPorts:       []string{"8333/tcp"},
		HostConfigModifier: publishOnIPv4("8333/tcp"),
		Env: map[string]string{
			"AWS_ACCESS_KEY_ID":     ObjectStorageAccessKey,
			"AWS_SECRET_ACCESS_KEY": ObjectStorageSecretKey,
		},
		Cmd: []string{"server", "-dir=/data", "-s3", "-volume.max=100", "-master.volumeSizeLimitMB=128"},
		// It answers a request without a signature with 403 once it is ready.
		WaitingFor: wait.ForHTTP("/").WithPort("8333/tcp").
			WithStatusCodeMatcher(func(status int) bool { return status == http.StatusForbidden }).
			WithStartupTimeout(2 * time.Minute),
	}
	reuse := reuseEnabled()
	if reuse {
		req.Name = "podzone-it-seaweedfs"
	}

	seaweedFSC, errSeaweedFS = testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
		Reuse:            reuse,
	})
	if errSeaweedFS != nil {
		return
	}
	host, err := ipv4Host(ctx, seaweedFSC)
	if err != nil {
		errSeaweedFS = err
		return
	}
	port, err := seaweedFSC.MappedPort(ctx, "8333/tcp")
	if err != nil {
		errSeaweedFS = err
		return
	}
	seaweedFSURL = "http://" + net.JoinHostPort(host, port.Port())
}
