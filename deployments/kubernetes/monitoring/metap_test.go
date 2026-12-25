package monitoring_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/metap-org/metap/pkg/observe/rules"
)

// The files in metap/ are those of the metap in go.mod.
func TestRulesOfMetap(t *testing.T) {
	names, err := fs.Glob(rules.Files, "*")
	require.NoError(t, err)
	require.NotEmpty(t, names)
	for _, name := range names {
		want, err := rules.Files.ReadFile(name)
		require.NoError(t, err)
		got, err := os.ReadFile(filepath.Join("metap", name))
		require.NoError(t, err)
		require.Equal(t, string(want), string(got), "%s is not that of metap: run `make metap-rules`", name)
	}
}
