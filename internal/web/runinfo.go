// Copyright (c) 2026 Aristarh Ucolov.
//
// What the running server was started with (.dayz-manager/server-run.json;
// run.json is the manager's own run, internal/launcher/lifecycle.go), and what
// has changed since. DayZ reads its configuration when it starts, so files may
// be edited while it runs; the panel then lists what waits for a restart
// instead of leaving the admin to wonder why nothing happens in the game.
package web

import (
	"encoding/json"
	"hash/crc32"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/util"
)

// fileStamp is a file as it was when the server started.
type fileStamp struct {
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"` // modification time, Unix nanoseconds
	CRC  uint32 `json:"crc"`
}

// runInfo is server-run.json.
type runInfo struct {
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
	CfgFile string    `json:"serverCfg"`
	Mission string    `json:"mission"`
	Args    []string  `json:"args"`
	// Settings are the launch settings and the ones of the panel's server mod
	// at the start (launchSettings).
	Settings config.Manager       `json:"settings"`
	Files    map[string]fileStamp `json:"files"` // by archive name
}

// runState is the run information of one server (handlers.run).
type runState struct {
	mu   sync.Mutex
	next *runInfo // taken right before a start, completed by launched
	cur  *runInfo
	// What waits for a restart, worked out at most every few seconds, and by
	// one request at a time (busy): it looks at every file of the mission's
	// configuration, and each open page asks for the status. A zero time: a
	// file was saved, the answer kept here is out of date. gen counts these
	// moments, so that an answer begun before one is not taken for a new one.
	at      time.Time
	busy    bool
	gen     int
	pending *pendingRestart
	crc     map[string]fileStamp // checksums of files that changed, by path
}

// pendingRestart is what the running server does not know yet.
type pendingRestart struct {
	Files  []string       `json:"files"`  // archive names: "mission/db/types.xml"
	Launch []launchChange `json:"launch"` // mods and launch settings
	Game   []string       `json:"game"`   // settings of the panel's server mod
	Since  int64          `json:"since"`  // the start they are compared with, Unix ms
}

func (p *pendingRestart) count() int {
	if p == nil {
		return 0
	}
	return len(p.Files) + len(p.Launch) + len(p.Game)
}

// launchSettings is the part of the settings a start of the server uses, and
// nothing else: no passwords, webhooks or schedules in the file.
func launchSettings(c config.Manager) config.Manager {
	c = c.Clone()
	// Of the Admin panel only the switch matters: the rest reaches the game
	// while it runs, and the admins' IDs do not belong in this file.
	var admin *config.AdminPanel
	if c.Admin != nil && c.Admin.Enabled {
		admin = &config.AdminPanel{Enabled: true}
	}
	return config.Manager{
		ServerCfg: c.ServerCfg, CPUCount: c.CPUCount, DoLogs: c.DoLogs, AdminLog: c.AdminLog, NetLog: c.NetLog,
		FreezeCheck: c.FreezeCheck, FilePatching: c.FilePatching, Mods: c.Mods, ServerMods: c.ServerMods,
		LimitFPS: c.LimitFPS, ExtraLaunchParams: c.ExtraLaunchParams, ServerPort: c.ServerPort,
		BEPath: c.BEPath, ProfilesDir: c.ProfilesDir,
		VehicleTweaks: c.VehicleTweaks, SpawnStats: c.SpawnStats, Unchambered: c.Unchambered, Arena: c.Arena, Safe: c.Safe, Admin: admin,
	}
}

func (h *handlers) runInfoPath() string { return filepath.Join(h.app.ManagerDir, "server-run.json") }

// machineFiles lie in the server folder and are read at a start, but belong to
// the machine or to its players and not to a profile.
var machineFiles = []string{jobSettingsFile, priorityFileName}

// runFiles are the files a start reads: the configuration set without what
// is the panel's own (manager.json) or BattlEye's (it renames its config), and
// the files of the machine.
func (h *handlers) runFiles(sc configScope) []configFile {
	var out []configFile
	for _, f := range h.configFiles(sc) {
		if f.Name != "manager.json" && !strings.HasPrefix(f.Name, "battleye/") {
			out = append(out, f)
		}
	}
	for _, name := range machineFiles {
		if p := filepath.Join(h.app.ServerDir, name); fileExists(p) {
			out = append(out, configFile{p, name})
		}
	}
	return out
}

func stampFile(path string) (fileStamp, bool) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return fileStamp{}, false
	}
	data, err := util.ReadFile(path)
	if err != nil {
		return fileStamp{}, false
	}
	return fileStamp{Size: st.Size(), Mod: st.ModTime().UnixNano(), CRC: crc32.ChecksumIEEE(data)}, true
}

// beforeLaunch remembers what the server is about to read.
func (h *handlers) beforeLaunch() {
	h.seasonsBeforeLaunch()
	sc := h.liveScope()
	ri := &runInfo{CfgFile: sc.CfgFile, Mission: sc.Mission, Settings: launchSettings(h.app.Cfg()), Files: map[string]fileStamp{}}
	for _, f := range h.runFiles(sc) {
		if st, ok := stampFile(f.Abs); ok {
			ri.Files[f.Name] = st
		}
	}
	h.run.mu.Lock()
	h.run.next = ri
	h.run.mu.Unlock()
}

