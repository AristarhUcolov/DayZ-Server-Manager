// Copyright (c) 2026 Aristarh Ucolov.
package web

// The Server updates page: the DayZ server itself installed and updated with
// the panel's SteamCMD — the one Mods → Direct download uses, signed in with
// the same Steam account (DayZ's server, like its Workshop, is served only to
// an account that owns the game; the password goes to SteamCMD alone).
//
//   - Install: a folder without a DayZ server (the first run of a manager
//     put in an empty folder) gets one; Servers → Add makes a new folder,
//     installs into it and adds it to the panel.
//   - Update: by hand ("Update now" with the server stopped, or "Update at a
//     restart" with the usual countdown), or by the check loop — "notify"
//     tells the admin about a new build and waits (a big patch can need new
//     mission files and mods first), "auto" installs it in a restart.
//   - The admin's files survive it: app.PrepareServerUpdate takes them aside,
//     app.FinishServerUpdate puts back every one the admin had edited and
//     keeps Bohemia's new version beside it to compare and take over.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/app"
	"dayzmanager/internal/config"
	srvpkg "dayzmanager/internal/server"
	"dayzmanager/internal/steamcmd"
	"dayzmanager/internal/util"
)

// srvJob is the server part of a SteamCMD job (kind "server" or "appinfo").
type srvJob struct {
	App      string                  `json:"app"`
	Dir      string                  `json:"dir"`
	Install  bool                    `json:"install,omitempty"`
	Name     string                  `json:"name,omitempty"` // a new server's name (Servers → Add)
	Phase    string                  `json:"phase"`          // prepare | download | apply | add | done
	Progress *steamcmd.AppProgress   `json:"progress,omitempty"`
	Bytes    int64                   `json:"bytes,omitempty"` // in SteamCMD's download folder now
	Result   *steamcmd.AppResult     `json:"result,omitempty"`
	Report   *app.ServerUpdateReport `json:"report,omitempty"`
	Latest   *steamcmd.AppBuild      `json:"latest,omitempty"` // a check's answer
	Added    string                  `json:"added,omitempty"`  // the new server's id
}

// srvUpdState is what the checks found, per server
// (.dayz-manager/server-update-state.json).
type srvUpdState struct {
	App      string            `json:"app"`
	Latest   steamcmd.AppBuild `json:"latest"`
	Checked  int64             `json:"checked,omitempty"`
	CheckErr string            `json:"checkErr,omitempty"`
	// Notified: the build the admin was told about (once per build).
	Notified string `json:"notified,omitempty"`
	// Failed: the build whose update failed — the auto mode does not restart
	// for it again and again (the admin's "Update now" still can).
	Failed string `json:"failed,omitempty"`
}

var srvStateMu sync.Mutex

// minInstallFree is the free disk space an install asks for: the server is
// about 3 GB, and SteamCMD keeps what it downloads aside until it is done.
const minInstallFree = 6 << 30

func (h *handlers) srvStatePath() string {
	return filepath.Join(h.app.ManagerDir, "server-update-state.json")
}

func (h *handlers) loadSrvState() srvUpdState {
	srvStateMu.Lock()
	defer srvStateMu.Unlock()
	return h.loadSrvStateLocked()
}

