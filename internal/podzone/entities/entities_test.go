package entities

import (
	"strings"
	"testing"

	"github.com/metap-org/metap/pkg/metadata"
	"github.com/stretchr/testify/require"
)

// Whatever is registered here becomes a table and an API in every workspace, also when an imported
// package registers it.
func TestAWorkspaceHasOnlyOurRecords(t *testing.T) {
	registry := metadata.NewMetadataRegistry()
	require.NoError(t, registry.RegisterAllSubmitted())
	for _, entity := range registry.Definitions() {
		require.True(t, strings.HasPrefix(entity.Name, "pod."), entity.Name)
	}
}
