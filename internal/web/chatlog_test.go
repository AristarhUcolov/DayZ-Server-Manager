// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dayzmanager/internal/rcon"
)

func TestChatArchiveWriteReadPrune(t *testing.T) {
	dir := t.TempDir()
	keep := 30
	a := newChatArchive(dir, func() int { return keep }, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { a.run(ctx); close(done) }()

	now := time.Now()
	yesterday := now.AddDate(0, 0, -1)
	a.push(rcon.ChatMsg{At: yesterday.UnixMilli(), Channel: "Global", Name: "Ann", Text: "old"})
	a.push(rcon.ChatMsg{At: now.UnixMilli(), Channel: "Global", Name: "Bob", Text: "Привет"})
	a.push(rcon.ChatMsg{At: now.UnixMilli() + 1, Channel: "Global", Text: "Restart soon", Source: rcon.ChatFromManager})
	cancel() // shutdown drains the queue
	<-done

	days := a.days()
	if len(days) != 2 || days[0].Date != now.Format("2006-01-02") || days[0].Count != 2 {
		t.Fatalf("days: %+v", days)
	}
	msgs, err := a.readDay(now.Format("2006-01-02"))
	if err != nil || len(msgs) != 2 || msgs[0].Text != "Привет" || msgs[1].Source != rcon.ChatFromManager {
		t.Fatalf("readDay: %+v %v", msgs, err)
	}
	if got := a.recent(2); len(got) != 2 || got[1].Text != "Restart soon" {
		t.Fatalf("recent: %+v", got)
	}
	if got := a.recent(10); len(got) != 3 || got[0].Text != "old" {
		t.Fatalf("recent across days: %+v", got)
	}
	// Path traversal through the date is refused.
	if _, err := a.readDay("../../manager"); err == nil {
		t.Fatal("bad date accepted")
	}
	// A torn last line (crash mid-write) is skipped, not fatal.
	f := filepath.Join(dir, "chat", now.Format("2006-01-02")+".jsonl")
	fh, _ := os.OpenFile(f, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = fh.WriteString(`{"at":1,"text":"tor`)
	fh.Close()
	if msgs, _ := a.readDay(now.Format("2006-01-02")); len(msgs) != 2 {
		t.Fatalf("torn line broke reading: %d", len(msgs))
	}
	// Retention.
	oldFile := filepath.Join(dir, "chat", now.AddDate(0, 0, -40).Format("2006-01-02")+".jsonl")
	_ = os.WriteFile(oldFile, []byte("{}\n"), 0o644)
	a.prune()
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatal("file past retention not pruned")
	}
	keep = 0 // forever
	_ = os.WriteFile(oldFile, []byte("{}\n"), 0o644)
	a.prune()
	if _, err := os.Stat(oldFile); err != nil {
		t.Fatal("retention 0 must keep everything")
	}
}

// The Dashboard asks for the newest messages every few seconds: they come from
// memory, and are the ones the files hold.
func TestChatNewestAtHand(t *testing.T) {
	dir := t.TempDir()
	a := newChatArchive(dir, func() int { return 0 }, nil)
	now := time.Now().Truncate(time.Second)
	day := now.Format("2006-01-02")
	file := filepath.Join(dir, "chat", day+".jsonl")
	msg := func(back int, text string) rcon.ChatMsg {
		return rcon.ChatMsg{At: now.UnixMilli() - int64(back), Channel: "Global", Name: "Ann", Text: text, Source: rcon.ChatFromPlayer}
	}
	// run writes the messages the way the panel does.
	run := func(list ...rcon.ChatMsg) {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { a.run(ctx); close(done) }()
		for _, m := range list {
			a.push(m)
		}
		cancel()
		<-done
	}
	texts := func(list []rcon.ChatMsg) (s string) {
		for _, m := range list {
			s += m.Text + " "
		}
		return s
	}
	if got := a.recent(5); len(got) != 0 {
		t.Fatalf("an empty archive: %+v", got)
	}
	run(msg(50, "b"), msg(10, "d"))
	run(msg(30, "c"), msg(9000, "a")) // from an admin log, later
	if got := texts(a.recent(10)); got != "a b c d " {
		t.Errorf("newest: %q", got)
	}
	fresh := newChatArchive(dir, func() int { return 0 }, nil)
	if got := texts(fresh.recent(10)); got != "a b c d " {
		t.Errorf("from the file: %q", got)
	}
	fresh.remember(msg(10, "d")) // was in the file already
	fresh.remember(msg(5, "e"))
	if got := texts(fresh.recent(3)); got != "c d e " {
		t.Errorf("after the file: %q", got)
	}
	got := fresh.recent(2)
	got[0].Text = "x" // the caller's own
	if got := texts(fresh.recent(2)); got != "d e " {
		t.Errorf("changed from outside: %q", got)
	}

	// The panel was cut off in the middle of a line: the next message is not
	// lost with it.
	f, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"at":1,"text":"tor`)
	f.Close()
	run(msg(1, "f"))
	if msgs, _ := a.readDay(day); texts(msgs) != "a b c d f " {
		t.Errorf("after a torn line: %q", texts(msgs))
	}
	if data, _ := os.ReadFile(file); strings.Contains(string(data), "\n\n") {
		t.Errorf("empty lines in the file: %q", data)
	}

	// As many as are kept, whatever the files hold.
	many := make([]rcon.ChatMsg, 0, chatAtHand+20)
	for i := 0; i < chatAtHand+20; i++ {
		many = append(many, msg(-i, "m"))
	}
	run(many...)
	if got := a.recent(1000); len(got) != chatAtHand || got[len(got)-1] != many[len(many)-1] {
		t.Errorf("%d messages at hand, the last %+v", len(got), got[len(got)-1])
	}
	// What the retention removes is gone from memory as well.
	old := msg(0, "old")
	old.At = now.AddDate(0, 0, -9).UnixMilli()
	b := newChatArchive(t.TempDir(), func() int { return 0 }, nil)
	a = b // what run writes to
	run(old, msg(0, "new"))
	if got := texts(b.recent(5)); got != "old new " {
		t.Errorf("before the retention: %q", got)
	}
	b.keepDays = func() int { return 5 }
	b.prune()
	if got := texts(b.recent(5)); got != "new " {
		t.Errorf("after the retention: %q", got)
	}
}
