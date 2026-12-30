// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	steamA = "76561198000000001"
	steamB = "76561198000000002"
)

func call(t *testing.T, f http.HandlerFunc, method, body string, out interface{}) int {
	t.Helper()
	rec := httptest.NewRecorder()
	f(rec, httptest.NewRequest(method, "/", strings.NewReader(body)))
	if out != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatalf("%s: %v in %q", body, err, rec.Body.String())
		}
	}
	return rec.Code
}

func readString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Admins write the file by hand, on several lines and with whatever between
// the IDs.
func TestParsePriority(t *testing.T) {
	got := parsePriority("\ufeff" + steamA + ";" + steamB + ";\r\n" + steamA + " ; nonsense\n")
	if want := []string{steamA, steamB, "nonsense"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("parsePriority = %q, want %q", got, want)
	}
	if got := parsePriority(" \n;"); len(got) != 0 {
		t.Fatalf("an empty file has entries: %q", got)
	}
}

type priorityAnswer struct {
	Enabled bool `json:"enabled"`
	Later   bool `json:"later"`
	Entries []struct {
		ID, Note, Until, Name, Key string
		Left                       *int
		Bad, Banned                bool
	} `json:"entries"`
}

func TestPriorityListLivesInTheGamesFile(t *testing.T) {
	h, a := profileApp(t)
	path := filepath.Join(a.ServerDir, "priority.txt")
	if err := os.WriteFile(path, []byte(steamB+";typo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	day := time.Now().AddDate(0, 0, 10).Format("2006-01-02")
	var added struct{ Added bool }
	if code := call(t, h.priorityAdd, "POST", `{"target":"https://steamcommunity.com/profiles/`+steamA+`/","note":"Sponsor","until":"`+day+`"}`, &added); code != 200 || !added.Added {
		t.Fatalf("add: %d %+v", code, added)
	}
	if got, want := readString(t, path), steamB+";typo;"+steamA; got != want {
		t.Fatalf("priority.txt = %q, want %q", got, want)
	}
	// Whoever is on the list already is changed, not listed twice.
	if code := call(t, h.priorityAdd, "POST", `{"target":"`+steamA+`","note":"Helper","until":"`+day+`"}`, &added); code != 200 || added.Added {
		t.Fatalf("second add: %d %+v", code, added)
	}
	var l priorityAnswer
	call(t, h.priorityList, "GET", "", &l)
	if !l.Enabled || len(l.Entries) != 3 {
		t.Fatalf("list: %+v", l)
	}
	if e := l.Entries[1]; !e.Bad || e.ID != "typo" {
		t.Errorf("the entry the server skips is not marked: %+v", e)
	}
	if e := l.Entries[2]; e.Note != "Helper" || e.Until != day || e.Left == nil || *e.Left != 10 {
		t.Errorf("entry: %+v", e)
	}
	for _, id := range []string{"typo", steamA, steamB} {
		if code := call(t, h.priorityRemove, "POST", `{"id":"`+id+`"}`, nil); code != 200 {
			t.Fatalf("remove %s: %d", id, code)
		}
	}
	for _, p := range []string{path, h.priorityNotesPath()} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s is still there with nobody on the list", filepath.Base(p))
		}
	}
}

func TestPriorityRefusesWhatTheServerCannotUse(t *testing.T) {
	h, _ := profileApp(t)
	for _, tc := range []struct{ body, key string }{
		{`{"target":"Survivor"}`, "prio.err.id"},
		{`{"target":"` + dayzIDFromSteam64(steamA) + `"}`, "prio.err.id"}, // the game's own ID is of no use here
		{`{"target":"` + steamA + `","until":"2020-01-01"}`, "prio.err.until"},
		{`{"target":"` + steamA + `","until":"soon"}`, "prio.err.until"},
	} {
		var e struct{ Error string }
		if code := call(t, h.priorityAdd, "POST", tc.body, &e); code != 400 || e.Error != tc.key {
			t.Errorf("%s: %d %q, want 400 %q", tc.body, code, e.Error, tc.key)
		}
	}
	if got := h.loadPriority().ids; len(got) != 0 {
		t.Fatalf("refused entries were written: %q", got)
	}
}

