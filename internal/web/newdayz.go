// Copyright (c) 2026 Aristarh Ucolov.

package web

// New in DayZ: what the game has gained since the mission's economy files were
// made — the weapons, clothes and vehicles that never reach a types.xml its
// admin has edited — and adding it to them. internal/vanilla does the work;
// Bohemia's files are downloaded only when the admin asks for the list.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/items"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
	"dayzmanager/internal/vanilla"
)

// bohemiaMu: one download of Bohemia's files at a time.
var bohemiaMu sync.Mutex

// bohemiaFresh is how long a downloaded copy is good enough.
const bohemiaFresh = 6 * time.Hour

func (h *handlers) bohemiaDir(world string) string {
	return filepath.Join(h.app.ManagerDir, "vanilla", world)
}

// economyMission is the economy of the mission the server is set to, read the
// way the server reads it (cfgeconomycore.xml), and the mission's name.
func (h *handlers) economyMission() (*vanilla.Mission, string, error) {
	tpl, err := h.missionTemplate()
	if err != nil {
		return nil, "", err
	}
	dir := dztypes.MissionDir(h.app.ServerDir, tpl)
	return vanilla.Open(dir, func(kind string) []string {
		var out []string
		for _, f := range missionEcoFiles(dir, kind) {
			out = append(out, f.Rel)
		}
		return out
	}), tpl, nil
}

