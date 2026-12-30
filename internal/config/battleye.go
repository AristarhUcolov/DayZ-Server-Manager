// Copyright (c) 2026 Aristarh Ucolov.
//
// Reader for BattlEye's beserver(_x64).cfg. DayZ keeps the RCon password
// there (not in server.cfg), which is why the panel previously showed
// "rcon not configured" even when the server was running fine — the manager
// config had no copy. We read whichever variant exists.
package config

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"dayzmanager/internal/util"
)

type BEConfig struct {
	Path         string
	RConPort     int
	RConPassword string
	RConIP       string
}

// FindBEConfig looks for the RCon config BattlEye uses. DayZ writes
// beserver_x64.cfg (lowercase) but some community tools use BEServer.cfg,
// so we accept both. Returns an empty value (no error) if nothing found.
func FindBEConfig(beDir string) *BEConfig {
	if beDir == "" {
		return nil
	}
	candidates := []string{
		"beserver_x64.cfg",
		"BEServer_x64.cfg",
		"beserver.cfg",
		"BEServer.cfg",
	}
	for _, name := range candidates {
		p := filepath.Join(beDir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return parseBEConfig(p)
		}
	}
	return nil
}

// FindActiveBEConfig returns the config BattlEye is using right now. When the
// server starts, BattlEye loads beserver_x64.cfg and renames it to
// beserver_x64_active_<id>.cfg — and when no beserver_x64.cfg exists at start
// it writes a new one with a RANDOM RCon password. So while the server runs,
// the newest *_active_* file holds the only password that logs in. Returns
// nil when there is none.
func FindActiveBEConfig(beDir string) *BEConfig {
	if beDir == "" {
		return nil
	}
	entries, err := os.ReadDir(beDir)
	if err != nil {
		return nil
	}
	var best string
	var bestMod int64
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if e.IsDir() || !strings.HasPrefix(name, "beserver") || !strings.Contains(name, "_active_") || !strings.HasSuffix(name, ".cfg") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if m := info.ModTime().UnixNano(); best == "" || m > bestMod {
			best, bestMod = e.Name(), m
		}
	}
	if best == "" {
		return nil
	}
	return parseBEConfig(filepath.Join(beDir, best))
}

// EnsureBEConfig makes sure beserver_x64.cfg in beDir declares the RCon
// password (and a port, if the file doesn't already have one, or always when
// forcePort is set — the admin chose that port explicitly). DayZ stores the
// RCon credential HERE, not in server.cfg — and BattlEye only enables RCon when
// this file exists with an RConPassword. On a fresh install the file is absent,
// which is exactly why the panel reports "rcon: not configured" no matter what
// password the user types: nothing was ever written where BattlEye looks.
//
// We create or update the file in place, preserving any other BE settings and,
// unless forcePort, any pre-existing RConPort. Returns true if the file changed. The change takes
// effect the next time the server starts (BattlEye reads it at launch).
func EnsureBEConfig(beDir, password string, port int, forcePort bool) (bool, error) {
	if beDir == "" {
		return false, errors.New("BattlEye path is not set")
	}
	if password == "" {
		return false, nil // nothing to enforce
	}
	if err := os.MkdirAll(beDir, 0o755); err != nil {
		return false, err
	}

	// Update an existing file (any casing) in place; otherwise create the
	// canonical lowercase name DayZ itself writes.
	path := filepath.Join(beDir, "beserver_x64.cfg")
	if be := FindBEConfig(beDir); be != nil && be.Path != "" {
		path = be.Path
	}

	orig := ""
	var lines []string
	data, err := util.ReadIfThere(path)
	if err != nil {
		return false, err // written anew, it would lose its other settings
	}
	if data != nil {
		orig = strings.ReplaceAll(string(data), "\r\n", "\n")
		lines = strings.Split(orig, "\n")
	}

	hasKey := func(key string) bool {
		for _, ln := range lines {
			t := strings.TrimSpace(ln)
			if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") {
				continue
			}
			f := strings.Fields(t)
			if len(f) > 0 && strings.EqualFold(f[0], key) {
				return true
			}
		}
		return false
	}
	setKey := func(key, val string) {
		for i, ln := range lines {
			t := strings.TrimSpace(ln)
			if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") {
				continue
			}
			f := strings.Fields(t)
			if len(f) > 0 && strings.EqualFold(f[0], key) {
				lines[i] = key + " " + val
				return
			}
		}
		lines = append(lines, key+" "+val)
	}

	setKey("RConPassword", password)
	// Only introduce a derived port if the file doesn't already specify one —
	// never clobber a working port the operator set by hand. An explicit panel
	// port is forced: the panel connects to it, so BattlEye must listen there.
	if port > 0 && (forcePort || !hasKey("RConPort")) {
		setKey("RConPort", strconv.Itoa(port))
	}

	out := strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
	if orig == out {
		return false, nil
	}
	// The only writer in the codebase that did not keep a copy — and it is the
	// one holding the RCon credentials.
	_ = util.BackupBeforeWrite(path)
	return true, util.WriteFile(path, []byte(out), 0o644)
}

func parseBEConfig(path string) *BEConfig {
	f, err := util.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	out := &BEConfig{Path: path}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "//") || strings.HasPrefix(line, "#") {
			continue
		}
		// BE format is `Key Value` separated by ANY whitespace — tabs are as
		// common as spaces in files BattlEye writes itself.
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		key := strings.ToLower(fields[0])
		val := strings.Join(fields[1:], " ")
		switch key {
		case "rconpassword":
			out.RConPassword = val
		case "rconport":
			if n, err := strconv.Atoi(val); err == nil {
				out.RConPort = n
			}
		case "rconip":
			out.RConIP = val
		}
	}
	return out
}
