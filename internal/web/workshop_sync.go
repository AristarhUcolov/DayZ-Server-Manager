// Copyright (c) 2026 Aristarh Ucolov.
package web

// The "Steam Workshop" mod source: the panel's SteamCMD is the source. Its
// download folder is what the Mods page installs from, and "Install & update
// mods", the update check and the auto-update before restarts ask the
// Workshop which installed mods are newer there, download those with
// SteamCMD and copy them into the server. The automatic update downloads while
// the server runs (workshopFetch) and copies in the restart
// (workshopInRestart).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/app"
	"dayzmanager/internal/config"
	"dayzmanager/internal/mods"
	srvpkg "dayzmanager/internal/server"
	"dayzmanager/internal/steamcmd"
)

// wsRow is one installed Workshop mod compared with the Workshop.
type wsRow struct {
	ID      string `json:"id"`
	Mod     string `json:"mod"`
	Title   string `json:"title"`
	Size    int64  `json:"size"`
	Updated int64  `json:"updated"`
	Local   int64  `json:"local"`
	// Newer: Steam has a newer version than SteamCMD downloaded — download
	// it. Copy: the download is newer than the server's copy — copy it.
	Newer bool `json:"newer"`
	Copy  bool `json:"copy,omitempty"`
	Exact bool `json:"exact,omitempty"` // decided by Steam's content ids
	// version names Steam's current version: its content id, else the time.
	version string
}

// workshopRows compares this server's installed Workshop mods with the
// Workshop (one request for all of them), by content id wherever Steam's or
// the panel's notes know it (mods.CompareWithSteam).
func (h *handlers) workshopRows(ctx context.Context) ([]wsRow, error) {
	content := ""
	if st := h.ws(); st != nil {
		content = st.tool.ContentDir()
	}
	byID := h.installedMods(content)
	var ids []string
	for id, m := range byID {
		if m.WorkshopPath == "" && content != "" {
			// Installed under another name than SteamCMD's: its download, if
			// any, compared with the server's copy directly.
			if p := filepath.Join(content, m.PublishedID); dirExists(p) {
				m.WorkshopPath = p
				m.UpdateAvailable = mods.SourceNewer(p, m.ServerPath)
				byID[id] = m
			}
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []wsRow{}
	if len(ids) == 0 {
		return out, nil
	}
	meta, err := h.workshopMeta(ctx, ids)
	if err != nil {
		if len(meta) == 0 {
			return nil, err
		}
		h.app.Log.Printf("Workshop: Steam answered for %d of %d mods only: %v", len(meta), len(ids), err)
	}
	for id, l := range byID {
		m, ok := meta[id]
		if !ok || m.Result != 1 {
			continue
		}
		st := mods.CompareWithSteam(l, m)
		r := wsRow{ID: id, Mod: l.Name, Title: m.Title, Size: m.FileSize, Updated: m.TimeUpdated.Unix(), Exact: st.Exact, version: m.Manifest}
		if r.version == "" {
			r.version = strconv.FormatInt(r.Updated, 10)
		}
		if !st.Local.IsZero() {
			r.Local = st.Local.Unix()
		}
		r.Newer = st.Status == mods.SteamOutdated
		r.Copy = st.Status == mods.SteamUpdate
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Mod) < strings.ToLower(out[j].Mod) })
	return out, nil
}

