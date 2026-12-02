// Copyright (c) 2026 Aristarh Ucolov.

package app

// A DayZ server update with SteamCMD writes Bohemia's files over the server
// folder — and the files an admin edits are Bohemia's files too: serverDZ.cfg,
// dayzsetting.xml, every mission's types.xml, events.xml, init.c… A plain
// app_update puts the vanilla version back over any of them the new build
// changed (and the first one in a folder SteamCMD did not install puts back
// every one that differs). So the panel takes the admin's files aside before
// SteamCMD runs and looks at each of them afterwards:
//
//   - untouched by the update: nothing to do;
//   - changed, and the admin had never edited it (it was the vanilla file
//     the panel recorded at the last install or update): the new version
//     stays — the server gets Bohemia's fix;
//   - changed, and the admin had edited it (or the panel has no record of
//     the vanilla file yet): the admin's version comes back, Bohemia's new
//     one is kept in the update's report folder to compare and take over.
//
// World saves (storage_*) are never touched by Steam and never copied.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ServerUpdateHooks are the web layer's SteamCMD server update (it owns
// SteamCMD): Update runs in a restart's down-window with the write lock held
// (force: update even when no newer build is known yet), Available checks
// Steam and tells the admin about a new build — true when the auto mode
// should restart for it.
type ServerUpdateHooks struct {
	Update    func(force bool) error
	Available func() (bool, error)
}

var serverHooksMu sync.Mutex

// SetServerUpdateHooks installs the SteamCMD server update hooks.
func (a *App) SetServerUpdateHooks(h ServerUpdateHooks) {
	serverHooksMu.Lock()
	a.srvUpdate = h
	serverHooksMu.Unlock()
}

func (a *App) serverUpdateHooks() ServerUpdateHooks {
	serverHooksMu.Lock()
	defer serverHooksMu.Unlock()
	return a.srvUpdate
}

// ServerUpdatesDir holds one folder per server update: the admin's files
// taken aside (before/), Bohemia's new versions of the ones kept (new/) and
// report.json.
func (a *App) ServerUpdatesDir() string { return filepath.Join(a.ManagerDir, "server-updates") }

// keepUpdates is how many update folders stay.
const keepUpdates = 5

// IsAdminFile reports whether a file of the server folder (a path relative to
// it) is one admins edit and a server update must not overwrite: the text
// files in the server folder itself (serverDZ.cfg, dayzsetting.xml,
// ban.txt…), in battleye/ and in every mission except its world saves.
func IsAdminFile(rel string) bool {
	r := strings.ToLower(filepath.ToSlash(rel))
	switch path.Ext(r) {
	case ".xml", ".json", ".cfg", ".txt", ".c", ".csv":
	default:
		return false
	}
	parts := strings.Split(r, "/")
	switch {
	case len(parts) == 1:
		return true
	case parts[0] == "battleye" && len(parts) == 2:
		return true
	case parts[0] == "mpmissions" && len(parts) >= 3:
		for _, p := range parts[1 : len(parts)-1] {
			if strings.HasPrefix(p, "storage_") {
				return false
			}
		}
		return true
	}
	return false
}

