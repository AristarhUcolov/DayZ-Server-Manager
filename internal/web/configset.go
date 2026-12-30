// Copyright (c) 2026 Aristarh Ucolov.
//
// The configuration set: which files make up a server's configuration, what
// they are called inside a backup or a config profile, and where each belongs
// when one is put back.
//
// An archive says which mission it was made with. Its mission files go into
// that mission's folder, whatever map the server runs today: a profile saved
// on Livonia and applied while Chernarus was active used to write Livonia's
// economy over Chernarus's.
package web

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"dayzmanager/internal/config"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

const (
	// archiveFormat is written into the manifest of backups and profiles.
	// 2 (v1.3.5): the manifest names the mission and the server.cfg, and the
	// set holds every file of the mission's configuration.
	archiveFormat = 2
	// archiveMaxFile is the largest single file a backup or profile holds
	// (object spawner files of big custom towns reach several MB).
	archiveMaxFile = 32 << 20

	defaultMission = "dayzOffline.chernarusplus"
	stockServerCfg = "serverDZ.cfg"
)

// configFile is one file of the configuration: where it lives and its name in
// an archive.
type configFile struct{ Abs, Name string }

// configScope is the server.cfg and the mission a set of files belongs to.
type configScope struct {
	Format  int
	CfgFile string // the server.cfg, relative to the server folder
	Mission string // the mission's folder name
	Known   bool   // false: the archive does not say, the live mission is assumed
}

// archiveManifest is manifest.json of a backup or a profile.
type archiveManifest struct {
	App       string `json:"app"`
	Version   string `json:"version"`
	Format    int    `json:"format,omitempty"`
	Mission   string `json:"mission,omitempty"`
	ServerCfg string `json:"serverCfg,omitempty"`
	Profile   bool   `json:"profile,omitempty"`
	Name      string `json:"name,omitempty"`
	Note      string `json:"note,omitempty"`
	Created   string `json:"created,omitempty"`
	Files     int    `json:"files,omitempty"`
}

// missionConfigNames are the configuration files of a mission that go by a
// fixed name. The big generated map files (areaflags.map, mapgroup*.xml,
// mapcluster*.xml) are the map's, not the admin's, and stay out.
var missionConfigNames = []string{
	"init.c", "cfgeconomycore.xml", "cfgeventspawns.xml", "cfgspawnabletypes.xml",
	"cfggameplay.json", "cfgweather.xml", "cfgenvironment.xml",
	"cfgeventgroups.xml", "cfgignorelist.xml", "cfgrandompresets.xml",
	// The manager's own Auto-fix writes to these two, so a backup that
	// omitted them could not undo the panel's own edits.
	"cfglimitsdefinition.xml", "cfglimitsdefinitionuser.xml",
	"cfgplayerspawnpoints.xml",
	"cfgundergroundtriggers.json", "cfgeffectarea.json",
	// DayZ 1.30 (Nasdara).
	"cfgbunkerbroadcast.json", "cfgexternallocks.json",
	"db/globals.xml", "db/economy.xml", "db/events.xml", "db/types.xml", "db/messages.xml",
}

// beConfigNames are the names BattlEye's config goes by.
var beConfigNames = []string{"beserver_x64.cfg", "BEServer_x64.cfg", "beserver.cfg", "BEServer.cfg"}

// liveScope is what the server is set to run now.
func (h *handlers) liveScope() configScope {
	sc := configScope{Format: archiveFormat, CfgFile: h.app.Cfg().ServerCfg, Mission: defaultMission, Known: true}
	if sc.CfgFile == "" {
		sc.CfgFile = stockServerCfg
	}
	// No template yet: the stock mission, so a fresh install with no cfg
	// still produces a useful backup.
	if t, err := h.missionTemplate(); err == nil && t != "" {
		sc.Mission = t
	}
	return sc
}

// configFiles lists the configuration files that exist for a scope.
func (h *handlers) configFiles(sc configScope) []configFile {
	var out []configFile
	add := func(abs, name string) {
		if st, err := os.Stat(abs); err == nil && st.Mode().IsRegular() && st.Size() <= archiveMaxFile {
			out = append(out, configFile{abs, name})
		}
	}
	add(filepath.Join(h.app.ManagerDir, "manager.json"), "manager.json")
	if p, err := h.resolve(sc.CfgFile); err == nil {
		add(p, stockServerCfg)
	}
	be := h.beDir()
	seen := map[string]bool{}
	for _, name := range beConfigNames {
		// On Windows two spellings are the same file.
		if real, ok := util.FoldPath(be, name); ok && !seen[strings.ToLower(real)] {
			seen[strings.ToLower(real)] = true
			add(filepath.Join(be, real), "battleye/"+real)
		}
	}
	if len(seen) == 0 {
		// BattlEye renames its config while the server runs: a backup made
		// then holds the one in use, under the name it is read from.
		if c := config.FindActiveBEConfig(be); c != nil {
			add(c.Path, "battleye/"+beConfigNames[0])
		}
	}
	dir := dztypes.MissionDir(h.app.ServerDir, sc.Mission)
	for _, rel := range missionConfigRels(dir) {
		add(filepath.Join(dir, filepath.FromSlash(rel)), "mission/"+rel)
	}
	return out
}

