// Copyright (c) 2026 Aristarh Ucolov.
//
// The map picture drawn from the server's own world (internal/terrain): the
// relief, water, forests, roads and buildings of the active mission's world,
// drawn once on this computer and kept as that world's map picture, with the
// world's place names on top. Nothing is downloaded and nothing leaves the
// machine — the files are the ones DayZ itself loads.
//
// The first map page opened draws it by itself when the world has no
// picture yet, and the Missions page draws the worlds of every installed
// mission the same way (modded maps included); the admin can draw it again
// (after a game update) or replace it with a picture of their own. Encrypted
// worlds (the DLC maps come as .ebo) are drawn from their navigation mesh,
// never opened.
package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"dayzmanager/internal/pbo"
	"dayzmanager/internal/terrain"
	"dayzmanager/internal/util"
)

// terrainRenderVersion: bump when the drawing changes, so generated pictures
// are drawn again.
const terrainRenderVersion = 1

// terrainMeta is kept next to a generated picture (maps/<key>.terrain.json).
type terrainMeta struct {
	V       int             `json:"v"`
	PBO     string          `json:"pbo"`
	Entry   string          `json:"entry"`
	PBOSize int64           `json:"pboSize"`
	PBOTime int64           `json:"pboTime"`
	Pixels  int             `json:"pixels"`
	World   float64         `json:"world"` // edge in metres
	At      int64           `json:"at"`
	Places  []terrain.Place `json:"places,omitempty"`
	StrPBO  string          `json:"strPbo,omitempty"` // the game's stringtable
	Mode    string          `json:"mode,omitempty"`   // "navmesh": drawn from the navigation mesh
}

// terrainFound is where the active mission's world is.
type terrainFound struct {
	World     string
	Src       terrain.Source // the terrain file (.wrp)
	Nav       terrain.Source // the navigation mesh (navmesh.nm)
	HasWRP    bool
	HasNav    bool
	Found     bool // either: the world can be drawn
	Encrypted bool // the terrain file comes only as an .ebo
	StrPBO    string
	Deep      bool // every mod archive was searched (not just the ones named after the world)
	at        time.Time
}

type terrainJob struct {
	State   string `json:"state"` // drawing | done | error
	Phase   string `json:"phase,omitempty"`
	Err     string `json:"error,omitempty"`
	Started int64  `json:"started"`
}

var terrains = struct {
	sync.Mutex
	jobs  map[string]*terrainJob
	found map[string]terrainFound
	deep  map[string]bool // a background search is running
	strs  map[string]terrain.StringTable
}{jobs: map[string]*terrainJob{}, found: map[string]terrainFound{}, deep: map[string]bool{}, strs: map[string]terrain.StringTable{}}

// One drawing at a time: it holds a few hundred MB while it works.
var terrainDrawMu sync.Mutex

func (h *handlers) terrainKey(mapKey string) string { return h.app.ServerDir + "|" + mapKey }

func (h *handlers) terrainMetaPath(key string) string {
	return filepath.Join(h.mapImageDir(), filepath.Base(key)+".terrain.json")
}

// terrainAutoPath marks that the picture was drawn by itself once: removing
// it later is the admin's choice and is not undone.
func (h *handlers) terrainAutoPath(key string) string {
	return filepath.Join(h.mapImageDir(), filepath.Base(key)+".terrain-auto")
}

func (h *handlers) readTerrainMeta(key string) *terrainMeta {
	data, err := util.ReadFile(h.terrainMetaPath(key))
	if err != nil {
		return nil
	}
	var m terrainMeta
	if json.Unmarshal(data, &m) != nil || m.V == 0 {
		return nil
	}
	// It describes the picture only while the picture is ours.
	if p := h.mapImageFile(key); p == "" || !strings.EqualFold(filepath.Ext(p), ".jpg") {
		return nil
	}
	return &m
}

// worldToken is the world name of a mission template ("dayzOffline.
// chernarusplus" → "chernarusplus").
func worldToken(template string) string {
	if i := strings.LastIndex(template, "."); i >= 0 {
		template = template[i+1:]
	}
	return strings.ToLower(strings.TrimSpace(template))
}

