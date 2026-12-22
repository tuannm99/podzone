package pdgrpcgateway

import (
	"net/url"
	"testing"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"github.com/stretchr/testify/require"

	pbcommonv1 "github.com/tuannm99/podzone/pkg/api/proto/common/v1"
	pbiamv1 "github.com/tuannm99/podzone/pkg/api/proto/iam/v1"
)

func TestCollectionFiltersReachTheRequest(t *testing.T) {
	newGatewayMux(GatewayMuxParams{})
	noFilter := utilities.NewDoubleArray(nil)

	request := &pbiamv1.ListTenantMembersRequest{}
	require.NoError(t, runtime.PopulateQueryParameters(request, url.Values{
		"collection.pageSize":            {"5"},
		"collection.filters[0].field":    {"roleName"},
		"collection.filters[0].operator": {"FILTER_OPERATOR_IN"},
		"collection.filters[0].values":   {"tenant_owner", "tenant_admin"},
	}, noFilter))
	require.Equal(t, int32(5), request.Collection.PageSize)
	require.Len(t, request.Collection.Filters, 1)
	require.Equal(t, "roleName", request.Collection.Filters[0].Field)
	require.Equal(t, pbcommonv1.FilterOperator_FILTER_OPERATOR_IN, request.Collection.Filters[0].Operator)
	require.Equal(t, []string{"tenant_owner", "tenant_admin"}, request.Collection.Filters[0].Values)

	require.Error(t, runtime.PopulateQueryParameters(&pbiamv1.ListTenantMembersRequest{}, url.Values{
		"collection.filters[0].field":    {"roleName"},
		"collection.filters[0].operator": {"nope"},
	}, noFilter))
}
