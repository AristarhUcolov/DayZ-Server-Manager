// Copyright (c) 2026 Aristarh Ucolov.
package types

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The starter preset must be valid JSON and match the fields DayZ reads —
// generating a file the game silently ignores is the whole failure mode this
// feature exists to prevent.
func TestStarterGearPresetIsValid(t *testing.T) {
	p := StarterGearPreset()
	dir := t.TempDir()
	path := filepath.Join(dir, "fresh.json")
	if err := p.Save(path); err != nil {
		t.Fatal(err)
	}
	back, err := LoadGearPreset(path)
	if err != nil {
		t.Fatalf("starter preset does not parse back: %v", err)
	}
	if back.SpawnWeight < 1 {
		t.Error("spawnWeight must be >= 1 or DayZ never picks the preset")
	}
	if len(back.AttachmentSlotItemSets) == 0 {
		t.Error("starter has no clothing — a naked spawn")
	}
	// The Body slot must offer at least one real item.
	var bodyItems int
	for _, s := range back.AttachmentSlotItemSets {
		if s.SlotName == "Body" {
			bodyItems = len(s.DiscreteItemSets)
		}
	}
	if bodyItems == 0 {
		t.Error("Body slot is empty")
	}
	// Fresh spawns must be PRISTINE, not worn: healthMin/healthMax are health
	// fractions where 1.0 = pristine. The first default shipped 0.45-0.7.
	for _, sl := range back.AttachmentSlotItemSets {
		for _, it := range sl.DiscreteItemSets {
			if it.Attributes == nil || it.Attributes.HealthMin == nil || *it.Attributes.HealthMin < 0.99 {
				t.Errorf("%s spawns worn (healthMin=%v), want pristine 1.0", it.ItemType, it.Attributes)
			}
		}
	}
	// Like vanilla's init.c, the carried starter items sit on distinct hotbar
	// keys.
	keys := map[int]bool{}
	for _, set := range back.DiscreteUnsortedItemSets {
		for _, c := range set.ComplexChildrenTypes {
			if c.QuickBarSlot == nil || *c.QuickBarSlot < 0 || keys[*c.QuickBarSlot] {
				t.Errorf("%s: hotbar slot %v", c.ItemType, c.QuickBarSlot)
				continue
			}
			keys[*c.QuickBarSlot] = true
		}
	}
	if len(keys) == 0 {
		t.Error("nothing on the hotbar")
	}
	// Round-trip must be byte-stable (no drift on a no-op edit).
	raw1, _ := os.ReadFile(path)
	if err := back.Save(path); err != nil {
		t.Fatal(err)
	}
	raw2, _ := os.ReadFile(path)
	if string(raw1) != string(raw2) {
		t.Error("re-saving an unchanged preset changed the bytes")
	}
}

// Registering a preset must not disturb the rest of cfggameplay.json — the
// events.xml lesson, applied to JSON.
func TestSetRegisteredGearFilesPreservesOtherConfig(t *testing.T) {
	dir := t.TempDir()
	gp := filepath.Join(dir, "cfggameplay.json")
	os.WriteFile(gp, []byte(`{
    "version": 123,
    "GeneralData": { "disableBaseDamage": true },
    "PlayerData": {
        "disableRespawnDialog": false,
        "spawnGearPresetFiles": []
    },
    "WorldsData": { "environmentMinTemps": [-2, -1, 0] }
}`), 0o644)

	if err := SetRegisteredGearFiles(gp, []string{"fresh.json", "military.json"}); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(gp)
	var doc map[string]interface{}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("registration produced invalid JSON: %v", err)
	}
	// Not even its layout changes: the admin wrote it.
	for _, line := range []string{`{ "disableBaseDamage": true },`, `"WorldsData": { "environmentMinTemps": [-2, -1, 0] }`} {
		if !strings.Contains(string(data), line) {
			t.Errorf("%s was rewritten:\n%s", line, data)
		}
	}
	// The unrelated sections must survive untouched.
	if doc["version"].(float64) != 123 {
		t.Error("version was lost or changed")
	}
	if doc["GeneralData"] == nil || doc["WorldsData"] == nil {
		t.Error("an unrelated top-level section was dropped")
	}
	pd := doc["PlayerData"].(map[string]interface{})
	if pd["disableRespawnDialog"] != false {
		t.Error("a sibling field inside PlayerData was dropped")
	}
	got := pd["spawnGearPresetFiles"].([]interface{})
	if len(got) != 2 || got[0] != "fresh.json" {
		t.Errorf("preset list wrong: %v", got)
	}

	// Reading it back through the typed helper agrees.
	files, err := RegisteredGearFiles(gp)
	if err != nil || len(files) != 2 {
		t.Fatalf("RegisteredGearFiles = %v, %v", files, err)
	}
}

