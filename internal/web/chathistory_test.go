// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dayzmanager/internal/rcon"
)

// Chat lines of an admin log come into the history with their real date
// (past midnight too), once: a line the RCon stream already delivered is not
// added again. The search then finds them across days, by player and words.
func TestChatHistoryFromADM(t *testing.T) {
	day := time.Now().AddDate(0, 0, -2)
	dir := t.TempDir()
	adm := filepath.Join(dir, "DayZServer_x64.ADM")
	body := "AdminLog started on " + day.Format("2006-01-02") + " at 23:50:00\n" +
		// The engine's own chat line; the one below names a channel.
		`23:58:10 | Chat("Alice"(id=AAA=)): hello all` + "\n" +
		`23:59:00 | Player "Bob" (id=BBB= pos=<1,2,3>) hit by Player "Alice"` + "\n" +
		`00:01:05 | Player "Bob" (id=BBB= pos=<1,2,3>) Chat("Side"): after midnight` + "\n"
	if err := os.WriteFile(adm, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	msgs := readADMChat(adm)
	if len(msgs) != 2 {
		t.Fatalf("chat lines: %+v", msgs)
	}
	if msgs[0].Channel != "Global" || msgs[0].Text != "hello all" || dayOf(msgs[0].At) != day.Format("2006-01-02") {
		t.Fatalf("first: %+v", msgs[0])
	}
	if msgs[1].Channel != "Side" || dayOf(msgs[1].At) != day.AddDate(0, 0, 1).Format("2006-01-02") {
		t.Fatalf("past midnight: %+v (%s)", msgs[1], dayOf(msgs[1].At))
	}

	a := newChatArchive(t.TempDir(), func() int { return 0 }, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go a.run(ctx)
	// The RCon stream had Alice's line two seconds later.
	a.push(rcon.ChatMsg{At: msgs[0].At + 2000, Channel: "Global", Name: "Alice", Text: "hello all"})
	waitFor(t, func() bool { m, _ := a.readDay(dayOf(msgs[0].At)); return len(m) == 1 })

	if n := a.addMissing(msgs, time.Now().AddDate(0, 0, -30)); n != 1 {
		t.Fatalf("added %d, want 1 (Alice's line was there)", n)
	}
	waitFor(t, func() bool { m, _ := a.readDay(dayOf(msgs[1].At)); return len(m) == 1 })
	if n := a.addMissing(msgs, time.Now().AddDate(0, 0, -30)); n != 0 {
		t.Fatalf("a second import added %d", n)
	}

	got, total, top, chans := a.search(chatQuery{limit: 10})
	if total != 2 || len(got) != 2 || got[0].Name != "Bob" {
		t.Fatalf("all: total %d %+v", total, got)
	}
	if len(top) != 2 || len(chans) != 2 {
		t.Fatalf("top %+v channels %v", top, chans)
	}
	if got, total, _, _ := a.search(chatQuery{player: "ali", limit: 10}); total != 1 || got[0].Name != "Alice" {
		t.Fatalf("by player: %+v", got)
	}
	if _, total, _, _ := a.search(chatQuery{q: "midnight", channel: "side", limit: 10}); total != 1 {
		t.Fatalf("by words and channel: %d", total)
	}
	if _, total, _, _ := a.search(chatQuery{from: day.AddDate(0, 0, 1).Format("2006-01-02"), limit: 10}); total != 1 {
		t.Fatalf("from a date: %d", total)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}
