// Copyright (c) 2026 Aristarh Ucolov.
//
// The Arena and Safe zones pages: their settings (manager.json, written for
// the panel's server-side mod by app.WriteArenaFiles), the arena's live score
// and its rounds (the mod's arena_state.json and arena_events.log), the
// settings an arena server wants (respawn delay, login timers, no infected —
// shown with the file's value, applied when ticked), and the rounds' results
// and kills for Discord.
package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/app"
	"dayzmanager/internal/config"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// arenaGet: the arena's settings (the defaults for a new one), the map, and
// whether the server runs the scripts now (switching the arena on or off
// takes a restart; the rest applies at the next round).
func (h *handlers) arenaGet(w http.ResponseWriter, r *http.Request) {
	cfg := h.app.Cfg()
	ar := app.DefaultArena()
	if cfg.Arena != nil {
		ar = *cfg.Arena
	}
	// An arena saved before there were several is the first of the list.
	if len(ar.Places) == 0 {
		ar.Places = append([]config.ArenaPlace{}, ar.PlaceList()...)
	}
	if ar.PerPlace < 1 {
		ar.PerPlace = 1
	}
	writeJSON(w, map[string]interface{}{
		"arena":   ar,
		"map":     h.currentMap(),
		"running": h.app.ServerIsRunning(),
		"loaded":  h.arenaLoaded(),
	})
}

// arenaLoaded reports whether the running server has the arena scripts: the
// mod is listed and its archive has them.
func (h *handlers) arenaLoaded() bool {
	if !h.app.ServerIsRunning() {
		return false
	}
	st, err := os.Stat(filepath.Join(h.app.ArenaFiles(), "arena_state.json"))
	return err == nil && time.Since(st.ModTime()) < 30*time.Second
}

func (h *handlers) arenaSave(w http.ResponseWriter, r *http.Request) {
	var ar config.Arena
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&ar); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := app.NormalizeArena(&ar, h.currentMap().Size); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	before := h.app.Cfg().Arena
	wasOn := before != nil && before.Enabled
	if err := h.app.MutateConfig(func(c *config.Manager) error { c.Arena = &ar; return nil }); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// The mod reads its settings at every round: written now, they apply
	// without a restart once its scripts are loaded.
	if err := h.app.WriteArenaFiles(); err != nil {
		h.app.Log.Printf("arena settings: %v", err)
	}
	writeJSON(w, map[string]interface{}{"status": "saved", "arena": ar,
		"restart": h.app.ServerIsRunning() && wasOn != ar.Enabled})
}

func (h *handlers) safeZonesGet(w http.ResponseWriter, r *http.Request) {
	sz := config.SafeZones{Notify: true}
	if c := h.app.Cfg().Safe; c != nil {
		sz = *c
	}
	if sz.Zones == nil {
		sz.Zones = []config.SafeZone{}
	}
	writeJSON(w, map[string]interface{}{"safe": sz, "map": h.currentMap(), "running": h.app.ServerIsRunning()})
}

func (h *handlers) safeZonesSave(w http.ResponseWriter, r *http.Request) {
	var sz config.SafeZones
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&sz); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := app.NormalizeSafeZones(&sz, h.currentMap().Size); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	before := h.app.Cfg().Safe
	if err := h.app.MutateConfig(func(c *config.Manager) error { c.Safe = &sz; return nil }); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := h.app.WriteArenaFiles(); err != nil {
		h.app.Log.Printf("safe zones: %v", err)
	}
	// The scripts come with the first zone or protection (and go with the
	// last): that needs a restart; changes to zones apply within a minute.
	writeJSON(w, map[string]interface{}{"status": "saved", "safe": sz,
		"restart": h.app.ServerIsRunning() && before.Active() != sz.Active()})
}

// ---- the score and the rounds

type arenaRound struct {
	At      string        `json:"at"`
	Round   int           `json:"round"`
	Mode    string        `json:"mode"`
	Winner  string        `json:"winner,omitempty"`
	Score   int           `json:"score"`
	Team    int           `json:"team,omitempty"`
	Team1   int           `json:"team1,omitempty"`
	Team2   int           `json:"team2,omitempty"`
	Top     []arenaKiller `json:"top"`
	Kills   int           `json:"kills"`
	Started string        `json:"started,omitempty"`
	Place   string        `json:"place,omitempty"` // the arena of the rotation
}

