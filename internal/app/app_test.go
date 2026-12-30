// Copyright (c) 2026 Aristarh Ucolov.
package app

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/server"
)

// A failed save must leave the live config untouched: committing first made
// the panel show unsaved values while the scheduler kept the old snapshot, and
// the change vanished on the next manager start.
func TestMutateConfigFailedSaveKeepsOldConfig(t *testing.T) {
	dir := t.TempDir()
	// The parent of manager.json is a file, so SaveManager cannot write.
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Manager{Language: "en", ServerPort: 2302}
	a := &App{
		Config:     cfg,
		configPath: filepath.Join(blocker, "manager.json"),
		Server:     server.NewController(dir, cfg, log.New(io.Discard, "", 0)),
	}
	err := a.MutateConfig(func(m *config.Manager) error {
		m.Language = "ru"
		return nil
	})
	if !errors.Is(err, ErrConfigSave) {
		t.Fatalf("want ErrConfigSave, got %v", err)
	}
	if got := a.Cfg().Language; got != "en" {
		t.Fatalf("unsaved change is live: language = %q, want en", got)
	}
}

// Every request reads the settings, several times. A disk that takes seconds to
// write manager.json must not hold up the whole panel for as long.
func TestReadingTheConfigDoesNotWaitForASave(t *testing.T) {
	a := &App{Config: &config.Manager{Language: "en", Exposure: "local"}, configPath: filepath.Join(t.TempDir(), "manager.json"),
		Log: log.New(io.Discard, "", 0)}
	a.Server = server.NewController(t.TempDir(), a.Config, a.Log)
	in, release, saved := make(chan struct{}), make(chan struct{}), make(chan error)
	go func() {
		saved <- a.MutateConfig(func(c *config.Manager) error {
			c.Language = "ru"
			close(in)
			<-release
			return nil
		})
	}()
	<-in
	read := make(chan string)
	go func() { read <- a.Cfg().Language + " " + a.Exposure() }()
	select {
	case got := <-read:
		if got != "en local" {
			t.Errorf("while the change is on its way: %q, want the settings before it", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("reading the settings waits for the change")
	}
	close(release)
	if err := <-saved; err != nil {
		t.Fatal(err)
	}
	if got := a.Cfg().Language; got != "ru" {
		t.Errorf("after the change: %q", got)
	}
}

func TestPlannedExitWindow(t *testing.T) {
	if plannedExit(4*time.Hour, 0) {
		t.Fatal("no countdown, no planned exit")
	}
	if !plannedExit(4*time.Hour+3*time.Minute, 240) {
		t.Fatal("a stop just after the countdown is the restart it asked for")
	}
	if plannedExit(90*time.Minute, 240) || plannedExit(5*time.Hour, 240) {
		t.Fatal("a stop far from the countdown is a crash")
	}
}
