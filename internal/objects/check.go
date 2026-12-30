// Copyright (c) 2026 Aristarh Ucolov.
package objects

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"dayzmanager/internal/pbo"
)

// Problem is why the game does not place an object, or not where it was meant.
type Problem string

const (
	NoName  Problem = "name"
	Model   Problem = "model"   // a model the game does not take by its path
	Unknown Problem = "unknown" // a class no config describes
	OffMap  Problem = "offmap"
	Twice   Problem = "twice" // the same object at the same place once more
)

// DefaultFolders are the folders whose models a list may name by path
// (VALID_PATHS of 3_Game/ObjectSpawner.c), as of DayZ 1.30. Everything else
// goes by its class.
var DefaultFolders = []string{"DZ/plants_sakhal", "DZ/plants_bliss", "DZ/plants", "DZ/rocks_sakhal", "DZ/rocks_bliss", "DZ/rocks"}

// IsModel tells a model's path from a class, as the game does.
func IsModel(name string) bool { return strings.ContainsAny(name, `/\`) }

// Checker looks through the objects of a server's files, one after another.
type Checker struct {
	Known   func(class string) bool // nil: the configs could not be read
	Folders []string                // Folders(serverDir)
	Size    float64                 // the edge of the map in metres, 0: not known
	seen    map[place]bool
}

type place struct {
	name string
	at   [6]int32
}

// Check returns what is wrong with an object, "" when nothing is.
func (c *Checker) Check(o Object) Problem {
	name := strings.TrimSpace(o.Name)
	switch {
	case name == "":
		return NoName
	case IsModel(name):
		if !c.takes(name) {
			return Model
		}
	case c.Known != nil && !c.Known(name):
		return Unknown
	}
	if c.Size > 0 && (o.Pos[0] < 0 || o.Pos[2] < 0 || o.Pos[0] > c.Size || o.Pos[2] > c.Size) {
		return OffMap
	}
	p := place{name: strings.ToLower(name)}
	for i := 0; i < 3; i++ {
		p.at[i] = int32(math.Round(o.Pos[i] * 50)) // 2 cm
		p.at[3+i] = int32(math.Round(o.YPR[i] * 10))
	}
	if c.seen == nil {
		c.seen = map[place]bool{}
	}
	if c.seen[p] {
		return Twice
	}
	c.seen[p] = true
	return ""
}

// takes: the game looks for one of its folders in the path, spelled exactly
// so, with either kind of slash.
func (c *Checker) takes(model string) bool {
	if !strings.HasSuffix(strings.ToLower(model), ".p3d") {
		return false
	}
	folders := c.Folders
	if len(folders) == 0 {
		folders = DefaultFolders
	}
	for _, f := range folders {
		if strings.Contains(model, f) || strings.Contains(model, strings.ReplaceAll(f, "/", `\`)) {
			return true
		}
	}
	return false
}

var (
	reFolders = regexp.MustCompile(`(?s)VALID_PATHS\s*=\s*\{(.*?)\}`)
	reFolder  = regexp.MustCompile(`"([^"]+)"`)
)

func parseFolders(script string) []string {
	m := reFolders.FindStringSubmatch(script)
	if m == nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, f := range reFolder.FindAllStringSubmatch(m[1], -1) {
		if p := strings.ReplaceAll(strings.ReplaceAll(f[1], `\\`, "/"), `\`, "/"); !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

var folderCache struct {
	sync.Mutex
	key  string
	list []string
}

// Folders reads the folders from the server's own scripts, so that they follow
// the game's updates; DefaultFolders when it cannot.
func Folders(serverDir string) []string {
	p := filepath.Join(serverDir, "dta", "scripts.pbo")
	st, err := os.Stat(p)
	if err != nil {
		return DefaultFolders
	}
	key := fmt.Sprintf("%s|%d|%d", p, st.Size(), st.ModTime().UnixNano())
	folderCache.Lock()
	defer folderCache.Unlock()
	if folderCache.key == key {
		return folderCache.list
	}
	list := DefaultFolders
	if f, err := pbo.Open(p); err == nil {
		for _, e := range f.Find("ObjectSpawner.c") {
			if data, err := f.Read(e); err == nil {
				if found := parseFolders(string(data)); len(found) > 0 {
					list = found
					break
				}
			}
		}
	}
	folderCache.key, folderCache.list = key, list
	return list
}
