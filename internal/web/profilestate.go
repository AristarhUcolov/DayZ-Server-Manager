// Copyright (c) 2026 Aristarh Ucolov.
//
// Which config profile the live files belong to, and what waits for the server
// to go down.
//
// The active profile is the one saved or applied last: the live files are its
// working copy. It is shown beside the server's name on every page.
//
// Another profile or another mission can be chosen while the server runs, the
// world can be told to go (wipe.go), and a mod it has loaded can be updated.
// Nothing is swapped under a running server: the choice is kept in staged.json
// and put in place while the server is down — in the next restart, whatever
// causes it, or at the next Start. Only a wipe does not go in when a crash
// restarts the server: no player was warned of it.
package web

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/mods"
	"dayzmanager/internal/util"
)

// profileState is config-profiles/state.json.
type profileState struct {
	Active string `json:"active,omitempty"` // slug; "": no profile is followed
	Name   string `json:"name,omitempty"`
	At     string `json:"at,omitempty"` // when it was saved or applied
}

// stagedChange is staged.json: what goes in at the next restart.
type stagedChange struct {
	Profile     string `json:"profile,omitempty"` // slug
	ProfileName string `json:"profileName,omitempty"`
	KeepEdits   bool   `json:"keepEdits,omitempty"`
	Mission     string `json:"mission,omitempty"`
	Wipe        string `json:"wipe,omitempty"` // server.WipeAll | server.WipeWorld
	// Mods whose newer version is there (in the mod source) and waits for the
	// server to let go of the old one.
	Mods []string `json:"mods,omitempty"`
	At   string   `json:"at,omitempty"`
}

func (ch *stagedChange) empty() bool {
	return ch == nil || (ch.Profile == "" && ch.Mission == "" && ch.Wipe == "" && len(ch.Mods) == 0)
}

func (h *handlers) profileStatePath() string {
	return filepath.Join(h.cfgProfilesDir(), "state.json")
}

func (h *handlers) stagedPath() string { return filepath.Join(h.app.ManagerDir, "staged.json") }

func readJSONFile(path string, v interface{}) bool {
	data, err := util.ReadFile(path)
	return err == nil && json.Unmarshal(data, v) == nil
}

