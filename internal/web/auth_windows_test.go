// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Another program has sessions.json open, so writing it takes long. Requests
// need the sessions all the time and must not wait for that; who signs in or
// out meanwhile is in the file afterwards.
func TestSessionsAreWrittenBesideTheRequests(t *testing.T) {
	dir := t.TempDir()
	m := newAuthManager(dir, nil)
	path := filepath.Join(dir, "sessions.json")
	add := func(id string) {
		m.sessions[id] = &session{ID: id, User: "admin", Created: int64(len(m.sessions)), Expires: time.Now().Add(time.Hour).Unix(), Remember: true}
		m.dirty = true
	}
	saved := func() (ids string) {
		var list []session
		data, _ := os.ReadFile(path)
		_ = json.Unmarshal(data, &list)
		for _, s := range list {
			ids += s.ID
		}
		return ids
	}
	add("a")
	m.flush()
	if got := saved(); got != "a" {
		t.Fatalf("saved %q", got)
	}
	held, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	add("b")
	done := make(chan bool)
	go func() { m.flush(); close(done) }()
	for m.isDirty() { // until the writing has begun
		time.Sleep(time.Millisecond)
	}
	select {
	case <-done:
		t.Fatal("the file could be replaced while it was open")
	default: // still being written, and the sessions were free to ask
	}
	signedIn := make(chan error)
	go func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		add("c")
		signedIn <- m.flushLocked()
	}()
	time.Sleep(20 * time.Millisecond)
	held.Close()
	if err := <-signedIn; err != nil {
		t.Fatal(err)
	}
	<-done
	if got := saved(); got != "abc" || m.dirty {
		t.Errorf("saved %q, still to be saved: %v", got, m.dirty)
	}
}

func (m *authManager) isDirty() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dirty
}
