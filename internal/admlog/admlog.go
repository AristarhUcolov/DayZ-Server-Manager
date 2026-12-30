// Copyright (c) 2026 Aristarh Ucolov.
//
// DayZ admin log (.ADM) parser.
//
// Each .ADM file has a header naming the server version and a timestamp. Every
// subsequent line starts with "HH:MM:SS |" followed by an event. The wording
// is the game's own — the engine writes the first group, the script plugin
// PluginAdminLog (scripts.pbo, 4_World) the rest; P stands for
// Player "<name>" (id=<id> pos=<x, z, y>), with (DEAD) after the name of a
// dead one:
//
//	Player "<name>" (id=<id>) is connecting
//	P is connected / P has been disconnected
//	Chat("<name>"(id=<id>)): <text>
//	PLAYER REPORT: <date_time> <name>: <text>              (#toadmin in the chat)
//
//	P[HP: 71] hit by P into Torso(3) for 28 damage (Bullet_556x45) with M4-A1 from 142.7 meters
//	P[HP: 92] hit by Infected into LeftArm(2) for 7 damage (MeleeInfected)
//	P killed by P with Mosin 91/30 from 311.8 meters
//	P killed by P (OffroadHatchback) / killed by NO DRIVER (OffroadHatchback)
//	P killed by ZmbM_HermitSkinny_Beard
//	P died. Stats> Water: 565 Energy: 566 Bleed sources: 2  (after "bled out", "committed suicide" too)
//	P is disconnecting while being unconscious
//	P                                                      (player list, every 5 min)
//	P placed …, built …, destroyed …                       (see base.go)
//	[CodeLock] Blocked exploit attempt: <name> (id <id>) - (pos <x, y, z>) | <reason>
//
// Anything that doesn't match falls into event type "other" with the raw tail.
package admlog

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Event struct {
	Time     string    `json:"time"`               // "HH:MM:SS" as-is from the log
	Type     string    `json:"type"`               // connect/disconnect/combatlog/kill/hit/chat/death/report/exploit/position/other
	Player   string    `json:"player,omitempty"`   // subject
	ID       string    `json:"id,omitempty"`       // subject's id= (DayZ's player ID) when present
	SteamID  string    `json:"steamId,omitempty"`  // subject's steamID=, in the one line that may carry it
	Dead     bool      `json:"dead,omitempty"`     // the subject is dead
	Target   string    `json:"target,omitempty"`   // victim/attacker for hit/kill
	TargetID string    `json:"targetId,omitempty"` // target's id= when present
	Weapon   string    `json:"weapon,omitempty"`   // "with Mosin 91/30 from …" → "Mosin 91/30"; the vehicle of a driver
	Distance string    `json:"distance,omitempty"` // "from 123.4 meters" → "123.4"
	Zone     string    `json:"zone,omitempty"`     // where a hit struck: "Torso"
	Damage   string    `json:"damage,omitempty"`   // of a hit: "28.6"
	Source   string    `json:"source,omitempty"`   // what did it when no player did: "ZmbM_HermitSkinny_Beard", "FallDamage"; of a death: see Cause…
	Message  string    `json:"message,omitempty"`  // chat text or raw tail
	Channel  string    `json:"channel,omitempty"`  // of a chat line that names one
	Pos      []float64 `json:"pos,omitempty"`      // [x,z,y]
	// Base is set on base-building lines (type "other"): build, raid or
	// stash; Act says what exactly was done — see BaseAction.
	Base string `json:"base,omitempty"`
	Act  *Base  `json:"act,omitempty"`
	Raw  string `json:"raw"`
}

// Causes of a death no one else did (Event.Source of a "death").
const (
	CauseBledOut = "BledOut"
	CauseDrowned = "Drowned"
	CauseThirst  = "Thirst"
	CauseHunger  = "Hunger"
)