func (h *handlers) loadSrvStateLocked() srvUpdState {
	var s srvUpdState
	if data, err := os.ReadFile(h.srvStatePath()); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

// updateSrvState changes the state file under its lock.
func (h *handlers) updateSrvState(fn func(s *srvUpdState)) srvUpdState {
	srvStateMu.Lock()
	defer srvStateMu.Unlock()
	s := h.loadSrvStateLocked()
	fn(&s)
	if data, err := json.MarshalIndent(s, "", "  "); err == nil {
		if err := writeFileAtomic(h.srvStatePath(), data); err != nil {
			h.app.Log.Printf("server update state: %v", err)
		}
	}
	return s
}

func (h *handlers) registerServerUpdate(mux *http.ServeMux) {
	mux.HandleFunc("/api/serverupdate/status", methods(h.srvUpdStatus, http.MethodGet))
	mux.HandleFunc("/api/serverupdate/check", methods(h.srvUpdCheck, http.MethodPost))
	mux.HandleFunc("/api/serverupdate/run", methods(h.srvUpdRun, http.MethodPost))
	mux.HandleFunc("/api/serverupdate/restart", methods(h.srvUpdRestart, http.MethodPost))
	mux.HandleFunc("/api/serverupdate/settings", methods(h.srvUpdSettings, http.MethodPost))
	mux.HandleFunc("/api/serverupdate/diff", methods(h.srvUpdDiff, http.MethodGet))
	mux.HandleFunc("/api/serverupdate/take", methods(h.srvUpdTake, http.MethodPost))
	mux.HandleFunc("/api/servers/install", methods(h.serversInstall, http.MethodPost))
}

// serverUpdateHooks are this server's SteamCMD update hooks for the restart
// window and the check loop (see app.ServerUpdateHooks).
func (h *handlers) serverUpdateHooks() app.ServerUpdateHooks {
	return app.ServerUpdateHooks{Update: h.serverUpdateInRestart, Available: h.serverUpdateCheck}
}

// wsBegin starts a SteamCMD job outside an HTTP request (the restart
// window); an error when SteamCMD is busy.
func (h *handlers) wsBegin(kind string) (*wsState, *wsJob, error) {
	st := h.ws()
	if st == nil {
		return nil, nil, errors.New("SteamCMD unavailable")
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.job != nil && st.job.State == "running" {
		return nil, nil, errors.New("SteamCMD is busy with another job")
	}
	job := &wsJob{Kind: kind, State: "running", Started: time.Now().Unix(), ServerID: h.app.ID}
	st.job = job
	return st, job, nil
}

func (h *handlers) srvUpdStatus(w http.ResponseWriter, r *http.Request) {
	cfg := h.app.Cfg()
	appID := cfg.ServerApp()
	_, exe := srvpkg.FindServerExe(h.app.ServerDir)
	inst, managed := steamcmd.InstalledApp(h.app.ServerDir, appID)
	state := h.loadSrvState()
	out := map[string]interface{}{
		"app":     appID,
		"branch":  cfg.ServerBranch,
		"mode":    cfg.ServerUpdateMode,
		"every":   cfg.ServerUpdateEvery(),
		"exe":     exe,
		"managed": managed,
		"running": h.app.ServerIsRunning(),
		"dir":     h.app.ServerDir,
		"failed":  state.Failed,
	}
	if managed {
		out["installed"] = inst
	}
	if state.App == appID {
		if state.Latest.Build != "" {
			out["latest"] = state.Latest
			out["available"] = managed && state.Latest.Build != inst.Build
		}
		out["checked"] = state.Checked
		out["checkErr"] = state.CheckErr
	}
	if free, err := util.DiskFree(h.app.ServerDir); err == nil && free > 0 {
		out["free"] = free
	}
	if p := h.app.Server.NextRestart(); p != nil && p.Reason == "serverupdate" {
		out["plan"] = p // the countdown of an update restart
	}
	reports := h.app.ServerUpdateReports()
	if len(reports) > 3 {
		reports = reports[:3]
	}
	out["reports"] = reports
	if st := h.ws(); st != nil {
		user := cfg.SteamUser
		st.mu.Lock()
		steam := map[string]interface{}{
			"installed": st.tool.Installed(),
			"user":      user,
			"loggedIn":  st.loggedIn,
			"saved":     validSteamUser(user) && st.tool.SavedLogin(user),
			"checked":   st.checked,
			"secure":    isLoopback(r) || (h.server != nil && h.server.httpsOn.Load()),
			"dir":       st.tool.Dir,
			"exe":       st.tool.Exe(),
		}
		if st.job != nil {
			cp := *st.job
			cp.Items = nil
			if cp.Server != nil {
				sj := *cp.Server
				cp.Server = &sj
			}
			steam["job"] = cp
		}
		st.mu.Unlock()
		out["steam"] = steam
	}
	writeJSON(w, out)
}

// srvUpdCheck asks Steam for the newest build now (the page's "Check").
func (h *handlers) srvUpdCheck(w http.ResponseWriter, r *http.Request) {
	st := h.ws()
	if st == nil || !st.tool.Installed() {
		authError(w, http.StatusBadRequest, "srvupd.needTool", nil)
		return
	}
	appID := h.app.Cfg().ServerApp()
	h.wsStart(w, "appinfo", nil, func(st *wsState, job *wsJob) {
		st.mu.Lock()
		job.Server = &srvJob{App: appID, Dir: h.app.ServerDir, Phase: "check"}
		st.mu.Unlock()
		latest, err := h.refreshLatest(context.Background(), st, appID)
		st.mu.Lock()
		defer st.mu.Unlock()
		job.Server.Phase = "done"
		if err != nil {
			job.State, job.Error = "error", err.Error()
			return
		}
		job.Server.Latest = &latest
	})
}

// refreshLatest asks Steam for app's newest build and records it.
func (h *handlers) refreshLatest(ctx context.Context, st *wsState, appID string) (steamcmd.AppBuild, error) {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	latest, err := st.tool.AppInfo(cctx, appID)
	h.updateSrvState(func(s *srvUpdState) {
		if s.App != appID {
			*s = srvUpdState{App: appID}
		}
		s.Checked = time.Now().Unix()
		if err != nil {
			s.CheckErr = err.Error()
			return
		}
		s.CheckErr = ""
		s.Latest = latest
	})
	return latest, err
}

// serverUpdateCheck is the check loop's: the newest build, the admin told
// about a new one (Discord), and true when the auto mode should restart for
// it. A server SteamCMD did not install is only checked: its first update
// through the panel checks every file and is the admin's to start.
func (h *handlers) serverUpdateCheck() (bool, error) {
	st := h.ws()
	if st == nil || !st.tool.Installed() {
		return false, nil
	}
	st.mu.Lock()
	busy := st.job != nil && st.job.State == "running"
	st.mu.Unlock()
	if busy {
		return false, nil // the next round asks again
	}
	appID := h.app.Cfg().ServerApp()
	latest, err := h.refreshLatest(context.Background(), st, appID)
	if err != nil {
		return false, err
	}
	inst, managed := steamcmd.InstalledApp(h.app.ServerDir, appID)
	if !managed || latest.Build == "" || latest.Build == inst.Build {
		return false, nil
	}
	s := h.updateSrvState(func(s *srvUpdState) {
		if s.Notified != latest.Build {
			s.Notified = latest.Build
			h.app.Notify("serverupdateavail", latest.Build+"\x1f"+inst.Build)
		}
	})
	return s.Failed != latest.Build, nil
}

// serverUpdateInRestart updates the server in a restart's down-window (the
// write lock is held, the server is stopped). force: the check loop found a
// new build or the admin asked for it; otherwise (auto mode) only when a
// newer build is known.
func (h *handlers) serverUpdateInRestart(force bool) error {
	appID := h.app.Cfg().ServerApp()
	inst, managed := steamcmd.InstalledApp(h.app.ServerDir, appID)
	if !force {
		if !managed {
			return nil // the first update through the panel is the admin's
		}
		s := h.loadSrvState()
		every := time.Duration(h.app.Cfg().ServerUpdateEvery()) * time.Minute
		if st := h.ws(); st != nil && st.tool.Installed() && (s.App != appID || time.Since(time.Unix(s.Checked, 0)) > every) {
			_, _ = h.refreshLatest(context.Background(), st, appID)
			s = h.loadSrvState()
		}
		if s.App != appID || s.Latest.Build == "" || s.Latest.Build == inst.Build || s.Failed == s.Latest.Build {
			return nil
		}
	}
	user := h.app.Cfg().SteamUser
	st := h.ws()
	if st == nil || !st.tool.Installed() || !validSteamUser(user) {
		h.app.Notify("serverupdatefail", "SteamCMD is not set up (Server updates page)")
		return errors.New("SteamCMD is not set up")
	}
	st, job, err := h.wsBegin("server")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	_, err = h.runServerUpdate(ctx, st, job, appID, false)
	st.mu.Lock()
	if job.State == "running" {
		job.State = "done"
		if err != nil {
			job.State, job.Error = "error", err.Error()
		}
	}
	st.mu.Unlock()
	return err
}

// srvUpdRun installs or updates the server now ({"validate": true} checks
// every file). The server must be stopped; the write lock is held until
// SteamCMD is done, so nothing writes or starts it meanwhile.
func (h *handlers) srvUpdRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Validate bool `json:"validate"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	cfg := h.app.Cfg()
	st := h.ws()
	if st == nil || !st.tool.Installed() {
		authError(w, http.StatusBadRequest, "srvupd.needTool", nil)
		return
	}
	if !validSteamUser(cfg.SteamUser) {
		authError(w, http.StatusBadRequest, "workshop.needLogin", nil)
		return
	}
	appID := cfg.ServerApp()
	if _, exe := srvpkg.FindServerExe(h.app.ServerDir); !exe {
		if free, err := util.DiskFree(h.app.ServerDir); err == nil && free > 0 && free < minInstallFree {
			authError(w, http.StatusBadRequest, "srvupd.noSpace", map[string]interface{}{"free": free})
			return
		}
	}
	unlock, ok := h.acquireWrite(w)
	if !ok {
		return
	}
	started := h.wsStart(w, "server", nil, func(st *wsState, job *wsJob) {
		defer unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
		defer cancel()
		if _, err := h.runServerUpdate(ctx, st, job, appID, req.Validate); err != nil {
			st.mu.Lock()
			job.State, job.Error = "error", err.Error()
			st.mu.Unlock()
		}
	})
	if !started {
		unlock()
	}
}

// srvUpdRestart counts down to a restart that updates the server.
func (h *handlers) srvUpdRestart(w http.ResponseWriter, r *http.Request) {
	cfg := h.app.Cfg()
	if st := h.ws(); st == nil || !st.tool.Installed() {
		authError(w, http.StatusBadRequest, "srvupd.needTool", nil)
		return
	}
	if !validSteamUser(cfg.SteamUser) {
		authError(w, http.StatusBadRequest, "workshop.needLogin", nil)
		return
	}
	if err := h.app.Server.RestartForServerUpdate(); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	// The admin asked: a build that failed before gets its try.
	h.updateSrvState(func(s *srvUpdState) { s.Failed = "" })
	writeJSON(w, map[string]interface{}{"ok": true})
}

// srvUpdSettings saves the update mode, the branch and the check interval.
func (h *handlers) srvUpdSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode   string `json:"mode"`
		Branch string `json:"branch"`
		Every  int    `json:"every"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	switch req.Mode {
	case config.ServerUpdateOff, config.ServerUpdateNotify, config.ServerUpdateAuto:
	default:
		http.Error(w, "unknown update mode", http.StatusBadRequest)
		return
	}
	switch req.Branch {
	case config.ServerBranchStable, config.ServerBranchExperimental:
	default:
		http.Error(w, "unknown branch", http.StatusBadRequest)
		return
	}
	if req.Every != 0 && (req.Every < 10 || req.Every > 24*60) {
		http.Error(w, "check every 10 minutes to 24 hours", http.StatusBadRequest)
		return
	}
	if err := h.app.MutateConfig(func(c *config.Manager) error {
		c.ServerUpdateMode, c.ServerBranch, c.ServerUpdateCheckMinutes = req.Mode, req.Branch, req.Every
		return nil
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true})
}

// srvUpdDiff compares the admin's file with Bohemia's new version an update
// kept beside it ("-": yours, "+": what taking the new version brings).
func (h *handlers) srvUpdDiff(w http.ResponseWriter, r *http.Request) {
	id, rel := r.URL.Query().Get("id"), r.URL.Query().Get("file")
	newCopy, err := h.app.UpdateNewCopy(id, rel)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	const maxDiff = 8 << 20
	newData, err := readCapped(newCopy, maxDiff)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	liveData, err := readCapped(filepath.Join(h.app.ServerDir, filepath.FromSlash(rel)), maxDiff)
	if err != nil && !os.IsNotExist(err) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]interface{}{"id": id, "file": rel, "diff": util.DiffLines(string(liveData), string(newData), 3)})
}