type arenaKiller struct {
	Name  string `json:"name"`
	Kills int    `json:"kills"`
}

type arenaKill struct {
	At     string `json:"at"`
	Round  int    `json:"round"`
	Killer string `json:"killer,omitempty"`
	Victim string `json:"victim"`
	Weapon string `json:"weapon,omitempty"`
	Dist   int    `json:"dist,omitempty"`
	Head   bool   `json:"head,omitempty"`
}

// arenaLog is what the events log tells: the rounds (newest first) and the
// latest kills and deaths (newest first).
type arenaLog struct {
	Rounds []arenaRound `json:"rounds"`
	Recent []arenaKill  `json:"recent"`
}

// parseArenaLog reads the mod's lines: "time\ttype\t…" (see Log in the
// script). A round's kills are counted between its round_start and
// round_end; "server" marks a server start (round numbers start again).
func parseArenaLog(r io.Reader, keepRounds, keepKills int) arenaLog {
	out := arenaLog{Rounds: []arenaRound{}, Recent: []arenaKill{}}
	tally := map[string]int{}
	kills := 0
	started := ""
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		f := strings.Split(strings.TrimRight(sc.Text(), "\r"), "\t")
		if len(f) < 2 {
			continue
		}
		at := func(i int) string {
			if i < len(f) {
				return f[i]
			}
			return ""
		}
		num := func(i int) int { n, _ := strconv.Atoi(strings.TrimSpace(at(i))); return n }
		switch f[1] {
		case "server", "round_start":
			tally, kills, started = map[string]int{}, 0, f[0]
		case "kill":
			tally[at(4)]++
			kills++
			out.Recent = append(out.Recent, arenaKill{At: f[0], Round: num(2), Killer: at(4), Victim: at(6),
				Weapon: at(7), Dist: num(8), Head: at(9) == "1"})
		case "death":
			out.Recent = append(out.Recent, arenaKill{At: f[0], Round: num(2), Victim: at(4), Weapon: at(5)})
		case "round_end":
			rd := arenaRound{At: f[0], Round: num(2), Mode: at(3), Winner: at(5), Score: num(6), Team: num(7),
				Team1: num(8), Team2: num(9), Kills: kills, Started: started, Top: topKillers(tally, 3), Place: at(10)}
			out.Rounds = append(out.Rounds, rd)
			tally, kills = map[string]int{}, 0
		}
	}
	// Newest first.
	for i, j := 0, len(out.Rounds)-1; i < j; i, j = i+1, j-1 {
		out.Rounds[i], out.Rounds[j] = out.Rounds[j], out.Rounds[i]
	}
	for i, j := 0, len(out.Recent)-1; i < j; i, j = i+1, j-1 {
		out.Recent[i], out.Recent[j] = out.Recent[j], out.Recent[i]
	}
	if len(out.Rounds) > keepRounds {
		out.Rounds = out.Rounds[:keepRounds]
	}
	if len(out.Recent) > keepKills {
		out.Recent = out.Recent[:keepKills]
	}
	return out
}

