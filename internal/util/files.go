// Copyright (c) 2026 Aristarh Ucolov.
//
// Reading and replacing files that others use at the same time.
//
// Windows refuses to replace or move a file another program has open, and to
// open one at the very moment it is being replaced. Both last milliseconds: a
// virus scanner or a sync program looks at the file, a page of the panel reads
// it. Tried once, a save fails now and then with "Access is denied"; tried
// again a moment later it goes through.
package util

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	renamePatience = 2 * time.Second
	readPatience   = 400 * time.Millisecond
	storePatience  = 3 * time.Second // of ReadIfThere: much hangs on the answer
	// deniedPatience: "access denied" to a reader can be a file about to be
	// gone, but far more often it is one this account may not read, which no
	// waiting helps.
	deniedPatience = 60 * time.Millisecond
)

// Rename is os.Rename that waits up to two seconds for a file another program
// has open.
func Rename(from, to string) error { return RenameWithin(renamePatience, from, to) }

// RenameWithin is Rename with a patience of its own.
func RenameWithin(patience time.Duration, from, to string) error {
	return patiently(patience, patience, func() error { return os.Rename(from, to) })
}

// Remove is os.Remove with the patience of Rename.
func Remove(path string) error {
	return patiently(renamePatience, renamePatience, func() error { return os.Remove(path) })
}

// RemoveAll is os.RemoveAll with the patience of Rename.
func RemoveAll(path string) error {
	return patiently(renamePatience, renamePatience, func() error { return os.RemoveAll(path) })
}

// patiently repeats what an open file stands in the way of: for up to held
// while another program has it to itself, for up to refused while the answer is
// "Access is denied".
func patiently(held, refused time.Duration, do func() error) error {
	start := time.Now()
	for wait := 2 * time.Millisecond; ; wait = min(2*wait, 100*time.Millisecond) {
		err := do()
		patience := time.Duration(0)
		switch {
		case err == nil:
			return nil
		case inUse(err):
			patience = held
		case denied(err):
			patience = refused
		}
		if time.Since(start)+wait > patience {
			return err
		}
		time.Sleep(wait)
	}
}

// writing keeps the writers of one file apart: they share its temporary file.
// (A lock per path would grow with the paths; two files that share one only
// wait for each other.)
var writing [32]sync.Mutex

// WriteFile replaces path in one step. The bytes go to a temporary file beside
// it and onto the disk before that takes the name: neither a crash nor a power
// cut leaves half a file, or one full of zeros.
func WriteFile(path string, data []byte, perm os.FileMode) error {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(filepath.Clean(path))))
	mu := &writing[h.Sum32()%uint32(len(writing))]
	mu.Lock()
	defer mu.Unlock()

	tmp := path + ".tmp"
	var f *os.File
	err := patiently(readPatience, deniedPatience, func() (err error) {
		f, err = os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
		return err
	})
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		_ = f.Sync() // some network drives do not offer it
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// ReadFile is os.ReadFile that waits a moment for a file that is just being
// replaced or that another program keeps to itself.
func ReadFile(path string) ([]byte, error) {
	return readWithin(readPatience, path)
}

func readWithin(patience time.Duration, path string) (data []byte, err error) {
	err = patiently(patience, deniedPatience, func() error {
		data, err = os.ReadFile(path)
		return err
	})
	return data, err
}

// Open is os.Open with the patience of ReadFile.
func Open(path string) (f *os.File, err error) {
	err = patiently(readPatience, deniedPatience, func() error {
		f, err = os.Open(path)
		return err
	})
	return f, err
}

// ReadIfThere reads a file that may not exist yet: no file is no data and no
// error. Any other failure is told, so that a list that cannot be read just
// now is not taken for an empty one and written over.
func ReadIfThere(path string) ([]byte, error) {
	data, err := readWithin(storePatience, path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return data, err
}

// LoadJSON fills v from a file the panel keeps; without the file v stays as it
// is. One that is no JSON any more (an edit by hand, a failing disk) is set
// aside and logged, for the next save would write over what may still be
// rescued. After an error the file is there and cannot be read just now: the
// caller must not save what it has.
func LoadJSON(path string, v interface{}, logf func(format string, args ...interface{})) error {
	data, err := ReadIfThere(path)
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if err != nil || len(data) == 0 || string(data) == "null" { // null would take a map away
		return err
	}
	err = json.Unmarshal(data, v)
	var kind *json.UnmarshalTypeError
	if err == nil || errors.As(err, &kind) { // a value of another kind: the rest is read
		return nil
	}
	aside := path + ".corrupt-" + time.Now().Format("20060102-150405")
	if rerr := Rename(path, aside); rerr != nil {
		return fmt.Errorf("%s cannot be read: %w", filepath.Base(path), err)
	}
	if logf != nil {
		logf("%s could not be read (%v): it is kept as %s, and the panel starts a new one", filepath.Base(path), err, filepath.Base(aside))
	}
	return nil
}
