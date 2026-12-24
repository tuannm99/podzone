package orders

import (
	"math"
	"time"
)

const day = 24 * time.Hour

// DueBy is when work must leave a partner that promises to send it within some days. It is nil for a
// partner that promises nothing.
func DueBy(from time.Time, promisedDays int32) *time.Time {
	if promisedDays <= 0 {
		return nil
	}
	due := from.Add(time.Duration(promisedDays) * day)
	return &due
}

// Timing says how long work took until it left the partner, in days with one decimal, and how late that was.
// late is nil when the work was in time or had no date to keep.
func Timing(started, left time.Time, due *time.Time) (took float64, late *float64) {
	took = days(max(0, left.Sub(started)))
	if due != nil && left.After(*due) {
		// A delay of an hour counts too, so it is never written as 0.
		by := max(0.1, days(left.Sub(*due)))
		late = &by
	}
	return took, late
}

func days(span time.Duration) float64 { return math.Round(span.Hours()/24*10) / 10 }