var reTerritoryFile = regexp.MustCompile(`<file\b[^>]*\bpath\s*=\s*"([^"]+)"`)

// missionConfigRels lists a mission's configuration files (paths relative to
// it): the ones with a fixed name, and every one those name — economy files
// registered in cfgeconomycore.xml, territories, loadouts, object spawners and
// restricted areas — plus the panel's own folders.
func missionConfigRels(dir string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(rel string) {
		rel, ok := missionConfigRel(rel)
		if !ok {
			return
		}
		if rel, ok = util.FoldPath(dir, rel); !ok || seen[strings.ToLower(rel)] {
			return
		}
		seen[strings.ToLower(rel)] = true
		out = append(out, rel)
	}
	folder := func(name string) {
		entries, _ := os.ReadDir(filepath.Join(dir, name))
		for _, e := range entries {
			if !e.IsDir() {
				add(name + "/" + e.Name())
			}
		}
	}
	for _, rel := range missionConfigNames {
		add(rel)
	}
	folder("env")
	if data, err := util.ReadFile(filepath.Join(dir, "cfgenvironment.xml")); err == nil {
		for _, m := range reTerritoryFile.FindAllStringSubmatch(string(data), -1) {
			add(dztypes.XMLUnescape(m[1]))
		}
	}
	// Custom loot files — the manager creates these itself from the Moded
	// page — and whatever else a mod's instructions had the admin register.
	folder(dztypes.ModedFolder)
	folder(dzmFolder)
	if refs, err := dztypes.ListEconomyCE(filepath.Join(dir, "cfgeconomycore.xml")); err == nil {
		for _, r := range refs {
			add(strings.Trim(r.Folder, `/\ `) + "/" + r.Name)
		}
	}
	for _, l := range [][2]string{{"PlayerData", "spawnGearPresetFiles"}, {objectsSection, objectsKey}, {"WorldsData", "playerRestrictedAreaFiles"}} {
		list, _ := dztypes.GameplayList(filepath.Join(dir, "cfggameplay.json"), l[0], l[1])
		for _, rel := range list {
			add(rel)
		}
	}
	for _, rel := range dztypes.FindGearPresetFiles(dir) {
		add(rel)
	}
	return out
}

