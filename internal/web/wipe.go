// Copyright (c) 2026 Aristarh Ucolov.
//
// Wiping the server: the mission's storage_<N> folders, where DayZ saves the
// players, bases, vehicles and the state of the economy. The map, the loot
// tables and every other setting stay as they are.
//
// Nothing is deleted. The folders are moved into .dayz-manager/wipes/<time>/
// (on the same disk: at once, and a backup for free) with a note of whose
// world it was, and can be put back.
//
// The world can only be moved while the server is down. Chosen while it runs,
// a wipe waits for the next restart with the other staged changes
// (profilestate.go); internal/server/wipe.go brings the scheduled ones.
package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"dayzmanager/internal/app"
	"dayzmanager/internal/config"
	"dayzmanager/internal/server"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

type wipeFolder struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
	// WorldBytes is the world part, <storage>/data — bases, vehicles, tents
	// and the economy's state. Players' characters are players.db, beside it.
	WorldBytes int64 `json:"worldBytes"`
	HasPlayers bool  `json:"hasPlayers"`
}

// worldWipeMarker marks a backup of a world-only wipe: its storage folders
// hold just the data folder, players.db stayed in the mission.
const worldWipeMarker = "world-only"

// wipeNote is wipe.json beside the folders a wipe took: whose they are. Older
// backups have none.
type wipeNote struct {
	Mission string `json:"mission"`
	Mode    string `json:"mode"`
	// Aside: not a wipe — the world that made room for an older one.
	Aside bool `json:"aside,omitempty"`
}

const wipeNoteName = "wipe.json"

var wipeDirRe = regexp.MustCompile(`^\d{8}-\d{6}$`)

func (h *handlers) wipesDir() string { return filepath.Join(h.app.ManagerDir, "wipes") }

func (h *handlers) wipeStorageFolders(missionDir string) []string {
	var names []string
	entries, _ := os.ReadDir(missionDir)
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "storage_") {
			names = append(names, e.Name())
		}
	}
	return names
}

func (h *handlers) wipePreview(w http.ResponseWriter, r *http.Request) {
	mission, err := h.missionTemplate()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	missionDir := dztypes.MissionDir(h.app.ServerDir, mission)

	folders := []wipeFolder{}
	var total int64
	for _, name := range h.wipeStorageFolders(missionDir) {
		dir := filepath.Join(missionDir, name)
		sz := dirSizeWalk(dir)
		_, perr := os.Stat(filepath.Join(dir, "players.db"))
		folders = append(folders, wipeFolder{Name: name, SizeBytes: sz,
			WorldBytes: dirSizeWalk(filepath.Join(dir, "data")), HasPlayers: perr == nil})
		total += sz
	}

	instanceID := ""
	if cfg, err := config.LoadServerCfg(filepath.Join(h.app.ServerDir, h.app.Cfg().ServerCfg)); err == nil {
		if v, ok := cfg.Get("instanceId"); ok {
			instanceID = v
		}
	}
	out := map[string]interface{}{
		"mission":       mission,
		"folders":       folders,
		"totalBytes":    total,
		"instanceId":    instanceID,
		"serverRunning": h.app.ServerIsRunning(),
	}
	if ch := h.stagedChange(); ch != nil {
		if ch.Wipe != "" {
			out["staged"] = ch.Wipe
		}
		if ch.Mission != "" || ch.Profile != "" {
			out["otherMap"] = true // the wipe follows the switch: the new map's world
		}
	}
	h.wipeTimes(out)
	writeJSON(w, out)
}

// wipeTimes adds the schedule to an answer: the next wipe, and for every entry
// the next moments it comes at (empty: never again).
func (h *handlers) wipeTimes(out map[string]interface{}) {
	if next, ok := h.app.Server.NextWipe(); ok {
		out["next"] = wipeMoment(next)
	}
	out["times"] = scheduleTimes(h.app.Cfg().ScheduledWipes)
}

