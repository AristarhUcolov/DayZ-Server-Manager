// Copyright (c) 2026 Aristarh Ucolov.
//
// The in-panel beginner's guide and the hover-help texts.
//
// Long-form documentation deliberately lives OUTSIDE the i18n bundle: that
// bundle is UI chrome and every locale must translate all of it (enforced by a
// parity test). A manual is a different beast, and mixing the two would mean a
// new language could not be added until someone had written the whole manual.
//
// The translatable text lives in text/<lang>.json, one file per language.
// Everything that is NOT translatable — which chapter carries which icon,
// which screenshot, and which panel route each step links to — stays here in
// Go, so it cannot drift between eleven copies. shape_test.go asserts every
// language matches the English structure exactly.
package guide

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

//go:embed text/*.json
var textFS embed.FS

// Step is one numbered instruction inside a chapter. Route, when set, renders
// as a button that jumps straight to that section of the panel.
type Step struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Route string `json:"route,omitempty"`
}

// Chapter is one topic of the guide.
type Chapter struct {
	ID    string   `json:"id"`
	Icon  string   `json:"icon"` // id of an inline SVG sprite symbol
	Title string   `json:"title"`
	Intro string   `json:"intro"`
	Image string   `json:"image,omitempty"` // screenshot under /img, per language
	Steps []Step   `json:"steps,omitempty"`
	Tips  []string `json:"tips,omitempty"` // gotchas worth calling out
}

// chapterSpec is the language-independent skeleton of one chapter.
type chapterSpec struct {
	ID   string
	Icon string
	Shot string // screenshot base name; resolved per language at read time
	// Routes is parallel to the chapter's steps: the panel route each step
	// links to, or "" for a step with no button.
	Routes []string
}

// specs defines the chapter order and everything non-translatable about them.
var specs = []chapterSpec{
	{ID: "start", Icon: "i-dashboard", Shot: "dashboard", Routes: []string{"", "settings", "dashboard"}},
	{ID: "install", Icon: "i-download", Shot: "serverupdate", Routes: []string{"serverupdate", "serverupdate", "serverupdate"}},
	{ID: "mods", Icon: "i-mods", Shot: "mods", Routes: []string{"", "mods", "", ""}},
	{ID: "economy", Icon: "i-types", Shot: "types", Routes: []string{"types", "", "", ""}},
	{ID: "presets", Icon: "i-economy", Shot: "economy", Routes: []string{"economy", "economy", "randompresets"}},
	{ID: "rules", Icon: "i-globals", Shot: "globals", Routes: []string{"globals", "globals", "gameplay"}},
	{ID: "attachments", Icon: "i-attach", Shot: "attachments", Routes: []string{"attachments", "", ""}},
	{ID: "loadout", Icon: "i-loadout", Shot: "loadout", Routes: []string{"loadout", "", ""}},
	{ID: "rcon", Icon: "i-rcon", Shot: "rcon", Routes: []string{"rcon", "", "messages"}},
	{ID: "messages", Icon: "i-messages", Shot: "messages", Routes: []string{"messages", "messages", "messages"}},
	{ID: "restarts", Icon: "i-refresh", Shot: "wipe", Routes: []string{"settings/restarts", "", "wipe", "cfgprofiles"}},
	{ID: "players", Icon: "i-players", Shot: "players", Routes: []string{"players", "players", "players"}},
	{ID: "admin", Icon: "i-admin", Shot: "admin", Routes: []string{"admin", "admin", "admin"}},
	{ID: "arena", Icon: "i-arena", Shot: "arena", Routes: []string{"arena", "arena", "safezones"}},
	{ID: "discord", Icon: "i-chat", Shot: "discord", Routes: []string{"settings/discord", "settings/discord", "settings/discord"}},
	{ID: "weather", Icon: "i-weather", Shot: "weather", Routes: []string{"weather", "", ""}},
	{ID: "holidays", Icon: "i-gift", Shot: "seasons", Routes: []string{"seasons", "", ""}},
	{ID: "maps", Icon: "i-eventmap", Shot: "eventmap", Routes: []string{"missions", "eventmap", "vehicles"}},
	{ID: "objects", Icon: "i-objects", Shot: "objects", Routes: []string{"", "objects", ""}},
	{ID: "maintenance", Icon: "i-validator", Shot: "validator", Routes: []string{"settings/backups", "validator", "logs"}},
	{ID: "health", Icon: "i-health", Shot: "health", Routes: []string{"health", "history", ""}},
	{ID: "servers", Icon: "i-servers", Shot: "servers", Routes: []string{"servers/add", "servers", "servers"}},
	{ID: "remote", Icon: "i-shield", Shot: "settings", Routes: []string{"settings/access", "settings/access", "settings/access", "settings/access"}},
}

