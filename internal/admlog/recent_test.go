// Copyright (c) 2026 Aristarh Ucolov.
package admlog

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// wholeLog is the plain way to answer: every line of the log, each time.
type wholeLog struct {
	all  []Event
	hide []bool // told by another line
}

func readWhole(path string) (l wholeLog) {
	f, _ := os.Open(path)
	defer f.Close()
	joining, died := map[string]int{}, map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		ev, ok := ParseLine(sc.Text())
		if !ok {
			continue
		}
		if ev.Type == "other" && strings.HasPrefix(ev.Message, "is connecting") {
			joining[ev.ID] = len(l.all)
		} else if ev.Type == "connect" {
			if at, ok := joining[ev.ID]; ok {
				l.hide[at] = true
				delete(joining, ev.ID)
			}
		} else if ev.Type == "death" {
			at, ok := died[ev.ID]
			died[ev.ID] = ev.Time
			if ok && secondsApart(at, ev.Time) <= 10 {
				continue
			}
		}
		l.all, l.hide = append(l.all, ev), append(l.hide, false)
	}
	return l
}

func (l *wholeLog) recent(q question) []Event {
	q.player = strings.ToLower(q.player)
	out := []Event{}
	for i := range l.all {
		if !l.hide[i] && q.wants(&l.all[i]) {
			out = append(out, l.all[i])
		}
	}
	return out[max(len(out)-q.limit, 0):]
}

// randomLog makes up a busy server: joins, deaths told twice, fights, chat and
// the player list.
type randomLog struct {
	rnd *rand.Rand
	at  time.Time
}

func (l *randomLog) lines(n int) string {
	var b strings.Builder
	id := func(k int) string { return fmt.Sprintf("%043d=", k) }
	say := func(k int, dead bool, text string) {
		l.at = l.at.Add(time.Duration(l.rnd.Intn(4)) * time.Second)
		mark := ""
		if dead {
			mark = " (DEAD)"
		}
		fmt.Fprintf(&b, "%s | Player \"Survivor %d\"%s (id=%s pos=<%d.5, 700.1, 12.0>)%s\n", l.at.Format("15:04:05"), k, mark, id(k), l.rnd.Intn(15000), text)
	}
	for i := 0; i < n; i++ {
		k := l.rnd.Intn(40)
		switch l.rnd.Intn(9) {
		case 0:
			say(k, false, " is connecting")
			if l.rnd.Intn(4) > 0 {
				say(k, false, " is connected")
			}
		case 1:
			say(k, false, " has been disconnected")
		case 2:
			say(k, true, " bled out")
			say(k, true, " died. Stats> Water: 100 Energy: 200 Bleed sources: 1")
		case 3:
			say(k, false, fmt.Sprintf(" hit by Player \"Survivor %d\" (id=%s pos=<1, 2, 3>) into Torso(12) for 20 damage (Bullet_556x45) with M4-A1 from 44.2 meters", (k+1)%40, id((k+1)%40)))
		case 4:
			say(k, false, " placed Fireplace")
		case 5:
			fmt.Fprintf(&b, "%s | Chat(\"Survivor %d\"(id=%s)): hello %d\n", l.at.Format("15:04:05"), k, id(k), i)
		default:
			fmt.Fprintf(&b, "%s | ##### PlayerList log: 40 players\n", l.at.Format("15:04:05"))
			for p := 0; p < 40; p++ {
				say(p, false, "")
			}
			fmt.Fprintf(&b, "%s | #####\n", l.at.Format("15:04:05"))
		}
	}
	return b.String()
}

// However the log grows, in whole lines or in the middle of one, the answer is
// the one of reading all of it.
func TestRecentGoesOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "DayZServer_x64.ADM")
	l := &randomLog{rand.New(rand.NewSource(7)), time.Date(2026, 12, 30, 22, 0, 0, 0, time.UTC)}
	// As many as are kept, so that each of them goes on from the last time.
	questions := []question{{limit: 20}, {limit: 200, kind: "all"}, {limit: 50, kind: "death"}, {limit: 200, player: "Survivor 7"},
		{limit: 30, kind: "position"}, {limit: 100, kind: "base"}, {limit: 3, kind: "chat"}, {limit: 200, kind: "nothing"}}
	check := func(when string) {
		t.Helper()
		log := readWhole(path)
		for _, q := range questions {
			got, err := Recent(path, q.limit, q.kind, q.player)
			if want := log.recent(q); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("%s, %+v: %d events (%v), want %d\nlast %+v\nwant %+v", when, q, len(got), err, len(want), tailOf(got), tailOf(want))
			}
		}
	}
	add := func(text string) {
		t.Helper()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			_, err = f.WriteString(text)
			f.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	add("")
	check("an empty log")
	add("AdminLog started on 2026-12-30 at 22:00:00")
	check("a head without its line break")
	add("\n\n" + l.lines(400))
	check("the first read")
	kept := slices.Clone(readings.list)
	parsed := 0
	for _, r := range kept {
		parsed += r.n
	}
	for i := 0; i < 12; i++ {
		text := l.lines(1 + l.rnd.Intn(6))
		cut := l.rnd.Intn(len(text))
		add(text[:cut])
		check(fmt.Sprintf("growth %d, a part of it", i))
		add(text[cut:])
		check(fmt.Sprintf("growth %d", i))
	}
	st, _ := os.Stat(path)
	if !slices.Equal(kept, readings.list) || len(kept) != len(questions) {
		t.Errorf("%d readings instead of the %d from before", len(readings.list), len(kept))
	}
	for _, r := range kept {
		parsed -= r.n
		if r.off != st.Size() || r.n < 100 {
			t.Errorf("%+v: read up to %d of %d, %d lines", r.question, r.off, st.Size(), r.n)
		}
	}
	if parsed >= 0 {
		t.Errorf("nothing was added to what had been read")
	}

	// Another log under the same name, longer than the former one was.
	old, _ := os.ReadFile(path)
	if err := os.WriteFile(path, []byte("AdminLog started on 2026-12-31 at 04:00:00\n\n"+l.lines(20)+strings.Repeat(l.lines(30), 8)+l.lines(400)), 0o644); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Size() <= int64(len(old)) {
		t.Fatalf("the new log is shorter: %d of %d", st.Size(), len(old))
	}
	check("a new log")
	if err := os.WriteFile(path, []byte(l.lines(3)), 0o644); err != nil {
		t.Fatal(err)
	}
	check("a short new log")
	if _, err := Recent(path+".gone", 20, "", ""); !os.IsNotExist(err) {
		t.Errorf("no log: %v", err)
	}
	// Other questions take the place of the oldest ones.
	questions = []question{{limit: 1}, {limit: 200}, {limit: 200, kind: "chat", player: "survivor 1"}}
	check("other questions")
	if n := len(readings.list); n != 8 || readings.list[7].question != (question{path, 200, "chat", "survivor 1"}) {
		t.Errorf("%d readings are kept, the last %+v", n, readings.list[n-1].question)
	}
}

func tailOf(list []Event) []Event { return list[max(len(list)-3, 0):] }