// A missing cfggameplay.json is created rather than erroring.
func TestSetRegisteredGearFilesCreatesFile(t *testing.T) {
	dir := t.TempDir()
	gp := filepath.Join(dir, "cfggameplay.json")
	if err := SetRegisteredGearFiles(gp, []string{"fresh.json"}); err != nil {
		t.Fatal(err)
	}
	files, err := RegisteredGearFiles(gp)
	if err != nil || len(files) != 1 || files[0] != "fresh.json" {
		t.Fatalf("files=%v err=%v", files, err)
	}
	data, _ := os.ReadFile(gp)
	var doc map[string]interface{}
	if json.Unmarshal(data, &doc) != nil || doc["version"] == nil {
		t.Error("created cfggameplay.json is missing a version")
	}
}

// Unknown top-level fields (a future DayZ addition, or a mod's) must survive an
// edit rather than being dropped.
func TestGearPresetPreservesUnknownFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.json")
	os.WriteFile(path, []byte(`{
    "spawnWeight": 2,
    "name": "X",
    "characterTypes": [],
    "attachmentSlotItemSets": [],
    "discreteUnsortedItemSets": [],
    "futureFieldFromDayZ_1_30": { "keep": [1, 2, 3] }
}`), 0o644)
	p, err := LoadGearPreset(path)
	if err != nil {
		t.Fatal(err)
	}
	p.Name = "Y"
	if err := p.Save(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !contains2(string(data), "futureFieldFromDayZ_1_30") {
		t.Errorf("unknown field was dropped on save:\n%s", data)
	}
}

// An item or cargo set the editor shows as "new" but that carries no explicit
// health must be written as pristine, not left to the engine's default — the
// exact way fresh spawns were arriving in worn gear despite a pristine setting.
func TestNormalizeFillsMissingConditionWithPristine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.json")
	// A worn item with no attributes, and a cargo set with loose children but
	// no inheritance flag — both the gaps that produced random condition.
	os.WriteFile(path, []byte(`{
    "spawnWeight": 1,
    "name": "X",
    "characterTypes": [],
    "attachmentSlotItemSets": [
        { "slotName": "Body", "discreteItemSets": [ { "itemType": "TShirt_Grey", "spawnWeight": 1 } ] }
    ],
    "discreteUnsortedItemSets": [
        { "name": "Cargo", "spawnWeight": 1, "simpleChildrenTypes": ["Rag", "Apple"] }
    ]
}`), 0o644)
	p, err := LoadGearPreset(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Save(path); err != nil { // Save normalizes
		t.Fatal(err)
	}
	back, err := LoadGearPreset(path)
	if err != nil {
		t.Fatal(err)
	}
	it := back.AttachmentSlotItemSets[0].DiscreteItemSets[0]
	if it.Attributes == nil || it.Attributes.HealthMin == nil || *it.Attributes.HealthMin != 1.0 {
		t.Errorf("worn item without attributes was not made pristine: %+v", it.Attributes)
	}
	set := back.DiscreteUnsortedItemSets[0]
	if set.Attributes == nil || set.Attributes.HealthMin == nil || *set.Attributes.HealthMin != 1.0 {
		t.Errorf("cargo set without attributes was not made pristine: %+v", set.Attributes)
	}
	// true = the rag and apple spawn as the game makes them (new, one rag);
	// absent would hand them the set's attributes.
	if set.SimpleChildrenUseDefault == nil || !*set.SimpleChildrenUseDefault {
		t.Error("cargo children were not set to spawn as new")
	}
	// DayZ reads a missing quickBarSlot as 0 (quick-bar slot 1) and a missing
	// quantity as 0 (empty).
	if it.QuickBarSlot == nil || *it.QuickBarSlot != -1 {
		t.Errorf("worn item without quickBarSlot was not unbound: %v", it.QuickBarSlot)
	}
	if it.Attributes.QuantityMin == nil || *it.Attributes.QuantityMin != 1.0 {
		t.Errorf("worn item without quantity would spawn empty: %+v", it.Attributes)
	}
}

