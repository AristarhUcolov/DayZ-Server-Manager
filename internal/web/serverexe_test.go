// Copyright (c) 2026 Aristarh Ucolov.
package web

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The server program is searched a megabyte at a time: a key that straddles
// two chunks is still found, and a missing one is not.
func TestFileContainsAcrossChunks(t *testing.T) {
	dir := t.TempDir()
	key := []byte("thirdPersonView")
	data := bytes.Repeat([]byte{0x90}, 3<<20)
	copy(data[1<<20-7:], key)
	p := filepath.Join(dir, "DayZServer_x64.exe")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, err := fileContains(p, key); err != nil || !ok {
		t.Fatalf("key across the chunk border not found: %v %v", ok, err)
	}
	if ok, _ := fileContains(p, []byte("noSuchSettingAnywhere")); ok {
		t.Fatal("found a key that is not there")
	}
	small := filepath.Join(dir, "small.bin")
	_ = os.WriteFile(small, []byte("abcthird"), 0o644)
	if ok, _ := fileContains(small, []byte("third")); !ok {
		t.Fatal("a short file")
	}
	if _, err := fileContains(filepath.Join(dir, "missing"), key); err == nil {
		t.Fatal("a missing file read")
	}
}
