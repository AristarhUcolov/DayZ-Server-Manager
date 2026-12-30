// Copyright (c) 2026 Aristarh Ucolov.
//go:build windows

package launcher

import (
	"testing"
	"time"
)

// As Windows 11 writes it: the newest first.
const sleepSample = `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Kernel-Power' Guid='{331c3b3a-2005-44c2-ac5e-77220c37d6b4}'/><EventID>42</EventID><Version>3</Version><TimeCreated SystemTime='2026-12-29T11:46:24.9761888Z'/><EventRecordID>117056</EventRecordID></System><EventData><Data Name='TargetState'>4</Data><Data Name='EffectiveState'>4</Data><Data Name='Reason'>0</Data><Data Name='Flags'>4</Data><Data Name='TransitionsToOn'>38</Data></EventData></Event>` +
	`<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Kernel-Power'/><EventID>42</EventID><TimeCreated SystemTime='2026-12-28T22:10:05.5Z'/></System><EventData><Data Name='TargetState'>4</Data><Data Name='EffectiveState'>4</Data><Data Name='Reason'>7</Data><Data Name='Flags'>0</Data></EventData></Event>`

func TestParseSleep(t *testing.T) {
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.UTC) }
	if !parseSleep(sleepSample, at(29, 11, 46), at(29, 17, 2)) {
		t.Error("the lid was closed at 11:46")
	}
	if parseSleep(sleepSample, at(28, 22, 9), at(29, 5, 0)) {
		t.Error("that sleep came from standing idle")
	}
	if parseSleep(sleepSample, at(27, 9, 0), at(27, 10, 0)) {
		t.Error("no record of that sleep")
	}
	if parseSleep("", at(29, 11, 46), at(29, 17, 2)) {
		t.Error("no records at all")
	}
}
