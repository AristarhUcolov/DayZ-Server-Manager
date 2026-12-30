// Copyright (c) 2026 Aristarh Ucolov.
//go:build windows

package config

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Another program has BattlEye's file to itself for a moment, just when the
// panel puts its password in. Taken for "no file", the settings the admin
// wrote there were gone.
func TestEnsureBEConfigWaitsForTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "beserver_x64.cfg")
	if err := os.WriteFile(path, []byte("RConPassword old\nRConPort 2399\nMaxPing 250\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	name, _ := syscall.UTF16PtrFromString(path)
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(150*time.Millisecond, func() { syscall.CloseHandle(h) })
	if _, err := EnsureBEConfig(dir, "new", 2306, false); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"RConPassword new", "RConPort 2399", "MaxPing 250"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("%q is missing in %q", want, data)
		}
	}
}
