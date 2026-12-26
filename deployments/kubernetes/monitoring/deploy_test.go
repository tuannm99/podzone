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
			require.True(t, restarts[name[1]], "make k8s does not restart %s of %s", name[1], path)
		}
		return nil
	}))
	require.GreaterOrEqual(t, ours, len(restarts))
}
