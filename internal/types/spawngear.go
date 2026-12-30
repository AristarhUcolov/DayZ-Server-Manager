// Copyright (c) 2026 Aristarh Ucolov.
//
// Player fresh-spawn loadout — DayZ's spawn-gear system.
//
// What a player spawns WEARING and CARRYING is not in cfggameplay.json (that is
// stamina, building, environment) and not in cfgeconomycore.xml. In vanilla it
// is hardcoded in the mission's init.c, which the panel must not touch. DayZ
// 1.20+ added a data-driven alternative: one or more preset files, each a plain
// JSON object, registered in cfggameplay.json under
// PlayerData.spawnGearPresetFiles. This models that file.
//
// Schema (verified against the Bohemia wiki and the DayZ modding wiki):
//
//	{
//	  "spawnWeight": 1,               // relative chance vs other presets
//	  "name": "Basic Survivor",
//	  "characterTypes": ["SurvivorM_Mirek", ...],  // one picked at random
//	  "attachmentSlotItemSets": [     // what is worn, per body slot
//	    { "slotName": "Body",
//	      "discreteItemSets": [ { "itemType": "TShirt_Beige", "spawnWeight": 1,
//	          "attributes": {healthMin,healthMax,quantityMin,quantityMax},
//	          "quickBarSlot": -1,
//	          "simpleChildrenTypes": [...], "complexChildrenTypes": [...] } ] } ],
//	  "discreteUnsortedItemSets": [   // what is carried loose in inventory
//	    { "name": "Cargo1", "spawnWeight": 1, "attributes": {...},
//	      "simpleChildrenTypes": ["Rag","Apple"] } ]
//	}
//
// Fields the schema does not name are preserved verbatim (json.RawMessage
// passthrough), so a future DayZ addition survives an edit — the same rule the
// XML writers follow.
package types

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"dayzmanager/internal/util"
)

// GearAttributes is the health/quantity range an item spawns with. Pointers so
// an omitted attribute round-trips as absent rather than as 0.
type GearAttributes struct {
	HealthMin   *float64 `json:"healthMin,omitempty"`
	HealthMax   *float64 `json:"healthMax,omitempty"`
	QuantityMin *float64 `json:"quantityMin,omitempty"`
	QuantityMax *float64 `json:"quantityMax,omitempty"`
}

// GearItem is one item variant, in a slot or in cargo.
type GearItem struct {
	ItemType                 string          `json:"itemType,omitempty"`
	Name                     string          `json:"name,omitempty"`        // cargo sets carry a name instead
	SpawnWeight              int             `json:"spawnWeight,omitempty"` // 0 only on contents, which have none
	Attributes               *GearAttributes `json:"attributes,omitempty"`
	QuickBarSlot             *int            `json:"quickBarSlot,omitempty"`
	SimpleChildrenTypes      []string        `json:"simpleChildrenTypes,omitempty"`
	ComplexChildrenTypes     []GearItem      `json:"complexChildrenTypes,omitempty"`
	SimpleChildrenUseDefault *bool           `json:"simpleChildrenUseDefaultAttributes,omitempty"`
}

// GearSlot is one attachment slot (Body, Legs, Feet, …) and its variants.
type GearSlot struct {
	SlotName         string     `json:"slotName"`
	DiscreteItemSets []GearItem `json:"discreteItemSets"`
}

// GearPreset is one loadout preset — the whole file.
type GearPreset struct {
	SpawnWeight              int        `json:"spawnWeight"`
	Name                     string     `json:"name"`
	CharacterTypes           []string   `json:"characterTypes"`
	AttachmentSlotItemSets   []GearSlot `json:"attachmentSlotItemSets"`
	DiscreteUnsortedItemSets []GearItem `json:"discreteUnsortedItemSets"`

	// extra keeps any top-level field the schema above does not model, so a
	// future DayZ addition is not silently dropped on save.
	extra map[string]json.RawMessage `json:"-"`
}

