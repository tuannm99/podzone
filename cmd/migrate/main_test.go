package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/pkg/testkit"
)

func TestRunCreatesTheDatabasesAndCanRunAgain(t *testing.T) {
	config := "sql:\n"
	for _, database := range databases {
		uri := testkit.PostgresDSNWithDB(t, "migrate_"+database.name)
		config += "  " + database.name + ":\n    provider: postgres\n    uri: '" + uri + "'\n"
	}
	path := filepath.Join(t.TempDir(), "config.yml")
	require.NoError(t, os.WriteFile(path, []byte(config), 0o600))
	t.Setenv("CONFIG_PATH", path)

	require.NoError(t, run(t.Context()))
	require.NoError(t, run(t.Context()))
}

func TestRunNeedsEveryDatabase(t *testing.T) {
	t.Setenv("CONFIG_PATH", "")
	require.ErrorContains(t, run(t.Context()), "sql.auth.uri")
}
