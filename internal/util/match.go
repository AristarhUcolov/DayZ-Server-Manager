// Copyright (c) 2026 Aristarh Ucolov.
package util

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Match returns the full paths of the entries of dir whose names match
// pattern, sorted by name.
//
// filepath.Glob reads the folder part as a pattern too: under a server folder
// named "[RU] Chernarus" it found nothing at all.
func Match(dir, pattern string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if ok, _ := filepath.Match(pattern, e.Name()); ok {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// FoldPath finds rel in dir the way Windows would, whatever the case, and
// returns it as it is spelled on the disk.
func FoldPath(dir, rel string) (string, bool) {
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if _, err := os.Stat(full); err == nil {
		return rel, true
	}
	if runtime.GOOS == "windows" {
		return rel, false
	}
	var real []string
	for _, seg := range strings.Split(rel, "/") {
		entries, err := os.ReadDir(filepath.Join(append([]string{dir}, real...)...))
		if err != nil {
			return rel, false
		}
		found := ""
		for _, e := range entries {
			if e.Name() == seg || (found == "" && strings.EqualFold(e.Name(), seg)) {
				found = e.Name()
			}
		}
		if found == "" {
			return rel, false
		}
		real = append(real, found)
	}
	return strings.Join(real, "/"), true
}