// LoadGearPreset reads and parses one preset file, keeping unknown top-level
// keys for round-tripping.
func LoadGearPreset(path string) (*GearPreset, error) {
	data, err := util.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p GearPreset
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parse %s: %w", filepath.Base(path), err)
	}
	// Second pass: capture every key, then delete the modelled ones, leaving
	// only the extras.
	raw := map[string]json.RawMessage{}
	_ = json.Unmarshal(data, &raw)
	for _, known := range []string{"spawnWeight", "name", "characterTypes",
		"attachmentSlotItemSets", "discreteUnsortedItemSets"} {
		delete(raw, known)
	}
	if len(raw) > 0 {
		p.extra = raw
	}
	return &p, nil
}

// Normalize makes the file spawn exactly what the editor shows. How DayZ
// reads a preset (scripts/4_World/Classes/PlayerGearSpawn, 1.29):
//
//   - a worn item WITHOUT "attributes" is invalid and skipped, so its slot
//     stays empty;
//   - once "attributes" is there, health and quantity are drawn from
//     healthMin..healthMax and quantityMin..quantityMax, and a missing bound
//     reads as 0: no health means a RUINED item, no quantity an empty canteen
//     or magazine;
//   - an attachment or content item written without "attributes" came out
//     ruined on live servers too (the JSON reader evidently hands it an empty
//     block, all zeros), so every item gets its own;
//   - a missing quickBarSlot reads as 0, binding the item to quick-bar slot 1;
//   - simpleChildrenUseDefaultAttributes = true spawns the loose children as
//     the game makes them (pristine, normal amount); false hands them the
//     set's own attributes.
//
// So every gap is filled with what the editor displays: pristine, full, no
// quick-bar slot, children as new. Values the user chose are never touched.
func (p *GearPreset) Normalize() {
	full := func() *float64 { v := 1.0; return &v }
	// A range with one bound missing takes the other one (DayZ would read
	// the missing bound as 0); with none, it is full.
	pair := func(lo, hi **float64) {
		switch {
		case *lo == nil && *hi == nil:
			*lo, *hi = full(), full()
		case *lo == nil:
			v := **hi
			*lo = &v
		case *hi == nil:
			v := **lo
			*hi = &v
		}
	}
	fillAttrs := func(a *GearAttributes) {
		pair(&a.HealthMin, &a.HealthMax)
		pair(&a.QuantityMin, &a.QuantityMax)
	}
	var fill func(it *GearItem, needAttrs, quickBar bool)
	fill = func(it *GearItem, needAttrs, quickBar bool) {
		if it.Attributes == nil && needAttrs {
			it.Attributes = &GearAttributes{}
		}
		if it.Attributes != nil {
			fillAttrs(it.Attributes)
		}
		if quickBar && it.QuickBarSlot == nil {
			none := -1
			it.QuickBarSlot = &none
		}
		if len(it.SimpleChildrenTypes) > 0 && it.SimpleChildrenUseDefault == nil {
			asNew := true
			it.SimpleChildrenUseDefault = &asNew
		}
		for i := range it.ComplexChildrenTypes {
			fill(&it.ComplexChildrenTypes[i], true, true)
		}
	}
	for si := range p.AttachmentSlotItemSets {
		for ii := range p.AttachmentSlotItemSets[si].DiscreteItemSets {
			fill(&p.AttachmentSlotItemSets[si].DiscreteItemSets[ii], true, true)
		}
	}
	for i := range p.DiscreteUnsortedItemSets {
		// Cargo sets have no quick-bar slot of their own.
		fill(&p.DiscreteUnsortedItemSets[i], true, false)
	}
}

