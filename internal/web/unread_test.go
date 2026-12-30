// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// unreadable puts a folder where a file belongs: something that is there and
// cannot be read, on any system and for any account.
func unreadable(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// A login file that is broken, or that belongs to the account the manager ran
// under before, never opens the panel to everyone.
func TestLoginStaysWhenItsFileCannotBeRead(t *testing.T) {
	quiet := log.New(io.Discard, "", 0)
	dir := t.TempDir()
	if newAuthManager(dir, quiet).enabled() {
		t.Error("a login without a file")
	}
	path := filepath.Join(dir, "auth.json")
	for _, broken := range []string{`{"enabled":true,"user":"adm`, strings.Repeat("\x00", 60)} {
		if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		if !newAuthManager(dir, quiet).enabled() {
			t.Errorf("%.20q opened the panel", broken)
		}
	}
	unreadable(t, path)
	if m := newAuthManager(dir, quiet); !m.enabled() {
		t.Error("an unreadable login file opened the panel")
	}
	if !LoginConfigured(dir) {
		t.Error("LoginConfigured: no")
	}
}

// What cannot be read is not taken for an empty list and written over.
func TestListsThatCannotBeReadAreLeftAlone(t *testing.T) {
	h, a := profileApp(t)
	ban := `{"target":"` + steamA + `","minutes":60}`

	unreadable(t, h.banStorePath())
	if code := call(t, h.bansAdd, "POST", ban, nil); code != 500 {
		t.Errorf("a ban the panel cannot note: %d", code)
	}
	if _, err := os.Stat(h.dayzBanPath()); !os.IsNotExist(err) {
		t.Error("it is in ban.txt all the same, and would never end")
	}
	// A broken one is kept, and the ban goes on record.
	if err := os.Remove(h.banStorePath()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.banStorePath(), []byte(`{"records":[{`), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := call(t, h.bansAdd, "POST", ban, nil); code != 200 {
		t.Errorf("a ban over a broken list: %d", code)
	}
	if kept, _ := filepath.Glob(h.banStorePath() + ".corrupt-*"); len(kept) != 1 || len(h.loadBanFile().Records) != 1 {
		t.Errorf("kept %v, records %+v", kept, h.loadBanFile().Records)
	}

	unreadable(t, h.bansPath())
	if err := h.addBEBan("0123456789abcdef0123456789abcdef", 0, "x"); err == nil {
		t.Error("BattlEye's bans were written over")
	}

	add := `{"target":"` + steamA + `","note":"Sponsor"}`
	unreadable(t, h.priorityPath())
	if code := call(t, h.priorityAdd, "POST", add, nil); code != 500 {
		t.Errorf("priority.txt: %d", code)
	}
	if code := call(t, h.priorityRemove, "POST", `{"id":"`+steamA+`"}`, nil); code != 500 {
		t.Errorf("priority.txt, removing: %d", code)
	}
	if err := os.Remove(h.priorityPath()); err != nil {
		t.Fatal(err)
	}
	unreadable(t, h.priorityNotesPath())
	if code := call(t, h.priorityAdd, "POST", add, nil); code != 500 {
		t.Errorf("priority.json: %d", code)
	}
	if _, err := os.Stat(h.priorityPath()); !os.IsNotExist(err) {
		t.Error("the list was written without its notes")
	}

	unreadable(t, h.markersFile())
	if code := call(t, h.mapMarkersEdit, "POST", `{"op":"add","marker":{"label":"Base","x":1,"z":2}}`, nil); code != 500 {
		t.Errorf("map-markers.json: %d", code)
	}

	unreadable(t, h.seasonsPath())
	if _, err := h.syncSeasons(); err == nil {
		t.Error("the holidays went on without knowing what they had changed")
	}
	for _, p := range []string{h.bansPath(), h.priorityNotesPath(), h.markersFile(), h.seasonsPath()} {
		if st, err := os.Stat(p); err != nil || !st.IsDir() {
			t.Errorf("%s was replaced (%v)", filepath.Base(p), err)
		}
	}
	_ = a
}