// fetchBohemia downloads Bohemia's files of a map, unless that was done a
// short while ago.
func (h *handlers) fetchBohemia(ctx context.Context, world string) error {
	bohemiaMu.Lock()
	defer bohemiaMu.Unlock()
	dir := h.bohemiaDir(world)
	if c := vanilla.Load(dir); c != nil && c.Table == vanilla.Newest() && time.Since(c.At).Abs() < bohemiaFresh {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	f, err := vanilla.Fetch(ctx, world)
	if err != nil {
		return err
	}
	return vanilla.Save(dir, f, time.Now())
}

// bohemiaFiles are Bohemia's files at hand: the downloaded ones ("github");
// without them the official mission beside this one ("folder"), or the new
// versions a server update left where it kept the admin's ("update").
func (h *handlers) bohemiaFiles(world, mission string) (f vanilla.Files, source string, at time.Time) {
	if c := vanilla.Load(h.bohemiaDir(world)); c != nil {
		return c.Files, "github", c.At
	}
	official := "dayzOffline." + world
	if !strings.EqualFold(official, mission) {
		if f := vanilla.Read(dztypes.MissionDir(h.app.ServerDir, official)); f != nil {
			return f, "folder", time.Time{}
		}
	}
	f = vanilla.Read(dztypes.MissionDir(h.app.ServerDir, mission))
	reports := h.app.ServerUpdateReports()
	for p := range f {
		for _, r := range reports { // newest first
			path, err := h.app.UpdateNewCopy(r.ID, "mpmissions/"+mission+"/"+p)
			if err != nil {
				continue
			}
			if data, err := util.ReadFile(path); err == nil {
				f[p], source = string(data), "update"
				if t := time.Unix(r.Finished, 0); t.After(at) {
					at = t
				}
			}
			break
		}
	}
	if source == "" {
		return nil, "", time.Time{}
	}
	return f, source, at
}

// otherMaps are the types.xml of Bohemia's other maps, by the map: from their
// missions in the server's folder, where they lie whether played or not. One
// that is gone comes from fetch, when there is one, or from an earlier fetch.
func (h *handlers) otherMaps(world string, own bool, fetch func(world string) (string, error)) map[string]string {
	if !own {
		world = "" // an own map: all of Bohemia's are others
	}
	out := map[string]string{}
	for _, w := range vanilla.Others(world) {
		if data, err := util.ReadFile(filepath.Join(dztypes.MissionDir(h.app.ServerDir, "dayzOffline."+w), "db", "types.xml")); err == nil {
			out[w] = string(data)
			continue
		}
		kept := filepath.Join(h.bohemiaDir(w), "items.xml")
		st, err := os.Stat(kept)
		if fetch != nil && (err != nil || time.Since(st.ModTime()).Abs() > bohemiaFresh) {
			text, err := fetch(w)
			if err == nil {
				if err = os.MkdirAll(filepath.Dir(kept), 0o755); err == nil {
					err = writeFileAtomic(kept, []byte(text))
				}
			}
			if err != nil {
				h.app.Log.Printf("items of %s: %v", w, err)
			}
		}
		if data, err := util.ReadFile(kept); err == nil {
			out[w] = string(data)
		}
	}
	return out
}

// newDayz is GET /api/newdayz: what the names alone tell, without a
// connection.
func (h *handlers) newDayz(w http.ResponseWriter, r *http.Request) {
	m, _, err := h.economyMission()
	if err != nil || len(m.Types) == 0 {
		writeJSON(w, map[string]interface{}{"state": "none"})
		return
	}
	mi := h.currentMap()
	world, own := vanilla.World(mi.Key)
	var (
		f       vanilla.Files
		checked int64
		known   func(string) bool
	)
	if c := vanilla.Load(h.bohemiaDir(world)); c != nil {
		checked = c.At.Unix()
		if c.Table == vanilla.Newest() { // not older than the panel's table
			f = c.Files
		}
	}
	if d := items.Ready(h.app.ServerDir, h.catalogMods()); d != nil {
		known = d.Known
	}
	look := m.Look(world, own, f, known)
	state := "current"
	switch {
	case look.From == "":
		state = "own" // a list of somebody's own: nothing in it tells its age
	case look.Types+look.Events > 0:
		state = "new"
	}
	writeJSON(w, struct {
		vanilla.Summary
		State   string `json:"state"`
		Map     string `json:"map"`
		Own     bool   `json:"own"` // Bohemia has files for this map
		Checked int64  `json:"checked"`
	}{look, state, mi.Name, own, checked})
}

// newDayzList is POST /api/newdayz/list: everything Bohemia's files have and
// the mission does not.
func (h *handlers) newDayzList(w http.ResponseWriter, r *http.Request) {
	m, tpl, err := h.economyMission()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	mi := h.currentMap()
	world, own := vanilla.World(mi.Key)
	offline := ""
	if err := h.fetchBohemia(r.Context(), world); err != nil {
		h.app.Log.Printf("new in DayZ: %v", err)
		offline = err.Error()
	}
	f, source, at := h.bohemiaFiles(world, tpl)
	if f == nil {
		authError(w, http.StatusBadGateway, "newdz.err.fetch", map[string]interface{}{"detail": offline})
		return
	}
	things := m.Missing(world, own, f)
	if d, err := h.catalogData(); err == nil {
		for i := range things {
			things[i].Unknown = unknownThing(things[i], d.Known)
		}
	}
	look := m.Look(world, own, f, nil)
	out := struct {
		Things  []vanilla.Thing `json:"things"`
		Scale   float64         `json:"scale"`
		Map     string          `json:"map"`
		Own     bool            `json:"own"`
		From    string          `json:"from"`
		To      string          `json:"to"`
		First   string          `json:"first"` // the oldest version told apart
		Source  string          `json:"source"`
		At      int64           `json:"at,omitempty"`
		Offline string          `json:"offline,omitempty"` // why there is nothing newer
	}{Things: things, Scale: m.Scale(f), Map: mi.Name, Own: own, From: look.From, To: look.To, First: vanilla.Oldest(), Source: source, Offline: offline}
	if !at.IsZero() {
		out.At = at.Unix()
	}
	writeJSON(w, out)
}

// newDayzAbroad is POST /api/newdayz/abroad: the items of other maps this one
// never has.
func (h *handlers) newDayzAbroad(w http.ResponseWriter, r *http.Request) {
	m, tpl, err := h.economyMission()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	mi := h.currentMap()
	world, own := vanilla.World(mi.Key)
	ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
	defer cancel()
	maps := h.otherMaps(world, own, func(w string) (string, error) { return vanilla.FetchTypes(ctx, w) })
	f, _, _ := h.bohemiaFiles(world, tpl)
	list := m.Abroad(f, maps)
	if d, err := h.catalogData(); err == nil {
		for i := range list {
			list[i].Unknown = !d.Known(list[i].Name)
		}
	}
	names := map[string]string{}
	for w := range maps {
		names[w] = worldFromTemplate("dayzOffline." + w).Name
	}
	writeJSON(w, map[string]interface{}{"items": list, "maps": names, "map": mi.Name, "scale": m.Scale(f)})
}

// unknownThing: the server's game files have nothing of it — they are older
// than Bohemia's list, or the list names what the game does not have.
func unknownThing(t vanilla.Thing, known func(string) bool) bool {
	if t.Kind == vanilla.Types {
		return !known(t.Name)
	}
	for _, c := range t.Holds {
		if known(c) {
			return false
		}
	}
	return len(t.Holds) > 0
}

// newDayzAdd is POST /api/newdayz/add {types, events, abroad, scale}.
func (h *handlers) newDayzAdd(w http.ResponseWriter, r *http.Request) {
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	var c vanilla.Choice
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if c.Scale < 0 || c.Scale > 20 {
		http.Error(w, "scale: 0 to 20", http.StatusBadRequest)
		return
	}
	m, tpl, err := h.economyMission()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	world, own := vanilla.World(h.currentMap().Key)
	f, _, _ := h.bohemiaFiles(world, tpl)
	if f == nil && len(c.Types)+len(c.Events) > 0 {
		authError(w, http.StatusConflict, "newdz.err.fetch", map[string]interface{}{"detail": ""})
		return
	}
	var maps map[string]string
	if len(c.Abroad) > 0 {
		maps = h.otherMaps(world, own, nil)
	}
	files, rep, err := m.Add(f, maps, c)
	if err == nil {
		err = m.Write(files)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// The ×1 of the loot amounts (Economy) is Bohemia's amounts for these.
	if base, ok := h.lootBaseline(tpl, "", true); ok {
		if src, err := util.ReadFile(base); err == nil {
			if out, err := vanilla.AddItems(string(src), f, rep.Items); err == nil {
				if out, _ = dztypes.SetAmountsSrc(out, rep.Amounts); out != string(src) {
					_ = writeFileAtomic(base, []byte(out))
				}
			}
		}
	}
	h.app.Log.Printf("new in DayZ: %d items and %d events added, %d items of other maps given an amount, in %s (%s)",
		rep.Types, rep.Events, rep.Abroad, tpl, strings.Join(rep.Files, ", "))
	writeJSON(w, rep)
}