// Children inside an item (a magazine in a weapon, a suppressor on it) get
// the missing bounds filled too, and one without attributes gets a pristine,
// full block: written without one, attachments spawned ruined on live
// servers.
func TestNormalizeComplexChildren(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.json")
	os.WriteFile(path, []byte(`{
    "spawnWeight": 1, "name": "X", "characterTypes": [],
    "attachmentSlotItemSets": [
        { "slotName": "shoulderL", "discreteItemSets": [
            { "itemType": "M4A1", "spawnWeight": 1, "attributes": { "healthMin": 0.5, "healthMax": 0.6 },
              "complexChildrenTypes": [
                { "itemType": "Mag_STANAG_30Rnd", "attributes": { "healthMin": 1, "healthMax": 1 } },
                { "itemType": "M4_Suppressor" },
                { "itemType": "M4_OEBttstck", "attributes": { "healthMax": 0.8, "quantityMin": 0.5 } } ] } ] }
    ],
    "discreteUnsortedItemSets": []
}`), 0o644)
	p, _ := LoadGearPreset(path)
	if g := p.Gaps(); g != 4 {
		t.Errorf("Gaps() = %d before Normalize, want 4 (gun without amount, magazine without amount, bare suppressor, half-set stock)", g)
	}
	p.Normalize()
	if g := p.Gaps(); g != 0 {
		t.Errorf("Gaps() = %d after Normalize, want 0", g)
	}
	gun := p.AttachmentSlotItemSets[0].DiscreteItemSets[0]
	if *gun.Attributes.HealthMin != 0.5 || gun.Attributes.QuantityMax == nil {
		t.Errorf("weapon attributes: %+v", gun.Attributes)
	}
	mag := gun.ComplexChildrenTypes[0]
	if mag.Attributes.QuantityMin == nil || *mag.Attributes.QuantityMin != 1 {
		t.Error("a magazine with attributes but no quantity would spawn empty")
	}
	if mag.QuickBarSlot == nil || *mag.QuickBarSlot != -1 {
		t.Error("a child without quickBarSlot was left bound to slot 1")
	}
	sup := gun.ComplexChildrenTypes[1].Attributes
	if sup == nil || sup.HealthMin == nil || *sup.HealthMin != 1 || *sup.HealthMax != 1 || *sup.QuantityMax != 1 {
		t.Errorf("an attachment without attributes must get a pristine, full block, got %+v", sup)
	}
	stock := gun.ComplexChildrenTypes[2].Attributes
	if *stock.HealthMin != 0.8 || *stock.HealthMax != 0.8 || *stock.QuantityMin != 0.5 || *stock.QuantityMax != 0.5 {
		t.Errorf("a range with one bound must take the other, got %v-%v / %v-%v",
			*stock.HealthMin, *stock.HealthMax, *stock.QuantityMin, *stock.QuantityMax)
	}
}

