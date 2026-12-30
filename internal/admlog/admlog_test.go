// Copyright (c) 2026 Aristarh Ucolov.
package admlog

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseLine(t *testing.T) {
	cases := []struct {
		in       string
		wantType string
		wantPlr  string
		wantTgt  string
	}{
		{`17:42:01 | Player "Survivor" (id=abc123= pos=<1234.5, 6789.0, 12.3>) connected`, "connect", "Survivor", ""},
		{`17:42:05 | Player "Survivor" (id=abc123= pos=<1234.5, 6789.0, 12.3>) disconnected`, "disconnect", "Survivor", ""},
		{`17:45:10 | Player "Victim" (DEAD) (id=xyz= pos=<100, 200, 5>) killed by Player "Killer" (id=k= pos=<105, 205, 5>) with AK74 from 12.5 meters`, "kill", "Victim", "Killer"},
		{`17:50:00 | Player "A" (id=a= pos=<0,0,0>) hit by Player "B" (id=b= pos=<0,0,0>) into LeftLeg with Mosin9130`, "hit", "A", "B"},
		{`17:55:00 | Player "Chatter" (id=c= pos=<0,0,0>) Chat("GLOBAL"): hello world`, "chat", "Chatter", ""},
		// Real vanilla-format lines (from a live server): the "[HP: nn]" health
		// annotation and the "is connected" wording used to break parsing.
		{`01:05:19 | Player "Aristarh Ucolov" (id=M9= pos=<7669.5, 5186.9, 214.9>)[HP: 98.1937] hit by Заражённый into LeftLeg(8) for 7.225 damage (MeleeInfectedLong)`, "hit", "Aristarh Ucolov", ""},
		{`01:00:00 | Player "A" (id=a= pos=<0,0,0>)[HP: 50] hit by Player "B" (id=b= pos=<1,1,1>) into Torso(1) for 10 damage (FirearmClose)`, "hit", "A", "B"},
		{`01:07:42 | Player "Aristarh Ucolov" (DEAD) (id=M9= pos=<7566.7, 5135.5, 214.0>) died. Stats> Water: 565.357 Energy: 566.556 Bleed sources: 2`, "death", "Aristarh Ucolov", ""},
		{`01:07:47 | Player "Aristarh Ucolov" (id=M9= pos=<7940.9, 3432.2, 8.5>) is connected`, "connect", "Aristarh Ucolov", ""},
	}
	for _, c := range cases {
		got, ok := ParseLine(c.in)
		if !ok {
			t.Errorf("ParseLine(%q) = !ok", c.in)
			continue
		}
		if got.Type != c.wantType {
			t.Errorf("type = %q, want %q (%q)", got.Type, c.wantType, c.in)
		}
		if got.Player != c.wantPlr {
			t.Errorf("player = %q, want %q (%q)", got.Player, c.wantPlr, c.in)
		}
		if got.Target != c.wantTgt {
			t.Errorf("target = %q, want %q (%q)", got.Target, c.wantTgt, c.in)
		}
	}
}

// A real hit line must still yield the player's position — that's what feeds the
// live map. Before the [HP: nn] fix this returned no position at all.
func TestParseLineHitCarriesPosition(t *testing.T) {
	ev, ok := ParseLine(`01:05:19 | Player "Aristarh Ucolov" (id=M9= pos=<7669.5, 5186.9, 214.9>)[HP: 98.1937] hit by Заражённый into LeftLeg(8) for 7.225 damage (MeleeInfectedLong)`)
	if !ok || ev.Type != "hit" {
		t.Fatalf("type = %q ok=%v, want hit", ev.Type, ok)
	}
	if len(ev.Pos) < 2 || ev.Pos[0] != 7669.5 || ev.Pos[1] != 5186.9 {
		t.Errorf("pos = %v, want [7669.5 5186.9 …]", ev.Pos)
	}
}