// wipeAt is a moment for the panel: the instant, and what the clock of the
// server's computer reads then — the schedule is set in that time, wherever
// the panel is opened.
type wipeAt struct {
	At    int64  `json:"at"`
	Local string `json:"local"`
	Mode  string `json:"mode,omitempty"`
}

func wipeMoment(p server.WipePlan) wipeAt {
	return wipeAt{At: p.At.UnixMilli(), Local: p.At.Local().Format("2006-01-02T15:04"), Mode: p.Mode}
}

func scheduleTimes(list []config.ScheduledWipe) [][]wipeAt {
	out := make([][]wipeAt, 0, len(list))
	for _, e := range list {
		times := []wipeAt{}
		for _, at := range server.WipeTimes(e, time.Now(), 4) {
			times = append(times, wipeMoment(server.WipePlan{At: at}))
		}
		out = append(out, times)
	}
	return out
}

// wipeWhen answers POST /api/wipe/times {wipes: […]}: when the entries of a
// schedule that is being edited would come.
func (h *handlers) wipeWhen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Wipes []config.ScheduledWipe `json:"wipes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, map[string]interface{}{"times": scheduleTimes(req.Wipes)})
}

// checkWipeSchedule refuses an entry that makes no sense: it would sit in the
// list and never come, or take more than it says.
func checkWipeSchedule(list []config.ScheduledWipe) error {
	for i := range list {
		e := &list[i]
		e.Time, e.Date = strings.TrimSpace(e.Time), strings.TrimSpace(e.Date)
		if e.Mode != server.WipeAll && e.Mode != server.WipeWorld {
			return fmt.Errorf("scheduled wipe: unknown mode %q", e.Mode)
		}
		if _, err := time.Parse("15:04", e.Time); err != nil {
			return fmt.Errorf("scheduled wipe: %q is not a time (HH:MM)", e.Time)
		}
		if e.Weekday < 0 || e.Weekday > 6 {
			return fmt.Errorf("scheduled wipe: weekday %d", e.Weekday)
		}
		switch e.Repeat {
		case config.WipeWeekly:
		case config.WipeMonthly:
			if e.Week < 1 || e.Week > 5 {
				return fmt.Errorf("scheduled wipe: week %d of the month", e.Week)
			}
		case config.WipeMonthDay:
			if e.Day < 1 || e.Day > 31 {
				return fmt.Errorf("scheduled wipe: day %d of the month", e.Day)
			}
		case config.WipeOnce, config.WipeTwoWeeks:
			if _, err := time.Parse("2006-01-02", e.Date); err != nil {
				return fmt.Errorf("scheduled wipe: %q is not a date", e.Date)
			}
		default:
			return fmt.Errorf("scheduled wipe: unknown repetition %q", e.Repeat)
		}
	}
	return nil
}

// wipeApply answers POST /api/wipe {mode, when}. mode "world": only the world
// — bases, vehicles, tents, the economy's state (<storage>/data) — while the
// players keep their characters (players.db); "all": everything. With the
// server running "when" says which restart brings it: "restart" the next one,
// "countdown" one that starts counting down now, "now" one right away.
func (h *handlers) wipeApply(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Mode string `json:"mode"`
		When string `json:"when"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Mode != server.WipeWorld {
		req.Mode = server.WipeAll
	}
	if req.When != "" && h.app.ServerIsRunning() {
		if err := h.editStaged(func(ch *stagedChange) { ch.Wipe = req.Mode }); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h.app.Log.Printf("a wipe (%s) waits for the next restart", req.Mode)
		h.restartWhen(req.When, "wipe")
		writeJSON(w, map[string]interface{}{"status": "staged", "when": req.When})
		return
	}
	unlock, ok := h.acquireWrite(w)
	if !ok {
		return
	}
	defer unlock()
	res, err := h.wipeMission(req.Mode)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if ch := h.stagedChange(); ch != nil && ch.Wipe != "" {
		_ = h.editStaged(func(ch *stagedChange) { ch.Wipe = "" }) // that was it
	}
	if len(res.folders) == 0 {
		writeJSON(w, map[string]interface{}{"wiped": 0, "message": "no persistence to wipe"})
		return
	}
	writeJSON(w, map[string]interface{}{
		"wiped":     len(res.folders),
		"folders":   res.folders,
		"backupDir": res.dir,
		"world":     req.Mode == server.WipeWorld,
	})
}