// terrainFind looks for the active mission's world among the game's addons,
// the DLC folders and the mods (results kept ten minutes). Archives named
// after the world are checked at once; when none holds it, every other mod
// archive is searched in the background and the next map page has the
// answer — a page never waits for a long search.
func (h *handlers) terrainFind() terrainFound {
	tpl, err := h.missionTemplate()
	if err != nil {
		return terrainFound{}
	}
	return h.terrainFindWorld(worldToken(tpl))
}

// terrainFindWorld finds one world (any installed mission's): see
// terrainFind. A world not found is looked for again after two minutes — a
// map mod installed meanwhile shows up without restarting the panel.
func (h *handlers) terrainFindWorld(world string) terrainFound {
	if world == "" {
		return terrainFound{}
	}
	ck := h.app.ServerDir + "|" + world
	terrains.Lock()
	if f, ok := terrains.found[ck]; ok {
		keep := 10 * time.Minute
		if !f.Found {
			keep = 2 * time.Minute
		}
		if time.Since(f.at) < keep || terrains.deep[ck] {
			terrains.Unlock()
			return f
		}
	}
	terrains.Unlock()
	cfg := h.app.Cfg()
	modPaths := append(append([]string(nil), cfg.Mods...), cfg.ServerMods...)
	f := findWorldIn(h.app.ServerDir, modPaths, world, false)
	f.at = time.Now()
	terrains.Lock()
	terrains.found[ck] = f
	deep := !f.Found && !f.Encrypted && !terrains.deep[ck]
	if deep {
		terrains.deep[ck] = true
	}
	terrains.Unlock()
	if deep {
		dir := h.app.ServerDir
		go util.SafeGo(h.app.Log, "world search", func() {
			d := findWorldIn(dir, modPaths, world, true)
			d.at = time.Now()
			terrains.Lock()
			terrains.found[ck] = d
			delete(terrains.deep, ck)
			terrains.Unlock()
		})
	}
	return f
}

// terrainSearching reports whether every mod archive is being searched for
// the world right now.
func (h *handlers) terrainSearching(world string) bool {
	terrains.Lock()
	defer terrains.Unlock()
	return terrains.deep[h.app.ServerDir+"|"+world]
}

// findWorld searches serverDir/addons and every <folder>/addons of the
// server (DLC worlds, mods) for the world: see findWorldIn.
func findWorld(serverDir, world string, deep bool) terrainFound {
	return findWorldIn(serverDir, nil, world, deep)
}

// worldSkipDirs are server folders that never hold mods (and may be big).
var worldSkipDirs = map[string]bool{"mpmissions": true, "profiles": true, "logs": true, "battleye": true, "keys": true,
	"dta": true, "addons": true, "steamapps": true, ".dayz-manager": true, "config": true, "server_manager": true,
	"bliss": true, "sakhal": true, "docs": true, "webview2": true}

// worldDirs are the addons folders a world may come from: the game's, the
// DLC folders and every mod folder of the server — also one level down (a
// "mods" or "!Workshop" folder holding the @mods) and the mods the server
// loads from elsewhere (paths in the mod lists).
func worldDirs(serverDir string, modPaths []string) (base string, dirs []string) {
	seen := map[string]bool{}
	add := func(d string) {
		if d == "" {
			return
		}
		k := strings.ToLower(filepath.Clean(d))
		if !seen[k] {
			seen[k] = true
			dirs = append(dirs, d)
		}
	}
	base = addonsDir(serverDir)
	add(base)
	isDir := func(e os.DirEntry) bool { return e.IsDir() || e.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 }
	if ents, err := os.ReadDir(serverDir); err == nil {
		for _, e := range ents {
			if !isDir(e) {
				continue
			}
			top := filepath.Join(serverDir, e.Name())
			if d := addonsDir(top); d != "" {
				add(d)
				continue
			}
			if worldSkipDirs[strings.ToLower(e.Name())] || strings.HasPrefix(e.Name(), "@") {
				continue
			}
			subs, err := os.ReadDir(top)
			if err != nil || len(subs) > 400 {
				continue
			}
			for _, s := range subs {
				if isDir(s) {
					add(addonsDir(filepath.Join(top, s.Name())))
				}
			}
		}
	}
	for _, m := range modPaths {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		p := m
		if !filepath.IsAbs(p) {
			p = filepath.Join(serverDir, m)
		}
		add(addonsDir(p))
	}
	return base, dirs
}

