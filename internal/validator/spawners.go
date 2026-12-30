// Copyright (c) 2026 Aristarh Ucolov.
package validator

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"dayzmanager/internal/objects"
	dztypes "dayzmanager/internal/types"
	"dayzmanager/internal/util"
)

// Custom objects: the files WorldsData.objectSpawnersArr of cfggameplay.json
// names (the Custom objects page). A file that is not there, or an object of a
// class nobody describes, is simply not placed: the game says so in its RPT
// only.

type spawnerList struct {
	gameplay string
	list     []string // as cfggameplay.json spells them
	files    []string // the ones that are there, relative to the mission
	missing  []string // not there, or outside the mission
	twice    []string
}

func readSpawners(md string) spawnerList {
	s := spawnerList{gameplay: filepath.Join(md, "cfggameplay.json")}
	list, err := dztypes.GameplayList(s.gameplay, "WorldsData", "objectSpawnersArr")
	if err != nil {
		return s // checkJSON reports the file itself
	}
	s.list = list
	seen := map[string]bool{}
	for _, l := range list {
		rel, ok := spawnerPath(l)
		if ok {
			rel, ok = util.FoldPath(md, rel)
		}
		switch key := strings.ToLower(rel); {
		case !ok:
			s.missing = append(s.missing, l)
		case seen[key]:
			s.twice = append(s.twice, rel)
		default:
			seen[key] = true
			s.files = append(s.files, rel)
		}
	}
	return s
}

// spawnerPath cleans a path of the list; false: it leads out of the mission.
func spawnerPath(l string) (string, bool) {
	l = strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(l), `\`, "/"), "$mission:")
	for _, seg := range strings.Split(l, "/") {
		if seg == ".." {
			return "", false
		}
	}
	rel := strings.TrimPrefix(path.Clean("/"+l), "/")
	return rel, rel != "" && !strings.Contains(rel, ":")
}

func checkSpawners(o Options) []Issue {
	md := o.missionDir()
	if md == "" {
		return nil
	}
	s := readSpawners(md)
	if len(s.list) == 0 {
		return nil
	}
	var out []Issue
	if len(s.missing) > 0 {
		names := strings.Join(s.missing, ", ")
		out = append(out, Issue{File: s.gameplay, Severity: SevError, Code: "objects.missing", Fix: "objects.missing",
			Message: "cfggameplay.json lists files of custom objects that are not in the mission folder (" + names + ") — the game places nothing from them",
			Args:    A("files", names)})
	}
	if len(s.twice) > 0 {
		names := strings.Join(s.twice, ", ")
		out = append(out, Issue{File: s.gameplay, Severity: SevWarning, Code: "objects.twice", Fix: "objects.twice",
			Message: "cfggameplay.json lists files of custom objects twice (" + names + ") — every object stands there two times",
			Args:    A("files", names)})
	}
	check := &objects.Checker{Folders: objects.Folders(o.ServerDir), Size: o.WorldSize}
	if o.Classes != nil {
		check.Known = o.Classes()
	}
	for _, rel := range s.files {
		full := filepath.Join(md, filepath.FromSlash(rel))
		data, err := util.ReadFile(full)
		if err != nil {
			continue
		}
		objs, err := objects.Read(data)
		if err != nil {
			// Broken JSON is checkJSON's; here it is JSON of another kind.
			if json.Valid(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))) {
				is := Issue{File: full, Severity: SevError, Code: "objects.broken",
					Message: "the game cannot read this file of custom objects: " + err.Error(), Args: A("err", err)}
				if se := (*objects.SyntaxError)(nil); errors.As(err, &se) {
					is.Line = se.Line
				}
				out = append(out, is)
			}
			continue
		}
		n, count := 0, map[string]int{}
		for _, ob := range objs {
			switch check.Check(ob) {
			case objects.Unknown, objects.Model, objects.NoName:
				n++
				count[path.Base(strings.ReplaceAll(ob.Name, `\`, "/"))]++
			}
		}
		if n > 0 {
			names := make([]string, 0, len(count))
			for name := range count {
				names = append(names, name)
			}
			sort.Slice(names, func(i, j int) bool {
				if count[names[i]] != count[names[j]] {
					return count[names[i]] > count[names[j]]
				}
				return names[i] < names[j]
			})
			few := joinFew(names, 5)
			out = append(out, Issue{File: full, Severity: SevWarning, Code: "objects.unplaced",
				Message: fmt.Sprintf("the game will not place %d of the %d objects (%s): neither the game nor the switched-on mods have them", n, len(objs), few),
				Args:    A("n", n, "total", len(objs), "names", few)})
		}
	}
	if len(s.files) > 0 {
		if on, cfgPath := o.gameplayOn(); !on {
			out = append(out, Issue{File: cfgPath, Severity: SevWarning, Code: "objects.flagOff",
				Message: "custom objects are set up but enableCfgGameplayFile is off in the server config — DayZ ignores cfggameplay.json and them",
				Args:    A()})
		}
	}
	return out
}

// fixSpawners takes files that are not there, and second mentions of one file,
// off the list.
func fixSpawners(o Options, missing, twice bool) ([]Fixed, error) {
	md := o.missionDir()
	if md == "" {
		return nil, nil
	}
	s := readSpawners(md)
	missing, twice = missing && len(s.missing) > 0, twice && len(s.twice) > 0
	if !missing && !twice {
		return nil, nil
	}
	gone := map[string]bool{}
	for _, l := range s.missing {
		gone[l] = true
	}
	var kept []string
	seen := map[string]bool{}
	for _, l := range s.list {
		if gone[l] {
			if !missing {
				kept = append(kept, l)
			}
			continue
		}
		rel, _ := spawnerPath(l)
		key := strings.ToLower(rel)
		if seen[key] && twice {
			continue
		}
		seen[key] = true
		kept = append(kept, l)
	}
	if err := util.BackupBeforeWrite(s.gameplay); err != nil {
		return nil, err
	}
	if err := dztypes.SetGameplayList(s.gameplay, "WorldsData", "objectSpawnersArr", kept); err != nil {
		return nil, err
	}
	var out []Fixed
	if missing {
		names := strings.Join(s.missing, ", ")
		out = append(out, F("objectsUnlisted", "took "+names+" off the list of custom objects: the files are not there", "files", names))
	}
	if twice {
		names := strings.Join(s.twice, ", ")
		out = append(out, F("objectsOnce", names+" is on the list of custom objects once now", "files", names))
	}
	return out, nil
}