var (
	// The subject in front of a line. A name may hold quotes, so it ends at
	// the quote before "(id=". (readSubject takes the usual lines apart.)
	rePlayer = regexp.MustCompile(`^Player "(.*?)"\s*(\(DEAD\)\s*)?\(\s*(id|steamID)=([^)]*?)\s*(?:pos=<([^>]*)>)?\s*\)\s*(.*)$`)
	// The other player of a hit or a kill, at the start of what follows "by".
	reByPlayer = regexp.MustCompile(`^Player "(.*?)"\s*(?:\(DEAD\)\s*)?\(\s*id=([^)]*?)\s*(?:pos=<[^>]*>)?\s*\)\s*(.*)$`)
	// The engine's chat line; a server may also write the channel in the
	// player's own line.
	reEngineChat = regexp.MustCompile(`^Chat\("(.*?)"\s*\(id=([^)]*)\)\):\s*(.*)$`)
	reChat       = regexp.MustCompile(`^Chat\("([^"]*)"\):\s*(.*)$`)
	reReport     = regexp.MustCompile(`^PLAYER REPORT:\s*(?:<[-\d_ :]*>\s*)?<(.*?)>:\s*(.*)$`)
	reExploit    = regexp.MustCompile(`^\[CodeLock\] Blocked exploit attempt:\s*(?:(.*) \(id ([^)]*)\)|unknown)(?:\s*- \(pos <([^>]*)>\))?\s*\|\s*(.*)$`)
	reHitBy      = regexp.MustCompile(`^(hit by|killed by)\s+(.*)$`)
	// DayZ prints a health annotation between the position and the verb on hit
	// lines: `pos=<…>)[HP: 98.19] hit by …`. Strip it so the verb detection sees
	// "hit by …" (without this, no hit line parses → no live-map positions).
	reHP = regexp.MustCompile(`^\[HP:[^\]]*\]\s*`)
	// into Torso(3) for 28.6 damage (Bullet_556x45)
	reInto = regexp.MustCompile(`^into ([A-Za-z0-9_]+)(?:\(-?\d+\))?(?:\s+for\s+([\d.]+(?:e[-+]?\d+)?)\s+damage)?(?:\s*\(([^)]*)\))?\s*(.*)$`)
	// with Mosin 91/30 from 311.8 meters
	reWith = regexp.MustCompile(`^with\s+(.+?)(?:\s+from\s+([\d.]+(?:e[-+]?\d+)?)\s*meters?)?\s*$`)
	// (OffroadHatchback) of a driver, "with TransportHit (…)" of a hit by one
	reVehicle = regexp.MustCompile(`^(?:with\s+[A-Za-z0-9_]+\s+)?\(([A-Za-z0-9_]+)\)\s*$`)
	reStats   = regexp.MustCompile(`Water:\s*(-?[\d.]+)\s+Energy:\s*(-?[\d.]+)`)
	reBleeds  = regexp.MustCompile(`Bleed sources:\s*(\d+)`)
)

// ParseLine turns a single .ADM line into an Event. Returns ok=false for the
// file header, blank lines and the frame of the player list.
func ParseLine(s string) (Event, bool) {
	s = strings.TrimRight(s, "\r\n")
	if s == "" {
		return Event{}, false
	}
	at, body, ok := splitLine(s)
	if !ok {
		return Event{}, false
	}
	ev := Event{Time: at, Raw: s}
	body = strings.TrimSpace(body)
	if strings.HasPrefix(body, "#####") {
		// "##### PlayerList log: 12 players" … "#####": no event.
		return Event{}, false
	}

	who, ok := readSubject(body)
	if !ok {
		ev.unattended(body)
		return ev, true
	}
	ev.Player, ev.Dead = who.name, who.dead
	if id := strings.TrimSpace(who.id); who.steam {
		ev.SteamID = id
	} else {
		ev.ID = id
	}
	if who.pos != "" {
		ev.Pos = parsePos(who.pos)
	}
	// Strip the "[HP: nn]" health annotation so a hit line's verb ("hit by …")
	// starts the tail.
	tail := strings.TrimSpace(who.rest)
	if strings.HasPrefix(tail, "[HP:") {
		tail = strings.TrimSpace(reHP.ReplaceAllString(tail, ""))
	}

	if strings.HasPrefix(tail, "Chat(") {
		if cm := reChat.FindStringSubmatch(tail); cm != nil {
			ev.Type, ev.Channel, ev.Message = "chat", strings.TrimSpace(cm[1]), strings.TrimSpace(cm[2])
			return ev, true
		}
	}
	if strings.HasPrefix(tail, "hit by") || strings.HasPrefix(tail, "killed by") {
		if hm := reHitBy.FindStringSubmatch(tail); hm != nil {
			ev.Type = "hit"
			if hm[1] == "killed by" {
				ev.Type = "kill"
			}
			ev.harm(hm[2])
			return ev, true
		}
	}
	if cause, ok := deathCause(tail); ok {
		ev.Type, ev.Source, ev.Message = "death", cause, tail
		return ev, true
	}
	switch {
	case strings.HasPrefix(tail, "is disconnecting while"):
		// Logging out while unconscious or restrained; the line about the
		// disconnect itself follows.
		ev.Type, ev.Message = "combatlog", tail
	case strings.Contains(tail, "disconnected"):
		ev.Type = "disconnect"
	case strings.Contains(tail, "connected"):
		ev.Type = "connect"
	case tail == "" && ev.Pos != nil:
		// The periodic player list (serverDZ.cfg adminLogPlayerList = 1)
		// writes each player as a bare `Player "X" (id=… pos=<…>)` every
		// five minutes — the steadiest position source the log has.
		ev.Type = "position"
	default:
		// "is connecting" too: "is connected" follows, and one join must not
		// count as two sessions.
		ev.Type, ev.Message = "other", tail
		if b, ok := BaseAction(ev); ok {
			ev.Base, ev.Act = b.Kind, &b
		}
	}
	return ev, true
}