// Gaps counts the items DayZ would not spawn the way the editor shows them:
// no "attributes" block, or one missing a health bound (ruined) or an amount
// bound (empty). Normalize fills them.
func (p *GearPreset) Gaps() int {
	n := 0
	var visit func(it *GearItem)
	visit = func(it *GearItem) {
		a := it.Attributes
		if a == nil || a.HealthMin == nil || a.HealthMax == nil || a.QuantityMin == nil || a.QuantityMax == nil {
			n++
		}
		for i := range it.ComplexChildrenTypes {
			visit(&it.ComplexChildrenTypes[i])
		}
	}
	for si := range p.AttachmentSlotItemSets {
		for ii := range p.AttachmentSlotItemSets[si].DiscreteItemSets {
			visit(&p.AttachmentSlotItemSets[si].DiscreteItemSets[ii])
		}
	}
	for i := range p.DiscreteUnsortedItemSets {
		visit(&p.DiscreteUnsortedItemSets[i])
	}
	return n
}

// DayZ's health levels (GameConstants): pristine above 0.7, worn above 0.5,
// damaged above 0.3, badly damaged above 0, ruined at 0. The editor's named
// conditions sit inside them: worn 0.55–0.65, damaged 0.35–0.45.
//
// legacyConds are the named conditions panels before 1.3 wrote, one level too
// good: their "worn" (0.7–0.9) spawned pristine and their "damaged"
// (0.45–0.65) mostly worn. [min, max] → the range they were meant to be.
var legacyConds = [][4]float64{{0.7, 0.9, 0.55, 0.65}, {0.45, 0.65, 0.35, 0.45}}

func near(a *float64, b float64) bool { return a != nil && *a-b < 0.001 && b-*a < 0.001 }

// walkAttrs calls fn for every item's attributes (worn, attached, carried).
func (p *GearPreset) walkAttrs(fn func(a *GearAttributes)) {
	var visit func(it *GearItem)
	visit = func(it *GearItem) {
		if it.Attributes != nil {
			fn(it.Attributes)
		}
		for i := range it.ComplexChildrenTypes {
			visit(&it.ComplexChildrenTypes[i])
		}
	}
	for si := range p.AttachmentSlotItemSets {
		for ii := range p.AttachmentSlotItemSets[si].DiscreteItemSets {
			visit(&p.AttachmentSlotItemSets[si].DiscreteItemSets[ii])
		}
	}
	for i := range p.DiscreteUnsortedItemSets {
		visit(&p.DiscreteUnsortedItemSets[i])
	}
}

// LegacyConditions counts the items with an older panel's condition range.
func (p *GearPreset) LegacyConditions() int {
	n := 0
	p.walkAttrs(func(a *GearAttributes) {
		for _, l := range legacyConds {
			if near(a.HealthMin, l[0]) && near(a.HealthMax, l[1]) {
				n++
				return
			}
		}
	})
	return n
}

// FixLegacyConditions gives those items the range they were meant to have
// and returns how many it changed.
func (p *GearPreset) FixLegacyConditions() int {
	n := 0
	p.walkAttrs(func(a *GearAttributes) {
		for _, l := range legacyConds {
			if near(a.HealthMin, l[0]) && near(a.HealthMax, l[1]) {
				lo, hi := l[2], l[3]
				a.HealthMin, a.HealthMax = &lo, &hi
				n++
				return
			}
		}
	})
	return n
}

// LooksLikeGearPreset reports whether JSON data is a spawn-gear preset rather
// than one of the mission's other JSON files (cfggameplay.json,
// cfgeffectarea.json, …).
func LooksLikeGearPreset(data []byte) bool {
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return false
	}
	_, slots := raw["attachmentSlotItemSets"]
	_, cargo := raw["discreteUnsortedItemSets"]
	_, chars := raw["characterTypes"]
	_, weight := raw["spawnWeight"]
	return slots || cargo || (chars && weight)
}