// installedMods are the server's Workshop mods by their id. Of two copies of
// one mod under different names, the one the server loads counts.
func (h *handlers) installedMods(content string) map[string]mods.Mod {
	cfg := h.app.Cfg()
	list, _ := mods.List(h.app.ServerDir, content)
	out := map[string]mods.Mod{}
	for _, m := range list {
		if !m.InstalledInServer || m.PublishedID == "" {
			continue
		}
		if old, dup := out[m.PublishedID]; dup && (modActive(cfg.Mods, cfg.ServerMods, old.Name) || !modActive(cfg.Mods, cfg.ServerMods, m.Name)) {
			continue
		}
		out[m.PublishedID] = m
	}
	return out
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// workshopScan compares the enabled mods with the Workshop (the automatic
// mod check of the "steamcmd" source).
func (h *handlers) workshopScan(ctx context.Context, enabled []string) (srvpkg.ModScan, error) {
	var scan srvpkg.ModScan
	rows, err := h.workshopRows(ctx)
	if err != nil {
		return scan, err
	}
	on := map[string]bool{}
	for _, n := range enabled {
		on[strings.ToLower(n)] = true
	}
	for _, r := range rows {
		if !on[strings.ToLower(r.Mod)] {
			continue // installed but not loaded: no reason to restart
		}
		scan.Checked++
		if r.Newer || r.Copy {
			scan.Outdated = append(scan.Outdated, srvpkg.ModUpdate{Name: r.Mod, Title: r.Title, Version: r.version})
		}
	}
	return scan, nil
}

// workshopFetch downloads the newer versions of the given mods into
// SteamCMD's own folder; the server may be running, its copies stay as they
// are until a restart puts the new ones in (workshopInRestart). Returns the
// mods whose new version is there, with what went wrong for the others.
func (h *handlers) workshopFetch(ctx context.Context, list []srvpkg.ModUpdate) ([]srvpkg.ModUpdate, error) {
	st := h.ws()
	if st == nil {
		return nil, errors.New("SteamCMD unavailable")
	}
	user := h.app.Cfg().SteamUser
	if !validSteamUser(user) || !st.tool.Installed() {
		return nil, errNoSteamLogin
	}
	// One SteamCMD serves the whole panel: a download of the admin's, or of
	// another server, finishes first.
	job, err := h.wsBeginWhenFree(ctx, "sync", time.Hour)
	if err != nil {
		return nil, err
	}
	jobErr := ""
	defer func() {
		st.mu.Lock()
		job.State = "done"
		if jobErr != "" {
			job.State, job.Error = "error", jobErr
		}
		st.mu.Unlock()
	}()
	// Compared now, not when the check ran: the download that was waited for
	// may have brought some of them.
	rows, err := h.workshopRows(ctx)
	if err != nil {
		jobErr = err.Error()
		return nil, err
	}
	want := map[string]srvpkg.ModUpdate{}
	for _, u := range list {
		want[strings.ToLower(u.Name)] = u
	}
	var ready []srvpkg.ModUpdate
	var ids []string
	byID := map[string]srvpkg.ModUpdate{}
	st.mu.Lock()
	job.Auto = true
	for _, r := range rows {
		u, ok := want[strings.ToLower(r.Mod)]
		if !ok || !(r.Newer || r.Copy) {
			continue
		}
		u.Version = r.version
		if !r.Newer {
			ready = append(ready, u) // downloaded before, not copied yet
			continue
		}
		ids = append(ids, r.ID)
		byID[r.ID] = u
		job.Items = append(job.Items, wsItem{ID: r.ID, Title: r.Title, Size: r.Size, State: "queued", Mod: r.Mod})
	}
	st.mu.Unlock()
	if len(ids) == 0 {
		return ready, nil
	}
	h.app.Log.Printf("SteamCMD: downloading the newer version of %d mod(s) as %s, the server keeps running", len(ids), user)
	stop := make(chan struct{})
	go h.trackProgress(st, job, stop)
	res, login, derr := st.tool.Download(ctx, user, ids)
	close(stop)
	if !h.wsLoginSeen(st, job, login) {
		jobErr = "login"
		return ready, errNoSteamLogin
	}
	content := st.tool.ContentDir()
	bad := &modErrors{}
	for _, r := range res {
		u := byID[r.ID]
		msg := ""
		switch {
		case !r.OK:
			if msg = r.Error; msg == "" && derr != nil {
				msg = derr.Error()
			}
			if msg == "" {
				msg = "download failed"
			}
		case !h.downloadDiffers(content, r.ID, u.Name):
			// Steam's servers can lag behind the Workshop page for a while.
			msg = "Steam still delivers the version the server has"
		}
		st.mu.Lock()
		for i := range job.Items {
			if it := &job.Items[i]; it.ID == r.ID {
				if msg != "" {
					it.State, it.Error = "error", msg
				} else {
					it.State = "downloaded"
					if r.Bytes > 0 {
						it.Bytes = r.Bytes
					}
				}
			}
		}
		st.mu.Unlock()
		if msg != "" {
			bad.add(u.Name, msg)
			continue
		}
		ready = append(ready, u)
	}
	if len(ready) == 0 {
		jobErr = bad.Error()
	}
	return ready, bad.orNil()
}

// downloadDiffers reports whether SteamCMD's copy of item id is another
// version than the one in the server's mod folder.
func (h *handlers) downloadDiffers(content, id, mod string) bool {
	src, dst := filepath.Join(content, id), filepath.Join(h.app.ServerDir, mod)
	if !dirExists(src) {
		return false
	}
	mk := mods.ReadMarker(dst)
	if it, ok := mods.SourceACF(src, id); ok && it.Manifest != "" && mk.Manifest != "" {
		return it.Manifest != mk.Manifest
	}
	return mods.SourceNewer(src, dst)
}

// wsLoginSeen records whether SteamCMD could sign in for a download; false:
// it could not, and every item of the job failed for it.
func (h *handlers) wsLoginSeen(st *wsState, job *wsJob, login steamcmd.LoginResult) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if !login.OK && (login.Reason != "" || login.Need != "") {
		no := false
		st.loggedIn = &no
		if job != nil {
			job.Login = &login
			for i := range job.Items {
				job.Items[i].State, job.Items[i].Error = "error", "login"
			}
		}
		return false
	}
	if login.OK {
		yes := true
		st.loggedIn, st.checked = &yes, time.Now().Unix()
	}
	return true
}

