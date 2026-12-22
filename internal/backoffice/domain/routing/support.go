package routing

import (
	"context"
	"strings"
	"time"

	"github.com/tuannm99/podzone/internal/backoffice/runtime/scope"
	"github.com/tuannm99/podzone/pkg/toolkit"
)

// RequiredStoreScope resolves the store ID a caller may act on. explicitStoreID
// must agree with the request scope IAM already checked permission against
// (scope.CurrentStoreID) - it is not a second source of truth. See MT5,
// docs/07-problems/multitenancy-2026-07-23.md: an explicit value that wins
// unconditionally would let a future DTO check permission on store A and
// act on store B.
func RequiredStoreScope(ctx context.Context, explicitStoreID string) (string, error) {
	explicit := strings.TrimSpace(explicitStoreID)
	scoped := strings.TrimSpace(scope.CurrentStoreID(ctx))
	switch {
	case explicit == "":
		explicit = scoped
	case scoped != "" && explicit != scoped:
		return "", ErrStoreScopeMismatch
	}
	if explicit == "" {
		return "", ErrStoreScopeRequired
	}
	return explicit, nil
}

func ActivityActorFromContext(ctx context.Context) string {
	userID, err := toolkit.GetUserID(ctx)
	if err != nil {
		return "system"
	}
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return "system"
	}
	return "user:" + userID
}

// DestinationOf is where the order goes. Orders made before orders had an address
// kept the region in their activity log.
func DestinationOf(order *RoutedOrder) Destination {
	if order.Country != "" {
		return DestinationForCountry(order.Country)
	}
	for _, activity := range order.ActivityLog {
		for _, detail := range activity.Details {
			if detail.Key == "ship_region" && strings.TrimSpace(detail.Value) != "" {
				return destinationForRegion(detail.Value)
			}
		}
	}
	return Destination{}
}

func NewActivity(
	activityType string,
	actor string,
	message string,
	createdAt time.Time,
	details []RoutedOrderActivityDetail,
) RoutedOrderActivity {
	return RoutedOrderActivity{
		Type:      strings.TrimSpace(activityType),
		Actor:     strings.TrimSpace(actor),
		Message:   strings.TrimSpace(message),
		Details:   details,
		CreatedAt: createdAt,
	}
}

func ActivityDetails(pairs ...string) []RoutedOrderActivityDetail {
	details := make([]RoutedOrderActivityDetail, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		key := strings.TrimSpace(pairs[i])
		value := strings.TrimSpace(pairs[i+1])
		if key == "" || value == "" {
			continue
		}
		details = append(details, RoutedOrderActivityDetail{Key: key, Value: value})
	}
	return details
}