// adminFiles hashes the admin's files of serverDir (sha256 by relative path,
// slash-separated). Only the server folder's own files, battleye/ and
// mpmissions/ are walked — never the game data or the mods.
func adminFiles(serverDir string) (map[string]string, error) {
	out := map[string]string{}
	add := func(full string) error {
		rel, err := filepath.Rel(serverDir, full)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !IsAdminFile(rel) {
			return nil
		}
		h, err := hashFile(full)
		if err != nil {
			return err
		}
		out[rel] = h
		return nil
	}
	for _, dir := range []string{serverDir, filepath.Join(serverDir, "battleye")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, e := range entries {
			if e.Type().IsRegular() {
				if err := add(filepath.Join(dir, e.Name())); err != nil {
					return nil, err
				}
			}
		}
	}
	missions := filepath.Join(serverDir, "mpmissions")
	err := filepath.WalkDir(missions, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) && p == missions {
				return filepath.SkipDir
			}
			return err
		}
		if d.IsDir() {
			if strings.HasPrefix(strings.ToLower(d.Name()), "storage_") {
				return filepath.SkipDir // the world save: Steam never ships it
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return add(p)
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	return out, nil
}

func hashFile(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// copyFileAtomic copies src to dst (folders made), through a temporary file
// so a crash never leaves half a config.
func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".dzm-tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// vanillaRecord is what the panel knows of Bohemia's own versions of the
// admin's files: their hashes as SteamCMD last installed them.
type vanillaRecord struct {
	App   string            `json:"app"`
	Build string            `json:"build,omitempty"`
	Files map[string]string `json:"files"`
}

func (a *App) vanillaPath() string { return vanillaFile(a.ServerDir) }

// vanillaFile is where the record of a server folder's vanilla files lives
// (its manager folder, which every server of the panel has).
func vanillaFile(serverDir string) string {
	return filepath.Join(serverDir, ".dayz-manager", "server-vanilla.json")
}

// RecordServerInstall notes a fresh SteamCMD install of app into serverDir —
// before the panel or the admin changes anything there: every one of the
// admin's files is Bohemia's own now, so the next update knows which ones
// get edited. An install report goes with it (the Server updates page of the
// new server shows it).
func RecordServerInstall(serverDir, appID, build string, started time.Time) error {
	files, err := adminFiles(serverDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(serverDir, ".dayz-manager"), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(vanillaRecord{App: appID, Build: build, Files: files}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(vanillaFile(serverDir), data, 0o644); err != nil {
		return err
	}
	id := started.Format("20060102-150405")
	r := ServerUpdateReport{ID: id, App: appID, To: build, Started: started.Unix(), Finished: time.Now().Unix(), OK: true, Install: true}
	dir := filepath.Join(serverDir, ".dayz-manager", "server-updates", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	rd, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "report.json"), rd, 0o644)
}

func (a *App) loadVanilla(app string) vanillaRecord {
	var v vanillaRecord
	data, err := os.ReadFile(a.vanillaPath())
	if err == nil {
		_ = json.Unmarshal(data, &v)
	}
	if v.App != app || v.Files == nil {
		// Another branch (stable ↔ experimental) is another set of files.
		v = vanillaRecord{App: app, Files: map[string]string{}}
	}
	return v
}

func (a *App) saveVanilla(v vanillaRecord) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.vanillaPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, a.vanillaPath())
}

// ServerUpdateReport is what one install or update did.
type ServerUpdateReport struct {
	ID       string `json:"id"` // its folder under server-updates
	App      string `json:"app"`
	From     string `json:"from,omitempty"` // build before (empty: none / unknown)
	To       string `json:"to,omitempty"`   // build after
	Started  int64  `json:"started"`
	Finished int64  `json:"finished,omitempty"`
	OK       bool   `json:"ok"`
	UpToDate bool   `json:"upToDate,omitempty"`
	Install  bool   `json:"install,omitempty"` // no server was there before
	Error    string `json:"error,omitempty"`
	// First: the panel had no record of the vanilla files, so it could not
	// tell an edited file from an outdated one — every file the update
	// changed was kept as it was.
	First bool `json:"first,omitempty"`
	// Kept: the admin's versions, put back; Bohemia's new ones are in new/.
	Kept []string `json:"kept,omitempty"`
	// Dropped: kept files the new build no longer has (no new version).
	Dropped []string `json:"dropped,omitempty"`
	// Updated: files the admin had never edited — now Bohemia's new version.
	Updated []string `json:"updated,omitempty"`
	// Added: new files of the update.
	Added []string `json:"added,omitempty"`
	// Taken: kept files whose new version the admin has taken over since.
	Taken []string `json:"taken,omitempty"`
}

// ServerUpdatePrep is the admin's files taken aside before SteamCMD runs.
type ServerUpdatePrep struct {
	report  ServerUpdateReport
	dir     string
	before  map[string]string
	backed  map[string]bool
	vanilla vanillaRecord
	full    bool // SteamCMD checks every file (first run in the folder, or validate)
}

// PrepareServerUpdate takes the admin's files aside for an update of app:
// all of them the first time (no record of the vanilla files yet), else only
// the ones that differ from the vanilla record (an edited file, a file of the
// admin's own). full: SteamCMD will check every file of the app, not only
// what the new build changed. from is the build installed now.
func (a *App) PrepareServerUpdate(app, from string, full, install bool) (*ServerUpdatePrep, error) {
	now := time.Now()
	id := now.Format("20060102-150405")
	dir := filepath.Join(a.ServerUpdatesDir(), id)
	for i := 2; ; i++ {
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			break
		}
		id = fmt.Sprintf("%s-%d", now.Format("20060102-150405"), i)
		dir = filepath.Join(a.ServerUpdatesDir(), id)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	before, err := adminFiles(a.ServerDir)
	if err != nil {
		return nil, fmt.Errorf("read the server's files: %w", err)
	}
	p := &ServerUpdatePrep{
		report:  ServerUpdateReport{ID: id, App: app, From: from, Started: now.Unix(), Install: install},
		dir:     dir,
		before:  before,
		backed:  map[string]bool{},
		vanilla: a.loadVanilla(app),
		full:    full,
	}
	p.report.First = len(p.vanilla.Files) == 0 && len(before) > 0 && !install
	for rel, h := range before {
		if v, ok := p.vanilla.Files[rel]; ok && v == h {
			continue // the vanilla file: the update may replace it
		}
		if err := copyFileAtomic(filepath.Join(a.ServerDir, filepath.FromSlash(rel)), filepath.Join(dir, "before", filepath.FromSlash(rel))); err != nil {
			return nil, fmt.Errorf("take %s aside: %w", rel, err)
		}
		p.backed[rel] = true
	}
	a.Log.Printf("server update: %d of the server's own files taken aside (%s)", len(p.backed), id)
	return p, nil
}

// FinishServerUpdate looks at the admin's files after SteamCMD ran (whether
// or not it succeeded — a run cut short may have written some): puts the
// admin's versions back, keeps Bohemia's new ones beside them, records the
// vanilla files and writes the report. to is the build installed now.
func (a *App) FinishServerUpdate(p *ServerUpdatePrep, ok, upToDate bool, to, errText string) (ServerUpdateReport, error) {
	r := p.report
	r.OK, r.UpToDate, r.To, r.Error = ok, upToDate, to, errText
	after, err := adminFiles(a.ServerDir)
	if err != nil {
		r.Error = strings.TrimSpace(r.Error + "; read the server's files: " + err.Error())
		after = map[string]string{}
	}
	vanilla := p.vanilla
	newFiles := map[string]string{}
	if !p.full {
		for k, v := range vanilla.Files {
			newFiles[k] = v
		}
	}
	var restoreErrs []string
	for rel, hb := range p.before {
		ha, exists := after[rel]
		if exists && ha == hb {
			if p.full {
				// SteamCMD checked every file of the app and left this one:
				// it is Bohemia's current version, or no file of Bohemia's
				// at all (which Steam never touches — recording it is
				// harmless).
				newFiles[rel] = hb
			}
			continue
		}
		if !p.backed[rel] {
			// The admin had never edited it: Bohemia's new version stays.
			if exists {
				r.Updated = append(r.Updated, rel)
				newFiles[rel] = ha
			} else {
				delete(newFiles, rel)
			}
			continue
		}
		live := filepath.Join(a.ServerDir, filepath.FromSlash(rel))
		if exists {
			if err := copyFileAtomic(live, filepath.Join(p.dir, "new", filepath.FromSlash(rel))); err != nil {
				restoreErrs = append(restoreErrs, rel+": "+err.Error())
				continue
			}
			newFiles[rel] = ha
		}
		if err := copyFileAtomic(filepath.Join(p.dir, "before", filepath.FromSlash(rel)), live); err != nil {
			restoreErrs = append(restoreErrs, rel+": "+err.Error())
			continue
		}
		r.Kept = append(r.Kept, rel)
		if !exists {
			r.Dropped = append(r.Dropped, rel) // Bohemia removed it: nothing to compare
		}
	}
	for rel, ha := range after {
		if _, was := p.before[rel]; !was {
			r.Added = append(r.Added, rel)
			newFiles[rel] = ha
		}
	}
	sort.Strings(r.Kept)
	sort.Strings(r.Dropped)
	sort.Strings(r.Updated)
	sort.Strings(r.Added)
	if len(restoreErrs) > 0 {
		msg := "could not put back: " + strings.Join(restoreErrs, "; ")
		r.Error = strings.TrimSpace(strings.TrimSpace(r.Error+"; ") + " " + msg)
		r.OK = false
	}
	vanilla.Files = newFiles
	if ok && to != "" {
		vanilla.Build = to
	}
	if err := a.saveVanilla(vanilla); err != nil {
		a.Log.Printf("server update: record of the vanilla files: %v", err)
	}
	r.Finished = time.Now().Unix()
	if err := a.saveUpdateReport(r); err != nil {
		return r, err
	}
	// The copies taken aside are back in place (or were never needed): only
	// a failed put-back keeps them, for the admin to copy by hand.
	if len(restoreErrs) == 0 {
		_ = os.RemoveAll(filepath.Join(p.dir, "before"))
	}
	a.pruneServerUpdates()
	a.Log.Printf("server update %s: ok=%v build %s → %s, kept %d of the server's own files, updated %d, added %d",
		r.ID, r.OK, orDash(r.From), orDash(r.To), len(r.Kept), len(r.Updated), len(r.Added))
	return r, nil
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func (a *App) saveUpdateReport(r ServerUpdateReport) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Join(a.ServerUpdatesDir(), r.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "report.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "report.json"))
}

// ServerUpdateReports are the update reports, newest first.
func (a *App) ServerUpdateReports() []ServerUpdateReport {
	entries, err := os.ReadDir(a.ServerUpdatesDir())
	if err != nil {
		return nil
	}
	var out []ServerUpdateReport
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.ServerUpdatesDir(), e.Name(), "report.json"))
		if err != nil {
			continue
		}
		var r ServerUpdateReport
		if json.Unmarshal(data, &r) == nil && r.ID == e.Name() {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out
}

// ServerUpdateReport returns one report by its id.
func (a *App) ServerUpdateReport(id string) (ServerUpdateReport, bool) {
	if !validUpdateID(id) {
		return ServerUpdateReport{}, false
	}
	for _, r := range a.ServerUpdateReports() {
		if r.ID == id {
			return r, true
		}
	}
	return ServerUpdateReport{}, false
}

func validUpdateID(id string) bool {
	if id == "" || len(id) > 40 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// UpdateNewCopy is Bohemia's new version of a file the update kept as the
// admin had it (rel must be one of the report's Kept files).
func (a *App) UpdateNewCopy(id, rel string) (string, error) {
	r, ok := a.ServerUpdateReport(id)
	if !ok {
		return "", errors.New("no such update")
	}
	for _, k := range r.Kept {
		if k == rel {
			p := filepath.Join(a.ServerUpdatesDir(), id, "new", filepath.FromSlash(rel))
			if _, err := os.Stat(p); err != nil {
				return "", errors.New("the update's copy of this file is gone")
			}
			return p, nil
		}
	}
	return "", errors.New("the update did not keep this file")
}

// TakeUpdateFile puts Bohemia's new version of a kept file in place (the
// admin's goes into the file's .bak history first — util.BackupBeforeWrite
// is the caller's).
func (a *App) TakeUpdateFile(id, rel string) error {
	src, err := a.UpdateNewCopy(id, rel)
	if err != nil {
		return err
	}
	if err := copyFileAtomic(src, filepath.Join(a.ServerDir, filepath.FromSlash(rel))); err != nil {
		return err
	}
	r, _ := a.ServerUpdateReport(id)
	for _, t := range r.Taken {
		if t == rel {
			return nil
		}
	}
	r.Taken = append(r.Taken, rel)
	sort.Strings(r.Taken)
	return a.saveUpdateReport(r)
}

// pruneServerUpdates keeps the newest keepUpdates update folders.
func (a *App) pruneServerUpdates() {
	entries, err := os.ReadDir(a.ServerUpdatesDir())
	if err != nil {
		return
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() && validUpdateID(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
	for i, id := range ids {
		if i >= keepUpdates {
			_ = os.RemoveAll(filepath.Join(a.ServerUpdatesDir(), id))
		}
	}
}
