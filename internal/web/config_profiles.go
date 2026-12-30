// Copyright (c) 2026 Aristarh Ucolov.
//
// Config profiles — named snapshots of the game configuration.
// A profile is a zip stored under .dayz-manager/config-profiles/<slug>.zip,
// holding the configuration set of configset.go (serverDZ.cfg, the mission's
// configuration, custom loot files, manager.json) minus BattlEye's config.
//
// Unlike the automatic History backups, profiles are user-named and meant to be
// switched between deliberately — e.g. "Weekend PvP" vs "Weekday PvE". Applying
// one restores every game file into the mission the profile was made with (a
// .bak of each current file is kept first) while the server is down. Of
// manager.json only the launch settings and the settings of the panel's server
// mod are applied (see mergeProfile): schedules, Discord, RCon and panel access
// stay as they are live.
//
// The panel remembers which profile the live files are a working copy of
// (profilestate.go), so the admin sees what is being edited, and switching to
// another one keeps the edits in the profile they were made in.
package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/util"
)

type cfgProfile struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Note    string `json:"note,omitempty"`
	Created string `json:"created"`
	Files   int    `json:"files"`
	Size    int64  `json:"size"`
	// The map it was made with ("" when an old profile does not say).
	Mission string `json:"mission,omitempty"`
	World   string `json:"world,omitempty"`
	// Missing: this server does not have that mission.
	Missing bool `json:"missing,omitempty"`
	// Previous: the state before its last save is kept too (undo).
	Previous bool `json:"previous,omitempty"`
}

func (h *handlers) cfgProfilesDir() string {
	return filepath.Join(h.app.ManagerDir, "config-profiles")
}

// slugify turns a display name into a safe file base: lowercase, alnum runs
// joined by '-', everything else dropped. Non-Latin names collapse to empty, so
// the caller falls back to a timestamp slug.
func slugify(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 48 {
		s = strings.Trim(s[:48], "-")
	}
	return s
}

// cfgProfilesList enumerates saved profiles, newest first.
func (h *handlers) cfgProfilesList(w http.ResponseWriter, r *http.Request) {
	dir := h.cfgProfilesDir()
	entries, _ := os.ReadDir(dir)
	out := []cfgProfile{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".zip") {
			continue
		}
		p, err := h.readProfileMeta(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	res := map[string]interface{}{"profiles": out, "keepEdits": !h.app.Cfg().ProfileDropEdits}
	if st := h.profileState(); st.Active != "" {
		active := map[string]interface{}{"slug": st.Active, "name": st.Name, "at": st.At}
		// How many files and settings differ from the saved profile by now.
		if n, err := h.profileChanges(st.Active); err == nil {
			active["changed"] = n
		}
		res["active"] = active
	}
	if ch := h.stagedChange(); ch != nil {
		res["staged"] = h.stagedInfo(ch)
	}
	writeJSON(w, res)
}

// readProfileMeta opens a profile zip and reads its manifest for display.
func (h *handlers) readProfileMeta(path string) (cfgProfile, error) {
	slug := strings.TrimSuffix(filepath.Base(path), ".zip")
	p := cfgProfile{Slug: slug, Name: slug}
	st, err := os.Stat(path)
	if err != nil {
		return p, err
	}
	p.Size = st.Size()
	p.Created = st.ModTime().UTC().Format(time.RFC3339)
	zr, err := zip.OpenReader(path)
	if err != nil {
		return p, err
	}
	defer zr.Close()
	m := readManifest(zr.File)
	if m.Name != "" {
		p.Name = m.Name
	}
	p.Note = m.Note
	if m.Created != "" {
		p.Created = m.Created
	}
	for _, zf := range zr.File {
		if zf.Name != "manifest.json" && !zf.FileInfo().IsDir() {
			p.Files++
		}
	}
	sc, err := h.archiveScope(zr.File)
	var mm *missingMission
	p.Missing = errors.As(err, &mm)
	if sc.Known {
		p.Mission, p.World = sc.Mission, worldFromTemplate(sc.Mission).Name
	}
	if _, err := os.Stat(path + previousExt); err == nil {
		p.Previous = true
	}
	return p, nil
}

// profileSlugFor picks the file a profile named name is saved to: the newest
// existing profile with that name (any case), so saving again updates it, or
// else a slug no other profile uses. slugify keeps only a–z and 0–9, so «PvP
// выходные» and «PvP будни» both came out as "pvp" (the second silently
// replaced the first), and «Выходные» got a new timestamp slug on every save.
func (h *handlers) profileSlugFor(name string) string {
	dir := h.cfgProfilesDir()
	entries, _ := os.ReadDir(dir)
	taken := map[string]bool{}
	match, matchCreated := "", ""
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".zip") {
			continue
		}
		taken[strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))] = true
		p, err := h.readProfileMeta(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(p.Name), name) && (match == "" || p.Created > matchCreated) {
			match, matchCreated = p.Slug, p.Created
		}
	}
	if match != "" {
		return match
	}
	base := slugify(name)
	if base != "" && !taken[base] {
		return base
	}
	if base == "" {
		base = "profile"
	}
	sum := sha1.Sum([]byte(strings.ToLower(name)))
	tag := hex.EncodeToString(sum[:4])
	slug := base + "-" + tag
	for i := 2; taken[slug]; i++ {
		slug = fmt.Sprintf("%s-%s-%d", base, tag, i)
	}
	return slug
}