// wsBeginWhenFree is wsBegin that waits, wait at most, for SteamCMD to finish
// what it is doing.
func (h *handlers) wsBeginWhenFree(ctx context.Context, kind string, wait time.Duration) (*wsJob, error) {
	deadline := time.Now().Add(wait)
	for {
		_, job, err := h.wsBegin(kind)
		if err == nil {
			return job, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

// workshopInRestart brings the server's Workshop mods up to date in a
// restart's down-window (server stopped, write lock held). What SteamCMD has
// downloaded already goes in first and needs no network; download: the rest is
// fetched now.
func (h *handlers) workshopInRestart(ctx context.Context, download bool) ([]string, error) {
	updated, err := h.workshopCopyDownloaded()
	if !download {
		return updated, err
	}
	bad := &modErrors{}
	bad.addErr(err)
	rows, err := h.workshopRows(ctx)
	if err != nil {
		bad.addErr(fmt.Errorf("Steam: %w", err))
		return updated, bad.orNil()
	}
	todo := rows[:0:0]
	for _, r := range rows {
		if r.Newer || r.Copy {
			todo = append(todo, r)
		}
	}
	if len(todo) == 0 {
		return updated, bad.orNil()
	}
	if t := h.ws(); t == nil || !t.tool.Installed() || !validSteamUser(h.app.Cfg().SteamUser) {
		bad.addErr(errNoSteamLogin)
		return updated, bad.orNil()
	}
	st, job, err := h.wsBegin("sync")
	if err != nil {
		bad.addErr(err)
		return updated, bad.orNil()
	}
	st.mu.Lock()
	job.Auto = true
	st.mu.Unlock()
	more, err := h.workshopUpdate(ctx, job, true, todo, nil)
	bad.addErr(err)
	h.finishSyncJob(st, job, more, err)
	return append(updated, more...), bad.orNil()
}

// finishSyncJob closes a sync job with what came of it.
func (h *handlers) finishSyncJob(st *wsState, job *wsJob, updated []string, err error) {
	var perMod *modErrors
	st.mu.Lock()
	defer st.mu.Unlock()
	switch {
	case errors.Is(err, errNoSteamLogin):
		job.State, job.Error = "error", "login"
	case errors.As(err, &perMod): // each row says its own
		job.State = "done"
		if len(updated) == 0 {
			job.State = "error"
		}
	case err != nil:
		job.State, job.Error = "error", err.Error()
	default:
		job.State = "done"
	}
}

// workshopCopyDownloaded copies every download that is another version than
// the server's copy of the same Workshop mod. Items SteamCMD is working on
// right now are left for later.
func (h *handlers) workshopCopyDownloaded() ([]string, error) {
	st := h.ws()
	if st == nil {
		return nil, nil
	}
	content := st.tool.ContentDir()
	if !dirExists(content) {
		return nil, nil
	}
	busy := map[string]bool{}
	st.mu.Lock()
	if st.job != nil && st.job.State == "running" {
		for _, it := range st.job.Items {
			if it.State == "queued" || it.State == "downloading" {
				busy[it.ID] = true
			}
		}
	}
	st.mu.Unlock()
	bad := &modErrors{}
	var updated []string
	for id, name := range h.installedByID() {
		if busy[id] || !dirExists(filepath.Join(content, id)) || !h.downloadDiffers(content, id, name) {
			continue
		}
		if err := mods.InstallFrom(h.app.ServerDir, filepath.Join(content, id), name); err != nil {
			bad.add(name, err.Error())
			continue
		}
		updated = append(updated, name)
	}
	sort.Strings(updated)
	h.markItems(st, updated, bad)
	return updated, bad.orNil()
}

// markItems shows on the download list what became of its mods.
func (h *handlers) markItems(st *wsState, updated []string, bad *modErrors) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.job == nil {
		return
	}
	for i := range st.job.Items {
		it := &st.job.Items[i]
		if it.State != "downloaded" && it.State != "waiting" {
			continue
		}
		if contains(updated, it.Mod) {
			it.State = "done"
		} else if msg := bad.of(it.Mod); msg != "" {
			it.State, it.Error = "error", msg
		}
	}
}

// modErrors is what went wrong per mod: the others went through.
type modErrors struct {
	names []string
	msgs  map[string]string
	other []string
}

func (e *modErrors) add(mod, msg string) {
	if e.msgs == nil {
		e.msgs = map[string]string{}
	}
	if _, dup := e.msgs[mod]; !dup {
		e.names = append(e.names, mod)
	}
	e.msgs[mod] = msg
}

// addErr adds another error, mod by mod when it is one of these.
func (e *modErrors) addErr(err error) {
	if err == nil {
		return
	}
	var m *modErrors
	if errors.As(err, &m) {
		for _, n := range m.names {
			e.add(n, m.msgs[n])
		}
		e.other = append(e.other, m.other...)
		return
	}
	e.other = append(e.other, err.Error())
}

func (e *modErrors) of(mod string) string { return e.msgs[mod] }

func (e *modErrors) orNil() error {
	if len(e.names) == 0 && len(e.other) == 0 {
		return nil
	}
	return e
}

func (e *modErrors) Error() string {
	parts := append([]string(nil), e.other...)
	for _, n := range e.names {
		parts = append(parts, n+": "+e.msgs[n])
	}
	return strings.Join(parts, "; ")
}

// modsCopied follows mods that were just copied into the server: the map
// missions and vehicles they bring, as the settings ask. Write lock held.
func (h *handlers) modsCopied(names []string) ([]autoMission, []autoVehicles) {
	return h.autoInstallModMissions(names), h.syncModVehicles(names)
}

var errNoSteamLogin = errors.New("not signed in to Steam (Mods → Direct download)")

// workshopSync downloads the newer Workshop versions of this server's mods
// with SteamCMD and copies them into the server. job (may be nil) shows the
// progress on the Mods page. locked: the caller already holds the write lock
// (a restart's down-window); otherwise each copy takes it.
func (h *handlers) workshopSync(ctx context.Context, job *wsJob, locked bool) ([]string, error) {
	st := h.ws()
	if st == nil {
		return nil, errors.New("SteamCMD unavailable")
	}
	user := h.app.Cfg().SteamUser
	if !validSteamUser(user) || !st.tool.Installed() {
		return nil, errNoSteamLogin
	}
	rows, err := h.workshopRows(ctx)
	if err != nil {
		return nil, err
	}
	return h.workshopUpdate(ctx, job, locked, rows, nil)
}

// workshopUpdate brings the given rows up to date: the ones newer on Steam
// are downloaded with SteamCMD (force: these ids even when they look current
// — an explicit "Update"), then every downloaded or newer copy is copied into
// the server folder that already holds it.
func (h *handlers) workshopUpdate(ctx context.Context, job *wsJob, locked bool, rows []wsRow, force map[string]bool) ([]string, error) {
	st := h.ws()
	user := h.app.Cfg().SteamUser
	var ids, all []string
	modOf := map[string]string{}
	for _, r := range rows {
		if !r.Newer && !r.Copy && !force[r.ID] {
			continue
		}
		all = append(all, r.ID)
		modOf[r.ID] = r.Mod
		if r.Newer || force[r.ID] {
			ids = append(ids, r.ID)
		}
		if job != nil {
			st.mu.Lock()
			job.Items = append(job.Items, wsItem{ID: r.ID, Title: r.Title, Size: r.Size, State: "queued", Mod: r.Mod})
			st.mu.Unlock()
		}
	}
	if len(all) == 0 {
		return nil, nil
	}
	ok := map[string]bool{}
	var res []steamcmd.ItemResult
	var derr error
	if len(ids) > 0 {
		h.app.Log.Printf("SteamCMD: updating %d Workshop mod(s) as %s", len(ids), user)
		var stop chan struct{}
		if job != nil {
			stop = make(chan struct{})
			go h.trackProgress(st, job, stop)
		}
		var login steamcmd.LoginResult
		res, login, derr = st.tool.Download(ctx, user, ids)
		if stop != nil {
			close(stop)
		}
		if !h.wsLoginSeen(st, job, login) {
			return nil, errNoSteamLogin
		}
		for _, r := range res {
			ok[r.ID] = r.OK
		}
	}
	for _, id := range all {
		if _, downloaded := ok[id]; !downloaded {
			ok[id] = true // a copy-only row: the download is already there
		}
	}
	var updated []string
	bad := &modErrors{}
	content := st.tool.ContentDir()
	for _, id := range all {
		setState := func(state, e string) {
			if state == "error" {
				bad.add(modOf[id], e)
			}
			if job == nil {
				return
			}
			st.mu.Lock()
			for k := range job.Items {
				if job.Items[k].ID == id {
					job.Items[k].State, job.Items[k].Error = state, e
				}
			}
			st.mu.Unlock()
		}
		if !ok[id] {
			msg := "download failed"
			for _, r := range res {
				if r.ID == id && r.Error != "" {
					msg = r.Error
				}
			}
			if derr != nil && msg == "download failed" {
				msg = derr.Error()
			}
			setState("error", msg)
			continue
		}
		name := modOf[id]
		if name == "" {
			name = h.wsTarget(content, id, h.installedByID())
		}
		if name == "" || !dirExists(filepath.Join(content, id)) {
			setState("error", errNotAMod.Error())
			continue
		}
		setState("installing", "")
		var ierr error
		later := false
		if locked {
			ierr = mods.InstallFrom(h.app.ServerDir, filepath.Join(content, id), name)
		} else {
			h.app.WriteMu.Lock()
			later, ierr = h.copyOrStage(filepath.Join(content, id), name)
			h.app.WriteMu.Unlock()
		}
		if ierr != nil {
			setState("error", ierr.Error())
			continue
		}
		if later {
			setState("waiting", "") // loaded by the running server
			continue
		}
		setState("done", "")
		updated = append(updated, name)
	}
	if len(updated) > 0 {
		h.app.Log.Printf("SteamCMD: updated %s", strings.Join(updated, ", "))
		if !locked {
			// (A restart's update does this for every mod source: app.go.)
			h.app.WriteMu.Lock()
			ms, vs := h.modsCopied(updated)
			h.app.WriteMu.Unlock()
			if job != nil {
				st.mu.Lock()
				job.Missions, job.Vehicles = ms, vs
				st.mu.Unlock()
			}
		}
	}
	return updated, bad.orNil()
}

// wsSync is "Install & update mods" of the Steam Workshop source.
func (h *handlers) wsSync(w http.ResponseWriter, r *http.Request) {
	if !validSteamUser(h.app.Cfg().SteamUser) {
		authError(w, http.StatusBadRequest, "workshop.needLogin", nil)
		return
	}
	if !h.requireEdit(w) {
		return
	}
	h.wsStart(w, "sync", nil, func(st *wsState, job *wsJob) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		updated, err := h.workshopSync(ctx, job, false)
		h.finishSyncJob(st, job, updated, err)
	})
}

// wsUpdateMods updates the given installed Workshop mods now ({"ids": […]}):
// downloaded again with SteamCMD and copied over the server folders that
// hold them — the Mods table's Update button with the Steam Workshop source.
func (h *handlers) wsUpdateMods(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if !validSteamUser(h.app.Cfg().SteamUser) {
		authError(w, http.StatusBadRequest, "workshop.needLogin", nil)
		return
	}
	if !h.requireEdit(w) {
		return
	}
	installed := h.installedByID()
	force := map[string]bool{}
	for _, id := range req.IDs {
		if m := reWSID.FindStringSubmatch(id); m != nil && m[1] == id && installed[id] != "" {
			force[id] = true
		}
	}
	if len(force) == 0 {
		http.Error(w, "none of these mods is installed from the Workshop", http.StatusBadRequest)
		return
	}
	h.wsStart(w, "sync", nil, func(st *wsState, job *wsJob) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
		defer cancel()
		rows, _ := h.workshopRows(ctx) // titles and sizes; Steam may be unreachable
		var pick []wsRow
		have := map[string]bool{}
		for _, rr := range rows {
			if force[rr.ID] {
				pick = append(pick, rr)
				have[rr.ID] = true
			}
		}
		for id := range force {
			if !have[id] {
				pick = append(pick, wsRow{ID: id, Mod: installed[id], Title: installed[id]})
			}
		}
		sort.Slice(pick, func(i, j int) bool { return pick[i].Mod < pick[j].Mod })
		updated, err := h.workshopUpdate(ctx, job, false, pick, force)
		h.finishSyncJob(st, job, updated, err)
	})
}

// workshopHooks are this server's update hooks for the auto-update before
// restarts (see app.WorkshopHooks).
func (h *handlers) workshopHooks() app.WorkshopHooks {
	return app.WorkshopHooks{
		Scan:  h.workshopScan,
		Fetch: h.workshopFetch,
		Sync:  h.workshopInRestart,
		After: func(updated []string) { h.modsCopied(updated) },
	}
}

// syncSteamCMDSource keeps the "steamcmd" mod source pointing at the
// panel's SteamCMD download folder.
func (h *handlers) syncSteamCMDSource() {
	cfg := h.app.Cfg()
	if cfg.EffectiveModSource() != config.ModSourceSteamCMD {
		return
	}
	st := h.ws()
	if st == nil {
		return
	}
	if want := st.tool.ContentDir(); cfg.SteamCMDContent != want {
		if h.app.MutateConfig(func(c *config.Manager) error {
			c.SteamCMDContent = want
			return nil
		}) == nil {
			h.app.ScheduleSnapshotSync() // the auto-update reads the source from it
		}
	}
}
