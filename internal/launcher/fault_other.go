// Copyright (c) 2026 Aristarh Ucolov.
//go:build !windows

package launcher

import (
	"os"
	"strconv"
	"strings"
	"time"
)

var processStart = time.Now()

// sinceBoot is a clock that goes on while the computer sleeps and that
// setting the date does not touch; Go's own stops during a sleep on Linux.
func sinceBoot() time.Duration {
	data, _ := os.ReadFile("/proc/uptime")
	if up, _, ok := strings.Cut(string(data), " "); ok {
		if s, err := strconv.ParseFloat(up, 64); err == nil {
			return time.Duration(s * float64(time.Second))
		}
	}
	return time.Since(processStart)
}

// windowsFault: only Windows keeps a crash record of its own.
func windowsFault(int, time.Time) string { return "" }

// sleptByLid: only Windows says what put the computer to sleep.
func sleptByLid(_, _ time.Time) bool { return false }