func topKillers(tally map[string]int, n int) []arenaKiller {
	out := make([]arenaKiller, 0, len(tally))
	for name, k := range tally {
		out = append(out, arenaKiller{Name: name, Kills: k})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kills != out[j].Kills {
			return out[i].Kills > out[j].Kills
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// tailFile is the last max bytes of a file, from the start of a line.
func tailFile(path string, max int64) ([]byte, error) {
	f, err := util.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	from := st.Size() - max
	if from < 0 {
		from = 0
	}
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if from > 0 {
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			data = data[i+1:]
		}
	}
	return data, nil
}

// arenaScore: the live round (when the mod wrote it in the last 15 s) and
// the past rounds and latest kills.
func (h *handlers) arenaScore(w http.ResponseWriter, r *http.Request) {
	dir := h.app.ArenaFiles()
	out := map[string]interface{}{"live": false, "state": nil}
	if data, err := util.ReadFile(filepath.Join(dir, "arena_state.json")); err == nil {
		var st map[string]interface{}
		if json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &st) == nil {
			out["state"] = st
			if info, err := os.Stat(filepath.Join(dir, "arena_state.json")); err == nil {
				out["live"] = h.app.ServerIsRunning() && time.Since(info.ModTime()) < 15*time.Second
			}
		}
	}
	lg := arenaLog{Rounds: []arenaRound{}, Recent: []arenaKill{}}
	if data, err := tailFile(filepath.Join(dir, "arena_events.log"), 2<<20); err == nil {
		lg = parseArenaLog(bytes.NewReader(data), 30, 40)
	}
	out["rounds"], out["recent"] = lg.Rounds, lg.Recent
	writeJSON(w, out)
}

// ---- the settings an arena server wants

// arenaPrep is one recommended setting: the file and key, what the file has
// now and what the arena wants.
type arenaPrep struct {
	ID      string `json:"id"`
	File    string `json:"file"`
	Key     string `json:"key"`
	Current string `json:"current"`
	Want    string `json:"want"`
	Done    bool   `json:"done"`
	Missing bool   `json:"missing,omitempty"` // the file has no such setting
}

var reRespawnDialog = regexp.MustCompile(`("disableRespawnDialog"\s*:\s*)(true|false|0|1)`)

// arenaPrepList is what the arena wants of the server's files: no respawn
// delay and no character dialog after a (real) death, no login and logout
// timers, bodies gone in a minute, no infected and animals in the arena.
func (h *handlers) arenaPrepList() ([]arenaPrep, error) {
	var out []arenaPrep
	cfgPath := filepath.Join(h.app.ServerDir, h.app.Cfg().ServerCfg)
	sc, err := config.LoadServerCfg(cfgPath)
	if err != nil {
		return nil, err
	}
	get := func(k string) string { v, _ := sc.Get(k); return strings.TrimSpace(v) }
	out = append(out, arenaPrep{ID: "respawnTime", File: "serverDZ.cfg", Key: "respawnTime", Current: get("respawnTime"), Want: "0"})
	// The character dialog: cfggameplay.json when the server reads it, else
	// serverDZ.cfg (vanilla reads it from there when the file is off).
	gpUsed := get("enableCfgGameplayFile") == "1"
	if gp, err := h.gameplayPath(); err == nil && gpUsed {
		cur, missing := "", true
		if data, err := util.ReadFile(gp); err == nil {
			if m := reRespawnDialog.FindSubmatch(data); m != nil {
				cur, missing = string(m[2]), false
			}
		}
		out = append(out, arenaPrep{ID: "respawnDialog", File: "cfggameplay.json", Key: "disableRespawnDialog", Current: cur, Want: "true", Missing: missing})
	} else {
		out = append(out, arenaPrep{ID: "respawnDialog", File: "serverDZ.cfg", Key: "disableRespawnDialog", Current: get("disableRespawnDialog"), Want: "1"})
	}
	if gl, err := h.globalsPath(); err == nil {
		doc, _ := dztypes.LoadGlobals(gl)
		val := func(name string) (string, bool) {
			if doc == nil {
				return "", false
			}
			for _, v := range doc.Vars {
				if strings.EqualFold(v.Name, name) {
					return v.Value, true
				}
			}
			return "", false
		}
		for _, g := range [][2]string{{"TimeLogin", "0"}, {"TimeLogout", "0"}, {"CleanupLifetimeDeadPlayer", "60"}, {"ZombieMaxCount", "0"}, {"AnimalMaxCount", "0"}} {
			cur, ok := val(g[0])
			out = append(out, arenaPrep{ID: g[0], File: "globals.xml", Key: g[0], Current: cur, Want: g[1], Missing: !ok})
		}
	}
	for i := range out {
		c, w := strings.ToLower(out[i].Current), strings.ToLower(out[i].Want)
		out[i].Done = c == w || (w == "true" && c == "1") || (w == "1" && c == "true")
	}
	return out, nil
}

func (h *handlers) arenaPrepGet(w http.ResponseWriter, r *http.Request) {
	list, err := h.arenaPrepList()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]interface{}{"items": list, "running": h.app.ServerIsRunning()})
}

