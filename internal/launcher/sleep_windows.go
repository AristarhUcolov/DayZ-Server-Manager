// Copyright (c) 2026 Aristarh Ucolov.
//go:build windows

package launcher

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"dayzmanager/internal/util"
)

// sinceBoot is a clock that goes on while the computer sleeps and that
// setting the date does not touch.
func sinceBoot() time.Duration { return windows.DurationSinceBoot() }

// sleptByLid reports whether this sleep came from the lid or the power or
// sleep button, by Windows' own record (System log, Kernel-Power 42). The
// manager keeps the computer from falling asleep by itself; this it cannot
// hold off.
func sleptByLid(from, to time.Time) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wevtutil", "qe", "System",
		"/q:*[System[Provider[@Name='Microsoft-Windows-Kernel-Power'] and EventID=42]]", "/c:5", "/rd:true", "/f:xml")
	util.HideWindow(cmd)
	out, err := cmd.Output()
	return err == nil && parseSleep(string(out), from, to)
}

// parseSleep finds the record of the sleep between from and to in wevtutil's
// XML. Reason 0 is "Button or Lid".
func parseSleep(xml string, from, to time.Time) bool {
	for _, ev := range reEvent.FindAllString(xml, -1) {
		m := reEventTime.FindStringSubmatch(ev)
		if m == nil {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, m[1])
		if err != nil || at.Before(from.Add(-time.Minute)) || at.After(to.Add(time.Minute)) {
			continue
		}
		for _, d := range reEventData.FindAllStringSubmatch(ev, -1) {
			if d[1] == "Reason" {
				return strings.TrimSpace(d[2]) == "0"
			}
		}
	}
	return false
}
