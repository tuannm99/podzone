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

// A person with a role in one store must not reach another one through a reference.
func TestReferencesBetweenRecordsOfStoresStayInTheStore(t *testing.T) {
	registry := metadata.NewMetadataRegistry()
	require.NoError(t, registry.RegisterAllSubmitted())
	ofStore := map[string]bool{}
	for _, entity := range registry.Definitions() {
		_, ofStore[entity.Name] = metadata.ScopeField(entity, ScopeStore)
	}
	for _, entity := range registry.Definitions() {
		for _, field := range entity.Fields {
			if field.Name == StoreField || field.RefEntity == nil || !ofStore[*field.RefEntity] {
				continue
			}
			require.NotNil(t, field.RefScope, "%s.%s: use SameStoreRef", entity.Name, field.Name)
		}
	}
}
