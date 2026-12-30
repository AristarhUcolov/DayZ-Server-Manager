// Copyright (c) 2026 Aristarh Ucolov.
//go:build windows

package util

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// hold opens path the way a program does that keeps it to itself.
func hold(t *testing.T, path string) syscall.Handle {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestFileHeldByAnother(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db", "types.xml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	// For a moment: both wait it out.
	for name, use := range map[string]func() error{
		"read": func() error { _, err := ReadFile(path); return err },
		"open": func() error {
			f, err := Open(path)
			if err == nil {
				f.Close()
			}
			return err
		},
		"write": func() error { return WriteFile(path, []byte("new"), 0o644) },
		"remove": func() error {
			if err := Remove(path); err != nil {
				return err
			}
			return WriteFile(path, []byte("new"), 0o644)
		},
		"remove the folder": func() error {
			if err := RemoveAll(filepath.Dir(path)); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return err
			}
			return WriteFile(path, []byte("new"), 0o644)
		},
	} {
		h := hold(t, path)
		time.AfterFunc(120*time.Millisecond, func() { syscall.CloseHandle(h) })
		if err := use(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	// For good: told in the end, and the file is as it was.
	h := hold(t, path)
	if _, err := ReadFile(path); !inUse(err) {
		t.Errorf("read of a held file: %v", err)
	}
	if err := WriteFile(path, []byte("newer"), 0o644); err == nil {
		t.Error("a held file was replaced")
	}
	syscall.CloseHandle(h)
	if data, _ := os.ReadFile(path); string(data) != "new" {
		t.Errorf("the file holds %q", data)
	}
	if _, err := os.Stat(path + ".tmp"); err == nil {
		t.Error("the temporary file stayed")
	}
}