// bundle mirrors one text/<lang>.json file.
type bundle struct {
	Chapters []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Intro string `json:"intro"`
		Steps []struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		} `json:"steps"`
		Tips []string `json:"tips"`
	} `json:"chapters"`
	Help map[string]string `json:"help"`
	// Per-field descriptions for the Gameplay and Globals editors. English and
	// Russian live in gameplay.go / globals.go; other languages ship them here.
	Gameplay map[string]string `json:"gameplay,omitempty"`
	Globals  map[string]string `json:"globals,omitempty"`
}

var (
	loadOnce sync.Once
	bundles  map[string]*bundle
)

func load() {
	bundles = map[string]*bundle{}
	entries, err := textFS.ReadDir("text")
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		data, err := textFS.ReadFile("text/" + name)
		if err != nil {
			continue
		}
		var b bundle
		if json.Unmarshal(data, &b) != nil {
			continue
		}
		bundles[strings.TrimSuffix(name, ".json")] = &b
	}
}

func bundleFor(lang string) *bundle {
	loadOnce.Do(load)
	if b := bundles[strings.ToLower(strings.TrimSpace(lang))]; b != nil {
		return b
	}
	return bundles["en"]
}

// Languages returns the language codes the guide is translated into.
func Languages() []string {
	loadOnce.Do(load)
	out := make([]string, 0, len(bundles))
	for k := range bundles {
		out = append(out, k)
	}
	return out
}

// Get returns the guide for a locale, falling back to English.
func Get(lang string) []Chapter {
	code := strings.ToLower(strings.TrimSpace(lang))
	b := bundleFor(code)
	if b == nil {
		return nil
	}
	loadOnce.Do(load)
	if _, ok := bundles[code]; !ok {
		code = "en"
	}

	byID := map[string]int{}
	for i := range b.Chapters {
		byID[b.Chapters[i].ID] = i
	}

	out := make([]Chapter, 0, len(specs))
	for _, sp := range specs {
		i, ok := byID[sp.ID]
		if !ok {
			continue // a translation missing a chapter simply omits it
		}
		src := b.Chapters[i]
		ch := Chapter{
			ID:    sp.ID,
			Icon:  sp.Icon,
			Title: src.Title,
			Intro: src.Intro,
			// Screenshots are per language, so a Korean reader sees a Korean
			// panel. shotFor falls back to English when a language has none.
			Image: shotFor(sp.Shot, code),
		}
		for si, st := range src.Steps {
			route := ""
			if si < len(sp.Routes) {
				route = sp.Routes[si]
			}
			ch.Steps = append(ch.Steps, Step{Title: st.Title, Body: st.Body, Route: route})
		}
		ch.Tips = append(ch.Tips, src.Tips...)
		out = append(out, ch)
	}
	return out
}

// shotSet lists the languages that have their own screenshots. It is a var so
// the capture script and the tests agree on one source of truth.
var shotSet = map[string]bool{
	"en": true, "ru": true, "de": true, "es": true, "fr": true, "it": true,
	"pt": true, "md": true, "zh": true, "ja": true, "ko": true,
}

func shotFor(base, lang string) string {
	if base == "" {
		return ""
	}
	if !shotSet[lang] {
		lang = "en"
	}
	return fmt.Sprintf("/img/%s/%s.webp", lang, base)
}

// Help returns the hover-tooltip texts for a locale. Missing keys fall back to
// English per key, so a half-translated language shows English for the rest
// rather than a raw key.
func Help(lang string) map[string]string {
	en := bundleFor("en")
	out := map[string]string{}
	if en != nil {
		for k, v := range en.Help {
			out[k] = v
		}
	}
	if b := bundleFor(lang); b != nil && b != en {
		for k, v := range b.Help {
			if strings.TrimSpace(v) != "" {
				out[k] = v
			}
		}
	}
	// cfggameplay field descriptions ride along under a "gp." prefix so the
	// Gameplay editor's per-field tooltips come from the same map.
	for k, v := range GameplayFieldHelp(lang) {
		out["gp."+k] = v
	}
	// globals.xml variable descriptions ride along under a "gl." prefix.
	for k, v := range GlobalsFieldHelp(lang) {
		out["gl."+k] = v
	}
	return out
}