// blank is what \s stands for in a regular expression.
const blank = "\t\n\f\r "

// splitLine takes "HH:MM:SS | rest" apart.
func splitLine(s string) (at, rest string, ok bool) {
	if len(s) < 9 {
		return "", "", false
	}
	for i := 0; i < 8; i++ {
		if c := s[i]; i%3 == 2 && c != ':' || i%3 != 2 && (c < '0' || c > '9') {
			return "", "", false
		}
	}
	rest, ok = strings.CutPrefix(strings.TrimLeft(s[8:], blank), "|")
	return s[:8], rest, ok
}

// subject is the player a line starts with, and what is told of them.
type subject struct {
	name, id, pos, rest string
	dead, steam         bool // steam: the id is a steamID
}

// readSubject takes `Player "<name>" (DEAD) (id=<id> pos=<…>) <rest>` apart.
// A busy server writes tens of thousands of these a day, so a line as the game
// writes it is cut directly (a fraction of the time); a name with quotes in it
// and anything else unusual is for the regular expression.
func readSubject(body string) (p subject, ok bool) {
	s, ok := strings.CutPrefix(body, `Player "`)
	if !ok {
		return p, false
	}
	if p, ok = cutSubject(s); ok {
		return p, true
	}
	m := rePlayer.FindStringSubmatch(body)
	if m == nil {
		return subject{}, false
	}
	return subject{name: m[1], dead: m[2] != "", steam: m[3] == "steamID", id: m[4], pos: m[5], rest: m[6]}, true
}

// cutSubject is readSubject for a usual line, from the name on.
func cutSubject(s string) (p subject, ok bool) {
	if p.name, s, ok = strings.Cut(s, `"`); !ok {
		return p, false
	}
	s = strings.TrimLeft(s, blank)
	if s, p.dead = strings.CutPrefix(s, "(DEAD)"); p.dead {
		s = strings.TrimLeft(s, blank)
	}
	if s, ok = strings.CutPrefix(s, "("); !ok {
		return p, false
	}
	s = strings.TrimLeft(s, blank)
	if s, p.steam = strings.CutPrefix(s, "steamID="); !p.steam {
		if s, ok = strings.CutPrefix(s, "id="); !ok {
			return p, false
		}
	}
	if s, p.rest, ok = strings.Cut(s, ")"); !ok {
		return p, false
	}
	p.rest = strings.TrimLeft(p.rest, blank)
	if id, pos, found := strings.Cut(s, "pos=<"); found {
		var after string
		if p.pos, after, ok = strings.Cut(pos, ">"); !ok || strings.TrimLeft(after, blank) != "" {
			return p, false
		}
		s = id
	}
	p.id = strings.TrimRight(s, blank)
	return p, true
}

// unattended reads a line that does not start with a player.
func (ev *Event) unattended(body string) {
	if m := reEngineChat.FindStringSubmatch(body); m != nil {
		ev.Type, ev.Player, ev.ID, ev.Message = "chat", m[1], strings.TrimSpace(m[2]), strings.TrimSpace(m[3])
		return
	}
	if m := reReport.FindStringSubmatch(body); m != nil {
		ev.Type, ev.Player, ev.Message = "report", strings.TrimSpace(m[1]), strings.TrimSpace(m[2])
		return
	}
	if m := reExploit.FindStringSubmatch(body); m != nil {
		ev.Type, ev.Player, ev.ID, ev.Message = "exploit", m[1], strings.TrimSpace(m[2]), strings.TrimSpace(m[4])
		// A vector of the game is x, height, z; the log's positions are
		// x, z, height.
		if p := parsePos(m[3]); len(p) == 3 {
			ev.Pos = []float64{p[0], p[2], p[1]}
		}
		return
	}
	ev.Type, ev.Message = "other", body
}

