package monitoring_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	deployment = regexp.MustCompile(`(?m)^kind: Deployment\nmetadata:(?: \{|\n) *name: ([a-z-]+)`)
	appLabel   = regexp.MustCompile(`(?m)^ +app: ([a-z-]+)$`)
	restarted  = regexp.MustCompile(`(?m)^(?:FIRST|THEN) = (.+)$`)
)

// The tag of an image is that of the environment, so Kubernetes sees no change when there is a new version.
// A program that `make k8s` does not restart stays the old one.
func TestNewVersionsReachAll(t *testing.T) {
	text, err := os.ReadFile(filepath.Join("..", "..", "..", "Makefile"))
	require.NoError(t, err)
	restarts := map[string]bool{}
	for _, line := range restarted.FindAllStringSubmatch(string(text), -1) {
		for name := range strings.SplitSeq(line[1], ", ") {
			restarts[name] = true
		}
	}
	ours := 0
	require.NoError(t, filepath.WalkDir("..", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".yml" {
			return err
		}
		text, err := os.ReadFile(path) //nolint:gosec // files of this repository
		if err != nil {
			return err
		}
		for part := range strings.SplitSeq(string(text), "\n---\n") {
			name := deployment.FindStringSubmatch(part)
			if name == nil || !strings.Contains(part, "image: tuannm99/") {
				continue
			}
			ours++
			if strings.Contains(part, "/metrics") || strings.Contains(part, "path: /ready, port: metrics") {
				require.Contains(t, part, "        watch: metap\n", "Prometheus does not find %s of %s", name[1], path)
			}
			if name[1] == "podzone-edge" {
				require.Contains(t, part, "        watch: caddy\n", "Prometheus does not find %s", path)
			}
			require.True(t, restarts[name[1]], "make k8s does not restart %s of %s", name[1], path)
		}
		return nil
	}))
	require.GreaterOrEqual(t, ours, len(restarts))
}

// Buyers and people who sign up would never get their mails.
func TestMockhubIsOnlyInStaging(t *testing.T) {
	for _, folder := range []string{"base", "programs", "components", "onprem", "cloud", "prod"} {
		look := func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			text, err := os.ReadFile(path) //nolint:gosec // files of this repository
			require.NotContains(t, string(text), "mockhub", path)
			return err
		}
		require.NoError(t, filepath.WalkDir(filepath.Join("..", folder), look))
	}
}

// On several nodes, who is not named in the policy of the storage gets no connection.
func TestStorageLetsItsProgramsIn(t *testing.T) {
	policy, err := os.ReadFile(filepath.Join("..", "onprem", "stores", "network.yml"))
	require.NoError(t, err)
	_, rest, found := strings.Cut(string(policy), "\n  name: seaweedfs\n")
	require.True(t, found)
	rest, _, _ = strings.Cut(rest, "\n---\n")
	users := map[string]bool{}
	for _, folder := range []string{"base", "programs", "components"} {
		require.NoError(t, filepath.WalkDir(filepath.Join("..", folder), func(path string, _ fs.DirEntry, err error) error {
			if err != nil || filepath.Ext(path) != ".yml" {
				return err
			}
			text, err := os.ReadFile(path) //nolint:gosec // files of this repository
			if err != nil {
				return err
			}
			for part := range strings.SplitSeq(string(text), "\n---\n") {
				if name := appLabel.FindStringSubmatch(part); name != nil && strings.Contains(part, "key: S3_ACCESS_KEY") {
					users[name[1]] = true
					require.Contains(t, rest, "{ app: "+name[1]+" }", "%s uses the storage", path)
				}
			}
			return nil
		}))
	}
	require.Greater(t, len(users), 5)
}

// Docker and the checks take the files of the one, and a cluster those of the other.
func TestOneVersionOfWatch(t *testing.T) {
	named := regexp.MustCompile(`metap-org/watch//[a-z-]+\?ref=([0-9a-f]{40})'`)
	commits := map[string]bool{}
	for _, folder := range []string{".", filepath.Join("..", "monitoring-three-nodes")} {
		text, err := os.ReadFile(filepath.Join(folder, "kustomization.yml")) //nolint:gosec // files of this repository
		require.NoError(t, err)
		found := named.FindStringSubmatch(string(text))
		require.NotNil(t, found, folder)
		commits[found[1]] = true
	}
	require.Len(t, commits, 1)
}
