package checkoutapi

import (
	"net/http"
	"testing"

	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/checkoutpb"
)

// checkout answers with this status, so switchyard asks for the cell again.
func TestAWorkspaceOfAnotherCell(t *testing.T) {
	err := asStatus(t.Context(), "Quote", &tenancy.RouterError{Kind: tenancy.ErrTenantElsewhere})
	details := status.Convert(err).Details()
	require.Len(t, details, 1)
	require.EqualValues(t, http.StatusMisdirectedRequest, details[0].(*checkoutpb.Problem).GetStatus())
}
