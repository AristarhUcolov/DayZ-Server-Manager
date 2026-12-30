// Copyright (c) 2026 Aristarh Ucolov.
//
// Extra handlers v2: ADM log viewer, config zip backup (export/import),
// dashboard live metrics. Kept separate from handlers_ext.go to keep each file
// readable.
package web

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/admlog"
	dzlogs "dayzmanager/internal/logs"
	"dayzmanager/internal/mods"
	"dayzmanager/internal/rcon"
	"dayzmanager/internal/util"
)

// ---------------------------------------------------------------------------
// ADM log viewer.

func (h *handlers) admlogRecent(w http.ResponseWriter, r *http.Request) {
	profilesDir := h.app.Cfg().ProfilesDir
	if !filepath.IsAbs(profilesDir) {
		profilesDir = filepath.Join(h.app.ServerDir, profilesDir)
	}
	path := r.URL.Query().Get("path")
	if f := r.URL.Query().Get("file"); f != "" && path == "" {
		// An earlier run's .ADM by its bare name, as the log list gives it.
		if path = dzlogs.Resolve(h.app.ServerDir, h.app.Cfg().ProfilesDir, "adm:"+f); path == "" {
			http.Error(w, "unknown admin log file", http.StatusNotFound)
			return
		}
	}
	if path == "" {
		path = admlog.Latest(profilesDir)
	} else {
		abs, err := filepath.Abs(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		profAbs, _ := filepath.Abs(profilesDir)
		rel, err := filepath.Rel(profAbs, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			http.Error(w, "path must be inside profiles dir", http.StatusForbidden)
			return
		}
		path = abs
	}
	if path == "" {
		writeJSON(w, map[string]interface{}{"events": []admlog.Event{}, "path": ""})
		return
	}
	limit := 200
	if s := r.URL.Query().Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 && n <= 2000 {
			limit = n
		}
	}
	typeFilter := r.URL.Query().Get("type")
	playerFilter := r.URL.Query().Get("player")
	events, err := admlog.Recent(path, limit, typeFilter, playerFilter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]interface{}{
		"events": events,
		"path":   path,
		"count":  len(events),
	})
}

// ---------------------------------------------------------------------------
// Dashboard metrics.

// h.dashMods caches the dashboard's mod counts so the heavy mods.List walk runs
// at most once per window instead of on every 5s poll. The stored map is
// replaced wholesale (never mutated), so sharing it across requests is safe.