// FindGearPresetFiles lists the preset files in a mission folder (the folder
// itself and two levels below), as mission-relative slash paths. A preset
// that is on disk but missing from cfggameplay.json — typically after a
// server update replaced that file — is found this way.
func FindGearPresetFiles(missionDir string) []string {
	var out []string
	var walk func(dir, rel string, depth int)
	walk = func(dir, rel string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				low := strings.ToLower(name)
				// Persistence and the economy database are big and never
				// hold presets.
				if depth < 2 && !strings.HasPrefix(name, ".") &&
					!strings.HasPrefix(low, "storage_") && low != "db" && low != "env" {
					walk(filepath.Join(dir, name), rel+name+"/", depth+1)
				}
				continue
			}
			if !strings.EqualFold(filepath.Ext(name), ".json") {
				continue
			}
			full := filepath.Join(dir, name)
			if st, err := e.Info(); err != nil || st.Size() > 4<<20 {
				continue
			}
			data, err := util.ReadFile(full)
			if err != nil || !LooksLikeGearPreset(data) {
				continue
			}
			out = append(out, rel+name)
		}
	}
	walk(missionDir, "", 0)
	sort.Strings(out)
	return out
}

// SameGearPath compares two mission-relative preset paths the way the file
// system would: separators and "./" ignored, case-insensitive (DayZ servers
// run on Windows far more often than not).
func SameGearPath(a, b string) bool {
	norm := func(s string) string {
		s = strings.TrimSpace(strings.ReplaceAll(s, `\`, "/"))
		s = strings.TrimPrefix(filepath.ToSlash(filepath.Clean(filepath.FromSlash(s))), "./")
		return strings.ToLower(s)
	}
	return norm(a) == norm(b)
}

// FreeGearFileName returns name, or name_2.json, name_3.json, … — the first
// that does not exist in the mission folder.
func FreeGearFileName(missionDir, name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	cand := name
	for i := 2; i < 1000; i++ {
		if _, err := os.Stat(filepath.Join(missionDir, filepath.FromSlash(cand))); os.IsNotExist(err) {
			return cand
		}
		cand = fmt.Sprintf("%s_%d.json", base, i)
	}
	return cand
}

// Save writes the preset as pretty JSON, folding the preserved extras back in.
func (p *GearPreset) Save(path string) error {
	p.Normalize() // never let a fresh spawn fall back to a random engine default
	// Marshal the modelled fields, then merge extras at the top level.
	base, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if len(p.extra) > 0 {
		var m map[string]json.RawMessage
		_ = json.Unmarshal(base, &m)
		for k, v := range p.extra {
			m[k] = v
		}
		base, err = json.Marshal(m)
		if err != nil {
			return err
		}
	}
	var out map[string]interface{}
	if err := json.Unmarshal(base, &out); err != nil {
		return err
	}
	pretty, err := json.MarshalIndent(out, "", "    ")
	if err != nil {
		return err
	}
	return writeAtomic(path, pretty)
}

// StarterGearPreset returns a sensible, valid starting loadout: the vanilla
// fresh-spawn clothes plus vanilla's bandage, chemlight and fruit on the
// hotbar, so enabling the system produces something that visibly works rather
// than a naked spawn.
func StarterGearPreset() *GearPreset {
	one := 1.0
	asNew := true
	// Pristine, not worn. healthMin/healthMax are HEALTH fractions (1.0 =
	// pristine, 0.0 = ruined), so the old 0.45–0.7 default spawned players in
	// worn/damaged clothes.
	pristine := 1.0
	noQuick := -1
	item := func(cls string) GearItem {
		return GearItem{
			ItemType: cls, SpawnWeight: 1, QuickBarSlot: &noQuick,
			Attributes: &GearAttributes{HealthMin: &pristine, HealthMax: &pristine},
		}
	}
	return &GearPreset{
		SpawnWeight:    1,
		Name:           "Fresh spawn",
		CharacterTypes: []string{}, // empty = all survivor types
		AttachmentSlotItemSets: []GearSlot{
			{SlotName: "Body", DiscreteItemSets: []GearItem{item("TShirt_Grey"), item("TShirt_Blue")}},
			{SlotName: "Legs", DiscreteItemSets: []GearItem{item("Jeans_Blue"), item("CanvasPants_Beige")}},
			{SlotName: "Feet", DiscreteItemSets: []GearItem{item("JoggingShoes_Black"), item("AthleticShoes_Grey")}},
		},
		DiscreteUnsortedItemSets: []GearItem{
			{
				Name: "Starter", SpawnWeight: 1,
				Attributes: &GearAttributes{
					HealthMin: &pristine, HealthMax: &pristine,
					QuantityMin: &one, QuantityMax: &one,
				},
				// What vanilla's init.c hands out, on the same hotbar keys:
				// a bandage (key 3), a chemlight (key 2) and a fruit (key 4).
				// Contents without attributes spawn as the game makes them.
				ComplexChildrenTypes: []GearItem{
					quick("BandageDressing", 2),
					quick("Chemlight_White", 1),
					quick("Apple", 3),
				},
				SimpleChildrenUseDefault: &asNew,
			},
		},
	}
}

// quick is a carried item bound to a hotbar slot (0-based: 0 is key 1).
func quick(cls string, slot int) GearItem {
	return GearItem{ItemType: cls, QuickBarSlot: &slot}
}

// ---- cfggameplay.json registration ---------------------------------------

// GameplayRegistration edits cfggameplay.json's PlayerData.spawnGearPresetFiles
// list without disturbing the rest of the file (stamina, building, etc.).
// cfggameplay.json is strict JSON with no comments, so a parse + re-marshal is
// content-safe — unlike the XML files, key order is not meaningful here.

// RegisteredGearFiles returns the preset paths listed in cfggameplay.json,
// relative to the mission folder. Missing file or field yields an empty list,
// not an error.
func RegisteredGearFiles(gameplayPath string) ([]string, error) {
	return GameplayList(gameplayPath, "PlayerData", "spawnGearPresetFiles")
}

// SetRegisteredGearFiles rewrites PlayerData.spawnGearPresetFiles to exactly
// the given list.
func SetRegisteredGearFiles(gameplayPath string, files []string) error {
	return SetGameplayList(gameplayPath, "PlayerData", "spawnGearPresetFiles", files)
}

// GameplayList reads a list of files from a section of cfggameplay.json:
// spawnGearPresetFiles, objectSpawnersArr, playerRestrictedAreaFiles. A
// missing file or key is an empty list, not an error.
func GameplayList(gameplayPath, section, key string) ([]string, error) {
	data, err := util.ReadFile(gameplayPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	doc := map[string]json.RawMessage{}
	if err := json.Unmarshal(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")), &doc); err != nil {
		return nil, fmt.Errorf("parse cfggameplay.json: %w", err)
	}
	sec := map[string]json.RawMessage{}
	if raw, ok := doc[section]; ok {
		if err := json.Unmarshal(raw, &sec); err != nil {
			return nil, fmt.Errorf("parse cfggameplay.json: %s: %w", section, err)
		}
	}
	var list []string
	if raw, ok := sec[key]; ok {
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, fmt.Errorf("parse cfggameplay.json: %s.%s: %w", section, key, err)
		}
	}
	return list, nil
}

// SetGameplayList writes such a list and leaves every other byte of the file
// as it is; a file that is not there is created (with a version).
func SetGameplayList(gameplayPath, section, key string, files []string) error {
	data, err := util.ReadFile(gameplayPath)
	if os.IsNotExist(err) {
		data, err = []byte("{\n    \"version\": 1\n}\n"), nil
	}
	if err != nil {
		return err
	}
	out, err := util.SetJSONStrings(data, []string{section, key}, files)
	if err != nil {
		return fmt.Errorf("parse cfggameplay.json: %w", err)
	}
	return writeAtomic(gameplayPath, out)
}

// GearFileName sanitises a preset name into a mission-relative json filename.
func GearFileName(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		out = "loadout"
	}
	return out + ".json"
}

// SortGearFiles returns the list in a stable, human order.
func SortGearFiles(files []string) []string {
	out := append([]string(nil), files...)
	sort.Strings(out)
	return out
}
