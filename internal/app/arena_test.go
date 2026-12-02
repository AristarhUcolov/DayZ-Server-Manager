// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"dayzmanager/internal/config"
	"dayzmanager/internal/pbo"
	"dayzmanager/internal/server"
)

// scriptFields are the fields of a class of the arena script, as the game's
// JSON reader matches them to the keys of the settings files.
func scriptFields(t *testing.T, class string) []string {
	t.Helper()
	re := regexp.MustCompile(`(?s)class ` + class + ` : Managed\s*\{(.*?)\n\}`)
	m := re.FindStringSubmatch(ArenaWorldScript)
	if m == nil {
		t.Fatalf("class %s not in the script", class)
	}
	var out []string
	for _, line := range strings.Split(m[1], "\n") {
		f := strings.Fields(strings.TrimSuffix(strings.TrimSpace(line), ";"))
		if len(f) >= 2 {
			out = append(out, f[len(f)-1])
		}
	}
	sort.Strings(out)
	return out
}

func jsonKeys(t *testing.T, v interface{}) []string {
	t.Helper()
	data, _ := json.Marshal(v)
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// The settings files carry exactly the fields the script reads: a key the
// script does not have is ignored by the game, a field the file lacks stays
// empty — either way the arena would run with settings it was not given.
func TestArenaFilesMatchTheScript(t *testing.T) {
	for class, v := range map[string]interface{}{
		"DZM_ArenaConfig": modArena{}, "DZM_SafeConfig": modSafe{}, "DZM_SafeZone": modZone{},
		"DZM_Point": modPoint{}, "DZM_Texts": modTexts{},
	} {
		if got, want := jsonKeys(t, v), scriptFields(t, class); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s:\n file   %v\n script %v", class, got, want)
		}
	}
}

// Every message the script shows exists in English (the fallback of every
// language).
func TestArenaTextsComplete(t *testing.T) {
	data, _ := json.Marshal(arenaTexts("en"))
	var m map[string]string
	_ = json.Unmarshal(data, &m)
	for k, v := range m {
		if strings.TrimSpace(v) == "" || strings.HasPrefix(v, "arena.msg.") {
			t.Errorf("arena text %q is missing", k)
		}
	}
}

// The script cannot be compiled here (only the game does): at least it is
// balanced, has no ternary operator (Enforce has none) and every DZM_ class
// it uses is its own.
func TestArenaScriptShape(t *testing.T) {
	for name, src := range map[string]string{"world": ArenaWorldScript, "mission": ArenaMissionScript} {
		code := stripEnforce(src)
		for _, pair := range []string{"{}", "()", "[]"} {
			if strings.Count(code, pair[:1]) != strings.Count(code, pair[1:]) {
				t.Errorf("%s: %s unbalanced", name, pair)
			}
		}
		if strings.Contains(code, "?") {
			t.Errorf("%s: a ternary operator (Enforce has none)", name)
		}
	}
	defined := map[string]bool{}
	for _, m := range regexp.MustCompile(`\bclass (DZM_\w+)`).FindAllStringSubmatch(ArenaWorldScript, -1) {
		defined[m[1]] = true
	}
	for _, src := range []string{ArenaWorldScript, ArenaMissionScript} {
		for _, m := range regexp.MustCompile(`\b(DZM_[A-Z]\w*)\.`).FindAllStringSubmatch(stripEnforce(src), -1) {
			if !defined[m[1]] {
				t.Errorf("%s is used but not defined", m[1])
			}
		}
	}
}

// stripEnforce blanks comments and the insides of strings.
func stripEnforce(src string) string {
	var b strings.Builder
	for i := 0; i < len(src); {
		switch {
		case strings.HasPrefix(src[i:], "//"):
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				return b.String()
			}
			i += j
		case src[i] == '"':
			j := i + 1
			for j < len(src) && src[j] != '"' {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			b.WriteString(`""`)
			i = j + 1
		default:
			b.WriteByte(src[i])
			i++
		}
	}
	return b.String()
}