// findWorldIn searches the addons folders (worldDirs) for the world's
// terrain file: <world>.wrp, or the only .wrp of an archive named after the
// world or whose prefix names it (map mods name their files as they like).
// The archives named after the world are opened at once; with deep, every
// other mod archive too.
func findWorldIn(serverDir string, modPaths []string, world string, deep bool) terrainFound {
	out := terrainFound{World: world, Deep: deep}
	if p := filepath.Join(serverDir, "dta", "languagecore.pbo"); fileExists(p) {
		out.StrPBO = p
	}
	base, dirs := worldDirs(serverDir, modPaths)
	var named, others []string
	for _, d := range dirs {
		ents, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range ents {
			name := strings.ToLower(e.Name())
			full := filepath.Join(d, e.Name())
			switch {
			case strings.HasSuffix(name, ".ebo"):
				if strings.Contains(name, world) {
					out.Encrypted = true
				}
			case strings.HasSuffix(name, ".pbo"):
				if strings.Contains(name, world) {
					named = append(named, full)
				} else if d != base {
					others = append(others, full)
				}
			}
		}
	}
	// The terrain file is the world itself; the navigation mesh (in a
	// "…nav…" archive) draws a world whose terrain file is encrypted or of a
	// version this panel does not read.
	// named: the archives named after the world; any other archive's mesh
	// must say it is this world's in its prefix (DZ\worlds\sakhal\navmesh).
	try := func(list []string, budget time.Duration, named bool) {
		start := time.Now()
		for _, p := range list {
			if time.Since(start) > budget || (out.HasWRP && out.HasNav) {
				return
			}
			base := strings.ToLower(filepath.Base(p))
			if !out.HasNav && strings.Contains(base, "nav") && (named || pboPrefixHas(p, world)) {
				if src, err := terrain.LocateNavmesh(p); err == nil {
					out.Nav, out.HasNav = src, true
					continue
				}
			}
			if !out.HasWRP {
				if src, err := terrain.Locate(p, world); err == nil {
					out.Src, out.HasWRP = src, true
				} else if named || pboPrefixHas(p, world) {
					// Its world file under another name.
					if src, err := terrain.Locate(p, ""); err == nil {
						out.Src, out.HasWRP = src, true
					}
				}
			}
		}
	}
	try(named, 20*time.Second, true)
	if !out.HasWRP && !out.HasNav && deep {
		try(others, 2*time.Minute, false)
	}
	out.Found = out.HasWRP || out.HasNav
	if out.HasWRP {
		out.Encrypted = false
	}
	return out
}

// pboPrefixHas reports whether a PBO's prefix names the world.
func pboPrefixHas(path, world string) bool {
	f, err := pbo.Open(path)
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(f.Properties["prefix"]), world)
}

