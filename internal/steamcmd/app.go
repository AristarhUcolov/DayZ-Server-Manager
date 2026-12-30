// Copyright (c) 2026 Aristarh Ucolov.

package steamcmd

// The DayZ server itself: installed and updated with app_update into the
// server folder, its newest build read from Steam's app info (anonymous —
// no account needed to ask), the installed build from the manifest SteamCMD
// keeps in that folder. Downloading the server, like the Workshop, needs an
// account that owns DayZ.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dayzmanager/internal/util"
	"dayzmanager/internal/vdf"
)

// The DayZ server's Steam apps.
const (
	ServerApp    = "223350"  // DayZ Server
	ServerExpApp = "1042420" // DayZ Server Exp(erimental)
)

// AppBuild is one build of an app: Steam's build id and when it came out (or,
// for an installed one, when it was installed).
type AppBuild struct {
	Build string    `json:"build"`
	Time  time.Time `json:"time"`
}

// AppResult is how an app_update run ended.
type AppResult struct {
	OK       bool   `json:"ok"`
	UpToDate bool   `json:"upToDate,omitempty"`
	Reason   string `json:"reason,omitempty"` // nosub | disk | network | state | unknown
	Error    string `json:"error,omitempty"`  // SteamCMD's own words
}

var (
	reAppOK    = regexp.MustCompile(`(?i)Success!\s*App\s*'(\d+)'\s*(fully installed|already up to date)`)
	reAppFail  = regexp.MustCompile(`(?i)ERROR!\s*Failed to install app\s*'(\d+)'\s*\(([^)]+)\)`)
	reAppState = regexp.MustCompile(`(?i)Error!\s*App\s*'(\d+)'\s*state is\s*(0x[0-9a-f]+)[^\n]*`)
	// "Update state (0x61) downloading, progress: 18.75 (504658392 / 2691417091)"
	reAppProgress = regexp.MustCompile(`(?i)Update state \((0x[0-9a-f]+)\)\s*([a-z][a-z ]*?),\s*progress:\s*([\d.]+)\s*\((\d+)\s*/\s*(\d+)\)`)
	reAppDigits   = regexp.MustCompile(`^\d{1,12}$`)
)

// ValidApp reports whether app is a Steam app id (it goes on SteamCMD's
// command line).
func ValidApp(app string) bool { return reAppDigits.MatchString(app) }

// ParseAppUpdate reads an app_update run's output for app.
func ParseAppUpdate(out, app string) AppResult {
	out = CleanOutput(out)
	for _, m := range reAppOK.FindAllStringSubmatch(out, -1) {
		if m[1] == app {
			return AppResult{OK: true, UpToDate: strings.Contains(strings.ToLower(m[2]), "up to date")}
		}
	}
	for _, m := range reAppFail.FindAllStringSubmatch(out, -1) {
		if m[1] != app {
			continue
		}
		e := strings.TrimSpace(m[2])
		low := strings.ToLower(e)
		r := AppResult{Error: e, Reason: "unknown"}
		switch {
		case strings.Contains(low, "subscription"), strings.Contains(low, "no license"):
			r.Reason = "nosub"
		case strings.Contains(low, "disk"), strings.Contains(low, "space"):
			r.Reason = "disk"
		case strings.Contains(low, "timeout"), strings.Contains(low, "connection"), strings.Contains(low, "unavailable"):
			r.Reason = "network"
		}
		return r
	}
	if m := reAppState.FindStringSubmatch(out); m != nil && m[1] == app {
		return AppResult{Reason: "state", Error: strings.TrimSpace(m[0])}
	}
	return AppResult{Reason: "unknown"}
}

// AppProgress is the last progress line of a running app_update.
type AppProgress struct {
	Phase   string  `json:"phase"` // downloading | verifying | committing | preallocating | …
	Percent float64 `json:"percent"`
	Done    int64   `json:"done"`
	Total   int64   `json:"total"`
}

// ParseAppProgress finds the newest progress line among lines (SteamCMD's
// console log, oldest first).
func ParseAppProgress(lines []string) (AppProgress, bool) {
	for i := len(lines) - 1; i >= 0; i-- {
		m := reAppProgress.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		var p AppProgress
		p.Phase = strings.TrimSpace(strings.ToLower(m[2]))
		p.Percent, _ = strconv.ParseFloat(m[3], 64)
		p.Done, _ = strconv.ParseInt(m[4], 10, 64)
		p.Total, _ = strconv.ParseInt(m[5], 10, 64)
		return p, true
	}
	return AppProgress{}, false
}

// AppUpdate installs or updates app into dir with user's saved login
// (validate: check every file, not only what the new build changed). SteamCMD
// carries on from what it already has, so a run that fails on the way —
// common with a 3 GB download — is tried again, up to three runs.
func (t *Tool) AppUpdate(ctx context.Context, user, app, dir string, validate bool) (AppResult, LoginResult, error) {
	if !ValidApp(app) {
		return AppResult{}, LoginResult{}, fmt.Errorf("not a Steam app: %q", app)
	}
	var (
		res AppResult
		lr  LoginResult
		err error
	)
	for attempt := 0; attempt < 3; attempt++ {
		res, lr, err = t.appUpdateOnce(ctx, user, app, dir, validate)
		if res.OK || !lr.OK || ctx.Err() != nil {
			break
		}
		if res.Reason != "state" && res.Reason != "network" && res.Reason != "unknown" {
			break // no account access, a full disk: another run changes nothing
		}
	}
	return res, lr, err
}