// The panel knows a player by the ID of the admin log, which is made from the
// Steam ID and cannot be turned back: it can tell whether the two belong
// together.
func TestPriorityChecksWhoseSteamIDItIs(t *testing.T) {
	h, a := profileApp(t)
	key := dayzIDFromSteam64(steamA)
	put(t, filepath.Join(a.ServerDir, "profiles", "DayZServer_x64.ADM"), "AdminLog started on 2026-10-20 at 18:00:00\n"+
		"18:00:05 | Player \"Ivan\" (id="+key+" pos=<1000.0, 2000.0, 50.0>) is connected\n")
	h.playersDB().Ingest(h.profilesAbs())
	if p, ok := h.playersDB().Get(key); !ok || p.Name != "Ivan" {
		t.Fatalf("the player is not in the database: %+v", p)
	}
	var e struct{ Error string }
	if code := call(t, h.priorityAdd, "POST", `{"key":"`+key+`","target":"`+steamB+`"}`, &e); code != 409 || e.Error != "prio.err.other" {
		t.Fatalf("somebody else's Steam ID: %d %+v", code, e)
	}
	if code := call(t, h.priorityAdd, "POST", `{"key":"`+key+`","target":"`+steamA+`"}`, nil); code != 200 {
		t.Fatalf("their own Steam ID: %d", code)
	}
	var l priorityAnswer
	call(t, h.priorityList, "GET", "", &l)
	if len(l.Entries) != 1 || l.Entries[0].Name != "Ivan" || l.Entries[0].Key != key {
		t.Fatalf("the entry is not linked to the player: %+v", l.Entries)
	}
	if id, _, ok := h.priorityOf(dayzIDFromSteam64(steamA)); !ok || id != steamA {
		t.Fatalf("priorityOf = %q %v", id, ok)
	}
}

func TestPriorityEndsByItself(t *testing.T) {
	h, _ := profileApp(t)
	today := time.Now()
	last := today.Format("2006-01-02")
	call(t, h.priorityAdd, "POST", `{"target":"`+steamA+`","until":"`+last+`"}`, nil)
	call(t, h.priorityAdd, "POST", `{"target":"`+steamB+`"}`, nil)
	h.expirePriority(today)
	if got := h.loadPriority().ids; len(got) != 2 {
		t.Fatalf("taken off on the last day: %q", got)
	}
	h.expirePriority(today.AddDate(0, 0, 1))
	if got := h.loadPriority().ids; len(got) != 1 || got[0] != steamB {
		t.Fatalf("after the last day: %q", got)
	}
}

func TestServerListsSwitchedOffInTheConfig(t *testing.T) {
	h, a := profileApp(t)
	cfg := filepath.Join(a.ServerDir, "serverDZ.cfg")
	const rest = "hostname = \"Test\"; // my server\nmaxPlayers = 60;\n"
	put(t, cfg, "disablePrioritylist = 1;\ndisableBanlist = true;\n"+rest)
	var l priorityAnswer
	call(t, h.priorityList, "GET", "", &l)
	var b struct{ Ignored bool }
	call(t, h.bansList, "GET", "", &b)
	if l.Enabled || !b.Ignored {
		t.Fatalf("priority enabled %v, bans ignored %v; want false, true", l.Enabled, b.Ignored)
	}
	if code := call(t, h.priorityEnable, "POST", `{"on":true}`, nil); code != 200 || !h.priorityOn() {
		t.Fatalf("switch on: %d, on %v", code, h.priorityOn())
	}
	if code := call(t, h.bansEnable, "POST", `{"on":true}`, nil); code != 200 || h.cfgSwitchOn("disableBanlist") {
		t.Fatalf("bans on: %d", code)
	}
	for _, on := range []bool{true, false} {
		if code := call(t, h.whitelistEnable, "POST", fmt.Sprintf(`{"on":%v}`, on), nil); code != 200 || h.whitelistEnabled() != on {
			t.Fatalf("whitelist %v: %d", on, code)
		}
	}
	if got := readString(t, cfg); !strings.Contains(got, rest) {
		t.Fatalf("the rest of serverDZ.cfg changed:\n%s", got)
	}
}

func TestSteamProfileLinks(t *testing.T) {
	var asked string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Path
		if r.URL.Path == "/id/gabelogannewell/" {
			_, _ = w.Write([]byte(`<?xml version="1.0"?><profile><steamID64>` + steamA + `</steamID64></profile>`))
			return
		}
		_, _ = w.Write([]byte(`<?xml version="1.0"?><response><error>The specified profile could not be found.</error></response>`))
	}))
	defer srv.Close()
	old := steamVanityURL
	steamVanityURL = srv.URL + "/id/%s/"
	defer func() { steamVanityURL = old }()

	for in, want := range map[string]string{
		" " + steamA + " ": steamA,
		"https://steamcommunity.com/profiles/" + steamB + "/inventory": steamB,
		"steamcommunity.com/id/gabelogannewell/":                       steamA,
		"Survivor":                                                     "Survivor",
	} {
		if got, err := steam64Of(context.Background(), in); err != nil || got != want {
			t.Errorf("steam64Of(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := steam64Of(context.Background(), "https://steamcommunity.com/id/nobody"); err != errNoProfile {
		t.Errorf("an unknown profile: %v (asked %s)", err, asked)
	}
	// The same link works for a ban.
	h, _ := profileApp(t)
	var e struct{ Error string }
	if code := call(t, h.priorityAdd, "POST", `{"target":"https://steamcommunity.com/id/nobody"}`, &e); code != 400 || e.Error != "steam.err.noProfile" {
		t.Errorf("add an unknown profile: %d %q", code, e.Error)
	}
}
