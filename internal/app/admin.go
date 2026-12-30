// Copyright (c) 2026 Aristarh Ucolov.
//
// The Admin panel's link with the running game. The panel's server-side mod
// (tweaks.go) carries two scripts for it (scripts/DZM_Panel*.c); the panel and
// the scripts talk through files in <profiles>/DZM/admin: settings.json,
// cmd_<n>.json (a command), result.log (its answer), live.json (players,
// vehicles, time, weather), inv_<n>.json (what a player carries) and
// events.log (what admins typed in the game chat). Players download nothing.
package app

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/i18n"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// PanelAdminScript is the 4_World script, PanelMissionScript the 5_Mission one.
//
//go:embed scripts/DZM_PanelAdmin.c
var PanelAdminScript string

//go:embed scripts/DZM_PanelMission.c
var PanelMissionScript string

// AdminFiles is the folder the panel and the game talk through.
func (a *App) AdminFiles() string { return filepath.Join(a.ArenaFiles(), "admin") }

func adminScriptsWanted(cfg *config.Manager) bool { return cfg.Admin != nil && cfg.Admin.Enabled }

var reSteam64 = regexp.MustCompile(`^7656119\d{10}$`)

// NormalizeAdmin checks the settings from the page.
func NormalizeAdmin(ad *config.AdminPanel) error {
	if len(ad.Admins) > 100 {
		return errors.New("at most 100 admins")
	}
	seen := map[string]bool{}
	out := []config.AdminUser{}
	for _, u := range ad.Admins {
		u.ID = strings.TrimSpace(u.ID)
		if !reSteam64.MatchString(u.ID) {
			return fmt.Errorf("%q is not a Steam64 ID", u.ID)
		}
		if seen[u.ID] {
			continue
		}
		seen[u.ID] = true
		u.Name = cleanLine(u.Name, 64)
		out = append(out, u)
	}
	ad.Admins = out
	return nil
}

// cleanLine drops control characters and cuts a text to max characters.
func cleanLine(s string, max int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

// AdminKit is a player loadout an admin can hand out.
type AdminKit struct {
	Name string `json:"name"`
	File string `json:"file"`
}

// AdminKits are the mission's readable player loadouts, the ones listed in
// cfggameplay.json first.
func (a *App) AdminKits() []AdminKit {
	out := []AdminKit{}
	sc, err := config.LoadServerCfg(filepath.Join(a.ServerDir, a.Cfg().ServerCfg))
	if err != nil || sc.MissionTemplate() == "" {
		return out
	}
	dir := dztypes.MissionDir(a.ServerDir, sc.MissionTemplate())
	reg, _ := dztypes.RegisteredGearFiles(filepath.Join(dir, "cfggameplay.json"))
	for _, f := range append(reg, dztypes.FindGearPresetFiles(dir)...) {
		dup := false
		for _, k := range out {
			dup = dup || dztypes.SameGearPath(k.File, f)
		}
		p, err := dztypes.LoadGearPreset(filepath.Join(dir, filepath.FromSlash(f)))
		if dup || err != nil {
			continue
		}
		name := cleanLine(p.Name, 64)
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
		}
		out = append(out, AdminKit{Name: name, File: filepath.ToSlash(f)})
	}
	return out
}

// adminTexts are what players and admins read in the game, in the panel's
// language (keys of DZM_AdminTexts).
func adminTexts(lang string) map[string]interface{} {
	t := func(k string) string {
		if s := i18n.Text(lang, "adm.msg."+k); s != "" {
			return s
		}
		return i18n.Text("en", "adm.msg."+k)
	}
	out := map[string]interface{}{}
	for _, k := range []string{"title", "done", "healed", "moved", "given", "frozen", "unfrozen", "godOn", "godOff",
		"noPlayer", "manyPlayers", "badClass", "dead", "failed", "noCar", "usage", "online"} {
		out[k] = t(k)
	}
	out["help"] = []string{
		"/players  /heal [" + t("wName") + "]  /god  /repair  /back  /free",
		"/kill /strip /freeze /bring <" + t("wName") + ">",
		"/tp <" + t("wName") + "> | <x> <z>",
		"/give <class> [n] [" + t("wName") + "]  /kit <" + t("wKit") + ">",
		"/car <class>  /fix  /fuel  /flip",
		"/time 14:30  /weather clear|cloudy|fog|rain|storm|snow|auto",
		"/say <" + t("wText") + ">",
	}
	return out
}

