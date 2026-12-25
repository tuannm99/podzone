package main

import (
	"strconv"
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

func TestFell(t *testing.T) {
	best := result{PerSecond: 1000, Statements: 3}
	assert.Empty(t, fell(best, result{PerSecond: 850, Statements: 4}), "two runs are never the same")
	assert.Contains(t, fell(best, result{PerSecond: 700, Statements: 3}), "it was 1000")
	assert.Contains(t, fell(best, result{PerSecond: 1000, Statements: 9}), "SQL")

	assert.InDelta(t, 1000, better(best, result{PerSecond: 900, Statements: 3}).PerSecond, 0.1, "small steps add up")
	up := better(best, result{PerSecond: 2000, Statements: 2})
	assert.InDelta(t, 1500, up.PerSecond, 0.1)
	assert.InDelta(t, 2, up.Statements, 0.1)
}

func TestAFewShopsHaveMostVisits(t *testing.T) {
	all := &crowd{}
	for i := range 1000 {
		all.shops = append(all.shops, guest{address: strconv.Itoa(i)})
	}
	next, first := all.visitor(), 0
	for range 10_000 {
		if len(next().address) < 3 {
			first++
		}
	}
	assert.InDelta(t, 7000, first, 800)
}

func TestCopyOfIsWhatPostgresMakes(t *testing.T) {
	// SELECT md5('0b9a4e6e-6f0c-4b7e-9d53-0d1f2f3a4b5c:7')::uuid
	assert.Equal(t, "81828f45-710b-9a54-537f-c6df72d3e49a", copyOf("0b9a4e6e-6f0c-4b7e-9d53-0d1f2f3a4b5c", 7))
}
