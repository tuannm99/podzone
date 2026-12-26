package checkoutapi_test

import (
	"testing"

	"github.com/metap-org/metap/pkg/observe/spans"
	"github.com/metap-org/metap/pkg/observe/spans/spanstest"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/tuannm99/podzone/internal/checkoutpb"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestOneTraceFromTheBuyerToTheJobThatMakesTheOrder(t *testing.T) {
	s := shoptest.New(t, "checkoutapi_trace")
	client := serve(t, s, &addresses{acme: s.Tenant}, token)
	s.OpenShop("tee-shop")
	_, mugs := s.Product("mug", "mug", "3", "9", nil)
	made, err := client.Start(t.Context(),
		start(basket(&checkoutpb.Line{VariantId: mugs[0].String(), Quantity: 1}), "14.00"))
	require.NoError(t, err)

	sent := spanstest.Record(t, "test")
	ctx, request := spans.Enter(t.Context(), spans.Server, "POST /public/checkouts/{key}/payment")
	_, err = client.Paid(ctx, &checkoutpb.PaidRequest{
		Host: "acme.localhost", Key: made.GetKey(), Provider: "mock", Payment: made.GetKey(),
		Currency: "USD", Amount: "14.00",
	})
	require.NoError(t, err)
	_, err = client.Quote(ctx, basket(&checkoutpb.Line{VariantId: mugs[0].String(), Quantity: -1}))
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	s.Work()
	request.End("")
	require.Len(t, s.List(entities.Orders, entities.StoreField, s.Store), 1)

	of := map[string]spanstest.Span{}
	for _, span := range sent() {
		require.False(t, span.Failed, "a wrong question of a buyer is nothing broken: %v", span)
		if span.Name == "call podzone" {
			span.Name = span.Fields["rpc.method"].(string) + " asked"
		}
		of[span.Name] = span
	}
	paid := of["/podzone.checkout.v1.Checkouts/Paid"]
	require.NotEmpty(t, paid.ID, "%v", of)
	asked := of["/podzone.checkout.v1.Checkouts/Paid asked"]
	require.Equal(t, asked.ID, paid.Parent)
	require.Equal(t, of["POST /public/checkouts/{key}/payment"].ID, asked.Parent)
	require.Equal(t, paid.ID, of["job checkout.place"].Parent)
	require.Equal(t, paid.Trace, of["job checkout.place"].Trace)
	require.Equal(t, s.Tenant.String(), paid.Fields["tenant_id"])
}
