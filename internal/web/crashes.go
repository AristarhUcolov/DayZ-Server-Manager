// Copyright (c) 2026 Aristarh Ucolov.
//
// Crash reasons for the Logs page: the crashes the panel saw (each analysed
// the moment it happened, app/crashes.go), DayZ's own crash reports it did not
// see, and the script errors of the current run counted by mod.
package web

import (
	"net/http"
	"sort"

	"dayzmanager/internal/logs"
)

// maxCrashesShown is how many crashes the page lists.
const maxCrashesShown = 10

func (h *handlers) registerCrashes(mux *http.ServeMux) {
	mux.HandleFunc("/api/logs/crashes", methods(h.logsCrashes, http.MethodGet))
	mux.HandleFunc("/api/logs/crashes/clear", methods(h.logsCrashesClear, http.MethodPost))
}

func (h *handlers) logsCrashes(w http.ResponseWriter, r *http.Request) {
	cfg := h.app.Cfg()
	ix := h.app.ModIndex()
	seen := h.app.CrashRecords()
	covered := map[string]bool{}
	out := []logs.Crash{}
	for _, c := range seen {
		if c.File != "" {
			covered[c.File] = true
		}
		out = append(out, c)
	}
	// DayZ's own reports the panel did not see (a crash while it was closed,
	// a server started by hand).
	for _, c := range logs.Crashes(h.app.ServerDir, cfg.ProfilesDir, ix, maxCrashesShown) {
		if !covered[c.File] {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	if len(out) > maxCrashesShown {
		out = out[:maxCrashesShown]
	}
	file, errs := logs.ScriptErrors(h.app.ServerDir, cfg.ProfilesDir, ix)
	if len(errs) > 8 {
		errs = errs[:8]
	}
	writeJSON(w, map[string]interface{}{
		"crashes":      out,
		"scriptLog":    file,
		"scriptErrors": errs,
		"running":      h.app.ServerIsRunning(),
	})
}

// logsCrashesClear forgets the panel's record. DayZ's crash_*.log files are
// the admin's and stay (the Health page's cleanup removes old logs).
func (h *handlers) logsCrashesClear(w http.ResponseWriter, r *http.Request) {
	if err := h.app.ClearCrashRecords(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}
