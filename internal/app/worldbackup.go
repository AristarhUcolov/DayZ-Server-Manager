// Copyright (c) 2026 Aristarh Ucolov.
package app

// World backups: the mission's storage_<instanceId> folder — the players,
// their bases and the vehicles — zipped while the server is down for a
// restart, when nothing is writing to it. The config backups (Settings →
// Backups) never held the world itself.

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"dayzmanager/internal/config"
	"dayzmanager/internal/util"
)

// WorldBackupDir is where the world backups are kept.
func (a *App) WorldBackupDir() string { return filepath.Join(a.ManagerDir, "world-backups") }

// StorageDir is the mission's storage_<instanceId> folder (instanceId 1 when
// serverDZ.cfg does not say).
func (a *App) StorageDir() (string, error) {
	sc, err := config.LoadServerCfg(filepath.Join(a.ServerDir, a.Cfg().ServerCfg))
	if err != nil {
		return "", err
	}
	tmpl := sc.MissionTemplate()
	if tmpl == "" {
		return "", fmt.Errorf("serverDZ.cfg names no mission")
	}
	id := "1"
	if v, ok := sc.Get("instanceId"); ok && strings.TrimSpace(v) != "" {
		id = strings.TrimSpace(v)
	}
	return filepath.Join(a.ServerDir, "mpmissions", tmpl, "storage_"+id), nil
}

// WorldBackup is one backup file.
type WorldBackup struct {
	Name string    `json:"name"`
	Size int64     `json:"size"`
	Time time.Time `json:"time"`
}

// WorldBackups lists the backups, newest first.
func (a *App) WorldBackups() []WorldBackup {
	entries, _ := os.ReadDir(a.WorldBackupDir())
	out := []WorldBackup{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".zip") {
			continue
		}
		if info, err := e.Info(); err == nil {
			out = append(out, WorldBackup{Name: e.Name(), Size: info.Size(), Time: info.ModTime()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

// BackupWorld zips the world save. Without force it runs only when switched
// on and the last backup is older than WorldBackupHours; "" = skipped.
func (a *App) BackupWorld(force bool) (string, error) {
	cfg := a.Cfg()
	if !force {
		if !cfg.WorldBackupOnRestart {
			return "", nil
		}
		if cfg.WorldBackupHours > 0 {
			if list := a.WorldBackups(); len(list) > 0 && time.Since(list[0].Time) < time.Duration(cfg.WorldBackupHours)*time.Hour {
				return "", nil
			}
		}
	}
	src, err := a.StorageDir()
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return "", fmt.Errorf("no world save at %s yet", src)
	}
	dir := a.WorldBackupDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	// <mission>-storage_N-<time>[-auto].zip: whose world it is, and whether
	// the restarts made it (only those are pruned). Two in one second get
	// -2, -3 rather than one over the other.
	prefix := worldBackupPrefix(src)
	stamp := prefix + time.Now().Format("20060102-150405")
	suffix := ""
	if !force {
		suffix = "-auto"
	}
	path := filepath.Join(dir, stamp+suffix+".zip")
	for n := 2; fileExists(path); n++ {
		path = filepath.Join(dir, fmt.Sprintf("%s-%d%s.zip", stamp, n, suffix))
	}
	if err := zipDir(src, path); err != nil {
		return "", err
	}
	if !force {
		keep := cfg.WorldBackupKeep
		if keep <= 0 {
			keep = 5
		}
		n := 0
		for _, b := range a.WorldBackups() {
			if !strings.HasPrefix(b.Name, prefix) || !strings.HasSuffix(b.Name, "-auto.zip") {
				continue // a backup made by hand, or another mission's
			}
			if n++; n > keep {
				_ = os.Remove(filepath.Join(dir, b.Name))
			}
		}
	}
	return path, nil
}

// worldBackupPrefix names a world save in its backups: the mission and the
// storage folder ("dayzOffline.chernarusplus-storage_1-").
func worldBackupPrefix(storage string) string {
	return filepath.Base(filepath.Dir(storage)) + "-" + filepath.Base(storage) + "-"
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// WorldPatience is how long moving a world waits for its files: on Windows
// those of a server that ended a moment ago can still be held for a while.
const WorldPatience = 6 * time.Second

// zipDir writes the folder src into a zip at dst, its files under the
// folder's own name.
func zipDir(src, dst string) error {
	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	base := filepath.Base(src)
	werr := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = base + "/" + filepath.ToSlash(rel)
		hdr.Method = zip.Deflate
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		in, err := util.Open(p)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, in)
		in.Close()
		return err
	})
	cerr := zw.Close()
	ferr := f.Close()
	if werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = ferr
	}
	if werr != nil {
		os.Remove(tmp)
		return werr
	}
	return util.Rename(tmp, dst)
}

