// Copyright (c) 2026 Aristarh Ucolov.
//
// Holidays (internal/season): which ones the admin has switched on or put on
// days of the year, and the mission's files brought in line with that — when
// the page changes it, right before every start, and now and then while the
// server is down, for a server the panel does not start itself.
//
// .dayz-manager/seasons.json remembers, for every mission, what the holidays
// changed and what it was before.
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/season"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// seasonState is seasons.json.
type seasonState struct {
	Missions map[string]*seasonMission `json:"missions"`
	// Clean: an older copy was put over the files since; one made during a
	// holiday brings its values in again.
	Clean bool `json:"clean,omitempty"`
	// Live are the holidays the server found in its files when it last started.
	Live []string `json:"live,omitempty"`

	unread error // the file is there and could not be read: it is left alone
}

type seasonMission struct {
	On []string `json:"on,omitempty"` // the holidays the files hold
	season.Record
}

// seasonMu guards seasons.json of all servers: it is touched rarely.
var seasonMu sync.Mutex

func (h *handlers) seasonsPath() string { return filepath.Join(h.app.ManagerDir, "seasons.json") }

func (h *handlers) seasonState() *seasonState {
	st := &seasonState{}
	st.unread = util.LoadJSON(h.seasonsPath(), st, h.app.Log.Printf)
	if st.Missions == nil {
		st.Missions = map[string]*seasonMission{}
	}
	return st
}