// cfgProfileSave snapshots the current config set into a named profile. Saving
// with an existing name updates that profile, and so does passing its slug
// (the list's "Update from current").
func (h *handlers) cfgProfileSave(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
		Note string `json:"note"`
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		http.Error(w, "profile name required", http.StatusBadRequest)
		return
	}
	h.app.WriteMu.Lock() // not while the files are being replaced
	defer h.app.WriteMu.Unlock()
	dir := h.cfgProfilesDir()
	slug := ""
	if s := strings.TrimSpace(req.Slug); s != "" {
		slug = filepath.Base(s)
		if _, err := os.Stat(filepath.Join(dir, slug+".zip")); err != nil {
			http.Error(w, "profile not found", http.StatusNotFound)
			return
		}
	} else {
		slug = h.profileSlugFor(name)
	}
	if err := h.writeProfile(slug, name, strings.TrimSpace(req.Note)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// The live files are this profile now.
	h.setActiveProfile(slug, name)
	p, _ := h.readProfileMeta(filepath.Join(dir, slug+".zip"))
	writeJSON(w, p)
}

// previousExt marks the copy of a profile from before its last save.
const previousExt = ".prev"

// writeProfile saves the live configuration as the profile slug; what the
// profile held before stays beside it (cfgProfileRevert brings it back).
func (h *handlers) writeProfile(slug, name, note string) error {
	dir := h.cfgProfilesDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, slug+".zip")
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	err = h.archiveConfig(f, h.liveScope(), archiveManifest{Profile: true, Name: name, Note: note}, profileSkips)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if _, err := os.Stat(path); err == nil {
		_ = os.Remove(path + previousExt)
		if err := util.Rename(path, path+previousExt); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	if err := util.Rename(tmp, path); err != nil {
		_ = util.Rename(path+previousExt, path)
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// cfgProfileRevert swaps a profile with its state before the last save (a
// second call swaps back). The live files are not touched.
func (h *handlers) cfgProfileRevert(w http.ResponseWriter, r *http.Request) {
	h.app.WriteMu.Lock()
	defer h.app.WriteMu.Unlock()
	var req struct {
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Slug) == "" {
		http.Error(w, "profile slug required", http.StatusBadRequest)
		return
	}
	path := filepath.Join(h.cfgProfilesDir(), filepath.Base(req.Slug)+".zip")
	if _, err := os.Stat(path + previousExt); err != nil {
		http.Error(w, "no earlier state of this profile", http.StatusNotFound)
		return
	}
	swap := path + ".swap"
	err := util.Rename(path, swap)
	if err == nil {
		if err = util.Rename(path+previousExt, path); err != nil {
			_ = util.Rename(swap, path)
		} else {
			err = util.Rename(swap, path+previousExt)
		}
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	p, _ := h.readProfileMeta(path)
	writeJSON(w, p)
}

// cfgProfileApply switches to a profile. With the server stopped it happens at
// once. While it runs the profile waits for the next moment the server is
// down: "when" says which — "restart" the next restart whenever it comes,
// "countdown" one that starts counting down now, "now" one right away.
func (h *handlers) cfgProfileApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug string `json:"slug"`
		When string `json:"when"`
		// KeepEdits saves what changed since into the profile that is active
		// now, before its files are replaced; left out, the setting decides.
		KeepEdits *bool `json:"keepEdits"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Slug) == "" {
		http.Error(w, "profile slug required", http.StatusBadRequest)
		return
	}
	slug := filepath.Base(req.Slug)
	keep := !h.app.Cfg().ProfileDropEdits
	if req.KeepEdits != nil {
		keep = *req.KeepEdits
	}
	if req.When != "" && h.app.ServerIsRunning() {
		h.stageProfile(w, slug, keep, req.When)
		return
	}
	unlock, ok := h.acquireWrite(w)
	if !ok {
		return
	}
	defer unlock()
	restored, skipped, err := h.switchProfile(slug, keep)
	if err != nil {
		if key, extra, ok := scopeError(err); ok {
			authError(w, http.StatusConflict, key, extra)
			return
		}
		code := http.StatusInternalServerError
		if os.IsNotExist(err) {
			code = http.StatusNotFound
		}
		http.Error(w, err.Error(), code)
		return
	}
	h.unstageProfile("")
	writeJSON(w, map[string]interface{}{"status": "applied", "restored": restored, "skipped": skipped, "count": len(restored)})
}

// switchProfile makes slug the live configuration: first, with keepEdits, what
// was changed since goes into the profile that is active now, then the files
// of slug are put in place. Applying the active profile again puts its saved
// state back. The caller holds the write lock with the server down.
func (h *handlers) switchProfile(slug string, keepEdits bool) (restored, skipped []string, err error) {
	path := filepath.Join(h.cfgProfilesDir(), filepath.Base(slug)+".zip")
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, nil, err
	}
	// Checked before anything is saved or written.
	_, err = h.archiveScope(zr.File)
	zr.Close()
	if err != nil {
		return nil, nil, err
	}
	if st := h.profileState(); keepEdits && st.Active != "" && !strings.EqualFold(st.Active, slug) {
		if err := h.keepProfileEdits(st.Active); err != nil {
			return nil, nil, fmt.Errorf("save the changes into %q: %w", st.Name, err)
		}
	}
	return h.applyProfileBySlug(slug)
}

// keepProfileEdits saves the live files into a profile when they differ.
func (h *handlers) keepProfileEdits(slug string) error {
	n, err := h.profileChanges(slug)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // the profile was deleted
		}
		return err
	}
	if n == 0 {
		return nil
	}
	p, err := h.readProfileMeta(filepath.Join(h.cfgProfilesDir(), slug+".zip"))
	if err != nil {
		return err
	}
	if err := h.writeProfile(slug, p.Name, p.Note); err != nil {
		return err
	}
	h.app.Log.Printf("config profile %q: %d changes saved into it before the switch", p.Name, n)
	return nil
}

// applyProfileBySlug restores every game file in a saved profile over the live
// config and applies its launch settings. The caller must ensure the server is
// stopped (the HTTP path via acquireWrite, the scheduler via the restart
// down-window). Also used by scheduled profile swaps.
func (h *handlers) applyProfileBySlug(slug string) (restored, skipped []string, err error) {
	slug = filepath.Base(slug)
	zr, err := zip.OpenReader(filepath.Join(h.cfgProfilesDir(), slug+".zip"))
	if err != nil {
		return nil, nil, err
	}
	defer zr.Close()
	sc, err := h.archiveScope(zr.File)
	if err != nil {
		return nil, nil, err
	}
	before := h.app.Cfg()
	if err := h.removeStaleDzm(sc, zr.File); err != nil {
		return nil, nil, err
	}
	restored = []string{}
	skipped = []string{}
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		name := strings.ReplaceAll(zf.Name, `\`, `/`)
		if name == "manifest.json" {
			continue
		}
		if profileSkips(name) {
			skipped = append(skipped, name)
			continue
		}
		if name == "manager.json" {
			raw, err := readZipEntry(zf, 4<<20)
			if err == nil {
				err = h.app.MutateConfig(func(c *config.Manager) error { return mergeProfile(c, raw, sc.Format) })
			}
			if err != nil {
				return restored, skipped, fmt.Errorf("apply launch settings: %w", err)
			}
			restored = append(restored, name)
			continue
		}
		abs, ok := h.configTarget(sc, name)
		if !ok {
			skipped = append(skipped, name)
			continue
		}
		if err := restoreOne(zf, abs); err != nil {
			return restored, skipped, fmt.Errorf("restore %s: %w", name, err)
		}
		restored = append(restored, name)
	}
	// The vehicles of a mod this profile switches on or off go with it, as
	// they do when the admin does it on the Mods page.
	after := h.app.Cfg()
	h.syncModVehicles(changedMods(before, after))
	h.filesReplaced()
	name := readManifest(zr.File).Name
	if name == "" {
		name = slug
	}
	h.setActiveProfile(slug, name)
	return restored, skipped, nil
}

// changedMods lists the mods that are active in only one of two settings.
func changedMods(a, b config.Manager) []string {
	var out []string
	for _, m := range [][2]config.Manager{{a, b}, {b, a}} {
		for _, list := range [][]string{m[0].Mods, m[0].ServerMods} {
			for _, mod := range list {
				if !modActive(m[1].Mods, m[1].ServerMods, mod) && !contains(out, mod) {
					out = append(out, mod)
				}
			}
		}
	}
	return out
}

// profileSkips names the archive entries a profile never applies: BattlEye's
// config holds the RCon port and password, which belong to the panel like its
// other RCon settings — an older copy put back an old password. Profiles saved
// before this still carry it.
func profileSkips(name string) bool {
	return strings.HasPrefix(name, "battleye/")
}

// mergeProfile copies the settings of the game stored in a profile's
// manager.json into dst: the mod lists, the server.cfg file, the launch flags
// and — since format 2 — what the panel's own server mod does (the arena, the
// safe zones, how a fresh character and vehicles start), which belongs to the
// map and the kind of server the profile is for. Everything else in
// manager.json — scheduled restarts and profile swaps, announcements, Discord,
// RCon, panel access, backups — stays as it is live. Restoring the whole file
// rolled back the very schedule that fired the swap (a profile is saved before
// any schedule exists), so the swap back never came, and Discord and RCon
// settings reverted with it.
func mergeProfile(dst *config.Manager, raw []byte, format int) error {
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	// Starting from the live values keeps them for keys an older or
	// hand-edited file lacks.
	src := dst.Clone()
	if format >= 2 {
		// Written by this version: a setting the file leaves out was not set.
		src.VehicleTweaks, src.SpawnStats, src.Unchambered, src.Arena, src.Safe = nil, nil, nil, nil, nil
	}
	if err := json.Unmarshal(raw, &src); err != nil {
		return err
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) == nil {
		if _, ok := keys["extraLaunchParams"]; !ok {
			src.ExtraLaunchParams = "" // the file omits it when empty
		}
	}
	if src.Mods == nil {
		src.Mods = []string{}
	}
	if src.ServerMods == nil {
		src.ServerMods = []string{}
	}
	dst.Mods, dst.ServerMods = src.Mods, src.ServerMods
	if src.ServerCfg != "" {
		dst.ServerCfg = src.ServerCfg
	}
	dst.CPUCount, dst.LimitFPS, dst.ExtraLaunchParams = src.CPUCount, src.LimitFPS, src.ExtraLaunchParams
	dst.DoLogs, dst.AdminLog, dst.NetLog = src.DoLogs, src.AdminLog, src.NetLog
	dst.FreezeCheck, dst.FilePatching = src.FreezeCheck, src.FilePatching
	if format >= 2 {
		dst.VehicleTweaks, dst.SpawnStats, dst.Unchambered = src.VehicleTweaks, src.SpawnStats, src.Unchambered
		dst.Arena, dst.Safe = src.Arena, src.Safe
	}
	return nil
}

// readZipEntry reads one archive entry, refusing anything larger than max.
func readZipEntry(zf *zip.File, max int64) ([]byte, error) {
	if zf.UncompressedSize64 > uint64(max) {
		return nil, fmt.Errorf("%s is too large", zf.Name)
	}
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, max))
}

type fileChange struct {
	Path    string `json:"path"`
	Status  string `json:"status"` // "changed" | "new" | "gone"
	Added   int    `json:"added,omitempty"`
	Removed int    `json:"removed,omitempty"`
}

type launchChange struct {
	Key  string `json:"key"`
	From string `json:"from"`
	To   string `json:"to"`
}

// profileDiff is what applying a profile would change.
type profileDiff struct {
	Files  []fileChange   `json:"files"`
	Launch []launchChange `json:"launch"`
	// Game are the changed settings of the panel's server mod: "arena",
	// "safeZones", "spawnStats", "unchambered", "vehicleTweaks".
	Game []string `json:"game"`
	Same int      `json:"same"`
	// Mission is set when the profile is for another map than the live one.
	Mission *launchChange `json:"mission,omitempty"`
	// Active: this profile is the one being edited; applying it puts its
	// saved state back. Otherwise Edits counts what the active one would
	// take along (keepEdits).
	Active     bool   `json:"active,omitempty"`
	ActiveName string `json:"activeName,omitempty"`
	Edits      int    `json:"edits,omitempty"`
}

// diffProfile compares a profile with the live configuration; lines: also count
// the changed lines of each file.
func (h *handlers) diffProfile(slug string, lines bool) (*profileDiff, error) {
	zr, err := zip.OpenReader(filepath.Join(h.cfgProfilesDir(), filepath.Base(slug)+".zip"))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	sc, err := h.archiveScope(zr.File)
	if err != nil {
		return nil, err
	}
	d := &profileDiff{Files: []fileChange{}, Launch: []launchChange{}, Game: []string{}}
	if live := h.liveScope(); !strings.EqualFold(live.Mission, sc.Mission) {
		d.Mission = &launchChange{Key: "mission", From: live.Mission, To: sc.Mission}
	}
	for _, zf := range zr.File {
		name := strings.ReplaceAll(zf.Name, `\`, `/`)
		if zf.FileInfo().IsDir() || name == "manifest.json" || profileSkips(name) {
			continue
		}
		if name == "manager.json" {
			raw, err := readZipEntry(zf, 4<<20)
			if err != nil {
				return nil, err
			}
			live := h.app.Cfg()
			next := live.Clone()
			if err := mergeProfile(&next, raw, sc.Format); err != nil {
				return nil, err
			}
			d.Launch, d.Game = launchChanges(live, next), gameChanges(live, next)
			continue
		}
		abs, ok := h.configTarget(sc, name)
		if !ok {
			continue
		}
		cur, err := util.ReadFile(abs)
		if err != nil {
			if os.IsNotExist(err) {
				d.Files = append(d.Files, fileChange{Path: name, Status: "new"})
			}
			continue
		}
		if uint64(len(cur)) == zf.UncompressedSize64 && crc32.ChecksumIEEE(cur) == zf.CRC32 {
			d.Same++
			continue
		}
		ch := fileChange{Path: name, Status: "changed"}
		if lines {
			prof, err := readZipEntry(zf, archiveMaxFile)
			if err != nil {
				continue
			}
			// Old = the live file, new = the profile: "+" is what applying brings.
			dl := util.DiffLines(string(cur), string(prof), 0)
			ch.Added, ch.Removed = dl.Added, dl.Removed
		}
		d.Files = append(d.Files, ch)
	}
	for _, rel := range h.staleDzm(sc, zr.File) {
		d.Files = append(d.Files, fileChange{Path: "mission/" + rel, Status: "gone"})
	}
	return d, nil
}

// launchChanges lists the launch settings two configurations differ in.
func launchChanges(live, next config.Manager) []launchChange {
	out := []launchChange{}
	add := func(key, from, to string) {
		if from != to {
			out = append(out, launchChange{key, from, to})
		}
	}
	add("mods", strings.Join(live.Mods, ";"), strings.Join(next.Mods, ";"))
	add("serverMods", strings.Join(live.ServerMods, ";"), strings.Join(next.ServerMods, ";"))
	add("serverCfg", live.ServerCfg, next.ServerCfg)
	add("cpuCount", strconv.Itoa(live.CPUCount), strconv.Itoa(next.CPUCount))
	add("limitFPS", strconv.Itoa(live.LimitFPS), strconv.Itoa(next.LimitFPS))
	add("extraLaunchParams", live.ExtraLaunchParams, next.ExtraLaunchParams)
	for _, f := range []struct {
		key      string
		from, to bool
	}{
		{"doLogs", live.DoLogs, next.DoLogs}, {"adminLog", live.AdminLog, next.AdminLog},
		{"netLog", live.NetLog, next.NetLog}, {"freezeCheck", live.FreezeCheck, next.FreezeCheck},
		{"filePatching", live.FilePatching, next.FilePatching},
	} {
		add(f.key, strconv.FormatBool(f.from), strconv.FormatBool(f.to))
	}
	return out
}

// gameChanges lists the settings of the panel's server mod that differ.
func gameChanges(live, next config.Manager) []string {
	out := []string{}
	for _, f := range []struct {
		key      string
		from, to interface{}
	}{
		{"arena", live.Arena, next.Arena}, {"safeZones", live.Safe, next.Safe},
		{"spawnStats", live.SpawnStats, next.SpawnStats}, {"unchambered", live.Unchambered, next.Unchambered},
		{"vehicleTweaks", live.VehicleTweaks, next.VehicleTweaks},
	} {
		a, _ := json.Marshal(f.from)
		b, _ := json.Marshal(f.to)
		if !bytes.Equal(a, b) && !(emptyJSON(a) && emptyJSON(b)) {
			out = append(out, f.key)
		}
	}
	return out
}

// emptyJSON: null, [] and {} all mean "not set".
func emptyJSON(b []byte) bool {
	s := string(b)
	return s == "null" || s == "[]" || s == "{}"
}

// profileChanges counts how many files and settings differ between the live
// configuration and a profile (0: the profile is up to date).
func (h *handlers) profileChanges(slug string) (int, error) {
	d, err := h.diffProfile(slug, false)
	if err != nil {
		return 0, err
	}
	n := len(d.Files) + len(d.Launch) + len(d.Game)
	if d.Mission != nil {
		return n + 1, nil
	}
	// Files made since: the profile does not have them yet.
	n += h.newSinceProfile(slug)
	return n, nil
}

// newSinceProfile counts the live configuration files a profile lacks. One
// made before format 2 lacks files it never could hold; those do not count.
func (h *handlers) newSinceProfile(slug string) int {
	zr, err := zip.OpenReader(filepath.Join(h.cfgProfilesDir(), filepath.Base(slug)+".zip"))
	if err != nil {
		return 0
	}
	defer zr.Close()
	if readManifest(zr.File).Format < 2 {
		return 0
	}
	have := map[string]bool{}
	for _, zf := range zr.File {
		have[strings.ToLower(strings.ReplaceAll(zf.Name, `\`, `/`))] = true
	}
	n := 0
	for _, it := range h.configFiles(h.liveScope()) {
		if !profileSkips(it.Name) && !have[strings.ToLower(it.Name)] {
			n++
		}
	}
	return n
}

// cfgProfileDiff tells what applying a profile would change, so the confirm
// can list it instead of a blind "every config is overwritten": each file whose
// content differs (with changed line counts), files the profile would create,
// and the launch settings (mods, flags) that would switch.
func (h *handlers) cfgProfileDiff(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimSpace(r.URL.Query().Get("slug"))
	if slug == "" {
		http.Error(w, "profile slug required", http.StatusBadRequest)
		return
	}
	d, err := h.diffProfile(slug, true)
	if err != nil {
		if key, extra, ok := scopeError(err); ok {
			authError(w, http.StatusConflict, key, extra)
			return
		}
		code := http.StatusInternalServerError
		if os.IsNotExist(err) {
			code = http.StatusNotFound
		}
		http.Error(w, err.Error(), code)
		return
	}
	if st := h.profileState(); st.Active != "" {
		d.ActiveName = st.Name
		if d.Active = strings.EqualFold(st.Active, filepath.Base(slug)); !d.Active {
			d.Edits, _ = h.profileChanges(st.Active)
		}
	}
	writeJSON(w, d)
}

// cfgProfileDelete removes a saved profile.
func (h *handlers) cfgProfileDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Slug) == "" {
		http.Error(w, "profile slug required", http.StatusBadRequest)
		return
	}
	slug := filepath.Base(req.Slug)
	path := filepath.Join(h.cfgProfilesDir(), slug+".zip")
	if err := util.Remove(path); err != nil && !os.IsNotExist(err) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_ = os.Remove(path + previousExt)
	if strings.EqualFold(h.profileState().Active, slug) {
		h.setActiveProfile("", "")
	}
	h.unstageProfile(slug)
	writeJSON(w, map[string]string{"status": "deleted"})
}