// missionConfigRel checks and cleans a path inside a mission: only
// configuration (xml, json, init.c), never the world's data, the map's big
// generated files or anything outside the mission.
func missionConfigRel(rel string) (string, bool) {
	rel = strings.ReplaceAll(strings.TrimSpace(rel), `\`, "/")
	rel = strings.TrimPrefix(rel, "$mission:")
	if rel == "" || strings.ContainsAny(rel, ":*?\"<>|\x00") {
		return "", false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == ".." {
			return "", false
		}
	}
	rel = strings.TrimPrefix(path.Clean("/"+rel), "/")
	if rel == "" {
		return "", false
	}
	low := strings.ToLower(rel)
	top, _, nested := strings.Cut(low, "/")
	if nested && (strings.HasPrefix(top, "storage_") || strings.HasPrefix(top, ".")) {
		return "", false
	}
	if !nested && (strings.HasPrefix(low, "mapgroup") || strings.HasPrefix(low, "mapcluster")) {
		return "", false
	}
	switch path.Ext(low) {
	case ".xml", ".json":
		return rel, true
	}
	return rel, low == "init.c"
}

// configTarget is where an archive entry is put back; false: not a file of
// the configuration. It goes by rules, not by what exists now: a custom loot
// file deleted since comes back too.
func (h *handlers) configTarget(sc configScope, name string) (string, bool) {
	switch {
	case name == "manager.json":
		return filepath.Join(h.app.ManagerDir, "manager.json"), true
	case name == stockServerCfg:
		p, err := h.resolve(sc.CfgFile)
		return p, err == nil && strings.EqualFold(filepath.Ext(p), ".cfg")
	case strings.HasPrefix(name, "battleye/"):
		base := strings.TrimPrefix(name, "battleye/")
		for _, n := range beConfigNames {
			if strings.EqualFold(n, base) {
				real, _ := util.FoldPath(h.beDir(), base)
				return filepath.Join(h.beDir(), real), true
			}
		}
	case strings.HasPrefix(name, "mission/"):
		rel, ok := missionConfigRel(strings.TrimPrefix(name, "mission/"))
		if !ok {
			return "", false
		}
		dir := dztypes.MissionDir(h.app.ServerDir, sc.Mission)
		rel, _ = util.FoldPath(dir, rel)
		return filepath.Join(dir, filepath.FromSlash(rel)), true
	}
	return "", false
}

// missingMission is an archive of a mission this server does not have.
type missingMission struct{ Mission string }

func (e *missingMission) Error() string {
	return fmt.Sprintf("made for the mission %q, which is not in mpmissions on this server", e.Mission)
}

// readManifest reads an archive's manifest.json (zero when there is none).
func readManifest(files []*zip.File) archiveManifest {
	var m archiveManifest
	for _, zf := range files {
		if zf.Name == "manifest.json" {
			if raw, err := readZipEntry(zf, 1<<20); err == nil {
				_ = json.Unmarshal(raw, &m)
			}
			break
		}
	}
	return m
}

// archiveScope tells which server.cfg and mission an archive's files belong
// to. Archives made before v1.3.5 do not say; the template in their server.cfg
// does, unless the server ran with another cfg file than the one they hold.
// An archive of a mission this server does not have is refused
// (*missingMission): writing it anywhere else is exactly the mistake.
func (h *handlers) archiveScope(files []*zip.File) (configScope, error) {
	sc := h.liveScope()
	m := readManifest(files)
	sc.Format = max(m.Format, 1)
	if m.Format >= 2 && m.Mission != "" {
		sc.Mission, sc.CfgFile = m.Mission, stockServerCfg
		if m.ServerCfg != "" {
			sc.CfgFile = m.ServerCfg
		}
	} else {
		sc.CfgFile, sc.Known = stockServerCfg, false
		var used struct {
			ServerCfg string `json:"serverCfg"`
		}
		tmpl := ""
		for _, zf := range files {
			switch strings.ReplaceAll(zf.Name, `\`, `/`) {
			case "manager.json":
				if raw, err := readZipEntry(zf, 4<<20); err == nil {
					_ = json.Unmarshal(raw, &used)
				}
			case stockServerCfg:
				if raw, err := readZipEntry(zf, 4<<20); err == nil {
					if cfg, err := config.ParseServerCfg(raw); err == nil {
						tmpl = cfg.MissionTemplate()
					}
				}
			}
		}
		if tmpl != "" && (used.ServerCfg == "" || strings.EqualFold(filepath.Clean(used.ServerCfg), stockServerCfg)) {
			sc.Mission, sc.Known = tmpl, true
		}
	}
	name, err := safeMissionName(sc.Mission)
	if err != nil {
		return sc, err
	}
	sc.Mission = name
	if st, err := os.Stat(dztypes.MissionDir(h.app.ServerDir, name)); err != nil || !st.IsDir() {
		for _, zf := range files {
			if strings.HasPrefix(strings.ReplaceAll(zf.Name, `\`, `/`), "mission/") {
				return sc, &missingMission{name}
			}
		}
	}
	return sc, nil
}

// scopeError answers a request whose archive cannot be put back here.
func scopeError(err error) (key string, extra map[string]interface{}, ok bool) {
	var mm *missingMission
	if errors.As(err, &mm) {
		return "cfgset.err.noMission", map[string]interface{}{"mission": mm.Mission, "message": mm.Error()}, true
	}
	return "", nil, false
}

// staleDzm lists the panel's mod-vehicle files that an archive's
// configuration did not have. The folder is the panel's own, and what is in it
// is registered in the mission before every start — left there, the vehicles
// of the other configuration would spawn in this one.
func (h *handlers) staleDzm(sc configScope, files []*zip.File) []string {
	if sc.Format < 2 {
		return nil // an older archive never held the folder
	}
	have := map[string]bool{}
	for _, zf := range files {
		have[strings.ToLower(strings.ReplaceAll(zf.Name, `\`, `/`))] = true
	}
	dir := dztypes.MissionDir(h.app.ServerDir, sc.Mission)
	entries, _ := os.ReadDir(filepath.Join(dir, dzmFolder))
	var out []string
	for _, e := range entries {
		rel := dzmFolder + "/" + e.Name()
		if _, ok := missionConfigRel(rel); ok && !e.IsDir() && !have["mission/"+strings.ToLower(rel)] {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out
}

// removeStaleDzm takes those files out; a .bak of each stays.
func (h *handlers) removeStaleDzm(sc configScope, files []*zip.File) error {
	dir := dztypes.MissionDir(h.app.ServerDir, sc.Mission)
	for _, rel := range h.staleDzm(sc, files) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := util.BackupBeforeWrite(p); err != nil {
			return err
		}
		if err := util.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