// stageWipe keeps a wipe of the schedule for the next ApplyStaged.
func (h *handlers) stageWipe(mode string) error {
	if mode != server.WipeAll && mode != server.WipeWorld {
		return fmt.Errorf("unknown wipe %q", mode)
	}
	return h.editStaged(func(ch *stagedChange) {
		if ch.Wipe != server.WipeAll { // one chosen by hand may take more
			ch.Wipe = mode
		}
	})
}

func (h *handlers) stagedWipe() string {
	if ch := h.stagedChange(); ch != nil {
		return ch.Wipe
	}
	return ""
}

// wiped is what a wipe took: the storage folders, and where they are now.
type wiped struct {
	folders []string
	dir     string
}

// wipeMission wipes the active mission. The server is down and the caller
// holds the write lock.
func (h *handlers) wipeMission(mode string) (*wiped, error) {
	mission, err := h.missionTemplate()
	if err != nil {
		return nil, err
	}
	res, err := h.moveWorldAway(mission, mode, false)
	if err != nil {
		return nil, err
	}
	if len(res.folders) == 0 {
		h.app.Log.Printf("server wipe: %s has no saved world yet, nothing to do", mission)
		return res, nil
	}
	if mode == server.WipeWorld {
		h.app.Log.Printf("server wipe (world only, players kept): moved the data of %d storage folder(s) of %s to %s", len(res.folders), mission, res.dir)
	} else {
		h.app.Log.Printf("server wipe: moved %d storage folder(s) of %s to %s", len(res.folders), mission, res.dir)
	}
	h.app.Notify("wipe", mode+"\x1f"+h.missionWorldName(mission))
	h.trimWipes(h.app.Cfg().WipeKeep)
	return res, nil
}

// missionWorldName is the map of a mission as players know it.
func (h *handlers) missionWorldName(mission string) string {
	return worldFromTemplate(mission).Name
}

// moveWorldAway moves the saved world of a mission into a new folder of its
// own under wipes. Either all of it goes or nothing.
func (h *handlers) moveWorldAway(mission, mode string, aside bool) (*wiped, error) {
	world := mode == server.WipeWorld
	missionDir := dztypes.MissionDir(h.app.ServerDir, mission)
	var rel []string
	for _, name := range h.wipeStorageFolders(missionDir) {
		if world {
			if !dirExists(filepath.Join(missionDir, name, "data")) {
				continue
			}
			name = filepath.Join(name, "data")
		}
		rel = append(rel, name)
	}
	if len(rel) == 0 {
		return &wiped{}, nil
	}
	dir := h.newWipeDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if world {
		_ = os.WriteFile(filepath.Join(dir, worldWipeMarker), []byte("players.db kept in the mission\n"), 0o644)
	}
	if err := writeJSONFile(filepath.Join(dir, wipeNoteName), wipeNote{Mission: mission, Mode: mode, Aside: aside}); err != nil {
		h.app.Log.Printf("wipe: %v", err)
	}
	if err := moveAll(missionDir, dir, rel); err != nil {
		_ = os.RemoveAll(dir) // everything went back: only the notes are in it
		return nil, err
	}
	res := &wiped{dir: dir}
	for _, name := range rel {
		res.folders = append(res.folders, strings.Split(filepath.ToSlash(name), "/")[0])
	}
	return res, nil
}

