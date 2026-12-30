// Copyright (c) 2026 Aristarh Ucolov.

package web

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"dayzmanager/internal/guide"
	"dayzmanager/internal/i18n"
)

// The scripts build many text keys from a fixed part and a value ('wipe.mode.'
// + mode). TestUILiteralKeysExist cannot see those, and a value without a text
// shows up on the page as a raw key. Here is every such fixed part with the
// values it can meet.
//
// from takes the values from the Go sources instead, so that a value added
// there fails this test until it has a text.
type dynKey struct {
	prefix   string
	values   string // separated by spaces
	suffixes string // besides the bare key: ".sub .hint"; "-" = no bare key
	from     []string
	re       string
	help     bool // the texts travel with the hover help
}

var dynKeys = []dynKey{
	{prefix: "admlog.ev.", from: []string{"../admlog/*.go"}, re: `\bType(?:\s*=|:)\s*"(\w+)"`},
	{prefix: "admlog.type.", values: "all connect disconnect kill hit death chat report base combatlog exploit position other"},
	{prefix: "adm.code.", from: []string{"../app/scripts/DZM_PanelAdmin.c"}, re: `(?:return|s_Err =) "([a-z]+)";`},
	{prefix: "adm.code.", from: []string{"../app/admin.go"}, re: `Code(?::| =) "([a-z]+)"`},
	{prefix: "adm.op.", from: []string{"admin.go"}, re: `(?s)adminOps = map\[string\]bool\{(.*?)\n\}`},
	{prefix: "adm.op.", values: "godOff unfreeze inv"},
	{prefix: "adm.cmd.", from: []string{"static/admin.js"}, re: `\['/[^']*', '(\w+)'\]`},
	{prefix: "adm.weather.", from: []string{"static/admin.js"}, re: `\['(\w+)', 'i-(?:sun|cloud|fog|drop|bolt|snow|refresh)'\]`},
	{prefix: "adm.tab.", from: []string{"static/admin.js"}, re: `(?:TABS = \[|, )\['(\w+)', 'i-(?:players|vehicles|weather|chat|history)'\]`},
	{prefix: "adm.intro.", values: "players world chat nodl"},
	{prefix: "adm.clear.", values: "infected animals bodies"},
	{prefix: "adm.kind.", values: "civil army police nbc wolf bear"},
	{prefix: "adm.cond.", values: "pristine worn damaged badly"},
	{prefix: "adm.into.", values: "inv hands ground"},
	{prefix: "adm.flag.", values: "dead unc bleed legs tied god frozen admin"},
	{prefix: "adm.stat.", values: "health blood shock water food"},
	{prefix: "adm.sky.", values: "overcast fog rain snow wind"},
	{prefix: "adm.time.", values: "dawn noon dusk night"},
	{prefix: "arena.mode.", values: "ffa tdm gungame lms koth", suffixes: ".desc"},
	{prefix: "arena.prep.", from: []string{"arena.go"}, re: `arenaPrep\{ID: "(\w+)"`},
	{prefix: "arena.team.", values: "0 1 2"},
	{prefix: "attach.kind.", values: "all weapon clothing container infected animal vehicle other"},
	{prefix: "ban.r.", values: "cheat toxic grief exploit combatlog rules"},
	{prefix: "cfg.", from: []string{"static/sections.js"}, re: `\{ k: '(\w+)'`},
	{prefix: "cfg.", from: []string{"static/sections.js"}, re: `\{ k: '(\w+)', kind: 'lines'`, suffixes: "- .ph"},
	{prefix: "cfg.thirdPersonView.", values: "1 0 2"},
	{prefix: "cfg.lightingConfig.", values: "0 1 2 3"},
	{prefix: "cfg.verifySignatures.", values: "2 0"},
	{prefix: "cfg.timeStampFormat.", values: "Short Full"},
	{prefix: "chathistory.range.", from: []string{"static/chathistory.js"}, re: `\['(\w+)', -?\d+\]`},
	{prefix: "crash.cause.", from: []string{"../logs/crash.go"}, re: `Cause\w+\s*=\s*"(\w+)"`, suffixes: ".hint"},
	{prefix: "crash.cause.", values: "unknown", suffixes: ".hint"},
	{prefix: "diag.sev.", values: "fatal warning"},
	{prefix: "diag.", from: []string{"../logs/diagnose.go"}, re: `\bcode: "(\w+)"`, suffixes: "- .title .detail", help: true},
	{prefix: "discord.", from: []string{"../app/discord.go"}, re: `\{Key: "(\w+)"`},
	{prefix: "discord.ev.", from: []string{"../app/discord.go"}, re: `\{Key: "(\w+)"`},
	{prefix: "discord.group.", from: []string{"../app/discord.go"}, re: `Group: "(\w+)"`},
	{prefix: "discord.ch.", from: []string{"../app/discord.go"}, re: `\bID: "(\w+)"|Channel: "(\w+)"|"(main)"`},
	{prefix: "events.cat.", values: "all animals infected vehicles static trajectory other mods"},
	{prefix: "events.pos.", values: "player territory uniform"},
	{prefix: "gl.feel.", values: "vanilla chill pvp hard", suffixes: ".sub"},
	{prefix: "gl.lvl.", from: []string{"static/globalsviz.js"}, re: `\[(?:\d+|Infinity), '(\w+)'\]`},
	{prefix: "gl.stay.", values: "animal infected player ruined default"},
	{prefix: "globals.group.", values: "world loot cleanup players bases other"},
	{prefix: "gp.hit.beh.", values: "0 1 2", suffixes: ".sub"},
	{prefix: "gp.hit.style.", values: "0 1 2", suffixes: ".sub"},
	{prefix: "gp.light.", values: "0 1 2 3", suffixes: ".sub"},
	{prefix: "health.cleanup.confirm.", values: "logs adm backups wipes"},
	{prefix: "heatmap.period.", values: "24h 7d 30d"},
	{prefix: "kill.kind.", values: "pvp env suicide"},
	{prefix: "layers.", values: "land tiers buildings infected wildlife toxic"},
	{prefix: "lo.chars.", values: "any male female pick"},
	{prefix: "lo.qty.", values: "full half empty random custom"},
	{prefix: "lo.stat.", values: "food water warm"},
	{prefix: "loadout.cond.", values: "pristine worn damaged badly ruined custom"},
	{prefix: "lootwhere.ref.", values: "preset event attachment cargo"},
	{prefix: "map.terrain.phase.", from: []string{"terrainmap.go"}, re: `\bphase\("(\w+)"|Phase: "(\w+)"`},
	{prefix: "missions.map.", values: "drawing searching notfound notfoundHint"},
	{prefix: "mod.action.", values: "ban unban kick expired"},
	{prefix: "modauto.wait.", from: []string{"../server/modcheck.go"}, re: `ModWait\w+\s*=\s*"(\w+)"`},
	{prefix: "mods.filter.", values: "all on off notinstalled update waiting server"},
	{prefix: "msgs.add.", values: "join repeat countdown once"},
	{prefix: "msgs.group.", values: "join repeat countdown once", suffixes: ".hint"},
	{prefix: "msgs.kind.", values: "join repeat countdown once"},
	{prefix: "msgs.v.", from: []string{"announce.go"}, re: `(?s)messageVars = \[\]string\{(.*?)\}`},
	{prefix: "msgs.var.", values: "name tmin"},
	{prefix: "newdz.from.", from: []string{"newdayz.go"}, re: `(?:Files|\bf|string\(data\)), "(\w+)"`},
	{prefix: "objects.left.", values: "removed attached editorOnly traders broken"},
	{prefix: "objects.p.", from: []string{"../objects/check.go"}, re: `Problem = "(\w+)"`},
	{prefix: "objects.s.", from: []string{"../objects/check.go"}, re: `Problem = "(\w+)"`},
	{prefix: "objects.state.", from: []string{"objects.go"}, re: `\.State = "(\w+)"`, suffixes: ".short"},
	{prefix: "pending.staged.wipe.", values: "all world"},
	{prefix: "pick.cat.", from: []string{"static/loadout.js"}, re: `LO_CATS = \[(.*?)\]`},
	{prefix: "prio.", values: "idle belownormal normal abovenormal high"},
	{prefix: "profile.base.", values: "build raid stash"},
	{prefix: "restart.", values: "postpone cancel", suffixes: "- .template"},
	{prefix: "restart.reason.", from: []string{"static/pending.js"}, re: `RESTART_REASONS = \[(.*?)\]`},
	{prefix: "seasons.", from: []string{"../season/season.go"}, re: `(?m)^\t\{ID: "(\w+)"`, suffixes: ".sub"},
	{prefix: "seasons.amount.", values: "few normal many"},
	{prefix: "seasons.mode.", values: "off on days"},
	{prefix: "seasons.p.", from: []string{"../season/season.go"}, re: `(?m)^\t\t\{ID: "(\w+)"`},
	{prefix: "seasons.why.", from: []string{"../season/plan.go"}, re: `No\w+\s*=\s*"(\w+)"`},
	{prefix: "server.group.", from: []string{"static/sections.js"}, re: `(?m)^\s*\{ id: '(\w+)', icon: '[\w-]+', (?:adv: true, )?(?:link: |fields: )`},
	{prefix: "settings.exposure.", values: "local lan internet"},
	{prefix: "spawnpoints.section.", values: "fresh hop travel"},
	{prefix: "srvupd.mode.", values: "off notify auto", suffixes: ".desc"},
	{prefix: "srvupd.phase.", values: "check prepare download apply add done"},
	{prefix: "srvupd.phase.steam.", values: "verify commit alloc download"},
	{prefix: "types.boost.", values: "nominal min"},
	{prefix: "types.kind.", values: "all weapons ammo mags clothes food tools containers explosives books lootdispatch other"},
	{prefix: "validator.severity.", values: "error warning info"},
	{prefix: "vcode.", from: []string{"../validator/*.go", "../web/*.go"}, re: `\bCode: "([\w.]+)"`},
	{prefix: "vcode.", values: "types.lifetimeZero types.minNominal types.quantOrder types.quantRange types.restockNeg other"},
	{prefix: "veh.fluid.", values: "default defaultFuel empty quarter half full random custom"},
	{prefix: "veh.slot.door.", values: "fl fr rl rr"},
	{prefix: "veh.slot.wheel.", values: "fl fr rl rr rl2 rr2"},
	{prefix: "settings.tab.", from: []string{"static/sections.js"}, re: `key: 'settings\.tab\.(\w+)'`, suffixes: ".subtitle"},
	{prefix: "vehicles.f.", values: "active nominal min max lifetime restock"},
	{prefix: "weather.preset.", from: []string{"../weather/weather.go"}, re: `presetOrder = \[\]string\{(.*?)\}`},
	{prefix: "when.", values: "restart countdown now"},
	{prefix: "wipe.confirm.", values: "restart countdown now"},
	{prefix: "wipe.go.", values: "restart countdown now"},
	{prefix: "wipe.mode.", values: "all world", suffixes: ".sub"},
	{prefix: "wipe.repeat.", values: "month week 2weeks monthday once"},
	{prefix: "wipe.staged.", values: "restart countdown now"},
	{prefix: "wipe.week.", values: "1 2 3 4 5"},
	{prefix: "wsdl.inst.", values: "mod server both off"},
	{prefix: "wsdl.login.err.", from: []string{"../steamcmd/steamcmd.go"}, re: `Reason = "(\w+)"`},
	{prefix: "wsdl.state.", values: "queued downloading downloaded installing done waiting error gone"},
	{prefix: "zones.loot.qty.", values: "game full most half low"},
	{prefix: "zones.mode.", from: []string{"static/zones.js"}, re: `modeBtn\('(\w+)'`},
	{prefix: "col.", values: "lastSeen name playtime kills sessions firstSeen"},
	{prefix: "logs.src.", from: []string{"../logs/logs.go"}, re: `\{"(\w+)", "`},
	{prefix: "map.color.", from: []string{"static/maptools.js"}, re: `MARKER_COLORS = \[(.*?)\]`},
	{prefix: "modtypes.why.", from: []string{"../types/detect.go"}, re: `NotTypes\w+\s*=\s*"(\w+)"`},
	{prefix: "modtypes.why.", values: "big parse"},
	{prefix: "msgs.ann.", from: []string{"static/announce.js"}, re: `Announcements', icon: '[\w-]+', id: '(\w+)'`},
	{prefix: "setup.item.", from: []string{"setup.go"}, re: `(?:^|\s|setupItem)\{"(\w+)", `},
	{prefix: "setup.why.", from: []string{"setup.go"}, re: `(?:^|\s|setupItem)\{"(\w+)", `},
	{prefix: "types.flag.", values: "countInCargo countInHoarder countInMap countInPlayer crafted deloot"},
	{prefix: "types.issue.", values: "minOverNominal quant negRestock noLifetime"},
}

