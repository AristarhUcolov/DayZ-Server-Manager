// Copyright (c) 2026 Aristarh Ucolov.
package players

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// The base holds everything the panel knows of the players: one that is broken
// is kept beside the new one, one that cannot be read is left alone.
func TestBaseThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "players.json")
	var said []string
	logf := func(f string, a ...interface{}) { said = append(said, fmt.Sprintf(f, a...)) }

	if err := os.WriteFile(path, []byte(`{"players":{"x":{"name":"Bo`), 0o644); err != nil {
		t.Fatal(err)
	}
	save := func(s *Store) { s.mu.Lock(); s.save(); s.unlock() }
	s := Open(dir, logf)
	save(s)
	kept, _ := filepath.Glob(path + ".corrupt-*")
	if len(kept) != 1 || len(said) != 1 || s.unread {
		t.Errorf("broken base: kept %v, said %q, unread %v", kept, said, s.unread)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("no new base: %v", err)
	}

	// A folder stands in for a file this account may not read.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	said = nil
	s = Open(dir, logf)
	save(s)
	if st, err := os.Stat(path); err != nil || !st.IsDir() || !s.unread || len(said) != 1 {
		t.Errorf("unreadable base: %v, unread %v, said %q", err, s.unread, said)
	}
	if n := len(s.d.Players); n != 0 || s.d.Offsets == nil {
		t.Errorf("the store cannot be used: %d players", n)
	}
}

// A slow disk holds up the writing, not the pages that read the players; and
// of two states on their way to the disk the newer one stays.
func TestReadingDoesNotWaitForTheDisk(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir, nil)
	s.mu.Lock()
	s.d.Players["ann"] = &Player{Name: "Ann"}
	s.mu.Unlock()
	s.file.Lock() // the disk is busy
	var done sync.WaitGroup
	for _, note := range []string{"first", "second", "third"} {
		done.Add(1)
		go func() { defer done.Done(); s.SetMeta("ann", note, false) }()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
			if p, _ := s.Get("ann"); p.Note == note {
				break
			}
			if time.Now().After(end) {
				t.Fatal("reading a player waits for the disk")
			}
		}
	}
	s.file.Unlock()
	done.Wait()
	if p, _ := Open(dir, nil).Get("ann"); p.Note != "third" {
		t.Errorf("on the disk: %q", p.Note)
	}
}
