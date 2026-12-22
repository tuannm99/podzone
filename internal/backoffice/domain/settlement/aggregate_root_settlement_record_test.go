package settlement

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

func TestUpdateSettlementRecalculatesMarginAndEmitsEvent(t *testing.T) {
	t.Parallel()

	record, err := RehydrateSettlementRecord(SettlementRecordSnapshot{
		OrderID:         "ord-1",
		Currency:        "USD",
		Total:           usd(t, "40.00"),
		FulfillmentCost: usd(t, "10.00"),
		ShippingCost:    usd(t, "4.00"),
		IssueCost:       usd(t, "3.00"),
		Status:          StatusPending,
	})
	require.NoError(t, err)

	systemChange, noteChange, err := record.UpdateSettlement(
		"$12.00",
		"$5.50",
		StatusReconciled,
		"Supplier invoice matched",
		time.Date(2026, 6, 4, 10, 30, 0, 0, time.UTC),
	)

	require.NoError(t, err)
	require.Contains(t, systemChange.Message, "Settlement reconciled")
	require.NotNil(t, noteChange)

	snapshot := record.Snapshot()
	require.Equal(t, "$19.50", snapshot.RealizedMargin.Format())
	require.Equal(t, StatusReconciled, snapshot.Status)

	events := record.PullEvents()
	require.Len(t, events, 1)
	require.Equal(t, "SettlementUpdated", events[0].EventType())
	require.Empty(t, record.PullEvents())
}

func TestUpdateIssueHandlingRequiresActiveIssue(t *testing.T) {
	t.Parallel()

	record, err := RehydrateSettlementRecord(SettlementRecordSnapshot{
		OrderID:         "ord-1",
		Currency:        "USD",
		Total:           usd(t, "40.00"),
		FulfillmentCost: usd(t, "10.00"),
		ShippingCost:    usd(t, "5.00"),
		IssueCost:       usd(t, "0.00"),
		Status:          StatusPending,
	})
	require.NoError(t, err)

	_, _, err = record.UpdateIssueHandling(
		"$6.00",
		IssueResolutionReprint,
		"Needs reprint",
		time.Date(2026, 6, 4, 10, 30, 0, 0, time.UTC),
	)

	require.Error(t, err)
	require.Contains(t, err.Error(), "active exception or delivery issue")
}

func TestUpdateIssueHandlingRecalculatesMarginAndEmitsEvent(t *testing.T) {
	t.Parallel()

	record, err := RehydrateSettlementRecord(SettlementRecordSnapshot{
		OrderID:         "ord-1",
		Currency:        "USD",
		Total:           usd(t, "40.00"),
		FulfillmentCost: usd(t, "10.00"),
		ShippingCost:    usd(t, "5.00"),
		IssueCost:       usd(t, "0.00"),
		Status:          StatusPending,
		ExceptionType:   "reprint_request",
	})
	require.NoError(t, err)

	systemChange, noteChange, err := record.UpdateIssueHandling(
		"$6.00",
		IssueResolutionReprint,
		"Reprint approved",
		time.Date(2026, 6, 4, 10, 30, 0, 0, time.UTC),
	)

	require.NoError(t, err)
	require.Contains(t, systemChange.Message, "Issue handling")
	require.NotNil(t, noteChange)

	snapshot := record.Snapshot()
	require.Equal(t, "$19.00", snapshot.RealizedMargin.Format())
	require.Equal(t, IssueResolutionReprint, snapshot.IssueResolution)

	events := record.PullEvents()
	require.Len(t, events, 1)
	require.Equal(t, "IssueHandlingUpdated", events[0].EventType())
}

func TestRehydrateSettlementRecordDoesNotEmitEvents(t *testing.T) {
	t.Parallel()

	record, err := RehydrateSettlementRecord(SettlementRecordSnapshot{
		OrderID:  "ord-1",
		Currency: "USD",
		Status:   StatusPending,
	})

	require.NoError(t, err)
	require.Empty(t, record.PullEvents())
}

func TestUpdateSettlementKeepsMarginUnknownWithAnUnknownCost(t *testing.T) {
	t.Parallel()

	record, err := RehydrateSettlementRecord(SettlementRecordSnapshot{
		OrderID:  "ord-1",
		Currency: "USD",
		Total:    usd(t, "40.00"),
		Status:   StatusPending,
	})
	require.NoError(t, err)

	_, _, err = record.UpdateSettlement("$12.00", "$5.50", StatusReconciled, "", time.Now())

	require.NoError(t, err)
	require.False(t, record.Snapshot().RealizedMargin.IsKnown(), "the issue cost is unknown")
}

func usd(t *testing.T, raw string) shared.Money {
	t.Helper()
	money, err := shared.ParseAmount(raw, shared.CurrencyUSD)
	require.NoError(t, err)
	return money
}