// launched ties it to the process that was started.
func (h *handlers) launched(pid int, at time.Time, args []string) {
	h.run.mu.Lock()
	defer h.run.mu.Unlock()
	ri := h.run.next
	h.run.next = nil
	if ri == nil {
		return
	}
	ri.PID, ri.Started, ri.Args = pid, at, args
	h.run.cur, h.run.pending, h.run.crc = ri, nil, nil
	h.run.gen++
	if err := writeJSONFile(h.runInfoPath(), ri); err != nil {
		h.app.Log.Printf("run info: %v", err)
	}
}

// runningWith returns what the running server was started with; nil when it is
// down or was not started by the panel (or by a version that did not keep it).
func (h *handlers) runningWith() *runInfo {
	pid := h.app.Server.PID()
	if pid <= 0 {
		return nil
	}
	h.run.mu.Lock()
	defer h.run.mu.Unlock()
	if h.run.cur != nil && h.run.cur.PID == pid {
		return h.run.cur
	}
	// A server from before the manager was restarted: the file still fits when
	// the process is the same one (process numbers are reused, start times
	// not).
	var ri runInfo
	if !readJSONFile(h.runInfoPath(), &ri) || ri.PID != pid {
		return nil
	}
	if d := h.app.Server.StartedAt().Sub(ri.Started); d > time.Minute || d < -time.Minute {
		return nil
	}
	h.run.cur, h.run.pending, h.run.crc = &ri, nil, nil
	h.run.gen++
	return &ri
}

// pendingRestart lists what was changed since the server started and applies
// only at its next start; nil while it is down.
func (h *handlers) pendingRestart() *pendingRestart {
	if !h.app.ServerIsRunning() {
		return nil
	}
	ri := h.runningWith()
	h.run.mu.Lock()
	if h.run.pending != nil && !h.run.at.IsZero() && (h.run.busy || time.Since(h.run.at) < 3*time.Second) {
		p := h.run.pending
		h.run.mu.Unlock()
		return p
	}
	gen := h.run.gen
	h.run.busy = true
	h.run.mu.Unlock()
	defer func() {
		h.run.mu.Lock()
		h.run.busy = false
		h.run.mu.Unlock()
	}()

	started := h.app.Server.StartedAt()
	p := &pendingRestart{Files: []string{}, Launch: []launchChange{}, Game: []string{}, Since: started.UnixMilli()}
	sc := h.liveScope()
	if ri != nil {
		// A template switched by hand is a change of serverDZ.cfg; the files
		// compared are the ones of the mission the server runs.
		sc.Mission = ri.Mission
		now := h.app.Cfg()
		p.Launch = launchChanges(ri.Settings, now)
		for _, c := range []launchChange{
			{"serverPort", strconv.Itoa(ri.Settings.ServerPort), strconv.Itoa(now.ServerPort)},
			{"bePath", ri.Settings.BEPath, now.BEPath},
			{"profilesDir", ri.Settings.ProfilesDir, now.ProfilesDir},
		} {
			if c.From != c.To {
				p.Launch = append(p.Launch, c)
			}
		}
		p.Game = pendingGame(ri.Settings, now)
	}
	seen := map[string]bool{}
	if cfg := h.app.Cfg(); cfg.MessagesByPanel() {
		seen["mission/db/messages.xml"] = true // the panel shows them, a change applies at once
	}
	for _, f := range h.runFiles(sc) {
		if seen[f.Name] {
			continue
		}
		seen[f.Name] = true
		if h.changedSince(f, ri, started) {
			p.Files = append(p.Files, f.Name)
		}
	}
	if ri != nil {
		for name := range ri.Files {
			if !seen[name] { // deleted, or no longer part of the configuration
				abs, ok := h.configTarget(sc, name)
				if contains(machineFiles, name) {
					abs, ok = filepath.Join(h.app.ServerDir, name), true
				}
				if ok {
					if _, err := os.Stat(abs); os.IsNotExist(err) {
						p.Files = append(p.Files, name)
					}
				}
			}
		}
	}
	sort.Strings(p.Files)
	h.run.mu.Lock()
	if h.run.gen == gen {
		h.run.pending, h.run.at = p, time.Now()
	}
	h.run.mu.Unlock()
	return p
}

// changedSince reports a file that is not what the server read. A file saved
// without a change (or changed back) is not one.
func (h *handlers) changedSince(f configFile, ri *runInfo, started time.Time) bool {
	st, err := os.Stat(f.Abs)
	if err != nil {
		return false
	}
	if ri == nil {
		// Not started by the panel: all there is to go by is the time.
		return st.ModTime().After(started)
	}
	was, ok := ri.Files[f.Name]
	if !ok {
		return true // new since
	}
	now := st.ModTime().UnixNano()
	if st.Size() == was.Size && now == was.Mod {
		return false
	}
	if st.Size() != was.Size {
		return true
	}
	h.run.mu.Lock()
	c, ok := h.run.crc[f.Abs]
	h.run.mu.Unlock()
	if !ok || c.Mod != now || c.Size != st.Size() {
		if c, ok = stampFile(f.Abs); !ok {
			return false
		}
		h.run.mu.Lock()
		if h.run.crc == nil {
			h.run.crc = map[string]fileStamp{}
		}
		h.run.crc[f.Abs] = c
		h.run.mu.Unlock()
	}
	return c.CRC != was.CRC
}