func TestNormalizeArena(t *testing.T) {
	ar := DefaultArena()
	ar.Enabled = true
	if err := NormalizeArena(&ar, 15360); err == nil {
		t.Error("an arena with no place on the map was accepted")
	}
	ar.CenterX, ar.CenterZ = 7000, 8000
	ar.Radius = 5
	ar.Protect = 500
	ar.Spawns = []config.ArenaPoint{{X: 7010, Z: 8010, Team: 9}}
	if err := NormalizeArena(&ar, 15360); err != nil {
		t.Fatal(err)
	}
	if ar.Radius != 20 || ar.Protect != 60 || ar.Spawns[0].Team != 0 {
		t.Errorf("not put in range: radius %v protect %v team %v", ar.Radius, ar.Protect, ar.Spawns[0].Team)
	}
	bad := ar
	bad.Mode = "chess"
	if NormalizeArena(&bad, 15360) == nil {
		t.Error("an unknown mode was accepted")
	}
	gg := ar
	gg.Mode = config.ArenaGunGame
	gg.GunGame = []string{"AKM"}
	if NormalizeArena(&gg, 15360) == nil {
		t.Error("a gun game with one weapon was accepted")
	}
	gg.GunGame = []string{"AKM", `M4A1"; Bad`}
	if NormalizeArena(&gg, 15360) == nil {
		t.Error("a class name that could break the script was accepted")
	}
	off := ar
	off.Places = []config.ArenaPlace{{CenterX: 7000, CenterZ: 8000, Radius: 100, Spawns: []config.ArenaPoint{{X: 99999, Z: 1}}}}
	if NormalizeArena(&off, 15360) == nil {
		t.Error("a spawn point off the map was accepted")
	}
}