// addonsDir is dir/addons in whatever case it is written ("" if none).
func addonsDir(dir string) string {
	for _, n := range []string{"addons", "Addons", "ADDONS"} {
		p := filepath.Join(dir, n)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return ""
}

// terrainStatus is the state for the map pages: what can be drawn, what is
// being drawn, whether the picture is ours. It also starts the first drawing
// of a world that has no picture yet.
func (h *handlers) terrainStatus(lang string) map[string]interface{} {
	mi := h.currentMap()
	key := mi.Key
	out := map[string]interface{}{"state": "none"}
	if key == "" || key == "unknown" {
		return out
	}
	f := h.terrainFind()
	meta := h.readTerrainMeta(key)
	out["world"] = f.World
	switch {
	case f.Found:
		out["state"] = "available"
	case f.Encrypted:
		out["state"] = "encrypted"
	case f.World != "" && h.terrainSearching(f.World):
		out["state"] = "searching"
	case f.World != "" && f.Deep:
		out["state"] = "notfound"
	}
	terrains.Lock()
	job := terrains.jobs[h.terrainKey(key)]
	var jc *terrainJob
	if job != nil {
		cp := *job
		jc = &cp
	}
	terrains.Unlock()
	if jc != nil && jc.State == "drawing" {
		out["state"] = "drawing"
		out["phase"] = jc.Phase
	} else if jc != nil && jc.State == "error" {
		out["error"] = jc.Err
	}
	if meta != nil {
		out["generated"] = true
		out["at"] = meta.At
		out["mode"] = meta.Mode
		out["places"] = h.terrainPlaces(meta, lang)
	}
	// Drawn by itself: the first time a world without a picture is shown,
	// and again when the drawing improved or the game updated the world.
	if f.Found && (jc == nil || jc.State != "drawing") {
		auto := false
		switch {
		case meta == nil && h.mapImageFile(key) == "" && !fileExists(h.terrainAutoPath(key)):
			auto = true
		case meta != nil && (meta.V < terrainRenderVersion || sourceChanged(meta, f)) && (jc == nil || jc.State != "error"):
			auto = true
		}
		if auto && h.startTerrainDraw(key, f, false, h.activeMissionDir()) {
			out["state"] = "drawing"
			out["phase"] = "read"
		}
	}
	return out
}

func sourceChanged(m *terrainMeta, f terrainFound) bool {
	src := f.Src.PBO
	if m.Mode == "navmesh" || !f.HasWRP {
		src = f.Nav.PBO
	}
	st, err := os.Stat(src)
	if err != nil {
		return false
	}
	return !strings.EqualFold(m.PBO, src) || m.PBOSize != st.Size() || m.PBOTime != st.ModTime().Unix()
}

// terrainPlaces are the world's names for the panel language, compact:
// [label, type, x, z].
func (h *handlers) terrainPlaces(meta *terrainMeta, lang string) [][]interface{} {
	var st terrain.StringTable
	need := map[string]bool{}
	for _, p := range meta.Places {
		if strings.HasPrefix(p.Name, "$") {
			need[strings.ToLower(strings.TrimPrefix(p.Name, "$"))] = true
		}
	}
	if len(need) > 0 && meta.StrPBO != "" {
		terrains.Lock()
		st = terrains.strs[meta.StrPBO]
		terrains.Unlock()
		if st == nil {
			if t, err := terrain.ReadStringTable(meta.StrPBO, need); err == nil {
				st = t
				terrains.Lock()
				terrains.strs[meta.StrPBO] = t
				terrains.Unlock()
			}
		}
	}
	out := make([][]interface{}, 0, len(meta.Places))
	for _, p := range meta.Places {
		if p.Type == "ViewPoint" {
			continue // dozens of lookouts would bury the towns
		}
		out = append(out, []interface{}{p.Label(lang, st), p.Type, round1(p.X), round1(p.Z)})
	}
	return out
}

func round1(v float64) float64 { return float64(int64(v*10+0.5)) / 10 }

// startTerrainDraw starts drawing key's picture in the background (false
// when one is already being drawn). manual: the admin asked, so it replaces
// any picture; a drawing that started by itself gives way to a picture the
// admin adds meanwhile.
func (h *handlers) startTerrainDraw(key string, f terrainFound, manual bool, missionDir string) bool {
	jk := h.terrainKey(key)
	terrains.Lock()
	if j := terrains.jobs[jk]; j != nil && j.State == "drawing" {
		terrains.Unlock()
		return false
	}
	job := &terrainJob{State: "drawing", Phase: "read", Started: time.Now().Unix()}
	terrains.jobs[jk] = job
	terrains.Unlock()
	_ = os.MkdirAll(h.mapImageDir(), 0o755)
	_ = os.WriteFile(h.terrainAutoPath(key), []byte(time.Now().Format(time.RFC3339)), 0o644)
	go util.SafeGo(h.app.Log, "map drawing", func() {
		err := h.drawTerrain(key, f, manual, missionDir, func(phase string) {
			terrains.Lock()
			job.Phase = phase
			terrains.Unlock()
		})
		terrains.Lock()
		if err != nil {
			job.State, job.Err = "error", err.Error()
		} else {
			job.State = "done"
		}
		terrains.Unlock()
		if err != nil {
			h.app.Log.Printf("map: could not draw %s from %s: %v", key, f.Src.PBO, err)
		}
	})
	return true
}

// drawTerrain reads the world, draws it and stores the picture as key's map
// picture. missionDir: a mission on this world (its forests and, for a
// world drawn from its navigation mesh, its land and size).
func (h *handlers) drawTerrain(key string, f terrainFound, manual bool, missionDir string, phase func(string)) error {
	terrainDrawMu.Lock()
	defer terrainDrawMu.Unlock()
	defer debug.FreeOSMemory() // hand the drawing's memory back at once
	start := time.Now()
	var w *terrain.World
	var err error
	var places []terrain.Place
	mode, from := "wrp", f.Src.PBO
	if f.HasWRP {
		if w, err = terrain.Read(f.Src); err == nil {
			places, _ = terrain.ReadPlaces(f.Src.PBO, f.World)
			terrain.AddClusterForests(w, missionDir)
		} else if !f.HasNav {
			return err
		} else {
			h.app.Log.Printf("map: %s: %v — drawing from the navigation mesh instead", filepath.Base(f.Src.PBO), err)
		}
	}
	if w == nil {
		// The world's navigation mesh and the mission's files (navmesh.go).
		mode, from = "navmesh", f.Nav.PBO
		if w, err = terrain.ReadNavmesh(f.Nav, missionDir, areaFlagsWorldSizeIn(missionDir)); err != nil {
			return err
		}
	}
	phase("draw")
	px := terrain.RenderSize(w.Size)
	img := w.Render(px)
	phase("save")
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 86}); err != nil {
		return err
	}
	img = nil
	st, err := os.Stat(from)
	if err != nil {
		return err
	}
	dir := h.mapImageDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// A picture the admin added meanwhile (it has no description of ours)
	// stays, unless they asked for this drawing.
	if !manual && h.mapImageFile(key) != "" && !fileExists(h.terrainMetaPath(key)) {
		return errors.New("a map picture was added meanwhile")
	}
	for _, e := range mapImageExts {
		if e != ".jpg" {
			_ = os.Remove(filepath.Join(dir, key+e))
		}
	}
	if err := writeFileAtomic(filepath.Join(dir, key+".jpg"), buf.Bytes()); err != nil {
		return err
	}
	entry := f.Src.Entry
	if mode == "navmesh" {
		entry = f.Nav.Entry
	}
	meta := terrainMeta{V: terrainRenderVersion, PBO: from, Entry: entry, PBOSize: st.Size(), PBOTime: st.ModTime().Unix(),
		Pixels: px, World: w.Size, At: time.Now().Unix(), Places: places, StrPBO: f.StrPBO, Mode: mode}
	data, _ := json.Marshal(meta)
	if err := writeFileAtomic(h.terrainMetaPath(key), data); err != nil {
		return err
	}
	h.app.Log.Printf("map: drew %s from %s (%d px, %.0f m) in %v", key, filepath.Base(from), px, w.Size, time.Since(start).Round(time.Second/10))
	return nil
}

