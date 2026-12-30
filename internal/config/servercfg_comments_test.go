// Copyright (c) 2026 Aristarh Ucolov.
package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The templates of other maps kept in class Missions, switched off with //,
// are not the mission: neither read nor changed. A brace in a comment ends no
// block.
func TestCommentedTemplatesAreNotTheMission(t *testing.T) {
	src := "hostname = \"x\";\nclass Missions // }; the maps\n{\n\tclass DayZ\n\t{\n" +
		"\t\t//template=\"dayzOffline.chernarusplus\";\n\t\t/* template=\"dayzOffline.sakhal\"; */\n" +
		"\t\ttemplate = \"dayzOffline.enoch\"; // was: template=\"old.map\"\n\t};\n};\nmaxPlayers = 60;\n"
	path := filepath.Join(t.TempDir(), "serverDZ.cfg")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadServerCfg(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.MissionTemplate(); got != "dayzOffline.enoch" {
		t.Fatalf("mission = %q, want the one that is not commented out", got)
	}
	if v, _ := cfg.Get("maxPlayers"); v != "60" {
		t.Fatalf("the line after the block was swallowed: maxPlayers = %q", v)
	}
	if !cfg.SetMissionTemplate("my$1.nasdara") {
		t.Fatal("not set")
	}
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(path)
	if want := strings.Replace(src, "template = \"dayzOffline.enoch\"", "template = \"my$1.nasdara\"", 1); string(out) != want {
		t.Fatalf("saved:\n%s\nwant:\n%s", out, want)
	}
	// Only switched-off lines: a live one is added.
	only, err := ParseServerCfg([]byte("class Missions\n{\n\tclass DayZ\n\t{\n\t\t// template=\"a.map\";\n\t};\n};\n"))
	if err != nil || only.MissionTemplate() != "" {
		t.Fatalf("mission = %q (%v), want none", only.MissionTemplate(), err)
	}
	if !only.SetMissionTemplate("b.map") || only.MissionTemplate() != "b.map" {
		t.Fatalf("mission = %q, want b.map", only.MissionTemplate())
	}
}

// A motd line switched off with // is no message; a "};" inside a string
// does not end the array; a comment after the array stays when it is saved.
func TestMotdCommentsAreNotMessages(t *testing.T) {
	src := "hostname = \"x\";\n" +
		"motd[] = {\n" +
		"    \"Welcome!\",\n" +
		"    // \"Double loot weekend!\",\n" +
		"    \"Rules: no KOS }; be nice\", /* old: \"Join TS\" */\n" +
		"    \"Join our Discord\"\n" +
		"}; // shown every motdInterval seconds\n" +
		"maxPlayers = 60;\n"
	path := filepath.Join(t.TempDir(), "serverDZ.cfg")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadServerCfg(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := cfg.GetArray("motd")
	want := []string{"Welcome!", "Rules: no KOS }; be nice", "Join our Discord"}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("motd = %q, want %q", got, want)
	}
	if v, _ := cfg.Get("maxPlayers"); v != "60" {
		t.Errorf("the line after the array was swallowed: maxPlayers = %q", v)
	}
	cfg.SetArray("motd", []string{"Welcome!", "Join our Discord"})
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(path)
	if !strings.Contains(string(out), `motd[] = {"Welcome!", "Join our Discord"}; // shown every motdInterval seconds`) {
		t.Errorf("saved:\n%s", out)
	}
	if strings.Contains(string(out), "Double loot") {
		t.Errorf("the switched-off line came back as a message:\n%s", out)
	}
}
