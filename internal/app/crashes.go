// Copyright (c) 2026 Aristarh Ucolov.
//
// The crash record: every time the server ends without being asked to, the
// logs of that run are read right then (logs.AnalyzeExit) and the verdict —
// the cause, the mod the stack points at, the evidence — is kept in
// <manager>/crashes.json for the Logs page, and travels with the Discord
// message. DayZ's own crash_*.log files are read on demand as well (Logs page),
// so a crash the panel did not see is still explained.
package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/logs"
	"dayzmanager/internal/mods"
	"dayzmanager/internal/util"
)

// crashRecordMax is how many recorded crashes are kept.
const crashRecordMax = 20

var crashMu sync.Mutex

func (a *App) crashesPath() string { return filepath.Join(a.ManagerDir, "crashes.json") }

// ModIndex maps script paths to the server's installed mod folders.
func (a *App) ModIndex() *logs.ModIndex {
	dirs := map[string]string{}
	if entries, err := os.ReadDir(a.ServerDir); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "@") && (e.IsDir() || e.Type()&os.ModeSymlink != 0) && !mods.IsStagingDir(e.Name()) {
				dirs[e.Name()] = filepath.Join(a.ServerDir, e.Name())
			}
		}
	}
	return logs.NewModIndex(dirs)
}

// CrashRecords are the crashes the panel saw, newest first.
func (a *App) CrashRecords() []logs.Crash {
	crashMu.Lock()
	defer crashMu.Unlock()
	list, _ := a.readCrashes()
	return list
}

func (a *App) readCrashes() ([]logs.Crash, error) {
	var out []logs.Crash
	err := util.LoadJSON(a.crashesPath(), &out, a.Log.Printf)
	return out, err
}

// RecordCrash analyses the run that just ended (exit: Go's text for how it
// ended) and keeps the verdict.
func (a *App) RecordCrash(exit string, at time.Time) logs.Crash {
	c := logs.AnalyzeExit(a.ServerDir, a.Cfg().ProfilesDir, exit, at, a.ModIndex())
	crashMu.Lock()
	defer crashMu.Unlock()
	list, err := a.readCrashes()
	if err == nil {
		list = append([]logs.Crash{c}, list...)
		if len(list) > crashRecordMax {
			list = list[:crashRecordMax]
		}
		var b []byte
		if b, err = json.MarshalIndent(list, "", " "); err == nil {
			err = writeFileAtomic(a.crashesPath(), b)
		}
	}
	if err != nil {
		a.Log.Printf("crash record: %v", err)
	}
	a.Log.Printf("crash: cause %s, mod %q, %s", c.Cause, c.Mod, c.Reason)
	return c
}

// ClearCrashRecords forgets the recorded crashes.
func (a *App) ClearCrashRecords() error {
	crashMu.Lock()
	defer crashMu.Unlock()
	err := os.Remove(a.crashesPath())
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// crashDetail appends the verdict to a "crashed" / "crashloop" event's detail
// (exit\x1fwatchdog) as cause\x1fmod\x1fguess\x1fwhere.
func crashDetail(detail string, c logs.Crash) string {
	f := strings.Split(detail, "\x1f")
	for len(f) < 2 {
		f = append(f, "")
	}
	where := ""
	switch {
	case c.Class != "" && c.Function != "":
		where = c.Class + "." + c.Function
	case c.Function != "":
		where = c.Function
	}
	if c.Script != "" {
		if where != "" {
			where += " — "
		}
		where += c.Script
	}
	guess := ""
	if c.ModGuess {
		guess = "1"
	}
	return strings.Join(append(f[:2], c.Cause, c.Mod, guess, where, c.Reason), "\x1f")
}

// truncRunes cuts s to at most n characters, with an ellipsis.
func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