// mapTerrain: GET the drawing's state (and the place names, ?lang=).
func (h *handlers) mapTerrain(w http.ResponseWriter, r *http.Request) {
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = h.app.Cfg().Language
	}
	writeJSON(w, h.terrainStatus(lang))
}

// mapTerrainDraw: POST to draw (again) a world's picture from the server's
// files, replacing the current picture: the active mission's, or
// {"mission": name} — one on the Missions page.
func (h *handlers) mapTerrainDraw(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mission string `json:"mission"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	mission := strings.TrimSpace(req.Mission)
	if mission == "" {
		mission, _ = h.missionTemplate()
	}
	if ok, err := safeMissionName(mission); err != nil || ok != mission || !dirExists(filepath.Join(h.mpmissionsDir(), mission)) {
		http.Error(w, "no such mission", http.StatusBadRequest)
		return
	}
	mi := worldFromTemplate(mission)
	if mi.Key == "" || mi.Key == "unknown" {
		http.Error(w, "no world", http.StatusBadRequest)
		return
	}
	terrains.Lock()
	for k := range terrains.found { // look again
		if strings.HasPrefix(k, h.app.ServerDir+"|") {
			delete(terrains.found, k)
		}
	}
	terrains.Unlock()
	world := worldToken(mission)
	missionDir := filepath.Join(h.mpmissionsDir(), mission)
	f := h.terrainFindWorld(world)
	if !f.Found {
		if f.Encrypted || !h.terrainSearching(world) {
			authError(w, http.StatusNotFound, map[bool]string{true: "map.terrain.encrypted", false: "map.terrain.notFound"}[f.Encrypted], nil)
			return
		}
		// Not in the archives named after the world: every mod archive is
		// searched in the background (up to a couple of minutes), and the
		// world is drawn as soon as it turns up. The page follows it.
		go util.SafeGo(h.app.Log, "world search for a drawing", func() {
			for i := 0; i < 240 && h.terrainSearching(world); i++ {
				time.Sleep(time.Second)
			}
			if f := h.terrainFindWorld(world); f.Found {
				h.startTerrainDraw(mi.Key, f, true, missionDir)
			}
		})
		writeJSON(w, map[string]interface{}{"ok": true, "searching": true})
		return
	}
	if !h.startTerrainDraw(mi.Key, f, true, missionDir) {
		authError(w, http.StatusConflict, "map.terrain.busy", nil)
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true})
}

// missionMapStates draws, by itself, the worlds of the installed missions
// that have no picture yet (one at a time, in the background) and reports
// each world's state for the Missions page: drawing | searching | notfound |
// encrypted | "" (has its picture, or nothing to do).
func (h *handlers) missionMapStates(missions []missionRow) map[string]string {
	out := map[string]string{}
	active, _ := h.missionTemplate()
	done := map[string]bool{}
	// The active mission first: its map pages use the same picture.
	order := append([]missionRow(nil), missions...)
	for i := range order {
		if strings.EqualFold(order[i].Name, active) && i > 0 {
			order[0], order[i] = order[i], order[0]
		}
	}
	var todo []missionRow
	for _, m := range order {
		key := m.WorldKey
		if key == "" || key == "unknown" || done[key] || !m.Valid {
			continue
		}
		done[key] = true
		terrains.Lock()
		job := terrains.jobs[h.terrainKey(key)]
		drawing := job != nil && job.State == "drawing"
		failed := job != nil && job.State == "error"
		ck := h.app.ServerDir + "|" + worldToken(m.Name)
		f, known := terrains.found[ck]
		searching := terrains.deep[ck]
		terrains.Unlock()
		if drawing {
			out[key] = "drawing"
			continue
		}
		if h.mapImageFile(key) != "" || fileExists(h.terrainAutoPath(key)) || failed {
			continue // has its picture, or was drawn once (removing it was the admin's choice)
		}
		// Only what is known already: the page never waits for a search.
		switch {
		case searching:
			out[key] = "searching"
		case known && f.Encrypted && !f.Found:
			out[key] = "encrypted"
		case known && f.Deep && !f.Found && time.Since(f.at) < 2*time.Minute:
			out[key] = "notfound"
		default:
			out[key] = "searching"
			todo = append(todo, m)
		}
	}
	if len(todo) > 0 && mapSweep.CompareAndSwap(false, true) {
		go util.SafeGo(h.app.Log, "map sweep", func() {
			defer mapSweep.Store(false)
			for _, m := range todo {
				if f := h.terrainFindWorld(worldToken(m.Name)); f.Found {
					h.startTerrainDraw(m.WorldKey, f, false, filepath.Join(h.mpmissionsDir(), m.Name))
				}
			}
		})
	}
	return out
}

// mapSweep: the Missions page's search for worlds without a picture runs
// once at a time.
var mapSweep atomic.Bool

// missionMaps: GET each installed world's picture state and time (the
// Missions page follows its drawings without listing the missions again).
func (h *handlers) missionMaps(w http.ResponseWriter, r *http.Request) {
	rows := h.missionRowsLite()
	states := h.missionMapStates(rows)
	out := map[string]interface{}{}
	for _, m := range rows {
		if m.WorldKey == "" {
			continue
		}
		row := map[string]interface{}{"state": states[m.WorldKey]}
		if img := h.mapImageFile(m.WorldKey); img != "" {
			if st, err := os.Stat(img); err == nil {
				row["imageVer"] = st.ModTime().Unix()
			}
		}
		out[m.WorldKey] = row
	}
	writeJSON(w, map[string]interface{}{"maps": out})
}