// WriteAdminFiles writes the scripts' settings; the running game reads them
// again on the command "reload".
func (a *App) WriteAdminFiles() error {
	cfg := a.Cfg()
	dir := a.AdminFiles()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ad := config.AdminPanel{}
	if cfg.Admin != nil {
		ad = *cfg.Admin
	}
	users := []map[string]string{}
	for _, u := range ad.Admins {
		users = append(users, map[string]string{"id": u.ID, "name": u.Name})
	}
	data, err := modJSON(map[string]interface{}{"enabled": ad.Enabled, "chat": ad.Chat, "tell": !ad.Quiet,
		"admins": users, "kits": a.AdminKits(), "texts": adminTexts(cfg.Language)})
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, "settings.json"), data)
}

// AdminCmd is one command for the game (DZM_Cmd): every field is always
// written, the scripts have no defaults of their own.
type AdminCmd struct {
	ID   int      `json:"id"`
	Op   string   `json:"op"`
	UID  string   `json:"uid"`
	UID2 string   `json:"uid2"`
	X    float64  `json:"x"`
	Y    float64  `json:"y"`
	Z    float64  `json:"z"`
	A    float64  `json:"a"`
	B    float64  `json:"b"`
	N    int      `json:"n"`
	Lo   int      `json:"lo"`
	Hi   int      `json:"hi"`
	S    string   `json:"s"`
	S2   string   `json:"s2"`
	List []string `json:"list"`
}

// AdminReply is the game's answer to a command. Code is "" when it was done,
// "noanswer" when the game did not take it, "lost" when it took it and said
// nothing.
type AdminReply struct {
	ID     int    `json:"id"`
	UID    string `json:"uid,omitempty"`
	OK     bool   `json:"ok"`
	Code   string `json:"code,omitempty"`
	Detail string `json:"detail,omitempty"`
}

var adminNumbers struct {
	sync.Mutex
	last int
}

// adminNumber gives commands growing numbers that go on after a restart of
// the panel: seconds since 2024, at least one more than the last.
func adminNumber() int {
	adminNumbers.Lock()
	defer adminNumbers.Unlock()
	n := int(time.Now().Unix() - 1704067200)
	if n <= adminNumbers.last {
		n = adminNumbers.last + 1
	}
	adminNumbers.last = n
	return n
}

// AdminWait is how long a command may take: the scripts look every half a
// second, a busy server a little later.
var AdminWait = 8 * time.Second

// AdminSend hands commands to the game and waits for the answers, in order.
// A command the game never took is taken back.
func (a *App) AdminSend(ctx context.Context, cmds []AdminCmd) ([]AdminReply, error) {
	dir := a.AdminFiles()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	logPath := filepath.Join(dir, "result.log")
	var from int64
	if st, err := os.Stat(logPath); err == nil {
		from = st.Size()
	}
	replies := make([]AdminReply, len(cmds))
	open := map[int]int{} // command number → place in replies
	name := func(id int) string { return filepath.Join(dir, fmt.Sprintf("cmd_%010d.json", id)) }
	for i := range cmds {
		c := &cmds[i]
		c.ID = adminNumber()
		if c.List == nil {
			c.List = []string{}
		}
		replies[i] = AdminReply{ID: c.ID, UID: c.UID, Code: "noanswer"}
		data, err := modJSON(c)
		if err == nil {
			err = writeFileAtomic(name(c.ID), data)
		}
		if err != nil {
			for id := range open {
				_ = os.Remove(name(id))
			}
			return nil, err
		}
		open[c.ID] = i
	}
	deadline := time.Now().Add(AdminWait)
	size := from
	for len(open) > 0 && time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			deadline = time.Now()
			continue
		case <-time.After(100 * time.Millisecond):
		}
		// Looked at by size first: the file is opened only when a line came.
		st, err := os.Stat(logPath)
		if err != nil || st.Size() == size {
			continue
		}
		if st.Size() < size {
			from = 0 // the server started again
		}
		data, err := readFrom(logPath, from)
		if err != nil {
			continue
		}
		size = st.Size()
		for _, line := range strings.Split(string(data), "\n") {
			f := strings.Split(strings.TrimRight(line, "\r"), "\t")
			if len(f) < 4 {
				continue
			}
			id, _ := strconv.Atoi(f[0])
			i, ok := open[id]
			if !ok {
				continue
			}
			replies[i].OK, replies[i].Code, replies[i].Detail = f[1] == "ok", f[2], f[3]
			delete(open, id)
		}
	}
	for id, i := range open {
		if os.Remove(name(id)) != nil {
			replies[i].Code = "lost"
		}
	}
	return replies, nil
}

