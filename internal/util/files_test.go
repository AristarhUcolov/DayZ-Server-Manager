// Copyright (c) 2026 Aristarh Ucolov.
package util

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// A file is saved again and again while others keep reading it: every save
// goes through (on Windows one in ten used to fail with "Access is denied"),
// and nobody ever sees half of it.
func TestWriteFileWhileRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.json")
	versions := [][]byte{bytes.Repeat([]byte("a"), 100_000), bytes.Repeat([]byte("b"), 60_000)}
	if err := WriteFile(path, versions[0], 0o644); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				data, err := ReadFile(path)
				if err != nil {
					t.Errorf("read: %v", err)
					return
				}
				if !bytes.Equal(data, versions[0]) && !bytes.Equal(data, versions[1]) {
					t.Errorf("read half a file: %d bytes", len(data))
					return
				}
				time.Sleep(time.Millisecond)
			}
		}()
	}
	for i := 1; i <= 60; i++ {
		if err := WriteFile(path, versions[i%2], 0o644); err != nil {
			t.Errorf("save %d: %v", i, err)
			break
		}
	}
	close(stop)
	wg.Wait()
}

// Several savers of one file at the same moment: it ends up holding what one
// of them wrote, never a mixture, and no temporary file stays behind.
func TestWriteFileTogether(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shared.xml")
	for round := 0; round < 5; round++ {
		var wg sync.WaitGroup
		for i := 0; i < 6; i++ {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				if err := WriteFile(path, bytes.Repeat([]byte{byte('a' + i)}, 50_000*(i+1)), 0o644); err != nil {
					t.Errorf("writer %d: %v", i, err)
				}
			}(i)
		}
		wg.Wait()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if want := bytes.Repeat(data[:1], 50_000*int(data[0]-'a'+1)); !bytes.Equal(data, want) {
			t.Fatalf("round %d: a mixture of %d bytes", round, len(data))
		}
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestReadIfThere(t *testing.T) {
	dir := t.TempDir()
	if data, err := ReadIfThere(filepath.Join(dir, "none.json")); err != nil || data != nil {
		t.Errorf("no file: %q, %v", data, err)
	}
	// A folder in its place is not "no file".
	if _, err := ReadIfThere(dir); err == nil {
		t.Error("a folder was read as an empty file")
	}
}

func TestLoadJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bans.json")
	var said []string
	logf := func(f string, a ...interface{}) { said = append(said, fmt.Sprintf(f, a...)) }
	type store struct {
		Names []string `json:"names"`
		N     int      `json:"n"`
	}
	put := func(s string) {
		if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	v := store{N: 7}
	if err := LoadJSON(path, &v, logf); err != nil || v.N != 7 {
		t.Errorf("no file: %+v, %v", v, err)
	}
	put("\ufeff{\"names\":[\"a\"],\"n\":1}") // Notepad's mark is no fault
	if err := LoadJSON(path, &v, logf); err != nil || v.N != 1 || len(v.Names) != 1 {
		t.Errorf("file: %+v, %v", v, err)
	}
	put(" null\n")
	if err := LoadJSON(path, &v, logf); err != nil || v.N != 1 {
		t.Errorf("null: %+v, %v", v, err)
	}
	put(`{"n":"three","names":["a","b"]}`) // of another version of the panel
	if err := LoadJSON(path, &v, logf); err != nil || len(v.Names) != 2 {
		t.Errorf("another kind of value: %+v, %v", v, err)
	}
	if len(said) != 0 {
		t.Errorf("logged: %q", said)
	}

	// What a power cut can leave, and an edit by hand.
	for _, broken := range []string{strings.Repeat("\x00", 40), `{"names":["a",]}`} {
		put(broken)
		said, v = nil, store{}
		if err := LoadJSON(path, &v, logf); err != nil || len(said) != 1 {
			t.Errorf("broken: %v, logged %q", err, said)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Error("the broken file is still in its place")
		}
	}
	kept, _ := filepath.Glob(path + ".corrupt-*")
	if len(kept) == 0 {
		t.Error("the broken file was not kept")
	}

	// There, but not to be read: nothing that may be saved over it.
	if err := LoadJSON(dir, &v, logf); err == nil {
		t.Error("an unreadable file was taken for none")
	}
}

// What no waiting helps is told at once.
func TestRenameMissing(t *testing.T) {
	dir := t.TempDir()
	start := time.Now()
	err := Rename(filepath.Join(dir, "none"), filepath.Join(dir, "x"))
	if !os.IsNotExist(err) {
		t.Errorf("err = %v", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %v", took)
	}
}