func TestFindGearPresetFiles(t *testing.T) {
	m := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(m, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	write("fresh_spawn.json", `{"spawnWeight":1,"name":"a","attachmentSlotItemSets":[]}`)
	write("custom/pvp.json", `{"discreteUnsortedItemSets":[]}`)
	write("cfggameplay.json", `{"version":130,"PlayerData":{"spawnGearPresetFiles":[]}}`)
	write("cfgeffectarea.json", `{"Areas":[]}`)
	write("storage_1/data/x.json", `{"attachmentSlotItemSets":[]}`)
	got := FindGearPresetFiles(m)
	if len(got) != 2 || got[0] != "custom/pvp.json" || got[1] != "fresh_spawn.json" {
		t.Errorf("found %v", got)
	}
	if !SameGearPath(`custom\pvp.json`, "./Custom/PVP.json") {
		t.Error("SameGearPath must ignore separators, ./ and case")
	}
	if FreeGearFileName(m, "fresh_spawn.json") != "fresh_spawn_2.json" || FreeGearFileName(m, "new.json") != "new.json" {
		t.Error("FreeGearFileName")
	}
}

// Normalize must never overwrite a condition the user chose on purpose.
func TestNormalizeLeavesExplicitConditionAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.json")
	os.WriteFile(path, []byte(`{
    "spawnWeight": 1, "name": "X", "characterTypes": [],
    "attachmentSlotItemSets": [
        { "slotName": "Body", "discreteItemSets": [
            { "itemType": "TShirt_Grey", "spawnWeight": 1, "attributes": { "healthMin": 0.45, "healthMax": 0.65 } } ] }
    ],
    "discreteUnsortedItemSets": []
}`), 0o644)
	p, _ := LoadGearPreset(path)
	if err := p.Save(path); err != nil {
		t.Fatal(err)
	}
	back, _ := LoadGearPreset(path)
	it := back.AttachmentSlotItemSets[0].DiscreteItemSets[0]
	if *it.Attributes.HealthMin != 0.45 || *it.Attributes.HealthMax != 0.65 {
		t.Errorf("explicit condition was overwritten: %v-%v", *it.Attributes.HealthMin, *it.Attributes.HealthMax)
	}
}

func contains2(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestGearFileName(t *testing.T) {
	cases := map[string]string{
		"Fresh spawn": "fresh_spawn.json", "Military!!!": "military.json",
		"": "loadout.json", "  PvP Kit ": "pvp_kit.json",
	}
	for in, want := range cases {
		if got := GearFileName(in); got != want {
			t.Errorf("GearFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Older panels wrote "worn" as 0.7–0.9 and "damaged" as 0.45–0.65 — one level
// too good in DayZ (above 0.7 is pristine). They get the level meant; any
// other range stays as the admin set it.
func TestFixLegacyConditions(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	p := &GearPreset{
		AttachmentSlotItemSets: []GearSlot{{SlotName: "Body", DiscreteItemSets: []GearItem{
			{ItemType: "TShirt_Beige", Attributes: &GearAttributes{HealthMin: f(0.7), HealthMax: f(0.9)},
				ComplexChildrenTypes: []GearItem{{ItemType: "Rag", Attributes: &GearAttributes{HealthMin: f(0.45), HealthMax: f(0.65)}}}},
			{ItemType: "Hoodie_Blue", Attributes: &GearAttributes{HealthMin: f(0.6), HealthMax: f(0.9)}},
		}}},
	}
	if n := p.LegacyConditions(); n != 2 {
		t.Fatalf("legacy items: %d", n)
	}
	if n := p.FixLegacyConditions(); n != 2 {
		t.Fatalf("fixed: %d", n)
	}
	shirt := p.AttachmentSlotItemSets[0].DiscreteItemSets[0]
	if *shirt.Attributes.HealthMin != 0.55 || *shirt.Attributes.HealthMax != 0.65 {
		t.Fatalf("worn: %v-%v", *shirt.Attributes.HealthMin, *shirt.Attributes.HealthMax)
	}
	if rag := shirt.ComplexChildrenTypes[0]; *rag.Attributes.HealthMin != 0.35 || *rag.Attributes.HealthMax != 0.45 {
		t.Fatalf("damaged: %v-%v", *rag.Attributes.HealthMin, *rag.Attributes.HealthMax)
	}
	if h := p.AttachmentSlotItemSets[0].DiscreteItemSets[1]; *h.Attributes.HealthMin != 0.6 {
		t.Fatal("a range of the admin's own was changed")
	}
	if p.LegacyConditions() != 0 {
		t.Fatal("still legacy after the fix")
	}
}
