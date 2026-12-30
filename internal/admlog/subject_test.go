// Copyright (c) 2026 Aristarh Ucolov.
package admlog

import (
	"math/rand"
	"regexp"
	"strings"
	"testing"
)

// The usual lines are cut directly. Whatever a line looks like, that must give
// what the regular expressions say.
func TestCutLikeTheExpressions(t *testing.T) {
	line := regexp.MustCompile(`^(\d{2}:\d{2}:\d{2})\s*\|\s*(.*)$`)
	rnd := rand.New(rand.NewSource(3))
	pick := func(list ...string) string { return list[rnd.Intn(len(list))] }
	const odd = "\"()<>=|[]:, \tpidDEA1й"
	usual, cut := 0, 0
	for i := 0; i < 60000; i++ {
		s := pick("12:34:56", "00:00:00", "1:2:3", "12:34:5x") + pick(" | ", "|", " |", "\t|  ", " ") +
			`Player "` + pick("Ann", "Bob (2)", `The "Wolf"`, "", " x ", "Иван", `a" (id=`) + `"` + pick(" ", "", " (DEAD) ", "(DEAD)", " (dead) ") +
			"(" + pick("id=", "steamID=", " id=", "ID=") + pick("AbC123=", "Unknown", "", "a b", "76561198000000000") +
			pick(" pos=<1.5, 2, 3>", "pos=<1,2,3>", " pos=<>", " pos=<1, 2", "", " pos=<1, 2, 3> x") + pick(")", " )", "") +
			pick("", " is connected", "[HP: 3] hit by Infected into Head(0) for 1 damage (Melee)", "  placed Fence Kit<FenceKit>", ` killed by Player "B" (id=x) with M4`)
		if n := rnd.Intn(4); i%3 > 0 { // and some of them damaged
			for ; n > 0; n-- {
				r := []rune(s)
				at := rnd.Intn(len(r))
				c := []rune(odd)[rnd.Intn(len([]rune(odd)))]
				switch rnd.Intn(3) {
				case 0:
					r = append(r[:at], r[at+1:]...)
				case 1:
					r[at] = c
				default:
					r = append(r[:at], append([]rune{c}, r[at:]...)...)
				}
				s = string(r)
			}
		}
		at, rest, ok := splitLine(s)
		m := line.FindStringSubmatch(s)
		if ok != (m != nil) || ok && (at != m[1] || strings.TrimLeft(rest, blank) != m[2]) {
			t.Fatalf("%q: %q %q %v, want %q", s, at, rest, ok, m)
		}
		_, body, _ := strings.Cut(s, "|")
		body = strings.TrimSpace(body)
		got, ok := readSubject(body)
		var want subject
		m = rePlayer.FindStringSubmatch(body)
		if m != nil {
			usual++
			want = subject{name: m[1], dead: m[2] != "", steam: m[3] == "steamID", id: m[4], pos: m[5], rest: m[6]}
			if p, direct := cutSubject(strings.TrimPrefix(body, `Player "`)); direct {
				cut++
				if p != want {
					t.Fatalf("%q cut: %+v, want %+v", body, p, want)
				}
			}
		}
		if ok != (m != nil) || got != want {
			t.Fatalf("%q: %+v %v, want %+v", body, got, ok, want)
		}
		// The other player of a hit.
		var by, exp Event
		by.harm(body)
		if m := reByPlayer.FindStringSubmatch(body); m != nil {
			exp.Target, exp.TargetID = m[1], strings.TrimSpace(m[2])
		}
		if by.Target != exp.Target || by.TargetID != exp.TargetID {
			t.Fatalf("by %q: %q %q, want %q %q", body, by.Target, by.TargetID, exp.Target, exp.TargetID)
		}
	}
	if usual < 10000 || cut < usual/2 {
		t.Errorf("%d lines with a player, %d of them cut directly", usual, cut)
	}
}
