package ordering_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/shoptest"
)

func TestSheet(t *testing.T) {
	s := shoptest.New(t, "ordering_sheet")
	partner := s.Partner("Tees", "7", "2", "t-shirt")
	tee, hood := product(s, "tee", "t-shirt", "8", "20", nil), product(s, "hood", "hoodie", "8", "40", nil)
	in := s.Order(tee, hood)
	order := s.Place(in)
	var made, blocked uuid.UUID
	for _, part := range s.List(entities.Fulfillments, "orderId", order) {
		if *part.Status == "routing_blocked" {
			blocked = part.ID
		} else {
			made = part.ID
		}
	}
	sheet := func(role string, ids ...uuid.UUID) (object, error) {
		return s.Run(s.As(role), entities.Fulfillments, entities.ActionSheet, uuid.Nil, object{"ids": ids})
	}

	out, err := sheet(roles.Operator, made)
	require.NoError(t, err)
	due, err := time.Parse(time.RFC3339, s.Get(entities.Fulfillments, made)["shipBy"].(string))
	require.NoError(t, err)
	require.Equal(t, []any{map[string]any{
		"id": made.String(), "orderId": order.String(), "partnerId": partner.String(),
		"shipBy":       due.UTC().Format(time.RFC3339),
		"customerName": "Alex POD",
		"address": map[string]any{
			"line1": "1 Main St", "line2": "", "city": "Austin", "region": "", "postalCode": "", "country": "US",
			"phone": "555",
		},
		"lines": []any{map[string]any{
			"sku": "TEE", "title": "tee", "color": "", "size": "", "quantity": 1.0,
			"files": []any{},
		}},
	}}, out["work"])

	_, err = sheet(roles.Operator, made, blocked)
	shoptest.RequireError(t, err, 409, "")
	_, err = sheet(roles.Operator)
	shoptest.RequireError(t, err, 422, "ids")
	_, err = sheet(roles.Operator, made, uuid.New())
	shoptest.RequireError(t, err, 404, "")
	mine := s.Store
	s.Store = s.Add(entities.Stores, object{"name": "Other"})
	_, err = sheet(roles.Operator, made)
	shoptest.RequireError(t, err, 404, "", "somebody of another store")
	s.Store = mine
	for _, role := range []string{roles.Viewer, roles.Designer} {
		_, err = sheet(role, made)
		shoptest.RequireError(t, err, 403, "")
	}
}