func (h *handlers) saveSeasonState(st *seasonState) error {
	if st.unread != nil {
		return st.unread
	}
	for k, m := range st.Missions {
		if len(m.Changes) == 0 && len(m.Ended) == 0 && len(m.On) == 0 {
			delete(st.Missions, k)
		}
	}
	if len(st.Missions) == 0 && !st.Clean && len(st.Live) == 0 {
		if err := util.Remove(h.seasonsPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return writeJSONFile(h.seasonsPath(), st)
}

// checkSeasons refuses holidays the panel does not know and days that are none.
func checkSeasons(list []config.SeasonPlan) error {
	seen := map[string]bool{}
	for _, p := range list {
		s := season.Find(p.ID)
		if s == nil || seen[p.ID] {
			return fmt.Errorf("unknown holiday %q", p.ID)
		}
		seen[p.ID] = true
		switch p.Mode {
		case "", "on":
		case "days":
			if !season.ValidDay(p.From) || !season.ValidDay(p.To) {
				return fmt.Errorf("holiday %s: the days it begins and ends on are missing", p.ID)
			}
		default:
			return fmt.Errorf("holiday %s: unknown mode %q", p.ID, p.Mode)
		}
		if p.Amount < 0 || p.Amount > 1000 {
			return fmt.Errorf("holiday %s: amount %d%%", p.ID, p.Amount)
		}
	}
	return nil
}

func seasonOn(p config.SeasonPlan, now time.Time) bool {
	return p.Mode == "on" || (p.Mode == "days" && season.InDays(now, p.From, p.To))
}

// seasonsOn are the holidays that should be in the files now.
func (h *handlers) seasonsOn(now time.Time) []config.SeasonPlan {
	var out []config.SeasonPlan
	for _, p := range h.app.Cfg().Seasons {
		if seasonOn(p, now) && season.Find(p.ID) != nil {
			out = append(out, p)
		}
	}
	return out
}

func seasonIDs(list []config.SeasonPlan) []string {
	out := []string{}
	for _, p := range list {
		out = append(out, p.ID)
	}
	sort.Strings(out)
	return out
}

func openSeason(dir string) (*season.Mission, error) {
	rel := func(kind string) []string {
		var out []string
		for _, f := range missionEcoFiles(dir, kind) {
			out = append(out, f.Rel)
		}
		return out
	}
	return season.Open(dir, rel("events"), rel("types"))
}

// syncSeasons brings the active mission in line with the holidays. The caller
// holds the write lock. It returns how many values changed.
func (h *handlers) syncSeasons() (int, error) {
	tpl, err := h.missionTemplate()
	if err != nil || tpl == "" {
		return 0, err
	}
	plans := h.seasonsOn(time.Now())
	seasonMu.Lock()
	defer seasonMu.Unlock()
	st := h.seasonState()
	if st.unread != nil {
		return 0, st.unread
	}
	key := strings.ToLower(tpl)
	ms := st.Missions[key]
	if ms == nil {
		ms = &seasonMission{}
	}
	if len(plans) == 0 && len(ms.Changes) == 0 && len(ms.On) == 0 && !(st.Clean && len(ms.Ended) > 0) {
		if st.Clean {
			st.Clean = false
			return 0, h.saveSeasonState(st)
		}
		return 0, nil // no holiday, and none to take away
	}
	dir := dztypes.MissionDir(h.app.ServerDir, tpl)
	m, err := openSeason(dir)
	if err != nil {
		return 0, err
	}
	before, err := m.Before(&ms.Record)
	if err != nil {
		return 0, err
	}
	var want season.Wanted
	for _, p := range plans {
		want.Add(before.Plan(season.Find(p.ID), p.Amount), p.Off)
	}
	had := append([]season.Change(nil), ms.Changes...)
	n, err := m.Sync(&ms.Record, want.List(), st.Clean)
	if err != nil {
		return 0, err
	}
	on := seasonIDs(plans)
	was := strings.Join(ms.On, ",")
	ms.On, st.Clean = on, false
	if n == 0 && strings.Join(on, ",") == was && len(had) == len(ms.Changes) {
		return 0, nil
	}
	// What the values were is written down before a file changes, and what was
	// put back is forgotten only after the files are written.
	final := ms.Record
	ms.Record = season.Record{Changes: season.Union(had, final.Changes), Ended: final.Ended}
	st.Missions[key] = ms
	if err := h.saveSeasonState(st); err != nil {
		return 0, err
	}
	files, err := m.Save()
	if err != nil {
		return 0, err
	}
	ms.Record = final
	st.Missions[key] = ms
	if err := h.saveSeasonState(st); err != nil {
		return 0, err
	}
	what := strings.Join(on, ", ")
	if what == "" {
		what = "none"
	}
	h.app.Log.Printf("holidays: %s; %d values changed in %s", what, n, strings.Join(files, ", "))
	return n, nil
}

// seasonsBeforeLaunch: the server is about to read its files.
func (h *handlers) seasonsBeforeLaunch() {
	if _, err := h.syncSeasons(); err != nil {
		h.app.Log.Printf("holidays: %v", err)
	}
	tpl, _ := h.missionTemplate()
	seasonMu.Lock()
	defer seasonMu.Unlock()
	st := h.seasonState()
	var on []string
	if ms := st.Missions[strings.ToLower(tpl)]; ms != nil {
		on = ms.On
	}
	if strings.Join(on, ",") == strings.Join(st.Live, ",") {
		return
	}
	st.Live = on
	if err := h.saveSeasonState(st); err != nil {
		h.app.Log.Printf("holidays: %v", err)
	}
}

// filesReplaced notes that an older copy went over the live files: a profile,
// a backup, one file of the History page, the loot amounts before a boost.
func (h *handlers) filesReplaced() {
	seasonMu.Lock()
	defer seasonMu.Unlock()
	st := h.seasonState()
	if len(st.Missions) == 0 || st.Clean {
		return
	}
	st.Clean = true
	if err := h.saveSeasonState(st); err != nil {
		h.app.Log.Printf("holidays: %v", err)
	}
}

// seasonsFrom takes over what the holidays had changed in a mission that has
// just been copied — file is the seasons.json it came with — so that the copy
// can give it back when they are over.
func (h *handlers) seasonsFrom(file, mission, name string) {
	seasonMu.Lock()
	defer seasonMu.Unlock()
	var from seasonState
	readJSONFile(file, &from)
	st := h.seasonState()
	key := strings.ToLower(name)
	ms := from.Missions[strings.ToLower(mission)]
	if ms == nil && st.Missions[key] == nil {
		return
	}
	delete(st.Missions, key) // of an earlier mission of this name
	if ms != nil {
		st.Missions[key] = ms
	}
	if err := h.saveSeasonState(st); err != nil {
		h.app.Log.Printf("holidays: %v", err)
	}
}

// seasonLoop looks twice an hour whether a holiday has come or gone while the
// server was down; a running one gets it in its next restart.
func (h *handlers) seasonLoop(ctx context.Context) {
	tick := time.NewTicker(30 * time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if h.app.ServerIsRunning() || len(h.app.Cfg().Seasons) == 0 {
			continue
		}
		h.app.WriteMu.Lock()
		if !h.app.ServerIsRunning() {
			if _, err := h.syncSeasons(); err != nil {
				h.app.Log.Printf("holidays: %v", err)
			}
		}
		h.app.WriteMu.Unlock()
	}
}

// ------------------------------------------------------------------ the page

type seasonOut struct {
	config.SeasonPlan
	UsualFrom string `json:"usualFrom"`
	UsualTo   string `json:"usualTo"`
	// Wanted: it should be on now. On: it is in the files. Live: the running
	// server has it.
	Wanted bool `json:"wanted"`
	On     bool `json:"on"`
	Live   bool `json:"live"`
	// When its days begin next and, while they last, when they end.
	Begins string            `json:"begins,omitempty"`
	Ends   string            `json:"ends,omitempty"`
	Parts  []season.PartPlan `json:"parts"`
}

func (h *handlers) seasonsInfo() (map[string]interface{}, error) {
	tpl, err := h.missionTemplate()
	if err != nil {
		return nil, err
	}
	dir := dztypes.MissionDir(h.app.ServerDir, tpl)
	seasonMu.Lock()
	st := h.seasonState()
	seasonMu.Unlock()
	running := h.app.ServerIsRunning()
	ms := st.Missions[strings.ToLower(tpl)]
	if ms == nil {
		ms = &seasonMission{}
	}
	m, err := openSeason(dir)
	if err != nil {
		return nil, err
	}
	if m, err = m.Before(&ms.Record); err != nil {
		return nil, err
	}
	now := time.Now()
	saved := map[string]config.SeasonPlan{}
	for _, p := range h.app.Cfg().Seasons {
		saved[p.ID] = p
	}
	list := make([]seasonOut, 0, len(season.All))
	for i := range season.All {
		s := &season.All[i]
		p, ok := saved[s.ID]
		if !ok {
			p = config.SeasonPlan{ID: s.ID}
		}
		if p.From == "" || p.To == "" {
			p.From, p.To = s.From, s.To
		}
		if p.Off == nil {
			p.Off = []string{}
		}
		o := seasonOut{SeasonPlan: p, UsualFrom: s.From, UsualTo: s.To, Wanted: seasonOn(p, now), On: contains(ms.On, s.ID),
			Live: running && contains(st.Live, s.ID), Parts: m.Plan(s, p.Amount)}
		if season.InDays(now, p.From, p.To) {
			o.Ends = season.NextDay(now, p.To).Format("2006-01-02")
		} else if d := season.NextDay(now, p.From); !d.IsZero() {
			o.Begins = d.Format("2006-01-02")
		}
		list = append(list, o)
	}
	return map[string]interface{}{
		"mission": tpl,
		"map":     worldFromTemplate(tpl).Name,
		"seasons": list,
		"files":   ms.Files(),
		"changes": len(ms.Changes),
		"today":   now.Format("2006-01-02"),
		"running": running,
	}, nil
}

// seasonNow names the holiday whose usual days are running and which the admin
// has not set up, for the hint on the Dashboard. It reads no mission files.
func (h *handlers) seasonNow(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	known := map[string]bool{}
	for _, p := range h.app.Cfg().Seasons {
		known[p.ID] = true
	}
	out := map[string]string{}
	for _, s := range season.All {
		if !known[s.ID] && season.InDays(now, s.From, s.To) {
			out["id"], out["until"] = s.ID, season.NextDay(now, s.To).Format("2006-01-02")
			break
		}
	}
	writeJSON(w, out)
}

// seasons shows the holidays (GET) and changes the plan of one (POST).
func (h *handlers) seasons(w http.ResponseWriter, r *http.Request) {
	changed := -1
	if r.Method == http.MethodPost {
		var p config.SeasonPlan
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s := season.Find(p.ID)
		if s == nil {
			http.Error(w, "unknown holiday", http.StatusBadRequest)
			return
		}
		if p.From == s.From && p.To == s.To {
			p.From, p.To = "", "" // its usual days, also if a later version knows better ones
			if p.Mode == "days" {
				p.From, p.To = s.From, s.To
			}
		}
		if p.Amount == season.AmountNormal {
			p.Amount = 0
		}
		if err := checkSeasons([]config.SeasonPlan{p}); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := h.app.MutateConfig(func(c *config.Manager) error {
			kept := make([]config.SeasonPlan, 0, len(c.Seasons)+1)
			for _, o := range c.Seasons {
				if o.ID != p.ID {
					kept = append(kept, o)
				}
			}
			if p.Mode != "" || p.From != "" || p.Amount != 0 || len(p.Off) > 0 {
				kept = append(kept, p)
			}
			c.Seasons = kept
			return nil
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Files may not change under a running server when the admin has
		// locked them: the next start does it.
		if !(h.app.Cfg().LockWhileRunning && h.app.ServerIsRunning()) {
			unlock, ok := h.acquireEdit(w)
			if !ok {
				return
			}
			n, err := h.syncSeasons()
			unlock()
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			changed = n
		}
	}
	out, err := h.seasonsInfo()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if changed >= 0 {
		out["changed"] = changed
	}
	writeJSON(w, out)
}