// harm reads what follows "hit by" and "killed by": who or what did it, where
// it struck and with what.
func (ev *Event) harm(rest string) {
	other, ok := strings.CutPrefix(rest, `Player "`)
	if by, usual := cutSubject(other); ok && usual && !by.steam {
		ev.Target, ev.TargetID, rest = by.name, strings.TrimSpace(by.id), by.rest
	} else if m := reByPlayer.FindStringSubmatch(rest); ok && m != nil {
		ev.Target, ev.TargetID, rest = m[1], strings.TrimSpace(m[2]), m[3]
	} else {
		// An infected, an animal, a fall, a grenade: a class or a name in the
		// server's language, up to where it struck or what it used.
		end := len(rest)
		for _, sep := range []string{" into ", " with ", " ("} {
			if i := strings.Index(rest, sep); i >= 0 && i < end {
				end = i
			}
		}
		ev.Source, rest = strings.TrimSpace(rest[:end]), rest[end:]
	}
	rest = strings.TrimSpace(rest)
	ev.Message = rest
	ammo := ""
	if m := reInto.FindStringSubmatch(rest); m != nil {
		ev.Zone, ev.Damage, ammo, rest = m[1], m[2], m[3], strings.TrimSpace(m[4])
	}
	if m := reVehicle.FindStringSubmatch(rest); m != nil {
		if ev.Target == "" && ev.Source == "NO DRIVER" {
			ev.Source = m[1] // a vehicle that rolled without a driver
		} else if ev.Target != "" {
			ev.Weapon = m[1]
		}
		return
	}
	if m := reWith.FindStringSubmatch(rest); m != nil {
		ev.Weapon, ev.Distance = strings.Trim(m[1], "() "), m[2]
	} else if ev.Target != "" && strings.HasPrefix(ammo, "MeleeFist") {
		ev.Weapon = "MeleeFist"
	}
}

// deathCause recognises the lines about a death no one else did. Only these:
// a dead player's other lines ("is choosing to respawn", the player list)
// carry (DEAD) as well.
func deathCause(tail string) (string, bool) {
	switch {
	case strings.HasPrefix(tail, "committed suicide"):
		return "", true
	case strings.HasPrefix(tail, "bled out"):
		return CauseBledOut, true
	case strings.HasPrefix(tail, "drowned"), strings.HasPrefix(tail, "has drowned"):
		return CauseDrowned, true
	case !strings.HasPrefix(tail, "died"):
		return "", false
	}
	if m := reBleeds.FindStringSubmatch(tail); m != nil && m[1] != "0" {
		return CauseBledOut, true
	}
	if m := reStats.FindStringSubmatch(tail); m != nil {
		if parseFloat(m[1]) <= 0 {
			return CauseThirst, true
		}
		if parseFloat(m[2]) <= 0 {
			return CauseHunger, true
		}
	}
	return "", true
}

func parsePos(s string) []float64 {
	parts := strings.Split(s, ",")
	if len(parts) < 2 {
		return nil
	}
	out := make([]float64, 0, 3)
	for _, p := range parts {
		f := parseFloat(strings.TrimSpace(p))
		out = append(out, f)
	}
	return out
}

func parseFloat(s string) float64 {
	var f float64
	var sign float64 = 1
	if strings.HasPrefix(s, "-") {
		sign = -1
		s = s[1:]
	}
	dot := false
	div := 1.0
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			f = f*10 + float64(r-'0')
			if dot {
				div *= 10
			}
		case r == '.':
			dot = true
		default:
			return sign * f / div
		}
	}
	return sign * f / div
}

// ---------------------------------------------------------------------------
// File helpers.

// Latest returns the newest-mtime .ADM in profilesDir, or "".
func Latest(profilesDir string) string {
	entries, err := os.ReadDir(profilesDir)
	if err != nil {
		return ""
	}
	type candidate struct {
		path string
		mod  time.Time
	}
	var best *candidate
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".adm") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		c := candidate{path: filepath.Join(profilesDir, e.Name()), mod: info.ModTime()}
		if best == nil || c.mod.After(best.mod) {
			cc := c
			best = &cc
		}
	}
	if best == nil {
		// fall back to name-desc sort (DayZ uses timestamps in filenames)
		names := []string{}
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".adm") {
				names = append(names, e.Name())
			}
		}
		sort.Sort(sort.Reverse(sort.StringSlice(names)))
		if len(names) > 0 {
			return filepath.Join(profilesDir, names[0])
		}
		return ""
	}
	return best.path
}

// secondsApart is how long after a the time b is, both "HH:MM:SS"; a log runs
// on over midnight.
func secondsApart(a, b string) int {
	sec := func(s string) int {
		t := 0
		for _, p := range strings.Split(s, ":") {
			n, _ := strconv.Atoi(p)
			t = t*60 + n
		}
		return t
	}
	return (sec(b) - sec(a) + 86400) % 86400
}
