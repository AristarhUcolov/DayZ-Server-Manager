// Copyright (c) 2026 Aristarh Ucolov.
//
// Small helper used everywhere the manager rewrites a DayZ-owned file.
// Before the new contents are written we snapshot the current file to
// `<file>.bak.<YYYYMMDD-HHMMSS>`, then trim all but the five newest
// backups sitting next to it. Lets the user recover from a bad save
// without running a full Git repo over mpmissions.
package util

import (
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxBackups = 5

// BackupBeforeWrite copies path → path.bak.<timestamp> if the file exists.
// It is a best-effort operation; callers ignore errors (the worst case is
// we failed to save a backup — the actual save will still proceed).
//
// Skips the snapshot when the most-recent existing backup is byte-identical
// to the current file. This avoids cluttering the directory when the user
// hits Save in Settings without making real changes — the most common cause
// of complaints about "auto-backup spam".
func BackupBeforeWrite(path string) error {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return nil // nothing to back up
	}
	if newest, ok := newestBackup(path); ok {
		if same, _ := filesEqual(path, newest); same {
			return nil // no-change save → no new backup
		}
	}
	// Two writes within one second: the first copy is the file as it was
	// before both and must not be overwritten, so the second gets the next
	// free second.
	at := time.Now()
	bak := path + ".bak." + at.Format("20060102-150405")
	for i := 0; i < 60; i++ {
		if _, err := os.Lstat(bak); err != nil {
			break
		}
		at = at.Add(time.Second)
		bak = path + ".bak." + at.Format("20060102-150405")
	}
	if err := copyFile(path, bak); err != nil {
		return err
	}
	pruneOld(path)
	return nil
}

// newestBackup returns the path of the youngest <file>.bak.<ts> sibling, or
// ("", false) when none exist.
func newestBackup(path string) (string, bool) {
	dir := filepath.Dir(path)
	base := filepath.Base(path) + ".bak."
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	var newestName string
	var newestTime time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), base) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().After(newestTime) {
			newestTime = info.ModTime()
			newestName = e.Name()
		}
	}
	if newestName == "" {
		return "", false
	}
	return filepath.Join(dir, newestName), true
}

// filesEqual is a cheap byte-equality check. Any I/O error is treated as
// "not equal" so callers fall through and create a backup just in case.
func filesEqual(a, b string) (bool, error) {
	sa, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	sb, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	if sa.Size() != sb.Size() {
		return false, nil
	}
	da, err := ReadFile(a)
	if err != nil {
		return false, err
	}
	db, err := ReadFile(b)
	if err != nil {
		return false, err
	}
	if len(da) != len(db) {
		return false, nil
	}
	for i := range da {
		if da[i] != db[i] {
			return false, nil
		}
	}
	return true, nil
}

func copyFile(src, dst string) error {
	in, err := Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return nil
}

func pruneOld(path string) {
	dir := filepath.Dir(path)
	base := filepath.Base(path) + ".bak."
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type bak struct {
		name string
		mod  time.Time
	}
	var list []bak
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), base) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		list = append(list, bak{e.Name(), info.ModTime()})
	}
	if len(list) <= maxBackups {
		return
	}
	sort.Slice(list, func(i, j int) bool { return list[i].mod.After(list[j].mod) })
	for _, b := range list[maxBackups:] {
		_ = os.Remove(filepath.Join(dir, b.name))
	}
}