func TestParseLineSkipsHeader(t *testing.T) {
	if _, ok := ParseLine("AdminLog started on 2026-04-21 at 12:00:00"); ok {
		t.Errorf("header line should not parse")
	}
	if _, ok := ParseLine(""); ok {
		t.Errorf("blank line should not parse")
	}
}

// The 5-minute player list (adminLogPlayerList = 1) is a bare player line
// with a position; it is its own type so the live map can use it.
func TestPlayerListLineIsPosition(t *testing.T) {
	ev, ok := ParseLine(`18:05:00 | Player "Anna" (id=AAA= pos=<1500.5, 2500.5, 51.0>)`)
	if !ok || ev.Type != "position" || ev.Player != "Anna" || len(ev.Pos) != 3 || ev.Pos[0] != 1500.5 {
		t.Fatalf("got %+v", ev)
	}
	for _, frame := range []string{`18:05:00 | ##### PlayerList log: 2 players`, `18:05:00 | #####`} {
		if ev, ok := ParseLine(frame); ok {
			t.Errorf("the list's frame parsed as %+v", ev)
		}
	}
}

// Every line as the game writes it (PluginAdminLog.c, the engine's own
// strings): who, what with, where it struck — and which lines are no death.
func TestGameLines(t *testing.T) {
	const ann = `Player "Ann" (id=A= pos=<100.5, 200.5, 30.1>)`
	const annDead = `Player "Ann" (DEAD) (id=A= pos=<100.5, 200.5, 30.1>)`
	const bob = `Player "Bob" (id=B= pos=<110.0, 210.0, 31.0>)`
	for _, c := range []struct {
		line string
		want Event // the fields that must match; Pos and Raw are not compared
	}{
		{`Player "Ann" (id=A=) is connecting`, Event{Type: "other", Player: "Ann", ID: "A=", Message: "is connecting"}},
		{ann + ` is connected`, Event{Type: "connect", Player: "Ann", ID: "A="}},
		{`Player "Ann" (steamID=76561198000000001 pos=<1.0, 2.0, 3.0>) is connected`, Event{Type: "connect", Player: "Ann", SteamID: "76561198000000001"}},
		{ann + ` has been disconnected`, Event{Type: "disconnect", Player: "Ann", ID: "A="}},
		{ann + ` is disconnecting while being unconscious`, Event{Type: "combatlog", Player: "Ann", ID: "A=", Message: "is disconnecting while being unconscious"}},
		{`Chat("Ann"(id=A=)): hello: there`, Event{Type: "chat", Player: "Ann", ID: "A=", Message: "hello: there"}},
		{`PLAYER REPORT: <2026-12-27_18-5-3> <Ann>: a cheater at the airfield: help`, Event{Type: "report", Player: "Ann", Message: "a cheater at the airfield: help"}},
		{`[CodeLock] Blocked exploit attempt: Ann (id A=) - (pos <100.5, 30.1, 200.5>) | code submitted while brute-force protection is active`,
			Event{Type: "exploit", Player: "Ann", ID: "A=", Message: "code submitted while brute-force protection is active"}},
		{`[CodeLock] Blocked exploit attempt: unknown | invalid sender`, Event{Type: "exploit", Message: "invalid sender"}},
		{ann + `[HP: 71.4] hit by ` + bob + ` into Torso(3) for 28.6 damage (Bullet_556x45) with M4-A1 from 142.7 meters `,
			Event{Type: "hit", Player: "Ann", ID: "A=", Target: "Bob", TargetID: "B=", Weapon: "M4-A1", Distance: "142.7", Zone: "Torso", Damage: "28.6"}},
		{ann + `[HP: 95] hit by ` + bob + ` into Head(0) for 5 damage (MeleeFist_Heavy)`, Event{Type: "hit", Player: "Ann", ID: "A=", Target: "Bob", TargetID: "B=", Weapon: "MeleeFist", Zone: "Head", Damage: "5"}},
		{ann + `[HP: 92.8] hit by Infected into LeftArm(2) for 7.2 damage (MeleeInfected)`, Event{Type: "hit", Player: "Ann", ID: "A=", Source: "Infected", Zone: "LeftArm", Damage: "7.2"}},
		{ann + `[HP: 40] hit by Заражённый into LeftLeg(8) for 7.225 damage (MeleeInfectedLong)`, Event{Type: "hit", Player: "Ann", ID: "A=", Source: "Заражённый", Zone: "LeftLeg", Damage: "7.225"}},
		{ann + `[HP: 40] hit by explosion (Explosion_M67)`, Event{Type: "hit", Player: "Ann", ID: "A=", Source: "explosion"}},
		{ann + `[HP: 40] hit by FallDamageHealth`, Event{Type: "hit", Player: "Ann", ID: "A=", Source: "FallDamageHealth"}},
		{ann + `[HP: 40] hit by ` + bob + ` with TransportHit (OffroadHatchback)`, Event{Type: "hit", Player: "Ann", ID: "A=", Target: "Bob", TargetID: "B=", Weapon: "OffroadHatchback"}},
		{annDead + ` killed by ` + bob + ` with Mosin 91/30 from 311.8 meters `, Event{Type: "kill", Player: "Ann", ID: "A=", Dead: true, Target: "Bob", TargetID: "B=", Weapon: "Mosin 91/30", Distance: "311.8"}},
		{annDead + ` killed by ` + bob + ` with Combat Knife`, Event{Type: "kill", Player: "Ann", ID: "A=", Dead: true, Target: "Bob", TargetID: "B=", Weapon: "Combat Knife"}},
		{annDead + ` killed by ` + bob + ` with (MeleeFist)`, Event{Type: "kill", Player: "Ann", ID: "A=", Dead: true, Target: "Bob", TargetID: "B=", Weapon: "MeleeFist"}},
		{annDead + ` killed by ` + bob + ` (Truck_01_Covered)`, Event{Type: "kill", Player: "Ann", ID: "A=", Dead: true, Target: "Bob", TargetID: "B=", Weapon: "Truck_01_Covered"}},
		{annDead + ` killed by NO DRIVER (Truck_01_Covered)`, Event{Type: "kill", Player: "Ann", ID: "A=", Dead: true, Source: "Truck_01_Covered"}},
		{annDead + ` killed by M67 Grenade`, Event{Type: "kill", Player: "Ann", ID: "A=", Dead: true, Source: "M67 Grenade"}},
		{annDead + ` killed by ZmbM_HermitSkinny_Beard`, Event{Type: "kill", Player: "Ann", ID: "A=", Dead: true, Source: "ZmbM_HermitSkinny_Beard"}},
		{annDead + ` died. Stats> Water: 565.3 Energy: 566.5 Bleed sources: 2`, Event{Type: "death", Player: "Ann", ID: "A=", Dead: true, Source: CauseBledOut}},
		{annDead + ` died. Stats> Water: 0 Energy: 566.5 Bleed sources: 0`, Event{Type: "death", Player: "Ann", ID: "A=", Dead: true, Source: CauseThirst}},
		{annDead + ` died. Stats> Water: 565 Energy: 0 Bleed sources: 0`, Event{Type: "death", Player: "Ann", ID: "A=", Dead: true, Source: CauseHunger}},
		{annDead + ` drowned. Stats> Water: 565 Energy: 10 Bleed sources: 0`, Event{Type: "death", Player: "Ann", ID: "A=", Dead: true, Source: CauseDrowned}},
		{annDead + ` bled out`, Event{Type: "death", Player: "Ann", ID: "A=", Dead: true, Source: CauseBledOut}},
		{ann + ` committed suicide`, Event{Type: "death", Player: "Ann", ID: "A="}},
		// A dead player's other lines are no second death.
		{annDead + ` is choosing to respawn`, Event{Type: "other", Player: "Ann", ID: "A=", Dead: true, Message: "is choosing to respawn"}},
		{annDead, Event{Type: "position", Player: "Ann", ID: "A=", Dead: true}},
		{`Player "The "Doc" Brown" (id=D= pos=<1, 2, 3>) is connected`, Event{Type: "connect", Player: `The "Doc" Brown`, ID: "D="}},
	} {
		got, ok := ParseLine("12:00:00 | " + c.line)
		if !ok {
			t.Errorf("not parsed: %s", c.line)
			continue
		}
		if (got.Type == "exploit" && got.Player != "") && (len(got.Pos) != 3 || got.Pos[1] != 200.5) {
			t.Errorf("position of the lock: %v", got.Pos)
		}
		got.Time, got.Raw, got.Pos = "", "", nil
		if c.want.Message == "" {
			got.Message = ""
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s\n got %+v\nwant %+v", c.line, got, c.want)
		}
	}
}