// arenaPrepApply writes the ticked settings (the server stopped): each file
// once, with a backup, only the values changed.
func (h *handlers) arenaPrepApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	unlock, ok := h.acquireEdit(w)
	if !ok {
		return
	}
	defer unlock()
	list, err := h.arenaPrepList()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	want := map[string]bool{}
	for _, id := range req.IDs {
		want[id] = true
	}
	cfgPath := filepath.Join(h.app.ServerDir, h.app.Cfg().ServerCfg)
	sc, err := config.LoadServerCfg(cfgPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var gdoc *dztypes.GlobalsDoc
	glPath, _ := h.globalsPath()
	scDirty, gDirty, applied := false, false, 0
	for _, it := range list {
		if !want[it.ID] || it.Done || it.Missing {
			continue
		}
		switch it.File {
		case "serverDZ.cfg":
			n, _ := strconv.Atoi(it.Want)
			sc.Set(it.Key, n)
			scDirty = true
			applied++
		case "cfggameplay.json":
			gp, err := h.gameplayPath()
			if err != nil {
				continue
			}
			data, err := util.ReadFile(gp)
			if err != nil {
				continue
			}
			patched := reRespawnDialog.ReplaceAll(data, []byte("${1}true"))
			if !bytes.Equal(patched, data) {
				_ = util.BackupBeforeWrite(gp)
				if err := writeFileAtomic(gp, patched); err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				applied++
			}
		case "globals.xml":
			if gdoc == nil && glPath != "" {
				gdoc, _ = dztypes.LoadGlobals(glPath)
			}
			if gdoc != nil && gdoc.SetValue(it.Key, it.Want) {
				gDirty = true
				applied++
			}
		}
	}
	if scDirty {
		_ = util.BackupBeforeWrite(cfgPath)
		if err := sc.Save(cfgPath); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if gDirty {
		_ = util.BackupBeforeWrite(glPath)
		if err := dztypes.SaveGlobals(glPath, gdoc); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	h.forgetValidation()
	list, _ = h.arenaPrepList()
	writeJSON(w, map[string]interface{}{"applied": applied, "items": list})
}

// ---- Discord: the rounds' results, and the kills the admin log does not
// see (with instant respawn nobody really dies).

func (h *handlers) arenaWatchLoop(ctx context.Context) {
	offsetPath := filepath.Join(h.app.ManagerDir, "arena-log-offset.txt")
	var offset int64 = -1
	if data, err := util.ReadFile(offsetPath); err == nil {
		offset, _ = strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	}
	tally := map[string]int{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		cfg := h.app.Cfg()
		path := filepath.Join(h.app.ArenaFiles(), "arena_events.log")
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		if offset < 0 || offset > st.Size() {
			// First look (or the log was started again): from its end, so
			// old rounds are not posted.
			offset = st.Size()
			_ = os.WriteFile(offsetPath, []byte(strconv.FormatInt(offset, 10)), 0o644)
			continue
		}
		if st.Size() == offset {
			continue
		}
		f, err := util.Open(path)
		if err != nil {
			continue
		}
		_, _ = f.Seek(offset, io.SeekStart)
		data, _ := io.ReadAll(io.LimitReader(f, 4<<20))
		f.Close()
		// Only whole lines; the rest waits for the next look.
		end := bytes.LastIndexByte(data, '\n')
		if end < 0 {
			continue
		}
		data = data[:end+1]
		offset += int64(len(data))
		_ = os.WriteFile(offsetPath, []byte(strconv.FormatInt(offset, 10)), 0o644)
		if cfg.Arena == nil || !cfg.DiscordEnabled {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			f := strings.Split(strings.TrimRight(line, "\r"), "\t")
			if len(f) < 2 {
				continue
			}
			at := func(i int) string {
				if i < len(f) {
					return f[i]
				}
				return ""
			}
			switch f[1] {
			case "server", "round_start":
				tally = map[string]int{}
			case "kill":
				tally[at(4)]++
				if cfg.Arena.Instant {
					dist := at(8)
					if dist == "0" {
						dist = ""
					}
					h.app.Notify("kill", strings.Join([]string{at(4), at(6), at(7), dist}, "\x1f"))
				}
			case "round_end":
				var top []string
				for _, k := range topKillers(tally, 3) {
					top = append(top, k.Name+"\x1e"+strconv.Itoa(k.Kills))
				}
				tally = map[string]int{}
				h.app.Notify("arena", strings.Join([]string{at(2), at(3), at(5), at(6), at(7), at(8), at(9), strings.Join(top, "\x1d"), at(10)}, "\x1f"))
			}
		}
	}
}
