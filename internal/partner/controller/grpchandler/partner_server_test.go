package grpchandler

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	partnerdomain "github.com/tuannm99/podzone/internal/partner/domain"
)

// Backoffice chooses partners by these fields, so none may be lost.
func TestToProtoPartnerMapsEveryField(t *testing.T) {
	createdAt := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)
	out := toProtoPartner(&partnerdomain.Partner{
		ID:                    "p1",
		TenantID:              "t1",
		Code:                  "ff",
		Name:                  "Fulfill Fast",
		ContactName:           "Sam",
		ContactEmail:          "sam@example.com",
		Notes:                 "note",
		PartnerType:           partnerdomain.PartnerTypePrintOnDemand,
		Status:                partnerdomain.PartnerStatusActive,
		SupportedProductTypes: []string{"tshirt"},
		SupportedRegions:      []string{"eu"},
		SLADays:               3,
		RoutingPriority:       100,
		BaseFulfillmentCost:   "$7.00",
		ShippingCostRules:     []partnerdomain.ShippingCostRule{{Region: "eu", Cost: "$2.00"}},
		CreatedAt:             createdAt,
		UpdatedAt:             createdAt.Add(time.Hour),
	})

	message := out.ProtoReflect()
	fields := message.Descriptor().Fields()
	for i := range fields.Len() {
		require.True(t, message.Has(fields.Get(i)), "%s is not mapped", fields.Get(i).Name())
	}
	require.Equal(t, []string{"tshirt"}, out.SupportedProductTypes)
	require.Equal(t, int32(3), out.SlaDays)
	require.Equal(t, "$2.00", out.ShippingCostRules[0].Cost)
	require.Equal(t, timestamppb.New(createdAt), out.CreatedAt)
}
