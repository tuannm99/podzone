package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestJudge(t *testing.T) {
	good := targetResult{
		PerSecond: 500, Asked: 157_500, Paid: 157_500, PaidMs: [3]float64{40, 90, 1999}, OrderSeconds: [3]float64{1, 2, 59},
		Waiting: 2500, BehindMs: 3,
	}
	good.judge()
	assert.Empty(t, good.Missed)
	assert.Empty(t, good.Invalid)

	for name, spoil := range map[string]func(*targetResult){
		"failed":      func(r *targetResult) { r.Failed = 1 },
		"lost":        func(r *targetResult) { r.Lost = 1 },
		"twice":       func(r *targetResult) { r.Twice = 1 },
		"slow":        func(r *targetResult) { r.PaidMs[2] = 2100 },
		"late":        func(r *targetResult) { r.OrderSeconds[2] = 61 },
		"queue grows": func(r *targetResult) { r.Waiting = 2501 },
	} {
		bad := good
		spoil(&bad)
		bad.judge()
		assert.Len(t, bad.Missed, 1, name)
		assert.Empty(t, bad.Invalid, name)
	}

	// Then the numbers are about the load program.
	tired := good
	tired.BehindMs = 150
	tired.judge()
	assert.NotEmpty(t, tired.Invalid)
}