// newWipeDir names the folder of a wipe that is made now. The names are times
// and tell the order: two within a second get different ones.
func (h *handlers) newWipeDir() string {
	const layout = "20060102-150405"
	at := time.Now()
	entries, _ := os.ReadDir(h.wipesDir())
	for _, e := range entries {
		ts, err := time.ParseInLocation(layout, e.Name(), time.Local)
		if err == nil && !ts.Before(at.Truncate(time.Second)) && ts.Sub(at) < time.Minute {
			at = ts.Add(time.Second)
		}
	}
	return filepath.Join(h.wipesDir(), at.Format(layout))
}

// moveAll moves folders (paths relative to both ends) from one place to
// another; when one cannot be moved, those before it go back.
func moveAll(from, to string, rel []string) error {
	for i, name := range rel {
		err := os.MkdirAll(filepath.Dir(filepath.Join(to, name)), 0o755)
		if err == nil {
			err = util.RenameWithin(app.WorldPatience, filepath.Join(from, name), filepath.Join(to, name))
		}
		if err != nil {
			for _, done := range rel[:i] {
				if berr := util.RenameWithin(app.WorldPatience, filepath.Join(to, done), filepath.Join(from, done)); berr != nil {
					return fmt.Errorf("move %s: %v — and %s could not be moved back from %s: %v", filepath.ToSlash(name), err, filepath.ToSlash(done), to, berr)
				}
			}
			return fmt.Errorf("move %s: %w", filepath.ToSlash(name), err)
		}
	}
	return nil
}

// trimWipes deletes the oldest wiped worlds, all but keep (0: none is
// deleted).
func (h *handlers) trimWipes(keep int) {
	if keep <= 0 {
		return
	}
	entries, _ := os.ReadDir(h.wipesDir())
	var names []string
	for _, e := range entries {
		if e.IsDir() && wipeDirRe.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for i := keep; i < len(names); i++ {
		if err := util.RemoveAll(filepath.Join(h.wipesDir(), names[i])); err != nil {
			h.app.Log.Printf("old wiped world %s: %v", names[i], err)
			continue
		}
		h.app.Log.Printf("old wiped world deleted: %s (the newest %d stay)", names[i], keep)
	}
}

// ---------------------------------------------------------------------------
// Undo a wipe.

type wipeSet struct {
	ID      string   `json:"id"`   // the timestamp folder name
	When    string   `json:"when"` // RFC3339, parsed from the folder name
	Folders []string `json:"folders"`
	Size    int64    `json:"size"`
	World   bool     `json:"world,omitempty"`   // a world-only wipe: the characters stayed
	Mission string   `json:"mission,omitempty"` // whose world it is; "": an older backup
	Map     string   `json:"map,omitempty"`
	Aside   bool     `json:"aside,omitempty"` // the world that made room for an older one
	// Replaces names folders the mission has again: the world players have been
	// building on since. It is set aside when this one is put back.
	Replaces []string `json:"replaces,omitempty"`
	// Gone: that mission is not in mpmissions any more.
	Gone bool `json:"gone,omitempty"`
}

// readWipeSet reads a backup folder; the paths of what it holds are relative
// to it and to the mission alike.
func (h *handlers) readWipeSet(id string) (set wipeSet, rel []string, err error) {
	dir := filepath.Join(h.wipesDir(), id)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return set, nil, err
	}
	set = wipeSet{ID: id, Folders: []string{}}
	if ts, err := time.ParseInLocation("20060102-150405", id, time.Local); err == nil {
		set.When = ts.Format(time.RFC3339)
	}
	_, werr := os.Stat(filepath.Join(dir, worldWipeMarker))
	set.World = werr == nil
	var note wipeNote
	if readJSONFile(filepath.Join(dir, wipeNoteName), &note) && note.Mission != "" {
		set.Mission, set.Aside = note.Mission, note.Aside
		set.Map = h.missionWorldName(note.Mission)
	}
	mission := set.Mission
	if mission == "" {
		mission, _ = h.missionTemplate() // not known: the active one, as ever
	}
	missionDir := ""
	if mission != "" {
		missionDir = dztypes.MissionDir(h.app.ServerDir, mission)
		set.Gone = !dirExists(missionDir)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if set.World {
			name = filepath.Join(name, "data") // only the world was taken; players.db stayed
		}
		rel = append(rel, name)
		set.Folders = append(set.Folders, filepath.ToSlash(name))
		if missionDir != "" && dirExists(filepath.Join(missionDir, name)) {
			set.Replaces = append(set.Replaces, filepath.ToSlash(name))
		}
	}
	return set, rel, nil
}

