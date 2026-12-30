// Copyright (c) 2026 Aristarh Ucolov.

package vanilla

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"dayzmanager/internal/util"
)

// Source is Bohemia's repository of the official missions; its main branch is
// the version the game's stable branch has.
var Source = "https://raw.githubusercontent.com/BohemiaInteractive/DayZ-Central-Economy/master/"

// Files are the files of a mission as text, by their path in its folder.
type Files map[string]string

// The files of a mission that name what the game puts into the world, with
// the tag of their document.
var roots = map[string]string{
	"db/types.xml":            "types",
	"db/events.xml":           "events",
	"cfgspawnabletypes.xml":   "spawnabletypes",
	"cfgrandompresets.xml":    "randompresets",
	"cfgeventspawns.xml":      "eventposdef",
	"cfgeventgroups.xml":      "eventgroupdef",
	"cfglimitsdefinition.xml": "lists",
}

// Paths are the files that are compared.
func Paths() []string {
	return []string{"db/types.xml", "db/events.xml", "cfgspawnabletypes.xml", "cfgrandompresets.xml", "cfgeventspawns.xml", "cfgeventgroups.xml", "cfglimitsdefinition.xml"}
}

const maxFile = 24 << 20

// Fetch downloads Bohemia's files of a map. Nothing about the server or its
// admin is sent along.
func Fetch(ctx context.Context, world string) (Files, error) {
	out := Files{}
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		first error
	)
	for _, p := range Paths() {
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			text, err := get(ctx, Source+"dayzOffline."+world+"/"+p)
			if err == nil && !strings.Contains(text, "</"+roots[p]+">") {
				err = fmt.Errorf("not the file it should be")
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if first == nil {
					first = fmt.Errorf("%s: %w", p, err)
				}
				return
			}
			out[p] = text
		}(p)
	}
	wg.Wait()
	if first != nil {
		return nil, first
	}
	return out, nil
}

// FetchTypes downloads a map's types.xml alone.
func FetchTypes(ctx context.Context, world string) (string, error) {
	const p = "db/types.xml"
	text, err := get(ctx, Source+"dayzOffline."+world+"/"+p)
	if err == nil && !strings.Contains(text, "</"+roots[p]+">") {
		err = fmt.Errorf("%s: not the file it should be", p)
	}
	return text, err
}

func get(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "DayZ-Server-Manager")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFile+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxFile {
		return "", fmt.Errorf("too large")
	}
	return string(data), nil
}

// Copy is Bohemia's files of a map as they were fetched.
type Copy struct {
	Files Files
	At    time.Time
	// Table is the newest version the panel knew of then: a copy is at least
	// as new as that.
	Table string
}

type fetched struct {
	At    int64  `json:"at"`
	Table string `json:"table"`
}

// Save keeps downloaded files in dir, Load reads them back; nil when there are
// none.
func Save(dir string, f Files, at time.Time) error {
	_ = os.Remove(filepath.Join(dir, "fetched.json")) // not whole while it is written
	for p, text := range f {
		to := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(to, []byte(text), 0o644); err != nil {
			return err
		}
	}
	data, _ := json.Marshal(fetched{At: at.Unix(), Table: Newest()})
	return os.WriteFile(filepath.Join(dir, "fetched.json"), data, 0o644)
}

func Load(dir string) *Copy {
	var meta fetched
	data, err := util.ReadFile(filepath.Join(dir, "fetched.json"))
	if err != nil || json.Unmarshal(data, &meta) != nil {
		return nil
	}
	f := Read(dir)
	if f == nil {
		return nil
	}
	return &Copy{Files: f, At: time.Unix(meta.At, 0), Table: meta.Table}
}

// Read takes the files of a mission folder; nil when one is missing.
func Read(dir string) Files {
	out := Files{}
	for _, p := range Paths() {
		text, err := util.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil {
			return nil
		}
		out[p] = string(text)
	}
	return out
}
