// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"dayzmanager/internal/config"
	"dayzmanager/internal/mods"
)

func TestWorkshopIDs(t *testing.T) {
	got := workshopIDs("https://steamcommunity.com/sharedfiles/filedetails/?id=1559212036\n" +
		"https://steamcommunity.com/workshop/filedetails/?l=russian&id=2116151222, 1559212036; 1828439124\nnot a link 12")
	want := []string{"1559212036", "2116151222", "1828439124"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// The Steam client's "Copy page URL" and an item's changelog page.
	got = workshopIDs("steam://url/CommunityFilePage/1564026768\nhttps://steamcommunity.com/sharedfiles/filedetails/changelog/2545327648")
	if !reflect.DeepEqual(got, []string{"1564026768", "2545327648"}) {
		t.Fatalf("got %v", got)
	}
}

// writeWorkshopItem lays out one SteamCMD download.
func writeWorkshopItem(t *testing.T, content, id, meta string) {
	t.Helper()
	for _, f := range []struct{ p, data string }{{"meta.cpp", meta}, {"addons/a.pbo", id}} {
		p := filepath.Join(content, id, filepath.FromSlash(f.p))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f.data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// An update goes into the folder the server already has for that Workshop
// id (here @CF from the DayZ Launcher), not into a second copy named after
// meta.cpp that nothing loads; and it never overwrites a different mod that
// happens to have the same name.
func TestWorkshopUpdateKeepsServerFolder(t *testing.T) {
	h, a := profileApp(t)
	content := filepath.Join(t.TempDir(), "221100")
	writeWorkshopItem(t, content, "1559212036", "protocol = 1;\npublishedid = 1559212036;\nname = \"Community Framework\";\n")
	old := filepath.Join(a.ServerDir, "@CF")
	os.MkdirAll(filepath.Join(old, "addons"), 0o755)
	os.WriteFile(filepath.Join(old, "meta.cpp"), []byte("publishedid = 1559212036;\nname = \"CF\";\n"), 0o644)
	os.WriteFile(filepath.Join(old, "addons", "old.pbo"), []byte("old"), 0o644)
	if err := a.MutateConfig(func(c *config.Manager) error { c.Mods = []string{"@CF"}; return nil }); err != nil {
		t.Fatal(err)
	}
	name, _, err := h.wsInstall(content, "1559212036", false)
	if err != nil || name != "@CF" {
		t.Fatalf("installed as %q (%v), want @CF", name, err)
	}
	if _, err := os.Stat(filepath.Join(old, "addons", "a.pbo")); err != nil {
		t.Fatal("the new version is not in @CF")
	}
	if _, err := os.Stat(filepath.Join(old, "addons", "old.pbo")); !os.IsNotExist(err) {
		t.Fatal("files of the old version linger")
	}
	if _, err := os.Stat(filepath.Join(a.ServerDir, "@Community Framework")); !os.IsNotExist(err) {
		t.Fatal("a second copy was made")
	}
	if cfg := a.Cfg(); len(cfg.Mods) != 1 || cfg.Mods[0] != "@CF" {
		t.Fatalf("mods %v", cfg.Mods)
	}

	// Another mod already called @Trader: the new one gets its own folder.
	other := filepath.Join(a.ServerDir, "@Trader")
	os.MkdirAll(filepath.Join(other, "addons"), 0o755)
	os.WriteFile(filepath.Join(other, "meta.cpp"), []byte("publishedid = 1111111;\nname = \"Trader\";\n"), 0o644)
	writeWorkshopItem(t, content, "2222222", "protocol = 1;\nname = \"Trader\";\n")
	name, _, err = h.wsInstall(content, "2222222", false)
	if err != nil || name != "@2222222" {
		t.Fatalf("clash installed as %q (%v), want @2222222", name, err)
	}
	if mods.PublishedIDOf(other) != "1111111" {
		t.Fatal("the other @Trader was overwritten")
	}
}

// The Steam password is refused from another device over plain HTTP.
func TestWorkshopLoginRefusedWhenInsecure(t *testing.T) {
	h, _ := profileApp(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/workshop/dl/login", strings.NewReader(`{"user":"bob","password":"secret"}`))
	req.RemoteAddr = "192.168.1.50:5555"
	h.wsLogin(rec, req)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "workshop.login.insecure") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	if h.app.Cfg().SteamUser != "" {
		t.Fatal("the account was stored although the login was refused")
	}
}

// A downloaded item installs under its meta.cpp name, brings its keys and
// is switched on — once, even when installed again (an update).
func TestWorkshopInstallFromSteamCMD(t *testing.T) {
	h, a := profileApp(t)
	content := filepath.Join(t.TempDir(), "221100")
	item := filepath.Join(content, "1559212036")
	for _, f := range []struct{ p, data string }{
		{"meta.cpp", "protocol = 1;\npublishedid = 1559212036;\nname = \"Community Framework\";\ntimestamp = 5249743004478005813;\n"},
		{"addons/cf.pbo", "pbo"},
		{"keys/cf.bikey", "key"},
	} {
		p := filepath.Join(item, filepath.FromSlash(f.p))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f.data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	name, _, err := h.wsInstall(content, "1559212036", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "@") {
		t.Fatalf("name %q", name)
	}
	if _, err := os.Stat(filepath.Join(a.ServerDir, name, "addons", "cf.pbo")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(a.ServerDir, "keys", "cf.bikey")); err != nil {
		t.Fatal("key not merged:", err)
	}
	if _, _, err := h.wsInstall(content, "1559212036", true); err != nil {
		t.Fatal(err)
	}
	cfg := a.Cfg()
	if len(cfg.Mods) != 1 || cfg.Mods[0] != name || len(cfg.ServerMods) != 0 {
		t.Fatalf("mods %v server mods %v", cfg.Mods, cfg.ServerMods)
	}
	if _, _, err := h.wsInstall(content, "999", false); err == nil {
		t.Fatal("a missing item installed")
	}
}

// "Install & update mods" of the Workshop source needs a Steam sign-in first.
func TestWorkshopSyncNeedsLogin(t *testing.T) {
	h, _ := profileApp(t)
	rec := httptest.NewRecorder()
	h.wsSync(rec, httptest.NewRequest("POST", "/api/workshop/dl/sync", strings.NewReader(`{}`)))
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "workshop.needLogin") {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
	if _, err := h.workshopSync(context.Background(), nil, true); err == nil {
		t.Fatal("a sync ran without SteamCMD or a Steam account")
	}
}

// The download list is a report: a mod deleted from the server since shows
// as gone, one row or the whole list can be cleared, never while running.
func TestWorkshopListClearAndGone(t *testing.T) {
	h, a := profileApp(t)
	h.server = &Server{app: a}
	st := h.ws()
	if err := os.MkdirAll(filepath.Join(a.ServerDir, "@Kept"), 0o755); err != nil {
		t.Fatal(err)
	}
	st.job = &wsJob{Kind: "download", State: "done", ServerID: a.ID, Items: []wsItem{
		{ID: "1", State: "done", Mod: "@Kept"}, {ID: "2", State: "done", Mod: "@Deleted"}, {ID: "3", State: "error"},
	}}
	status := func() string {
		rec := httptest.NewRecorder()
		h.wsStatus(rec, httptest.NewRequest("GET", "/api/workshop/dl/status", nil))
		return rec.Body.String()
	}
	if s := status(); strings.Count(s, `"gone":true`) != 1 || !strings.Contains(s, `"mod":"@Deleted","gone":true`) {
		t.Fatalf("status: %s", s)
	}
	clear := func(body string) int {
		rec := httptest.NewRecorder()
		h.wsClear(rec, httptest.NewRequest("POST", "/api/workshop/dl/clear", strings.NewReader(body)))
		return rec.Code
	}
	if code := clear(`{"id":"2"}`); code != 200 || len(st.job.Items) != 2 {
		t.Fatalf("remove one: %d %+v", code, st.job)
	}
	st.job.State = "running"
	if code := clear(`{}`); code != 409 {
		t.Fatalf("cleared a running job: %d", code)
	}
	st.job.State = "done"
	if code := clear(`{}`); code != 200 || st.job != nil {
		t.Fatalf("clear all: %d %+v", code, st.job)
	}
}
