package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewDesign(t *testing.T) {
	t.Parallel()
	design, err := NewDesign("d", Scope{TenantID: "t", StoreID: "s"}, " Sun.png ", 10, false)
	require.NoError(t, err)
	assert.Equal(t, "Sun.png", design.Name)
	assert.Equal(t, "tenants/t/uploads/d.png", design.UploadKey)
	original, preview := design.ImageKeys()
	assert.NotEqual(t, design.UploadKey, original)
	assert.NotEqual(t, original, preview)

	var invalid *InvalidError
	_, err = NewDesign("d", Scope{}, " ", 10, false)
	require.ErrorAs(t, err, &invalid)
	_, err = NewDesign("d", Scope{}, "a", MaxDesignBytes+1, false)
	require.ErrorAs(t, err, &invalid)
	_, err = NewDesign("d", Scope{}, "a", 0, false)
	require.ErrorAs(t, err, &invalid)
}