func (t *Tool) appUpdateOnce(ctx context.Context, user, app, dir string, validate bool) (AppResult, LoginResult, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return AppResult{}, LoginResult{}, err
	}
	// force_install_dir goes before the login (SteamCMD insists on it).
	args := []string{"+@ShutdownOnFailedCommand", "1", "+@NoPromptForPassword", "1",
		"+force_install_dir", dir, "+login", user, "+app_update", app}
	if validate {
		args = append(args, "validate")
	}
	args = append(args, "+quit")
	out, _, err := t.Run(ctx, 4*time.Hour, args...)
	lr := ParseLogin(out)
	res := ParseAppUpdate(out, app)
	if res.OK || res.Reason == "nosub" || res.Reason == "disk" || res.Reason == "state" {
		// It got as far as the app: the login worked, whatever it printed.
		lr.OK, lr.Reason, lr.Need = true, "", ""
	}
	if errors.Is(err, ErrNeed32bit) {
		lr.OK, lr.Reason = false, "lib32"
	}
	if !lr.OK && lr.Reason == "" && lr.Need == "" {
		lr.Reason = "unknown"
	}
	// The manifest on disk is the truth when the summary line went missing.
	if !res.OK && lr.OK && err == nil {
		if b, ok := InstalledApp(dir, app); ok && b.Complete {
			res = AppResult{OK: true}
		}
	}
	return res, lr, err
}

// AppInfo asks Steam for app's newest public build (an anonymous login: the
// app info is public, and the saved login is not touched).
func (t *Tool) AppInfo(ctx context.Context, app string) (AppBuild, error) {
	if !ValidApp(app) {
		return AppBuild{}, fmt.Errorf("not a Steam app: %q", app)
	}
	out, _, err := t.Run(ctx, 5*time.Minute, "+@ShutdownOnFailedCommand", "1", "+@NoPromptForPassword", "1",
		"+login", "anonymous", "+app_info_update", "1", "+app_info_print", app, "+quit")
	if err != nil {
		return AppBuild{}, err
	}
	b, ok := ParseAppInfo(out, app)
	if !ok {
		if lr := ParseLogin(out); !lr.OK && lr.Reason == "network" {
			return AppBuild{}, errors.New("Steam could not be reached")
		}
		return AppBuild{}, errors.New("Steam sent no build for this app")
	}
	return b, nil
}

// ParseAppInfo reads the public branch's build out of app_info_print output.
func ParseAppInfo(out, app string) (AppBuild, bool) {
	out = CleanOutput(out)
	// The app's block: `"223350"` and then `{` on the next line.
	re := regexp.MustCompile(`"` + regexp.QuoteMeta(app) + `"\s*\{`)
	loc := re.FindStringIndex(out)
	if loc == nil {
		return AppBuild{}, false
	}
	root := vdf.Parse(out[loc[0]:])
	pub := vdf.Block(root, app, "depots", "branches", "public")
	build := vdf.String(pub, "buildid")
	if !reAppDigits.MatchString(build) {
		return AppBuild{}, false
	}
	b := AppBuild{Build: build}
	if ts, err := strconv.ParseInt(vdf.String(pub, "timeupdated"), 10, 64); err == nil && ts > 0 {
		b.Time = time.Unix(ts, 0)
	}
	return b, true
}

// InstalledBuild is the build SteamCMD installed into a folder.
type InstalledBuild struct {
	AppBuild
	// Complete: the last app_update finished (StateFlags 4); a download cut
	// short leaves another state and the server folder half updated.
	Complete bool `json:"complete"`
}

// ManifestPath is where SteamCMD keeps what it installed into dir.
func ManifestPath(dir, app string) string {
	return filepath.Join(dir, "steamapps", "appmanifest_"+app+".acf")
}

// InstalledApp reads app's manifest in dir (false: SteamCMD never installed
// it there — the server came from the Steam client or a copy).
func InstalledApp(dir, app string) (InstalledBuild, bool) {
	data, err := util.ReadFile(ManifestPath(dir, app))
	if err != nil {
		return InstalledBuild{}, false
	}
	st := vdf.Block(vdf.Parse(string(data)), "AppState")
	b := InstalledBuild{AppBuild: AppBuild{Build: vdf.String(st, "buildid")}}
	if ts, err := strconv.ParseInt(vdf.String(st, "LastUpdated"), 10, 64); err == nil && ts > 0 {
		b.Time = time.Unix(ts, 0)
	}
	flags, _ := strconv.ParseInt(vdf.String(st, "StateFlags"), 10, 64)
	b.Complete = flags == 4
	return b, b.Build != ""
}