func (h *handlers) dashboardMetrics(w http.ResponseWriter, r *http.Request) {
	out := h.serverState()
	out["scene"] = h.currentScene()

	// Mods count. mods.List walks the whole mod tree (and !Workshop), which is
	// too heavy to run on every 5s poll — especially while installing mods. We
	// cache the counts for a short window; the dashboard only shows totals, not
	// sizes, so slightly stale numbers are fine.
	{
		h.dashMods.mu.Lock()
		stale := h.dashMods.val == nil || time.Since(h.dashMods.at) > 15*time.Second
		start := stale && !h.dashMods.refreshing
		if start {
			h.dashMods.refreshing = true
		}
		cur := h.dashMods.val
		h.dashMods.mu.Unlock()

		if start {
			// Refresh in the background: mods.List walks the whole mod tree and
			// !Workshop, which can take seconds on large modpacks. Running it in
			// the request stalled one dashboard poll every 15s; the refreshing
			// guard also collapses concurrent pollers into a single walk.
			// One snapshot for the whole pass: this runs on a 5s poll, and
			// re-taking it per loop would copy every slice each time.
			cfg := h.app.Cfg()
			serverDir, vanilla := h.app.ServerDir, cfg.ModSourceDir()
			active := map[string]bool{}
			for _, name := range cfg.Mods {
				active[name] = true
			}
			for _, name := range cfg.ServerMods {
				active[name] = true
			}
			go func() {
				defer func() {
					if r := recover(); r != nil {
						h.app.Log.Printf("BUG: dashboard mod count panicked: %v", r)
					}
				}()
				var v map[string]interface{}
				if list, err := mods.List(serverDir, vanilla); err == nil {
					installed, enabled := 0, 0
					for _, m := range list {
						if m.InstalledInServer {
							installed++
						}
						if active[m.Name] {
							enabled++
						}
					}
					v = map[string]interface{}{"total": len(list), "installed": installed, "active": enabled}
				}
				h.dashMods.mu.Lock()
				if v != nil {
					h.dashMods.val = v
				}
				h.dashMods.at = time.Now() // throttle retries to the window even on error
				h.dashMods.refreshing = false
				h.dashMods.mu.Unlock()
			}()
		}
		if cur != nil {
			out["mods"] = cur
		}
	}

	// Disk free on the drive holding the server dir.
	if free, err := util.DiskFree(h.app.ServerDir); err == nil {
		out["diskFreeBytes"] = free
	}

	// Process stats for DayZServer_x64.exe (Windows only; no-op stub elsewhere).
	if pid := h.app.Server.PID(); pid > 0 {
		if cpu, mem, err := util.ProcessStats(uint32(pid)); err == nil {
			cores := runtime.NumCPU()
			norm := cpu
			if cores > 0 {
				norm = cpu / float64(cores)
			}
			out["proc"] = map[string]interface{}{
				"cpuPercent":    norm,
				"cpuPercentRaw": cpu,
				"memBytes":      mem,
				"cores":         cores,
			}
		}
	}

	// Live player count — read from the shared RCon cache. PlayersFresh never
	// blocks: it returns the last known list and refreshes in the background at
	// most once per window, so the dashboard stays snappy and reuses the single
	// RCon connection instead of opening one per poll. (RCon is configured at
	// boot and on config change, not here.)
	if h.app.ServerIsRunning() {
		players := h.app.RCon.PlayersFresh(8 * time.Second)
		if h.app.RCon.PlayersKnown() {
			out["playerCount"] = len(players)
		}
		out["players"] = players
		out["rconConfigured"] = h.app.RCon.Configured()
		// Distinguish "RCon not connected / erroring" from a genuinely empty
		// server so the dashboard shows an honest state, not a false "0 players".
		if err := h.app.RCon.LastPlayersErr(); err != nil {
			out["rconError"] = err.Error()
		}
	}

	// Log sources with sizes.
	logSources := dzlogs.Discover(h.app.ServerDir, h.app.Cfg().ProfilesDir)
	out["logs"] = logSources

	// Server FPS, from the newest "Average server FPS" line of the RPT log
	// (written only with logAverageFps in serverDZ.cfg and -doLogs). A log that
	// has not been written for a while belongs to a hung or previous run.
	if h.app.ServerIsRunning() {
		started := time.Now().Add(-h.app.Server.Uptime())
		for _, s := range logSources {
			if s.ID != "rpt" || !s.Exists {
				continue
			}
			// The newest RPT may still be the previous run's for the first
			// seconds after a start — only a log written since then counts.
			if fps, written, ok := dzlogs.LastServerFPS(s.Path); ok && written.After(started) && time.Since(written) < 15*time.Minute {
				out["serverFps"] = float64(int(fps*10+0.5)) / 10
			}
		}
	}

	// Recent ADM events (last 20) for the activity strip.
	for _, s := range logSources {
		if s.ID != "adm" || !s.Exists {
			continue
		}
		if events, err := admlog.Recent(s.Path, 20, "", ""); err == nil {
			out["recentAdm"] = events
		}
	}
	// The players' latest chat beside them (modern DayZ writes no chat into
	// the .ADM; the panel keeps what the RCon stream delivers).
	if h.chat != nil {
		var chat []rcon.ChatMsg
		for _, m := range h.chat.recent(40) {
			if m.Source == rcon.ChatFromPlayer && time.Since(time.UnixMilli(m.At)) < 7*24*time.Hour {
				chat = append(chat, m)
			}
		}
		if len(chat) > 6 {
			chat = chat[len(chat)-6:]
		}
		out["recentChat"] = chat
	}

	writeJSON(w, out)
}

// ---------------------------------------------------------------------------
// Config zip backup.
//
// The backup is a straight zip of config files — no server binary, no mods.
// Restoring overwrites in-place; each file we touch gets a .bak via
// util.BackupBeforeWrite, so a bad import is reversible.

func (h *handlers) backupExport(w http.ResponseWriter, r *http.Request) {
	fname := fmt.Sprintf("dayz-manager-backup-%s.zip", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+fname+`"`)
	_ = h.writeBackupZip(w)
}

// writeBackupZip streams the standard backup zip (the configuration of the
// server and its mission, configset.go, plus a manifest) to any writer —
// shared by the download endpoint and the scheduled/on-demand disk backups.
func (h *handlers) writeBackupZip(w io.Writer) error {
	return h.archiveConfig(w, h.liveScope(), archiveManifest{}, nil)
}

// archiveConfig writes the files of a scope and the manifest as a zip; skip
// leaves entries out by their archive name.
func (h *handlers) archiveConfig(w io.Writer, sc configScope, m archiveManifest, skip func(string) bool) error {
	zw := zip.NewWriter(w)
	defer zw.Close()
	for _, it := range h.configFiles(sc) {
		if skip != nil && skip(it.Name) {
			continue
		}
		ok, err := zipConfigFile(zw, it)
		if err != nil {
			return fmt.Errorf("%s: %w", it.Name, err)
		}
		if ok {
			m.Files++
		}
	}
	m.App, m.Version, m.Format = h.app.Name, h.app.Version, archiveFormat
	m.Mission, m.ServerCfg = sc.Mission, filepath.ToSlash(sc.CfgFile)
	m.Created = time.Now().UTC().Format(time.RFC3339)
	mf, err := zw.Create("manifest.json")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(mf).Encode(m); err != nil {
		return err
	}
	return zw.Close()
}

// zipConfigFile adds one file; false: it is gone meanwhile.
func zipConfigFile(zw *zip.Writer, it configFile) (bool, error) {
	f, err := util.Open(it.Abs)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return false, err
	}
	zf, err := zw.CreateHeader(&zip.FileHeader{Name: it.Name, Method: zip.Deflate, Modified: st.ModTime()})
	if err != nil {
		return false, err
	}
	_, err = io.Copy(zf, f)
	return err == nil, err
}