// dynOptional: the code that uses these copes with a missing text (it shows the
// name itself, or leaves the line out).
var dynOptional = map[string]string{
	"gl.":                "help of a global; none = no help mark",
	"glv.":               "name of a global; none = the name in the file",
	"gp.":                "name of a gameplay key; none = the key, spelled out",
	"lo.stat.game.":      "checked with lo.stat. below",
	"nav.":               "checked by TestUILiteralKeysExist (the menu)",
	"spawnpoints.param.": "none = the name in the file",
	"vehicles.":          "help of a field",
	"zones.f.":           "none = the name in the file",
}

func dynValues(t *testing.T, d dynKey) []string {
	t.Helper()
	if len(d.from) == 0 {
		return strings.Fields(d.values)
	}
	re := regexp.MustCompile(d.re)
	quoted := regexp.MustCompile(`['"]([\w.]+)['"]`)
	seen := map[string]bool{}
	for _, pat := range d.from {
		files, _ := filepath.Glob(filepath.FromSlash(pat))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range re.FindAllStringSubmatch(string(data), -1) {
				for _, v := range m[1:] {
					if q := quoted.FindAllStringSubmatch(v, -1); q != nil {
						for _, x := range q {
							seen[x[1]] = true
						}
					} else if v != "" {
						seen[v] = true
					}
				}
			}
		}
	}
	if len(seen) == 0 {
		t.Errorf("%s: nothing found by %s in %v", d.prefix, d.re, d.from)
	}
	out := make([]string, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func TestDynamicKeysExist(t *testing.T) {
	en, help := i18n.Get("en"), guide.Help("en")
	known := map[string]bool{}
	for _, d := range dynKeys {
		known[d.prefix] = true
		vals := dynValues(t, d)
		for _, v := range vals {
			sfx := []string{""}
			for _, s := range strings.Fields(d.suffixes) {
				if s == "-" {
					sfx = nil
					continue
				}
				sfx = append(sfx, s)
			}
			for _, s := range sfx {
				_, ok := en[d.prefix+v+s]
				if d.help {
					_, ok = help[d.prefix+v+s]
				}
				if !ok {
					t.Errorf("no English text for %s%s%s", d.prefix, v, s)
				}
			}
		}
	}
	use := regexp.MustCompile("'([a-z][\\w-]*(?:\\.[\\w-]+)*\\.)'\\s*\\+|`([a-z][\\w-]*(?:\\.[\\w-]+)*\\.)\\$\\{")
	for name, src := range staticSources(t) {
		for _, m := range use.FindAllStringSubmatchIndex(src, -1) {
			i, j := m[2], m[3]
			if i < 0 {
				i, j = m[4], m[5]
			}
			p := src[i:j]
			if !known[p] && dynOptional[p] == "" {
				known[p] = true
				t.Errorf("%s:%d builds keys from %q: add it with its values to dynKeys", name, lineOf(src, i), p)
			}
		}
	}
}