// pendingGame lists the settings of the panel's server mod that need a
// restart. The arena and the safe zones reach a running server by themselves
// once their scripts are loaded: only switching them on (or the last one off)
// waits.
func pendingGame(was, now config.Manager) []string {
	out := []string{}
	for _, k := range gameChanges(was, now) {
		switch k {
		case "arena":
			if (was.Arena != nil && was.Arena.Enabled) == (now.Arena != nil && now.Arena.Enabled) {
				continue
			}
		case "safeZones":
			if was.Safe.Active() == now.Safe.Active() {
				continue
			}
		}
		out = append(out, k)
	}
	if (was.Admin != nil && was.Admin.Enabled) != (now.Admin != nil && now.Admin.Enabled) {
		out = append(out, "admin")
	}
	return out
}

// loadedMods are the mods the running server holds open: their files cannot be
// replaced under it. Without run information every enabled mod counts.
func (h *handlers) loadedMods() map[string]bool {
	out := map[string]bool{}
	if !h.app.ServerIsRunning() {
		return out
	}
	s := h.app.Cfg()
	if ri := h.runningWith(); ri != nil {
		s = ri.Settings
	}
	for _, list := range [][]string{s.Mods, s.ServerMods} {
		for _, m := range list {
			out[strings.ToLower(strings.TrimSpace(m))] = true
		}
	}
	return out
}

func (h *handlers) modLoaded(name string) bool {
	return h.loadedMods()[strings.ToLower(strings.TrimSpace(name))]
}

// pendingGet answers GET /api/pending-restart.
func (h *handlers) pendingGet(w http.ResponseWriter, r *http.Request) {
	out := map[string]interface{}{"running": h.app.ServerIsRunning(), "locked": h.app.Cfg().LockWhileRunning}
	if p := h.pendingRestart(); p != nil {
		out["pending"] = p
	}
	if ch := h.stagedChange(); ch != nil {
		out["staged"] = h.stagedInfo(ch)
	}
	writeJSON(w, out)
}

// serverRestartCountdown restarts the server after the usual warnings to the
// players.
func (h *handlers) serverRestartCountdown(w http.ResponseWriter, r *http.Request) {
	h.app.Server.ClearLoopPause() // as in serverStart
	if err := h.app.Server.RestartWithCountdown("changes"); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeJSON(w, map[string]string{"status": "counting"})
}

// serverRestartOrder moves the restart that is counting down ({minutes: 10})
// or calls it off ({minutes: 0}); message, when given, tells the players.
func (h *handlers) serverRestartOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Minutes int    `json:"minutes"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Minutes < 0 || req.Minutes > 24*60 {
		http.Error(w, "minutes: 0 to 1440", http.StatusBadRequest)
		return
	}
	msg := strings.TrimSpace(req.Message)
	var err error
	if req.Minutes == 0 {
		err = h.app.Server.CancelRestart(msg)
	} else {
		err = h.app.Server.PostponeRestart(time.Duration(req.Minutes)*time.Minute, msg)
	}
	if err != nil {
		authError(w, http.StatusConflict, "restart.err.none", nil)
		return
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

// acquireEdit is acquireWrite for the configuration DayZ reads only when it
// starts: it may be edited while the server runs, and applies at the next
// restart. "Lock the settings while the server runs" (Settings → General)
// brings the old rule back.
func (h *handlers) acquireEdit(w http.ResponseWriter) (func(), bool) {
	if h.app.Cfg().LockWhileRunning {
		return h.acquireWrite(w)
	}
	h.app.WriteMu.Lock()
	return func() {
		h.app.WriteMu.Unlock()
		h.pendingChanged()
	}, true
}

// pendingChanged: what waits for a restart is looked up again when it is asked
// for next.
func (h *handlers) pendingChanged() {
	h.run.mu.Lock()
	h.run.at = time.Time{}
	h.run.gen++
	h.run.mu.Unlock()
}

// inWorldStorage reports a path inside a mission's saved world (storage_*).
func (h *handlers) inWorldStorage(abs string) bool {
	rel, err := filepath.Rel(filepath.Join(h.app.ServerDir, "mpmissions"), abs)
	if err != nil {
		return false
	}
	parts := strings.Split(strings.ToLower(filepath.ToSlash(rel)), "/")
	return len(parts) > 2 && strings.HasPrefix(parts[1], "storage_")
}

// requireEdit is acquireEdit for handlers that take the lock themselves later.
func (h *handlers) requireEdit(w http.ResponseWriter) bool {
	unlock, ok := h.acquireEdit(w)
	if ok {
		unlock()
	}
	return ok
}
