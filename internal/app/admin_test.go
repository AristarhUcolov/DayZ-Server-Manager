// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/config"
)

func adminApp(t *testing.T) *App {
	t.Helper()
	a := &App{ServerDir: t.TempDir(), Config: &config.Manager{}}
	if err := os.MkdirAll(a.AdminFiles(), 0o755); err != nil {
		t.Fatal(err)
	}
	return a
}

// The game's side in a test: takes every command and answers like the script.
func playGame(t *testing.T, dir string, stop chan struct{}, answer func(AdminCmd) string) {
	for {
		select {
		case <-stop:
			return
		case <-time.After(20 * time.Millisecond):
		}
		files, _ := filepath.Glob(filepath.Join(dir, "cmd_*.json"))
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			os.Remove(f)
			var c AdminCmd
			if err := json.Unmarshal(data, &c); err != nil {
				t.Errorf("command: %v", err)
				continue
			}
			if line := answer(c); line != "" {
				fh, _ := os.OpenFile(filepath.Join(dir, "result.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
				fmt.Fprintf(fh, "%d\t%s\r\n", c.ID, line)
				fh.Close()
			}
		}
	}
}

func TestAdminSend(t *testing.T) {
	a := adminApp(t)
	dir := a.AdminFiles()
	os.WriteFile(filepath.Join(dir, "result.log"), []byte("1\tok\t\told line\r\n"), 0o644)
	stop := make(chan struct{})
	defer close(stop)
	go playGame(t, dir, stop, func(c AdminCmd) string {
		if c.UID == "gone" {
			return "err\tnoplayer\t"
		}
		return "ok\t\t" + c.S
	})
	rep, err := a.AdminSend(context.Background(), []AdminCmd{{Op: "give", UID: "a", S: "Apple"}, {Op: "heal", UID: "gone"}})
	if err != nil {
		t.Fatal(err)
	}
	if !rep[0].OK || rep[0].Detail != "Apple" || rep[1].OK || rep[1].Code != "noplayer" {
		t.Fatalf("%+v", rep)
	}
	if rep[1].ID <= rep[0].ID {
		t.Fatalf("numbers do not grow: %+v", rep)
	}
}

// A command nobody takes is taken back, so it cannot be carried out later;
// one that was taken without an answer says so.
func TestAdminSendNoAnswer(t *testing.T) {
	a := adminApp(t)
	old := AdminWait
	AdminWait = 300 * time.Millisecond
	defer func() { AdminWait = old }()
	rep, err := a.AdminSend(context.Background(), []AdminCmd{{Op: "kill", UID: "x"}})
	if err != nil || rep[0].Code != "noanswer" {
		t.Fatalf("%+v %v", rep, err)
	}
	if left, _ := filepath.Glob(filepath.Join(a.AdminFiles(), "cmd_*")); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	stop := make(chan struct{})
	defer close(stop)
	go playGame(t, a.AdminFiles(), stop, func(AdminCmd) string { return "" })
	if rep, _ = a.AdminSend(context.Background(), []AdminCmd{{Op: "heal"}}); rep[0].Code != "lost" {
		t.Fatalf("%+v", rep)
	}
}

// Every field the script reads is in the file, whatever the command.
func TestAdminCmdFields(t *testing.T) {
	data, _ := modJSON(AdminCmd{List: []string{}})
	i := strings.Index(PanelAdminScript, "class DZM_Cmd ")
	body := PanelAdminScript[i : i+strings.Index(PanelAdminScript[i:], "}")]
	for _, line := range strings.Split(body, "\n")[2:] {
		f := strings.Fields(strings.TrimSuffix(strings.TrimSpace(line), ";"))
		if len(f) < 2 {
			continue
		}
		if name := f[len(f)-1]; !strings.Contains(string(data), `"`+name+`":`) {
			t.Errorf("field %s is not written", name)
		}
	}
}

// Every text the script reads is written, in every key.
func TestAdminTexts(t *testing.T) {
	tx := adminTexts("ru")
	i := strings.Index(PanelAdminScript, "class DZM_AdminTexts ")
	body := PanelAdminScript[i : i+strings.Index(PanelAdminScript[i:], "}")]
	for _, line := range strings.Split(body, "\n")[2:] {
		f := strings.Fields(strings.TrimSuffix(strings.TrimSpace(line), ";"))
		if len(f) < 2 {
			continue
		}
		name := f[len(f)-1]
		if v, ok := tx[name]; !ok || v == "" {
			t.Errorf("no text for %s", name)
		}
	}
}

func TestNormalizeAdmin(t *testing.T) {
	ad := config.AdminPanel{Admins: []config.AdminUser{{ID: " 76561198000000001 ", Name: "A\tB"}, {ID: "76561198000000001"}}}
	if err := NormalizeAdmin(&ad); err != nil || len(ad.Admins) != 1 || ad.Admins[0].Name != "A B" {
		t.Fatalf("%+v %v", ad, err)
	}
	ad.Admins = []config.AdminUser{{ID: "12345"}}
	if NormalizeAdmin(&ad) == nil {
		t.Fatal("a bad Steam ID was taken")
	}
}

// The game writes the file while the panel reads it.
func TestReadAdminLive(t *testing.T) {
	a := adminApp(t)
	path := filepath.Join(a.AdminFiles(), "live.json")
	os.WriteFile(path, []byte(`{"ver":1,"players":[{"id"`), 0o644)
	go func() {
		time.Sleep(50 * time.Millisecond)
		os.WriteFile(path, []byte(`{"ver":1,"players":[{"id":"x","alive":1,"god":false,"hp":0.5}],"cars":null}`), 0o644)
	}()
	lv, _, err := a.ReadAdminLive()
	if err != nil || len(lv.Players) != 1 || !bool(lv.Players[0].Alive) || bool(lv.Players[0].God) || lv.Cars == nil {
		t.Fatalf("%+v %v", lv, err)
	}
}
