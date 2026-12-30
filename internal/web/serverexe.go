// Copyright (c) 2026 Aristarh Ucolov.

package web

import (
	"bytes"
	"io"
	"os"
	"sync"
	"time"

	"dayzmanager/internal/server"
	"dayzmanager/internal/util"
)

// serverKnows reports whether the DayZ server program in serverDir reads a
// serverDZ.cfg key — new keys come with game updates (thirdPersonView with
// 1.30), and the panel offers them only when the server will use them. The
// program is searched for the key's name once per build (its size and time).
func serverKnows(serverDir, key string) bool {
	exe, ok := server.FindServerExe(serverDir)
	if !ok {
		return false
	}
	st, err := os.Stat(exe)
	if err != nil {
		return false
	}
	ck := exeKey{path: exe, size: st.Size(), mod: st.ModTime(), key: key}
	exeKeys.Lock()
	defer exeKeys.Unlock()
	if v, ok := exeKeys.seen[ck]; ok {
		return v
	}
	v, err := fileContains(exe, []byte(key))
	if err != nil {
		return false
	}
	if exeKeys.seen == nil {
		exeKeys.seen = map[exeKey]bool{}
	}
	exeKeys.seen[ck] = v
	return v
}

// fileContains searches a file for needle a megabyte at a time: the server
// program is tens of megabytes, and reading it whole put all of it in memory
// for one look (the Server page waited seconds for it the first time).
func fileContains(path string, needle []byte) (bool, error) {
	f, err := util.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	if len(needle) == 0 {
		return true, nil
	}
	buf := make([]byte, 1<<20+len(needle))
	keep := 0 // the tail of the last chunk, so a match across chunks is found
	for {
		n, err := io.ReadFull(f, buf[keep:])
		if n > 0 {
			if bytes.Contains(buf[:keep+n], needle) {
				return true, nil
			}
			tail := len(needle) - 1
			if keep+n < tail {
				tail = keep + n
			}
			copy(buf, buf[keep+n-tail:keep+n])
			keep = tail
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
}

// warmServerKnows looks the server program over in the background once the
// panel starts, so the Server page finds the answer ready.
func warmServerKnows(serverDir string) {
	go func() {
		defer func() { _ = recover() }()
		serverKnows(serverDir, "thirdPersonView")
	}()
}

type exeKey struct {
	path string
	size int64
	mod  time.Time
	key  string
}

var exeKeys struct {
	sync.Mutex
	seen map[exeKey]bool
}