// Several arenas: an old config becomes the first of the list, every arena
// is checked, the first active one is also the config's own circle, and the
// mod gets the active ones in order with their names.
func TestArenaPlaces(t *testing.T) {
	ar := DefaultArena()
	ar.Enabled, ar.Mode = true, config.ArenaKOTH
	ar.CenterX, ar.CenterZ, ar.Radius = 1000, 2000, 150
	ar.Spawns = []config.ArenaPoint{{X: 1010, Z: 2010}}
	if err := NormalizeArena(&ar, 15360); err != nil {
		t.Fatal(err)
	}
	if len(ar.Places) != 1 || ar.Places[0].CenterX != 1000 || len(ar.Places[0].Spawns) != 1 {
		t.Fatalf("old config not moved into the list: %+v", ar.Places)
	}
	if ar.Places[0].HillX != 1000 || ar.Places[0].HillZ != 2000 {
		t.Errorf("king of the hill without a hill: the middle expected, got %v %v", ar.Places[0].HillX, ar.Places[0].HillZ)
	}
	ar.Places = []config.ArenaPlace{
		{Name: " Off\tone ", CenterX: 500, CenterZ: 500, Radius: 100, Off: true},
		{Name: "", CenterX: 3000, CenterZ: 4000, Radius: 9999, HillX: 3010, HillZ: 4010},
		{Name: "Not placed yet", Off: true},
		{Name: "Port", CenterX: 6000, CenterZ: 7000, Radius: 200, Spawns: []config.ArenaPoint{{X: 6010, Z: 7010, Team: 2}}},
	}
	ar.Rotate, ar.PerPlace = "shuffle", 0
	if err := NormalizeArena(&ar, 15360); err != nil {
		t.Fatal(err)
	}
	if ar.Rotate != "" || ar.PerPlace != 1 || ar.Places[0].Name != "Offone" || ar.Places[1].Radius != 3000 {
		t.Errorf("not cleaned: rotate %q per %d name %q radius %v", ar.Rotate, ar.PerPlace, ar.Places[0].Name, ar.Places[1].Radius)
	}
	if ar.CenterX != 3000 || ar.CenterZ != 4000 || ar.HillX != 3010 {
		t.Errorf("the first active arena is not the config's circle: %v %v", ar.CenterX, ar.CenterZ)
	}
	unplaced := ar
	unplaced.Places = append([]config.ArenaPlace(nil), ar.Places...)
	unplaced.Places[2].Off = false
	if err := NormalizeArena(&unplaced, 15360); err == nil || !strings.Contains(err.Error(), "Not placed yet") {
		t.Errorf("an active arena without a place: %v", err)
	}
	tooMany := ar
	tooMany.Places = make([]config.ArenaPlace, MaxArenaPlaces+1)
	if NormalizeArena(&tooMany, 15360) == nil {
		t.Error("too many arenas accepted")
	}

	dir := t.TempDir()
	cfg := &config.Manager{ProfilesDir: "profiles", Language: "en", Arena: &ar}
	a := &App{Config: cfg, ServerDir: dir, ManagerDir: filepath.Join(dir, ".dayz-manager"), Log: log.New(io.Discard, "", 0)}
	if err := a.WriteArenaFiles(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(a.ArenaFiles(), "arena.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m modArena
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Places) != 2 || m.Places[0].Name != "Arena 2" || m.Places[1].Name != "Port" || m.Places[1].Spawns[0].Team != 2 {
		t.Fatalf("places for the mod: %+v", m.Places)
	}
	if m.Cx != 3000 || m.PerPlace != 1 || m.Texts.Next == "" {
		t.Errorf("first place %v, per %d, next %q", m.Cx, m.PerPlace, m.Texts.Next)
	}
}

func TestNormalizeSafeZones(t *testing.T) {
	sz := config.SafeZones{SpawnProtect: 999, Zones: []config.SafeZone{{Name: " Trader\n\t" + strings.Repeat("x", 60), X: 100, Z: 100, Radius: 1}}}
	if err := NormalizeSafeZones(&sz, 15360); err != nil {
		t.Fatal(err)
	}
	if sz.SpawnProtect != 120 || sz.Zones[0].Radius != 5 || strings.ContainsAny(sz.Zones[0].Name, "\n\t") || len([]rune(sz.Zones[0].Name)) > 40 {
		t.Errorf("not cleaned: %+v", sz)
	}
}

// The mod gets the scripts only while the arena is on or a safe zone or the
// spawn protection is set; the settings files go to <profiles>/DZM.
func TestArenaInTheTweaksMod(t *testing.T) {
	dir := t.TempDir()
	cfg := &config.Manager{ProfilesDir: "profiles", Language: "en"}
	a := &App{Config: cfg, ServerDir: dir, ManagerDir: filepath.Join(dir, ".dayz-manager"), Log: log.New(io.Discard, "", 0),
		Server: server.NewController(dir, cfg, log.New(io.Discard, "", 0))}
	_ = os.MkdirAll(a.ManagerDir, 0o755)
	a.configPath = filepath.Join(a.ManagerDir, "manager.json")

	ar := DefaultArena()
	ar.Enabled, ar.CenterX, ar.CenterZ = true, 7000, 8000
	a.Config.Arena = &ar
	if err := a.SyncServerTweaks(); err != nil {
		t.Fatal(err)
	}
	p, err := pbo.Open(filepath.Join(dir, TweaksMod, "addons", "dzm_servertweaks.pbo"))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, e := range p.Entries {
		names[strings.ReplaceAll(e.Name, "\\", "/")] = true
	}
	if !names["Scripts/4_World/DZM_Arena.c"] || !names["Scripts/5_Mission/DZM_ArenaMission.c"] {
		t.Fatalf("the arena scripts are not in the mod: %v", names)
	}
	// What the archive holds — the scripts the server compiles — passes the
	// compiler's limits (the safe zones alone brought this file to a server
	// that then stopped with "Formula too complex").
	for _, e := range p.Entries {
		if !strings.HasSuffix(e.Name, ".c") {
			continue
		}
		data, err := p.Read(e)
		if err != nil || len(data) == 0 {
			t.Fatalf("%s: %v", e.Name, err)
		}
		for _, prob := range enforceProblems(string(data)) {
			t.Errorf("%s:%s", e.Name, prob)
		}
	}
	var got modArena
	data, err := os.ReadFile(filepath.Join(dir, "profiles", ArenaDir, "arena.json"))
	if err != nil || json.Unmarshal(data, &got) != nil || !got.Enabled || got.Cx != 7000 || got.RoundSec != 600 || got.Texts.Title == "" {
		t.Fatalf("arena.json: %v %s", err, data)
	}
	if _, err := os.Stat(filepath.Join(dir, "profiles", ArenaDir, "safezones.json")); err != nil {
		t.Fatal("safezones.json was not written")
	}
	listed := false
	for _, m := range a.Config.ServerMods {
		if m == TweaksMod {
			listed = true
		}
	}
	if !listed {
		t.Error("the mod is not among the server-side mods")
	}

	// Off, with nothing else set: the mod goes.
	a.Config.Arena.Enabled = false
	if err := a.SyncServerTweaks(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, TweaksMod)); !os.IsNotExist(err) {
		t.Error("the mod stayed with nothing to do")
	}
	// Spawn protection alone brings the scripts back.
	a.Config.Safe = &config.SafeZones{SpawnProtect: 10}
	if err := a.SyncServerTweaks(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, TweaksMod, "addons", "dzm_servertweaks.pbo")); err != nil {
		t.Error("spawn protection did not bring the scripts")
	}
}

// The mod's settings keep "&", "<" and ">" as they are (a zone named
// "Trader & Spawn"); quotes are escaped the plain JSON way.
func TestModJSONKeepsSigns(t *testing.T) {
	b, err := modJSON(modZone{Name: `Trader & <Spawn> "A"`})
	if err != nil || !strings.Contains(string(b), `"name": "Trader & <Spawn> \"A\""`) {
		t.Fatalf("%s %v", b, err)
	}
	var back modZone
	if json.Unmarshal(b, &back) != nil || back.Name != `Trader & <Spawn> "A"` {
		t.Fatalf("does not read back: %s", b)
	}
}