func writeJSONFile(path string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

// profileState returns the active profile (kept in memory: the status poll
// asks for it every few seconds).
func (h *handlers) profileState() profileState {
	h.prof.mu.Lock()
	defer h.prof.mu.Unlock()
	if !h.prof.loaded {
		h.prof.loaded = true
		if err := util.LoadJSON(h.profileStatePath(), &h.prof.state, h.app.Log.Printf); err != nil {
			h.app.Log.Printf("config profiles: %v", err)
		}
		var ch stagedChange
		if err := util.LoadJSON(h.stagedPath(), &ch, h.app.Log.Printf); err != nil {
			h.app.Log.Printf("what waits for the restart: %v", err)
		} else if !ch.empty() {
			h.prof.staged = &ch
		}
	}
	return h.prof.state
}

func (h *handlers) setActiveProfile(slug, name string) {
	h.profileState() // loaded
	h.prof.mu.Lock()
	defer h.prof.mu.Unlock()
	h.prof.state = profileState{}
	if slug != "" {
		h.prof.state = profileState{Active: slug, Name: name, At: time.Now().UTC().Format(time.RFC3339)}
	}
	if err := writeJSONFile(h.profileStatePath(), h.prof.state); err != nil {
		h.app.Log.Printf("config profiles: %v", err)
	}
}

// stagedChange returns what waits for the server to go down (nil: nothing).
func (h *handlers) stagedChange() *stagedChange {
	h.profileState() // loaded
	h.prof.mu.Lock()
	defer h.prof.mu.Unlock()
	if h.prof.staged == nil {
		return nil
	}
	ch := *h.prof.staged
	ch.Mods = append([]string(nil), ch.Mods...)
	return &ch
}

func (h *handlers) setStaged(ch *stagedChange) error {
	h.profileState() // loaded
	h.prof.mu.Lock()
	defer h.prof.mu.Unlock()
	h.prof.stagedErr = ""
	if ch.empty() {
		h.prof.staged = nil
		if err := util.Remove(h.stagedPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	ch.At = time.Now().UTC().Format(time.RFC3339)
	if err := writeJSONFile(h.stagedPath(), ch); err != nil {
		return err
	}
	h.prof.staged = ch
	return nil
}

// editStaged changes what waits for the restart, one change at a time: the
// automatic mod check and the admin can be at it in the same moment.
func (h *handlers) editStaged(fn func(ch *stagedChange)) error {
	h.prof.edit.Lock()
	defer h.prof.edit.Unlock()
	ch := h.stagedChange()
	if ch == nil {
		ch = &stagedChange{}
	}
	fn(ch)
	return h.setStaged(ch)
}

// unstageProfile drops a waiting profile (slug "": any), which another choice
// or its deletion made pointless.
func (h *handlers) unstageProfile(slug string) {
	ch := h.stagedChange()
	if ch == nil || ch.Profile == "" || (slug != "" && !strings.EqualFold(ch.Profile, slug)) {
		return
	}
	if err := h.editStaged(func(ch *stagedChange) { ch.Profile, ch.ProfileName, ch.KeepEdits = "", "", false }); err != nil {
		h.app.Log.Printf("staged change: %v", err)
	}
}

// stageMods keeps the update of mods for the server's next down time.
func (h *handlers) stageMods(names ...string) error {
	if len(names) == 0 {
		return nil
	}
	return h.editStaged(func(ch *stagedChange) {
		for _, n := range names {
			if !contains(ch.Mods, n) {
				ch.Mods = append(ch.Mods, n)
			}
		}
	})
}

// unstageMods: these are up to date (or gone) by other means.
func (h *handlers) unstageMods(names ...string) {
	ch := h.stagedChange()
	if ch == nil {
		return
	}
	waits := false
	for _, m := range names {
		waits = waits || contains(ch.Mods, m)
	}
	if !waits {
		return
	}
	if err := h.editStaged(func(ch *stagedChange) {
		for _, m := range names {
			ch.Mods = removeOnce(ch.Mods, m)
		}
	}); err != nil {
		h.app.Log.Printf("staged change: %v", err)
	}
}

// copyStagedMod puts the newer version of a mod in: from the panel's SteamCMD
// downloads, or from the mod folder it is installed from.
func (h *handlers) copyStagedMod(name string) error {
	dst := filepath.Join(h.app.ServerDir, name)
	if h.app.Cfg().EffectiveModSource() == config.ModSourceSteamCMD {
		st, id := h.ws(), mods.PublishedIDOf(dst)
		if st == nil || id == "" {
			return errNotAMod
		}
		src := filepath.Join(st.tool.ContentDir(), id)
		if !dirExists(src) {
			return errNotAMod
		}
		return mods.InstallFrom(h.app.ServerDir, src, name)
	}
	return mods.Update(h.app.ServerDir, h.app.Cfg().ModSourceDir(), name)
}

// runningMission is the mission the running server has loaded ("" while it is
// down).
func (h *handlers) runningMission() string {
	if !h.app.ServerIsRunning() {
		return ""
	}
	if ri := h.runningWith(); ri != nil {
		return ri.Mission
	}
	t, _ := h.missionTemplate()
	return t
}

// switchMission makes name the active mission: at once while the server is
// down, otherwise at its next restart (true). Until then everything the panel
// shows of the running server stays with the map it runs.
func (h *handlers) switchMission(name string) (bool, error) {
	if !h.app.ServerIsRunning() {
		if ch := h.stagedChange(); ch != nil && ch.Mission != "" {
			_ = h.editStaged(func(ch *stagedChange) { ch.Mission = "" })
		}
		return false, h.activateMission(name)
	}
	if t, _ := h.missionTemplate(); strings.EqualFold(t, name) && strings.EqualFold(h.runningMission(), name) {
		name = "" // back to what is active: nothing to switch
	}
	err := h.editStaged(func(ch *stagedChange) { ch.Mission = name })
	return name != "", err
}

func (h *handlers) stagedInfo(ch *stagedChange) map[string]interface{} {
	out := map[string]interface{}{"at": ch.At}
	if ch.Profile != "" {
		out["profile"] = map[string]string{"slug": ch.Profile, "name": ch.ProfileName}
	}
	if ch.Mission != "" {
		out["mission"] = ch.Mission
		out["world"] = worldFromTemplate(ch.Mission).Name
	}
	if ch.Wipe != "" {
		out["wipe"] = ch.Wipe
	}
	if len(ch.Mods) > 0 {
		out["mods"] = ch.Mods
	}
	return out
}

// profileStatus is the part of the status poll about profiles and staged
// changes; keys are left out when there is nothing to say.
func (h *handlers) profileStatus(out map[string]interface{}) {
	if st := h.profileState(); st.Active != "" {
		out["profile"] = map[string]string{"slug": st.Active, "name": st.Name}
	}
	if saved := util.Match(h.cfgProfilesDir(), "*.zip"); len(saved) > 0 {
		out["profiles"] = len(saved)
	}
	if ch := h.stagedChange(); ch != nil {
		out["staged"] = h.stagedInfo(ch)
	}
	h.prof.mu.Lock()
	if h.prof.stagedErr != "" {
		out["stagedError"] = h.prof.stagedErr
	}
	h.prof.mu.Unlock()
}

// stageProfile keeps the switch to a profile for the server's next down time
// and, if asked, starts the restart that brings it.
func (h *handlers) stageProfile(w http.ResponseWriter, slug string, keep bool, when string) {
	path := filepath.Join(h.cfgProfilesDir(), slug+".zip")
	p, err := h.readProfileMeta(path)
	if err != nil {
		code := http.StatusInternalServerError
		if os.IsNotExist(err) {
			code = http.StatusNotFound
		}
		http.Error(w, err.Error(), code)
		return
	}
	if p.Missing {
		// Said now, not after the restart.
		_, err := h.diffProfile(slug, false)
		if key, extra, ok := scopeError(err); ok {
			authError(w, http.StatusConflict, key, extra)
			return
		}
	}
	// (A mission chosen before gives way: the profile brings its own.)
	if err := h.editStaged(func(ch *stagedChange) {
		ch.Profile, ch.ProfileName, ch.KeepEdits, ch.Mission = slug, p.Name, keep, ""
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.app.Log.Printf("config profile %q waits for the next restart", p.Name)
	h.restartWhen(when, "profile")
	writeJSON(w, map[string]interface{}{"status": "staged", "when": when})
}

// restartWhen starts the restart a staged change was chosen with: "countdown"
// warns the players first, "now" does not, anything else leaves it to the next
// restart.
func (h *handlers) restartWhen(when, reason string) {
	switch when {
	case "countdown":
		if err := h.app.Server.RestartWithCountdown(reason); err != nil {
			h.app.Log.Printf("restart (%s): %v", reason, err)
		}
	case "now":
		h.app.Server.ClearLoopPause()
		go util.SafeGo(h.app.Log, "restart", func() {
			if err := h.app.Server.Restart(); err != nil {
				h.app.Log.Printf("restart (%s): %v", reason, err)
			}
		})
	}
}

// stagedCancel drops what waits for the restart (POST /api/staged/cancel):
// all of it, or only the profile, the mission, the wipe or the mods ("what").
// Any call also takes away the note about a change that could not be put in
// place. A countdown that was started for the wipe or the profile is called off
// with it.
func (h *handlers) stagedCancel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		What string `json:"what"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req) // no body: everything
	before := h.stagedChange()
	err := h.editStaged(func(ch *stagedChange) {
		switch req.What {
		case "profile":
			ch.Profile, ch.ProfileName, ch.KeepEdits = "", "", false
		case "mission":
			ch.Mission = ""
		case "wipe":
			ch.Wipe = ""
		case "mods":
			ch.Mods = nil
		default:
			*ch = stagedChange{}
		}
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if before != nil {
		after := h.stagedChange()
		if after == nil {
			after = &stagedChange{}
		}
		p := h.app.Server.NextRestart()
		if p != nil && (p.Active || p.Postponed) && p.Wipe == "" &&
			((p.Reason == "wipe" && before.Wipe != "" && after.Wipe == "") ||
				// (Not the restart of a schedule that brings a profile of its own.)
				(p.Reason == "profile" && before.Profile != "" && after.Profile == "" && !h.app.Server.ProfilePlanned())) {
			_ = h.app.Server.CancelRestart("")
		}
	}
	writeJSON(w, map[string]string{"status": "ok"})
}

// takeStaged takes out of the waiting list what goes in now (nil: nothing).
func (h *handlers) takeStaged(crashed bool) *stagedChange {
	h.prof.edit.Lock()
	defer h.prof.edit.Unlock()
	ch := h.stagedChange()
	if ch == nil {
		return nil
	}
	var rest *stagedChange
	if crashed && ch.Wipe != "" {
		rest = &stagedChange{Wipe: ch.Wipe}
		if ch.Wipe = ""; ch.empty() {
			return nil
		}
	}
	if err := h.setStaged(rest); err != nil {
		h.app.Log.Printf("staged change: %v", err)
	}
	return ch
}

// applyStaged puts the waiting change in place, and scheduled, the profile the
// schedule brings now ("" none). The server is down and the caller holds the
// write lock (before every start the panel makes). It returns the profile it
// applied, "" when there was none. A change that cannot be made is dropped and
// told: retried forever, it would come as a surprise weeks later. crashed: a
// wipe keeps waiting for a restart the players know of.
func (h *handlers) applyStaged(crashed bool, scheduled string) string {
	ch := h.takeStaged(crashed)
	if ch == nil {
		if scheduled == "" {
			return ""
		}
		ch = &stagedChange{}
	}
	fail := func(what string, err error) {
		h.app.Log.Printf("%s was not put in place: %v", what, err)
		h.prof.mu.Lock()
		h.prof.stagedErr = what + ": " + err.Error()
		h.prof.mu.Unlock()
	}
	applied := ""
	if ch.Profile != "" {
		if _, _, err := h.switchProfile(ch.Profile, ch.KeepEdits); err != nil {
			fail(ch.ProfileName, err)
		} else {
			applied = ch.Profile
			h.app.Log.Printf("config profile applied: %s", ch.ProfileName)
		}
	}
	// One the admin picked for this start by hand wins over the schedule's.
	if scheduled != "" && applied != "" {
		h.app.Log.Printf("scheduled profile %q skipped: %q was chosen for this restart", scheduled, ch.ProfileName)
	} else if scheduled != "" {
		if err := h.scheduledProfile(scheduled); err != nil {
			fail(scheduled, err)
		} else {
			applied = scheduled
			h.app.Log.Printf("scheduled profile applied: %s", scheduled)
		}
	}
	if ch.Mission != "" {
		if err := h.activateMission(ch.Mission); err != nil {
			fail(ch.Mission, err)
		} else {
			h.app.Log.Printf("mission switched to %s", ch.Mission)
		}
	}
	// After the switches: the world of the map that starts now.
	if ch.Wipe != "" {
		if _, err := h.wipeMission(ch.Wipe); err != nil {
			fail("wipe", err)
		}
	}
	var updated []string
	for _, m := range ch.Mods {
		if err := h.copyStagedMod(m); err != nil {
			fail(m, err)
			continue
		}
		updated = append(updated, m)
	}
	if len(updated) > 0 {
		h.app.Log.Printf("mods updated: %s", strings.Join(updated, ", "))
		h.modsCopied(updated)
		h.app.Notify("modupdate", strings.Join(updated, ", "))
	}
	return applied
}

// wireServer gives the server controller what only the web layer can do.
func (h *handlers) wireServer() {
	c := h.app.Server
	// Put in what the admin chose while the server was running, and a config
	// profile of the schedule, while the server is down.
	c.ApplyStaged = func(crashed bool, profile string) { h.applyStaged(crashed, profile) }
	c.StageWipe = h.stageWipe
	c.StagedWipe = h.stagedWipe
	// Remember what each start read: the panel lists what changed since.
	c.BeforeLaunch = h.beforeLaunch
	c.Launched = h.launched
	// Messages to the players (announce.go).
	c.PlayersInGame = h.playersInGame
	c.Tell = h.app.RCon.Whisper
	c.FillMessage = h.fillMessage
	c.MissionMessages = h.missionMessages
}

// scheduledProfile is the swap a schedule asked for, in the down window of its
// restart. When that profile is active already, what was edited since stays —
// it is this profile's.
func (h *handlers) scheduledProfile(slug string) error {
	keep := !h.app.Cfg().ProfileDropEdits
	if keep && strings.EqualFold(h.profileState().Active, slug) {
		if err := h.keepProfileEdits(slug); err != nil {
			h.app.Log.Printf("config profile %q: %v", slug, err)
		}
		return nil
	}
	_, _, err := h.switchProfile(slug, keep)
	return err
}