// runBackupToDisk writes a backup zip into .dayz-manager/backups/ and prunes
// old ones down to `keep`. Returns the created file path.
func (h *handlers) runBackupToDisk(keep int) (string, error) {
	dir := filepath.Join(h.app.ManagerDir, "backups")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, fmt.Sprintf("backup-%s.zip", time.Now().Format("20060102-150405")))
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if err := h.writeBackupZip(f); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := util.Rename(tmp, path); err != nil {
		return "", err
	}
	// Prune: newest `keep` stay.
	if keep < 1 {
		keep = 10
	}
	entries, _ := os.ReadDir(dir)
	type bak struct {
		name string
		mod  time.Time
	}
	var list []bak
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "backup-") || !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		if info, err := e.Info(); err == nil {
			list = append(list, bak{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].mod.After(list[j].mod) })
	for i := keep; i < len(list); i++ {
		_ = os.Remove(filepath.Join(dir, list[i].name))
	}
	return path, nil
}

// backupRun creates an on-demand disk backup (same zip as the download).
func (h *handlers) backupRun(w http.ResponseWriter, r *http.Request) {
	path, err := h.runBackupToDisk(h.app.Cfg().BackupKeep)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"status": "ok", "path": path})
}

// autoBackupLoop writes a scheduled backup every BackupIntervalHours. The
// cadence derives from the newest existing backup file, so manager restarts
// don't reset the clock. Runs for the process lifetime; exits with ctx.
func (h *handlers) autoBackupLoop(ctx context.Context) {
	dir := filepath.Join(h.app.ManagerDir, "backups")
	newest := func() time.Time {
		var t time.Time
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.IsDir() || !strings.HasPrefix(e.Name(), "backup-") {
				continue
			}
			if info, err := e.Info(); err == nil && info.ModTime().After(t) {
				t = info.ModTime()
			}
		}
		return t
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Minute):
		}
		hours := h.app.Cfg().BackupIntervalHours
		if hours <= 0 {
			continue
		}
		if time.Since(newest()) < time.Duration(hours)*time.Hour {
			continue
		}
		if path, err := h.runBackupToDisk(h.app.Cfg().BackupKeep); err != nil {
			h.app.Log.Printf("auto-backup: %v", err)
		} else {
			h.app.Log.Printf("auto-backup written: %s", path)
			h.app.Notify("backup", filepath.Base(path))
		}
	}
}

func (h *handlers) backupImport(w http.ResponseWriter, r *http.Request) {
	unlock, ok := h.acquireWrite(w)
	if !ok {
		return
	}
	defer unlock()

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	file, fh, err := r.FormFile("zip")
	if err != nil {
		http.Error(w, "missing zip field", http.StatusBadRequest)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, 128<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	zr, err := zip.NewReader(newByteReaderAt(data), int64(len(data)))
	if err != nil {
		http.Error(w, "bad zip: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Whose files these are: a backup of another map goes into that map's
	// mission, and is refused when this server does not have it.
	sc, err := h.archiveScope(zr.File)
	if err != nil {
		if key, extra, ok := scopeError(err); ok {
			authError(w, http.StatusConflict, key, extra)
			return
		}
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := h.removeStaleDzm(sc, zr.File); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	restored := []string{}
	skipped := []string{}
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		name := strings.ReplaceAll(zf.Name, `\`, `/`)
		if name == "manifest.json" {
			continue
		}
		abs, ok := h.configTarget(sc, name)
		if !ok {
			skipped = append(skipped, name)
			continue
		}
		if err := restoreOne(zf, abs); err != nil {
			http.Error(w, fmt.Sprintf("restore %s: %v", name, err), http.StatusInternalServerError)
			return
		}
		restored = append(restored, name)
	}

	h.filesReplaced()

	// Reload config if manager.json was restored.
	for _, n := range restored {
		if n == "manager.json" {
			if err := h.app.ReloadConfig(); err != nil {
				http.Error(w, "reload config: "+err.Error(), http.StatusInternalServerError)
				return
			}
			break
		}
	}
	writeJSON(w, map[string]interface{}{
		"uploaded": fh.Filename,
		"restored": restored,
		"skipped":  skipped,
		"mission":  sc.Mission,
	})
}

// restoreOne writes one archive entry over the live file, of which a .bak is
// kept. A file that is the same already is left alone.
func restoreOne(zf *zip.File, abs string) error {
	data, err := readZipEntry(zf, archiveMaxFile)
	if err != nil {
		return err
	}
	if cur, err := util.ReadFile(abs); err == nil && bytes.Equal(cur, data) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	_ = util.BackupBeforeWrite(abs)
	return writeFileAtomic(abs, data)
}

// byteReaderAt adapts a []byte to io.ReaderAt for zip.NewReader without pulling
// in bytes.Reader just to avoid the one import.
type byteReaderAt struct{ b []byte }

func newByteReaderAt(b []byte) *byteReaderAt { return &byteReaderAt{b: b} }

func (r *byteReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 || off >= int64(len(r.b)) {
		return 0, io.EOF
	}
	n := copy(p, r.b[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
