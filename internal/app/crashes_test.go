// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/logs"
)

// The verdict travels with the event: cause, mod (and whether it is only a
// guess), where and the engine's words — and the Discord text shows them.
func TestCrashDetailInDiscord(t *testing.T) {
	c := logs.Crash{Cause: logs.CauseScript, Mod: "@Expansion", Class: "Market", Function: "Buy",
		Script: "DayZExpansion/Market/x.c:12", Reason: "NULL pointer to instance"}
	d := crashDetail("exit status 3221225477\x1fwatchdog", c)
	f := strings.Split(d, "\x1f")
	if len(f) != 7 || f[0] != "exit status 3221225477" || f[1] != "watchdog" || f[2] != "script" || f[3] != "@Expansion" ||
		f[4] != "" || f[5] != "Market.Buy — DayZExpansion/Market/x.c:12" || f[6] != "NULL pointer to instance" {
		t.Fatalf("detail %q", f)
	}
	a := &App{}
	_, desc := a.discordTexts("en", "crashed", d)
	// notify.Escape puts a zero-width space after "@" so no mention fires.
	for _, want := range []string{"**@\u200bExpansion**", "`Market.Buy — DayZExpansion/Market/x.c:12`", "NULL pointer to instance", "exit status 3221225477"} {
		if !strings.Contains(desc, want) {
			t.Errorf("description lacks %q:\n%s", want, desc)
		}
	}
	if strings.Contains(desc, "crash.cause.") || strings.Contains(desc, "discord.f.") {
		t.Errorf("untranslated key in:\n%s", desc)
	}
	// Without the watchdog field the positions hold.
	d = crashDetail("exit status 1", logs.Crash{Cause: logs.CauseMemory, Mod: "@X", ModGuess: true})
	if f := strings.Split(d, "\x1f"); len(f) != 7 || f[1] != "" || f[2] != "memory" || f[4] != "1" {
		t.Fatalf("detail %q", f)
	}
	_, desc = a.discordTexts("ru", "crashloop", d)
	if !strings.Contains(desc, "**@\u200bX**") || strings.Contains(desc, "exit status") {
		t.Errorf("crashloop description:\n%s", desc)
	}
}

// RecordCrash keeps the newest verdicts and ClearCrashRecords forgets them.
func TestRecordCrash(t *testing.T) {
	server := t.TempDir()
	if err := os.MkdirAll(filepath.Join(server, "profiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	a := &App{Config: &config.Manager{ProfilesDir: "profiles"}, ServerDir: server,
		ManagerDir: filepath.Join(server, ".dayz-manager"), Log: log.New(io.Discard, "", 0)}
	if err := os.MkdirAll(a.ManagerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < crashRecordMax+3; i++ {
		a.RecordCrash("exit status 3221225725", time.Now())
	}
	got := a.CrashRecords()
	if len(got) != crashRecordMax || got[0].Cause != logs.CauseStack || got[0].Code != "C00000FD" {
		t.Fatalf("%d records, first %+v", len(got), got[0])
	}
	if err := a.ClearCrashRecords(); err != nil || len(a.CrashRecords()) != 0 {
		t.Fatalf("clear: %v, %d left", err, len(a.CrashRecords()))
	}
	if err := a.ClearCrashRecords(); err != nil {
		t.Fatalf("clearing nothing: %v", err)
	}
}
