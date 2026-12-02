// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"strings"
	"testing"
	"time"
)

// The summary counts only the last 24 hours: the peak of the samples and the
// share of them with the server up.
func TestDailySummary(t *testing.T) {
	h, _ := testHandlers(t)
	now := time.Now()
	n := func(v int) *int { return &v }
	h.metrics.mu.Lock()
	h.metrics.samples = append(h.metrics.samples,
		histSample{T: now.Add(-30 * time.Hour).Unix(), Running: true, Players: n(50)}, // older than a day
		histSample{T: now.Add(-3 * time.Hour).Unix(), Running: true, Players: n(7)},
		histSample{T: now.Add(-2 * time.Hour).Unix(), Running: true, Players: n(3)},
		histSample{T: now.Add(-1 * time.Hour).Unix(), Running: false},
		histSample{T: now.Add(-30 * time.Minute).Unix(), Running: true, Players: nil},
	)
	h.metrics.mu.Unlock()
	f := strings.Split(h.dailySummary(now), "\x1f")
	if len(f) != 8 || f[0] != "7" || f[7] != "75" {
		t.Fatalf("summary: %q", f)
	}
}