// srvUpdTake puts Bohemia's new version of a kept file in place; the admin's
// goes into that file's backup history first.
func (h *handlers) srvUpdTake(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   string `json:"id"`
		File string `json:"file"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := h.app.UpdateNewCopy(req.ID, req.File); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	unlock, ok := h.acquireWrite(w)
	if !ok {
		return
	}
	defer unlock()
	live := filepath.Join(h.app.ServerDir, filepath.FromSlash(req.File))
	if _, err := os.Stat(live); err == nil {
		if err := util.BackupBeforeWrite(live); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if err := h.app.TakeUpdateFile(req.ID, req.File); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.app.Log.Printf("server update %s: took Bohemia's new %s", req.ID, req.File)
	writeJSON(w, map[string]interface{}{"ok": true})
}

// runServerUpdate runs one install or update of this server with SteamCMD,
// keeping the admin's files (the caller holds the write lock and owns job).
func (h *handlers) runServerUpdate(ctx context.Context, st *wsState, job *wsJob, appID string, validate bool) (*app.ServerUpdateReport, error) {
	dir := h.app.ServerDir
	user := h.app.Cfg().SteamUser
	inst, managed := steamcmd.InstalledApp(dir, appID)
	_, exe := srvpkg.FindServerExe(dir)
	h.app.UpdatingServer.Store(true)
	defer h.app.UpdatingServer.Store(false)
	from := ""
	if managed {
		from = inst.Build
	}
	if !exe && managed {
		// SteamCMD installed the server here and its program is gone: a plain
		// app_update says "already up to date" and brings nothing back —
		// only checking every file does.
		validate = true
	}
	sj := &srvJob{App: appID, Dir: dir, Install: !exe, Phase: "prepare"}
	setPhase := func(p string) {
		st.mu.Lock()
		sj.Phase = p
		st.mu.Unlock()
	}
	st.mu.Lock()
	job.Server = sj
	st.mu.Unlock()
	h.app.Log.Printf("server update: SteamCMD app %s into %s as %s (installed build %s, validate=%v)", appID, dir, user, orNone(from), validate)

	prep, err := h.app.PrepareServerUpdate(appID, from, validate || !managed, !exe)
	if err != nil {
		return nil, err
	}
	setPhase("download")
	stop := make(chan struct{})
	go h.trackAppProgress(st, sj, appID, dir, stop)
	res, lr, rerr := st.tool.AppUpdate(ctx, user, appID, dir, validate)
	close(stop)
	if !lr.OK {
		no := false
		st.mu.Lock()
		st.loggedIn = &no
		job.Login = &lr
		st.mu.Unlock()
	}
	setPhase("apply")
	after, _ := steamcmd.InstalledApp(dir, appID)
	errText := ""
	switch {
	case rerr != nil:
		errText = rerr.Error()
		if errors.Is(rerr, steamcmd.ErrNeed32bit) {
			errText = "lib32"
		}
	case !lr.OK:
		errText = "login"
	case !res.OK:
		errText = res.Reason
		if res.Error != "" {
			errText += ": " + res.Error
		}
	}
	ok := rerr == nil && lr.OK && res.OK
	rep, ferr := h.app.FinishServerUpdate(prep, ok, res.UpToDate, after.Build, errText)
	st.mu.Lock()
	sj.Result, sj.Report, sj.Phase = &res, &rep, "done"
	if !rep.OK && job.Error == "" {
		job.State, job.Error = "error", rep.Error
	}
	st.mu.Unlock()
	h.updateSrvState(func(s *srvUpdState) {
		if s.App != appID {
			*s = srvUpdState{App: appID}
		}
		if rep.OK {
			s.Failed = ""
			if after.Build != "" && (s.Latest.Build == "" || s.Latest.Build == after.Build || s.Checked == 0) {
				s.Latest = after.AppBuild
			}
			return
		}
		s.Failed = s.Latest.Build
	})
	switch {
	case rep.OK && rep.Install:
		h.app.Notify("serverupdate", "\x1f"+rep.To+"\x1f0")
		h.app.ScheduleSnapshotSync()
	case rep.OK && rep.From != rep.To && !rep.UpToDate:
		h.app.Notify("serverupdate", rep.From+"\x1f"+rep.To+"\x1f"+fmt.Sprint(len(rep.Kept)))
	case !rep.OK:
		h.app.Notify("serverupdatefail", rep.Error)
	}
	if ferr != nil {
		return &rep, ferr
	}
	if !rep.OK {
		return &rep, errors.New(rep.Error)
	}
	return &rep, nil
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// trackAppProgress follows a running app_update: its progress lines in
// SteamCMD's console log (only this run's) and the size of its download
// folder.
func (h *handlers) trackAppProgress(st *wsState, sj *srvJob, appID, dir string, stop chan struct{}) {
	off := st.tool.LogSize()
	dl := filepath.Join(dir, "steamapps", "downloading", appID)
	for {
		select {
		case <-stop:
			return
		case <-time.After(1500 * time.Millisecond):
		}
		lines := st.tool.LogSince(off, 60)
		p, ok := steamcmd.ParseAppProgress(lines)
		n := steamcmd.FolderSize(dl)
		var tail []string
		if len(lines) > 6 {
			tail = lines[len(lines)-6:]
		} else {
			tail = lines
		}
		st.mu.Lock()
		if ok {
			pp := p
			sj.Progress = &pp
		}
		sj.Bytes = n
		if st.job != nil {
			st.job.Log = tail
		}
		st.mu.Unlock()
	}
}

// serversInstall makes a new server with SteamCMD ({name, dir}): the folder
// (new or empty), the DayZ server of this server's branch in it, free ports,
// and the server added to the panel.
func (h *handlers) serversInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Dir  string `json:"dir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f := h.fleet()
	if f == nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	if len(f.Members()) >= app.MaxServers {
		http.Error(w, fmt.Sprintf("one manager runs at most %d servers", app.MaxServers), http.StatusBadRequest)
		return
	}
	dir, err := f.CheckNewDir(req.Dir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
		http.Error(w, "the folder is not empty — choose a new or empty folder for the server", http.StatusBadRequest)
		return
	}
	cfg := h.app.Cfg()
	st := h.ws()
	if st == nil || !st.tool.Installed() {
		authError(w, http.StatusBadRequest, "srvupd.needTool", nil)
		return
	}
	if !validSteamUser(cfg.SteamUser) {
		authError(w, http.StatusBadRequest, "workshop.needLogin", nil)
		return
	}
	if free, err := util.DiskFree(existingParent(dir)); err == nil && free > 0 && free < minInstallFree {
		authError(w, http.StatusBadRequest, "srvupd.noSpace", map[string]interface{}{"free": free})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = filepath.Base(dir)
	}
	appID, user := cfg.ServerApp(), cfg.SteamUser
	branch, mode, every := cfg.ServerBranch, cfg.ServerUpdateMode, cfg.ServerUpdateCheckMinutes
	h.wsStart(w, "server", nil, func(st *wsState, job *wsJob) {
		sj := &srvJob{App: appID, Dir: dir, Install: true, Name: name, Phase: "download"}
		st.mu.Lock()
		job.Server = sj
		st.mu.Unlock()
		fail := func(e string) {
			st.mu.Lock()
			job.State, job.Error = "error", e
			st.mu.Unlock()
			h.app.Log.Printf("new server %q in %s: %s", name, dir, e)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fail(err.Error())
			return
		}
		started := time.Now()
		h.app.Log.Printf("new server %q: SteamCMD app %s into %s as %s", name, appID, dir, user)
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
		defer cancel()
		stop := make(chan struct{})
		go h.trackAppProgress(st, sj, appID, dir, stop)
		res, lr, rerr := st.tool.AppUpdate(ctx, user, appID, dir, false)
		close(stop)
		st.mu.Lock()
		sj.Result = &res
		if !lr.OK {
			no := false
			st.loggedIn = &no
			job.Login = &lr
		}
		st.mu.Unlock()
		switch {
		case rerr != nil:
			fail(rerr.Error())
			return
		case !lr.OK:
			fail("login")
			return
		case !res.OK:
			fail(strings.TrimSpace(res.Reason + ": " + res.Error))
			return
		}
		if _, ok := srvpkg.FindServerExe(dir); !ok {
			fail("SteamCMD finished, but there is no DayZ server in the folder")
			return
		}
		inst, _ := steamcmd.InstalledApp(dir, appID)
		// Before anything changes there: every one of its files is Bohemia's.
		if err := app.RecordServerInstall(dir, appID, inst.Build, started); err != nil {
			h.app.Log.Printf("new server %q: record of its files: %v", name, err)
		}
		st.mu.Lock()
		sj.Phase = "add"
		st.mu.Unlock()
		a, err := f.Add(dir, name)
		if err != nil {
			fail(err.Error())
			return
		}
		h.server.adopt(a)
		a.WriteMu.Lock()
		p, perr := f.AssignFreePorts(a)
		a.WriteMu.Unlock()
		if perr != nil {
			a.Log.Printf("ports: %v", perr)
		}
		if err := a.MutateConfig(func(c *config.Manager) error {
			c.SteamUser, c.ServerBranch, c.ServerUpdateMode, c.ServerUpdateCheckMinutes = user, branch, mode, every
			return nil
		}); err != nil {
			a.Log.Printf("settings: %v", err)
		}
		a.Log.Printf("installed with SteamCMD (app %s, build %s) — game port %d, query port %d, RCon port %d",
			appID, inst.Build, p.Game, p.Query, p.RCon)
		st.mu.Lock()
		sj.Added, sj.Phase = a.ID, "done"
		st.mu.Unlock()
	})
}
