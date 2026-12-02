// Copyright (c) 2026 Aristarh Ucolov.
package logs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/pbo"
)

// crashServer makes a server folder with three mods: two with PBOs whose
// prefixes name their scripts, one without readable archives.
func crashServer(t *testing.T) (server, prof string, ix *ModIndex) {
	t.Helper()
	server = t.TempDir()
	prof = filepath.Join(server, "profiles")
	if err := os.MkdirAll(prof, 0o755); err != nil {
		t.Fatal(err)
	}
	mk := func(mod, pboName, prefix string) {
		dir := filepath.Join(server, mod, "addons")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if pboName == "" {
			return
		}
		props := [][2]string{{"product", "dayz"}}
		if prefix != "" {
			props = append(props, [2]string{"prefix", prefix})
		}
		if err := pbo.Write(filepath.Join(dir, pboName), props, []WriteFile{{Name: "config.cpp", Data: []byte("class CfgPatches{};")}}); err != nil {
			t.Fatal(err)
		}
	}
	mk("@DayZ-Expansion-Market", "DayZExpansion_Market_Scripts.pbo", `DayZExpansion\Market\Scripts`)
	mk("@CF", "JM_CF_Scripts.pbo", `JM\CF\Scripts`)
	mk("@CF", "CF_GUI.pbo", "") // no prefix: mounted under its own name
	mk("@VPPAdminTools", "", "")
	dirs := map[string]string{}
	for _, m := range []string{"@DayZ-Expansion-Market", "@CF", "@VPPAdminTools"} {
		dirs[m] = filepath.Join(server, m)
	}
	return server, prof, NewModIndex(dirs)
}

// WriteFile is pbo.WriteFile, shortened for the tests.
type WriteFile = pbo.WriteFile