func (h *handlers) wipeList(w http.ResponseWriter, r *http.Request) {
	entries, _ := os.ReadDir(h.wipesDir())
	out := []wipeSet{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		set, _, err := h.readWipeSet(e.Name())
		if err != nil {
			continue
		}
		set.Size = dirSizeWalk(filepath.Join(h.wipesDir(), e.Name()))
		out = append(out, set)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	writeJSON(w, map[string]interface{}{"wipes": out, "dir": h.wipesDir()})
}

// wipeDelete deletes one wiped world for good.
func (h *handlers) wipeDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !wipeDirRe.MatchString(req.ID) {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	dir := filepath.Join(h.wipesDir(), req.ID)
	if !dirExists(dir) {
		http.Error(w, "no such wipe", http.StatusNotFound)
		return
	}
	h.app.WriteMu.Lock() // not while it is being put back
	err := util.RemoveAll(dir)
	h.app.WriteMu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h.app.Log.Printf("wiped world %s deleted", req.ID)
	writeJSON(w, map[string]string{"status": "ok"})
}

// wipeRestore puts a wiped world back into the mission it came from. What that
// mission has built since is set aside first, as a backup of its own.
func (h *handlers) wipeRestore(w http.ResponseWriter, r *http.Request) {
	unlock, ok := h.acquireWrite(w)
	if !ok {
		return
	}
	defer unlock()

	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.ID) == "" {
		http.Error(w, "id required", http.StatusBadRequest)
		return
	}
	// The id is a folder name we generated; refuse anything that could escape.
	if strings.ContainsAny(req.ID, `/\`) || strings.Contains(req.ID, "..") {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	src := filepath.Join(h.wipesDir(), req.ID)
	if !dirExists(src) {
		http.Error(w, "no such wipe", http.StatusNotFound)
		return
	}
	set, rel, err := h.readWipeSet(req.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	mission := set.Mission
	if mission == "" {
		if mission, err = h.missionTemplate(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	missionDir := dztypes.MissionDir(h.app.ServerDir, mission)
	if !dirExists(missionDir) {
		authError(w, http.StatusConflict, "wipe.undo.noMission", map[string]interface{}{"mission": mission})
		return
	}
	mode := server.WipeAll
	if set.World {
		mode = server.WipeWorld
	}
	aside := &wiped{}
	if len(set.Replaces) > 0 {
		if aside, err = h.moveWorldAway(mission, mode, true); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		h.app.Log.Printf("the world of %s as it was now is kept in %s", mission, aside.dir)
	}
	if err := moveAll(src, missionDir, rel); err != nil {
		if aside.dir != "" { // the present world comes back
			back, brel, berr := h.readWipeSet(filepath.Base(aside.dir))
			if berr == nil {
				berr = moveAll(aside.dir, missionDir, brel)
			}
			if berr != nil {
				h.app.Log.Printf("restore of wipe %s failed, and the present world is still in %s: %v", req.ID, aside.dir, berr)
			} else {
				_ = os.RemoveAll(filepath.Join(h.wipesDir(), back.ID))
			}
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Only the notes (and the empty storage folders of a world-only wipe) are
	// left; the folder would clutter the list.
	_ = os.RemoveAll(src)

	h.app.Log.Printf("wipe %s undone: restored %d storage folder(s) of %s", req.ID, len(rel), mission)
	writeJSON(w, map[string]interface{}{"restored": set.Folders, "count": len(rel), "aside": filepath.Base(aside.dir)})
}