// backupMission reads the mission out of a backup's name; false for names
// without one.
func backupMission(name string) (string, bool) {
	i := strings.Index(name, "-storage_")
	if i <= 0 {
		return "", false
	}
	return name[:i], true
}

// RestoreWorld puts a backup back: the world save as it is now is moved
// aside (storage_N.before-restore-<time>) and the backup unpacked in its
// place. The server must be stopped. Returns where the old save went.
func (a *App) RestoreWorld(name string) (string, error) {
	if name == "" || strings.ContainsAny(name, `/\`) || !strings.HasSuffix(strings.ToLower(name), ".zip") {
		return "", fmt.Errorf("not a world backup: %q", name)
	}
	zr, err := zip.OpenReader(filepath.Join(a.WorldBackupDir(), name))
	if err != nil {
		return "", err
	}
	defer zr.Close()
	dst, err := a.StorageDir()
	if err != nil {
		return "", err
	}
	// Another mission's world (or another storage folder) does not go here:
	// its positions belong to another map.
	if mission, ok := backupMission(name); ok && !strings.HasPrefix(name, worldBackupPrefix(dst)) {
		return "", fmt.Errorf("%s is a backup of %s, not of the active mission's %s", name, mission, strings.TrimSuffix(worldBackupPrefix(dst), "-"))
	}
	aside := ""
	if _, err := os.Stat(dst); err == nil {
		aside = dst + ".before-restore-" + time.Now().Format("20060102-150405")
		if err := util.RenameWithin(WorldPatience, dst, aside); err != nil {
			return "", err
		}
	}
	undo := func() {
		os.RemoveAll(dst)
		if aside != "" {
			util.RenameWithin(WorldPatience, aside, dst)
		}
	}
	for _, zf := range zr.File {
		// Entries are "<folder>/<path>": the folder is the backup's own name.
		parts := strings.SplitN(filepath.ToSlash(zf.Name), "/", 2)
		if len(parts) < 2 || parts[1] == "" || strings.HasSuffix(zf.Name, "/") {
			continue
		}
		target := filepath.Join(dst, filepath.FromSlash(parts[1]))
		if rel, err := filepath.Rel(dst, target); err != nil || strings.HasPrefix(rel, "..") {
			undo()
			return "", fmt.Errorf("unsafe path in the backup: %s", zf.Name)
		}
		if err := extractZipFile(zf, target); err != nil {
			undo()
			return "", err
		}
	}
	return aside, nil
}

func extractZipFile(zf *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	in, err := zf.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if zf.Modified.IsZero() {
		return nil
	}
	return os.Chtimes(target, zf.Modified, zf.Modified)
}

// DeleteWorldBackup removes one backup file.
func (a *App) DeleteWorldBackup(name string) error {
	if name == "" || strings.ContainsAny(name, `/\`) || !strings.HasSuffix(strings.ToLower(name), ".zip") {
		return fmt.Errorf("not a world backup: %q", name)
	}
	return util.Remove(filepath.Join(a.WorldBackupDir(), name))
}
