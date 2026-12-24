package orders

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestTiming(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	require.Nil(t, DueBy(start, 0))
	due := DueBy(start, 3)
	require.Equal(t, time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC), *due)

	took, late := Timing(start, start.Add(60*time.Hour), due)
	require.InDelta(t, 2.5, took, 0.001)
	require.Nil(t, late)

	took, late = Timing(start, due.Add(36*time.Hour), due)
	require.InDelta(t, 4.5, took, 0.001)
	require.InDelta(t, 1.5, *late, 0.001)

	_, late = Timing(start, due.Add(time.Minute), due)
	require.InDelta(t, 0.1, *late, 0.001, "a minute late is late")

	took, late = Timing(start, start.Add(-time.Hour), nil)
	require.Zero(t, took)
	require.Nil(t, late)
}