// The player list (adminLogPlayerList = 1) writes every player every five
// minutes: those lines stay out of "all events" and are there on request.
func TestRecentLeavesOutThePlayerList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.ADM")
	log := "AdminLog started on 2026-12-27 at 10:00:00\n\n" +
		"10:00:01 | Player \"Ann\" (id=A= pos=<1.0, 2.0, 3.0>) is connected\n" +
		"10:05:00 | ##### PlayerList log: 2 players\n" +
		"10:05:00 | Player \"Ann\" (id=A= pos=<1.0, 2.0, 3.0>)\n" +
		"10:05:00 | Player \"Bob\" (id=B= pos=<4.0, 5.0, 6.0>)\n" +
		"10:05:00 | #####\n"
	if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	for filter, want := range map[string]int{"": 1, "all": 1, "connect": 1, "position": 2, "other": 0} {
		got, err := Recent(path, 100, filter, "")
		if err != nil || len(got) != want {
			t.Errorf("filter %q: %d events (%v), want %d: %+v", filter, len(got), err, want, got)
		}
	}
}

// A join that worked and a death with its "died." line are one event each; a
// join that did not work stays, and so does a second death later on. The last
// `limit` events come out, however many there were.
func TestRecentTellsAnEventOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.ADM")
	log := "23:59:50 | Player \"Ann\" (id=A=) is connecting\n" +
		"23:59:52 | Player \"Bob\" (id=B=) is connecting\n" +
		"23:59:58 | Player \"Ann\" (id=A= pos=<1.0, 2.0, 3.0>) is connected\n" +
		"23:59:59 | Player \"Ann\" (DEAD) (id=A= pos=<1.0, 2.0, 3.0>) bled out\n" +
		"00:00:00 | Player \"Ann\" (DEAD) (id=A= pos=<1.0, 2.0, 3.0>) died. Stats> Water: 500 Energy: 500 Bleed sources: 1\n" +
		"00:20:00 | Player \"Ann\" (DEAD) (id=A= pos=<1.0, 2.0, 3.0>) died. Stats> Water: 0 Energy: 500 Bleed sources: 0\n"
	for i := 0; i < 50; i++ {
		log += fmt.Sprintf("00:21:%02d | Player \"Ann\" (id=A= pos=<1.0, 2.0, 3.0>) placed Fence Kit<FenceKit>\n", i)
	}
	if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Recent(path, 100, "", "")
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range got[:4] {
		kinds = append(kinds, e.Type+" "+e.Player+" "+e.Source)
	}
	want := []string{"other Bob ", "connect Ann ", "death Ann BledOut", "death Ann Thirst"}
	if !reflect.DeepEqual(kinds, want) || len(got) != 54 {
		t.Errorf("%d events, first %q, want %q", len(got), kinds, want)
	}
	if a := got[4].Act; a == nil || a.Action != "placed" || a.Class != "FenceKit" {
		t.Errorf("the building line lost what was done: %+v", got[4])
	}
	for _, limit := range []int{1, 7, 25} {
		got, err := Recent(path, limit, "base", "")
		if err != nil || len(got) != limit || got[limit-1].Time != "00:21:49" {
			t.Errorf("limit %d: %d events (%v), last %+v", limit, len(got), err, got[len(got)-1])
		}
	}
}