func write(t *testing.T, path, body string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(body, "\n", "\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if !at.IsZero() {
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

func TestModIndexOwner(t *testing.T) {
	_, _, ix := crashServer(t)
	cases := map[string]string{
		"DayZExpansion/Market/Scripts/4_World/DayZExpansion_Market/ExpansionMarketModule.c": "@DayZ-Expansion-Market",
		`dayzexpansion\market\scripts\3_Game\x.c`:                                           "@DayZ-Expansion-Market",
		"JM/CF/Scripts/3_Game/CommunityFramework/CF.c":                                      "@CF",
		"CF_GUI/layouts/x.c":                            "@CF",
		"VPPAdminTools/Scripts/4_World/Tools.c":         "@VPPAdminTools", // by folder name
		"scripts/4_World/entities/manbase/playerbase.c": "",
		"SomethingElse/x.c":                             "",
	}
	for path, want := range cases {
		if got := ix.Owner(path); got != want {
			t.Errorf("Owner(%q) = %q, want %q", path, got, want)
		}
	}
	if !IsVanilla("scripts/5_Mission/mission/missionserver.c") || IsVanilla("JM/CF/Scripts/x.c") {
		t.Error("IsVanilla")
	}
}

func TestExitCode(t *testing.T) {
	for in, want := range map[string]string{
		"exit status 3221225477":  "C0000005",
		"exit status 3221225725":  "C00000FD",
		"exit status -1073741819": "C0000005",
		"exit status 1":           "1",
	} {
		if got, ok := ExitCode(in); !ok || got != want {
			t.Errorf("ExitCode(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := ExitCode("signal: killed"); ok {
		t.Error("no exit status read as one")
	}
}

// A crash report with a script stack: the innermost frame is the game's own,
// the one that called it is a mod's — the mod is named.
func TestAnalyzeCrashFileNamesTheMod(t *testing.T) {
	_, prof, ix := crashServer(t)
	at := time.Date(2026, 12, 1, 14, 31, 22, 0, time.Local)
	write(t, filepath.Join(prof, "DayZServer_x64_2026-12-01_12-00-00.RPT"), "12:00:00 started\n", at)
	write(t, filepath.Join(prof, "crash_2026-12-01_14-31-22.log"), `=====================================================================
14:31:22.531
Unhandled exception

Program: D:\DayZServer\DayZServer_x64.exe
Reason: Access violation. Illegal read by 0x7ff7dd3b2ba4 at 0x8

Class:      'ExpansionMarketModule'
Entity id:5765

Function: 'Exec_RequestPurchase'
Stack trace:
scripts/4_World/entities/itembase.c:614                    Function GetQuantity
DayZExpansion/Market/Scripts/4_World/DayZExpansion_Market/Systems/MarketModule/ExpansionMarketModule.c:1802 Function Exec_RequestPurchase
JM/CF/Scripts/3_Game/CommunityFramework/RPC/RPCManager.c:120 Function OnRPC
`, at)
	got := Crashes(filepath.Dir(prof), "profiles", ix, 5)
	if len(got) != 1 {
		t.Fatalf("%d crashes, want 1", len(got))
	}
	c := got[0]
	if c.Cause != CauseScript || c.Mod != "@DayZ-Expansion-Market" || c.ModGuess {
		t.Fatalf("cause %q mod %q guess %v", c.Cause, c.Mod, c.ModGuess)
	}
	if !strings.HasPrefix(c.Script, "DayZExpansion/Market/Scripts/") || !strings.HasSuffix(c.Script, ":1802") {
		t.Errorf("script %q", c.Script)
	}
	if c.Class != "ExpansionMarketModule" || c.Function != "Exec_RequestPurchase" || !strings.HasPrefix(c.Reason, "Access violation") {
		t.Errorf("class %q function %q reason %q", c.Class, c.Function, c.Reason)
	}
	if len(c.Stack) != 3 || c.RPT != "DayZServer_x64_2026-12-01_12-00-00.RPT" || c.File != "crash_2026-12-01_14-31-22.log" {
		t.Errorf("stack %v rpt %q file %q", c.Stack, c.RPT, c.File)
	}
}

// A native crash without a stack: the exception code says what, the script
// error written just before it in the run's script log says which mod.
func TestAnalyzeExitUsesTheScriptLogAndExitCode(t *testing.T) {
	server, prof, ix := crashServer(t)
	at := time.Now()
	start := at.Add(-2 * time.Hour)
	stamp := start.Format("2006-01-02_15-04-05")
	write(t, filepath.Join(prof, "DayZServer_x64_"+stamp+".RPT"), "14:00:00 Mission read.\n14:30:00 Player \"x\" connected\n", time.Time{})
	write(t, filepath.Join(prof, "script_"+stamp+".log"), `14:29:59.100 SCRIPT       : loaded
14:30:01.613 SCRIPT    (E): NULL pointer to instance
Class:      'ExpansionMarketModule'
Function: 'GetMarketZone'
Stack trace:
DayZExpansion/Market/Scripts/4_World/DayZExpansion_Market/ExpansionMarketModule.c:1170 Function GetMarketZone
scripts/5_Mission/mission/missionserver.c:320 Function OnUpdate
`, time.Time{})
	c := AnalyzeExit(server, "profiles", "exit status 3221225477", at, ix)
	if c.Cause != CauseAccess || c.Code != "C0000005" {
		t.Fatalf("cause %q code %q", c.Cause, c.Code)
	}
	if c.Mod != "@DayZ-Expansion-Market" || !c.ModGuess || c.Reason != "NULL pointer to instance" {
		t.Fatalf("mod %q guess %v reason %q", c.Mod, c.ModGuess, c.Reason)
	}

	// A stack overflow by its code alone.
	c = AnalyzeExit(server, "profiles", "exit status 3221225725", at, ix)
	if c.Cause != CauseStack || c.Code != "C00000FD" {
		t.Fatalf("overflow: cause %q code %q", c.Cause, c.Code)
	}
	// Linux: the signal names it.
	c = AnalyzeExit(server, "profiles", "signal: segmentation fault (core dumped)", at, ix)
	if c.Cause != CauseAccess || c.Code != "SIGSEGV" {
		t.Fatalf("SIGSEGV: cause %q code %q", c.Cause, c.Code)
	}
}

func TestAnalyzeExitReadsTheRPTsLastWords(t *testing.T) {
	cases := []struct {
		name, tail, cause, mod string
	}{
		{"memory", "15:00:00 Out of memory, requested 4096 KB\n", CauseMemory, ""},
		{"error", "15:00:00 ErrorMessage: Cannot open object @CF\\data\\model.p3d\n", CauseError, "@CF"},
		{"addon", "15:00:00 Warning Message: Addon 'DayZExpansion_Market_Scripts' requires addon 'DayZExpansion_Core_Scripts'\n", CauseAddon, "@DayZ-Expansion-Market"},
		{"compile", "15:00:00 SCRIPT    (E): Can't compile \"World\" script module!\n\nDayZExpansion/Market/Scripts/4_World/x.c(12): Unknown type 'ExpansionCore'\n", CauseCompile, "@DayZ-Expansion-Market"},
		{"nothing", "15:00:00 Player \"x\" disconnected\n", CauseUnknown, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, prof, ix := crashServer(t)
			at := time.Now()
			write(t, filepath.Join(prof, "DayZServer_x64_"+at.Add(-time.Hour).Format("2006-01-02_15-04-05")+".RPT"),
				"14:00:00 Mission read.\n"+tc.tail, time.Time{})
			c := AnalyzeExit(server, "profiles", "exit status 1", at, ix)
			if c.Cause != tc.cause || c.Mod != tc.mod {
				t.Fatalf("cause %q mod %q, want %q %q (reason %q lines %q)", c.Cause, c.Mod, tc.cause, tc.mod, c.Reason, c.Lines)
			}
			if tc.cause != CauseUnknown && len(c.Lines) == 0 {
				t.Error("no evidence lines")
			}
		})
	}
}

// Script errors are counted by the mod each stack points at; the game's own
// scripts and errors without a stack are kept apart.
func TestScriptErrorsByMod(t *testing.T) {
	server, prof, ix := crashServer(t)
	stamp := time.Now().Add(-time.Hour).Format("2006-01-02_15-04-05")
	var b strings.Builder
	for i := 0; i < 3; i++ {
		b.WriteString(`10:00:01.000 SCRIPT    (E): Virtual Machine Exception

Reason: NULL pointer to instance
Class:      'ExpansionMarketModule'
Function: 'GetMarketZone'
Stack trace:
DayZExpansion/Market/Scripts/4_World/ExpansionMarketModule.c:1170 Function GetMarketZone

`)
	}
	b.WriteString(`10:00:02.000 SCRIPT    (E): Index out of range
Class: 'PlayerBase'
Function: 'OnTick'
Stack trace:
scripts/4_World/entities/manbase/playerbase.c:2178 Function OnTick
10:00:03.000 SCRIPT    (E): JM/CF/Scripts/3_Game/CF.c(40): Unknown variable 'x'
10:00:04.000 SCRIPT       : all fine
`)
	write(t, filepath.Join(prof, "script_"+stamp+".log"), b.String(), time.Time{})
	file, got := ScriptErrors(server, "profiles", ix)
	if file != "script_"+stamp+".log" {
		t.Fatalf("file %q", file)
	}
	if len(got) != 3 {
		t.Fatalf("%d groups: %+v", len(got), got)
	}
	if got[0].Mod != "@DayZ-Expansion-Market" || got[0].Count != 3 || got[0].Reason != "NULL pointer to instance" {
		t.Errorf("first %+v", got[0])
	}
	var vanilla, cf bool
	for _, g := range got[1:] {
		if g.Vanilla && g.Count == 1 && g.Reason == "Index out of range" {
			vanilla = true
		}
		if g.Mod == "@CF" && g.Count == 1 {
			cf = true
		}
	}
	if !vanilla || !cf {
		t.Errorf("groups %+v", got)
	}
}
