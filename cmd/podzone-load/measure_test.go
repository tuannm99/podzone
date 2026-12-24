package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPercentile(t *testing.T) {
	var times []time.Duration
	assert.Zero(t, percentile(times, 99))
	for i := range 100 {
		times = append(times, time.Duration(i+1)*time.Millisecond)
	}
	assert.InDelta(t, 50, percentile(times, 50), 0.001)
	assert.InDelta(t, 99, percentile(times, 99), 0.001)
	assert.InDelta(t, 1, percentile(times[:1], 99), 0.001)
}

func TestMetric(t *testing.T) {
	page := "# HELP a_total Some.\na_total{pool=\"service\"} 1\na_total{pool=\"tenant\"} 2.5e-01\n"
	assert.InDelta(t, 0.25, metric(page, `a_total{pool="tenant"}`), 0.001)
	assert.Zero(t, metric(page, "b_total"))
}