func readFrom(path string, from int64) ([]byte, error) {
	f, err := util.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(f, 4<<20))
}

// AdminLive is the game's live.json (DZM_Live); shares are 0–1.
type AdminLive struct {
	Ver      int           `json:"ver"`
	Seq      int           `json:"seq"`
	Enabled  bool          `json:"enabled"`
	FPS      int           `json:"fps"`
	Up       int           `json:"up"`
	Year     int           `json:"year"`
	Month    int           `json:"month"`
	Day      int           `json:"day"`
	Hour     int           `json:"hour"`
	Minute   int           `json:"minute"`
	Overcast float64       `json:"overcast"`
	Fog      float64       `json:"fog"`
	Rain     float64       `json:"rain"`
	Snow     float64       `json:"snow"`
	Wind     float64       `json:"wind"`
	Held     modBool       `json:"held"`
	Players  []AdminPlayer `json:"players"`
	Cars     []AdminCar    `json:"cars"`
}

// modBool reads a bool the game may write as 0/1.
type modBool bool

func (b *modBool) UnmarshalJSON(d []byte) error {
	s := string(bytes.TrimSpace(d))
	*b = s == "1" || s == "true"
	return nil
}

type AdminPlayer struct {
	ID     string  `json:"id"`
	SID    string  `json:"sid"`
	Name   string  `json:"name"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Z      float64 `json:"z"`
	Dir    float64 `json:"dir"`
	Alive  modBool `json:"alive"`
	HP     float64 `json:"hp"`
	Blood  float64 `json:"blood"`
	Shock  float64 `json:"shock"`
	Water  float64 `json:"water"`
	Food   float64 `json:"food"`
	Heat   float64 `json:"heat"`
	Bleed  int     `json:"bleed"`
	Unc    modBool `json:"unc"`
	Tied   modBool `json:"tied"`
	Legs   modBool `json:"legs"`
	God    modBool `json:"god"`
	Frozen modBool `json:"frozen"`
	Admin  modBool `json:"admin"`
	Hands  string  `json:"hands"`
	Car    string  `json:"car"`
	CarLo  int     `json:"carLo"`
	CarHi  int     `json:"carHi"`
	Driver modBool `json:"driver"`
	Ping   int     `json:"ping"`
}

type AdminCar struct {
	Lo      int     `json:"lo"`
	Hi      int     `json:"hi"`
	Type    string  `json:"type"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Z       float64 `json:"z"`
	Dir     float64 `json:"dir"`
	HP      float64 `json:"hp"`
	Fuel    float64 `json:"fuel"`
	Crew    int     `json:"crew"`
	On      modBool `json:"on"`
	Flipped modBool `json:"flipped"`
}

// ReadAdminLive reads what the game wrote last and how old it is. The game
// may be writing it right now: a half-written file is read again.
func (a *App) ReadAdminLive() (*AdminLive, time.Duration, error) {
	path := filepath.Join(a.AdminFiles(), "live.json")
	var err error
	for try := 0; try < 4; try++ {
		if try > 0 {
			time.Sleep(40 * time.Millisecond)
		}
		var st os.FileInfo
		if st, err = os.Stat(path); err != nil {
			return nil, 0, err
		}
		var data []byte
		if data, err = util.ReadFile(path); err != nil {
			continue
		}
		lv := &AdminLive{}
		if err = json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), lv); err == nil {
			if lv.Players == nil {
				lv.Players = []AdminPlayer{}
			}
			if lv.Cars == nil {
				lv.Cars = []AdminCar{}
			}
			return lv, time.Since(st.ModTime()), nil
		}
	}
	return nil, 0, err
}

// AdminFresh is how old live.json may be while the game answers: it is
// written every 20 seconds when nobody looks.
const AdminFresh = 45 * time.Second

// AdminLinked reports whether the running server has the scripts.
func (a *App) AdminLinked() bool {
	if !a.ServerIsRunning() {
		return false
	}
	st, err := os.Stat(filepath.Join(a.AdminFiles(), "live.json"))
	return err == nil && time.Since(st.ModTime()) < AdminFresh
}
