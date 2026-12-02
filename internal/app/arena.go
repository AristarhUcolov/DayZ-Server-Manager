// Copyright (c) 2026 Aristarh Ucolov.
//
// The arena and the safe zones, run by the panel's server-side mod
// (@DZM_ServerTweaks, tweaks.go): its scripts are below; their settings go to
// <profiles>/DZM/arena.json and safezones.json, which the mod reads at start,
// again at every round (the arena) or every minute (the safe zones). The mod
// writes back the round's score (arena_state.json) and a line per kill, death
// and round (arena_events.log) for the Arena page and Discord.
//
// Everything is server-side: players download nothing. The hooks the scripts
// use were checked against the server's own scripts (1.29): a lethal hit is
// cancelled in EEOnDamageCalculated, a new character's place is the pos of
// MissionServer.OnClientNewEvent, the spawn gear is the server's own
// (cfggameplay.json), notifications are the game's NotificationSystem.
package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"dayzmanager/internal/config"
	"dayzmanager/internal/i18n"
)

// ArenaDir is the mod's folder under the server's profiles folder.
const ArenaDir = "DZM"

// ProfilesPath is the server's profiles folder (-profiles), absolute.
func (a *App) ProfilesPath() string {
	prof := a.Cfg().ProfilesDir
	if prof == "" {
		prof = "profiles"
	}
	if !filepath.IsAbs(prof) {
		prof = filepath.Join(a.ServerDir, prof)
	}
	return prof
}

// ArenaFiles is where the mod reads and writes its files.
func (a *App) ArenaFiles() string { return filepath.Join(a.ProfilesPath(), ArenaDir) }

// arenaScriptsWanted reports whether the mod needs the arena and safe-zone
// scripts: the arena switched on, or a safe zone or spawn protection set.
func arenaScriptsWanted(cfg *config.Manager) bool {
	return (cfg.Arena != nil && cfg.Arena.Enabled) || cfg.Safe.Active()
}

var reArenaClass = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// ArenaModes are the arena's game modes.
var ArenaModes = []string{config.ArenaFFA, config.ArenaTDM, config.ArenaLMS, config.ArenaGunGame, config.ArenaKOTH}

// DefaultArena is a new arena: free-for-all, 10-minute rounds, instant
// respawn with 3 s of protection, the boundary on.
func DefaultArena() config.Arena {
	return config.Arena{Mode: config.ArenaFFA, Radius: 150, RoundMinutes: 10, WaitSeconds: 15, FragLimit: 25,
		HillRadius: 25, HillPoints: 120, Instant: true, Protect: 3, Boundary: true}
}

// NormalizeArena checks an arena from the page and puts its numbers in range.
// worldSize is the map's size in metres (0: unknown).
func NormalizeArena(ar *config.Arena, worldSize float64) error {
	valid := false
	for _, m := range ArenaModes {
		if ar.Mode == m {
			valid = true
		}
	}
	if !valid {
		return fmt.Errorf("unknown arena mode %q", ar.Mode)
	}
	limit := worldSize
	if limit <= 0 {
		limit = 30000
	}
	in := func(v float64) bool { return !math.IsNaN(v) && v >= -100 && v <= limit+100 }
	// A config from before the rotation is one place: its circle.
	if len(ar.Places) == 0 {
		ar.Places = append([]config.ArenaPlace(nil), ar.PlaceList()...)
	}
	if len(ar.Places) > MaxArenaPlaces {
		return fmt.Errorf("at most %d arenas", MaxArenaPlaces)
	}
	active := -1
	for i := range ar.Places {
		pl := &ar.Places[i]
		pl.Name = strings.Map(func(r rune) rune {
			if r < 32 || r == 127 {
				return -1
			}
			return r
		}, strings.TrimSpace(pl.Name))
		if len([]rune(pl.Name)) > 40 {
			pl.Name = string([]rune(pl.Name)[:40])
		}
		label := pl.Name
		if label == "" {
			label = fmt.Sprintf("#%d", i+1)
		}
		placed := pl.CenterX != 0 || pl.CenterZ != 0
		if !placed {
			if ar.Enabled && !pl.Off {
				return fmt.Errorf("arena %s has no place on the map yet", label)
			}
		} else if !in(pl.CenterX) || !in(pl.CenterZ) {
			return fmt.Errorf("arena %s: the centre is off the map", label)
		}
		pl.Radius = clampF(pl.Radius, 20, 3000)
		if len(pl.Spawns) > 200 {
			return fmt.Errorf("arena %s: at most 200 spawn points", label)
		}
		for j := range pl.Spawns {
			pt := &pl.Spawns[j]
			if !in(pt.X) || !in(pt.Z) {
				return fmt.Errorf("arena %s: a spawn point is off the map", label)
			}
			if pt.Team < 0 || pt.Team > 2 {
				pt.Team = 0
			}
		}
		if pl.Lobby != nil && (!in(pl.Lobby.X) || !in(pl.Lobby.Z)) {
			return fmt.Errorf("arena %s: the waiting place is off the map", label)
		}
		if pl.Lobby != nil {
			pl.Lobby.Team = 0
		}
		if !in(pl.HillX) || !in(pl.HillZ) {
			return fmt.Errorf("arena %s: the hill is off the map", label)
		}
		if pl.HillRadius == 0 {
			pl.HillRadius = ar.HillRadius
		}
		pl.HillRadius = clampF(pl.HillRadius, 5, 500)
		// King of the hill without a hill: the middle of the circle.
		if placed && ar.Mode == config.ArenaKOTH && pl.HillX == 0 && pl.HillZ == 0 {
			pl.HillX, pl.HillZ = pl.CenterX, pl.CenterZ
		}
		if placed && !pl.Off && active < 0 {
			active = i
		}
	}
	if ar.Enabled && active < 0 {
		return errors.New("the arena has no place on the map yet")
	}
	if ar.Rotate != "random" {
		ar.Rotate = ""
	}
	ar.PerPlace = clampI(ar.PerPlace, 1, 50)
	// The first arena of the rotation is also the config's own circle (what
	// older versions read).
	if active >= 0 {
		first := ar.Places[active]
		ar.CenterX, ar.CenterZ, ar.Radius = first.CenterX, first.CenterZ, first.Radius
		ar.Spawns, ar.Lobby = append([]config.ArenaPoint(nil), first.Spawns...), first.Lobby
		ar.HillX, ar.HillZ, ar.HillRadius = first.HillX, first.HillZ, first.HillRadius
	}
	ar.Radius = clampF(ar.Radius, 20, 3000)
	ar.HillRadius = clampF(ar.HillRadius, 5, 500)
	ar.RoundMinutes = clampI(ar.RoundMinutes, 0, 240)
	ar.WaitSeconds = clampI(ar.WaitSeconds, 5, 600)
	ar.FragLimit = clampI(ar.FragLimit, 0, 10000)
	ar.HillPoints = clampI(ar.HillPoints, 10, 36000)
	ar.Protect = clampI(ar.Protect, 0, 60)
	if len(ar.GunGame) > 60 {
		return errors.New("at most 60 gun game weapons")
	}
	clean := make([]string, 0, len(ar.GunGame))
	for _, c := range ar.GunGame {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if !reArenaClass.MatchString(c) {
			return fmt.Errorf("%q is not a class name", c)
		}
		clean = append(clean, c)
	}
	ar.GunGame = clean
	if ar.Enabled && ar.Mode == config.ArenaGunGame && len(ar.GunGame) < 2 {
		return errors.New("the gun game needs at least two weapons")
	}
	return nil
}

// MaxArenaPlaces is how many arenas a rotation may have.
const MaxArenaPlaces = 20

// NormalizeSafeZones checks the safe zones from the page.
func NormalizeSafeZones(sz *config.SafeZones, worldSize float64) error {
	limit := worldSize
	if limit <= 0 {
		limit = 30000
	}
	if len(sz.Zones) > 100 {
		return errors.New("at most 100 safe zones")
	}
	for i := range sz.Zones {
		z := &sz.Zones[i]
		if math.IsNaN(z.X) || math.IsNaN(z.Z) || z.X < -100 || z.Z < -100 || z.X > limit+100 || z.Z > limit+100 {
			return errors.New("a safe zone is off the map")
		}
		z.Radius = clampF(z.Radius, 5, 5000)
		z.Name = strings.Map(func(r rune) rune {
			if r < 32 || r == 127 {
				return -1
			}
			return r
		}, strings.TrimSpace(z.Name))
		if len([]rune(z.Name)) > 40 {
			z.Name = string([]rune(z.Name)[:40])
		}
	}
	sz.SpawnProtect = clampI(sz.SpawnProtect, 0, 120)
	return nil
}

func clampF(v, lo, hi float64) float64 {
	if math.IsNaN(v) || v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampI(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// The mod's settings files (field names are the script's: DZM_ArenaConfig,
// DZM_SafeConfig, DZM_Texts).
type modPoint struct {
	X    float64 `json:"x"`
	Z    float64 `json:"z"`
	Team int     `json:"team"`
}

type modTexts struct {
	Title       string `json:"title"`
	Wait        string `json:"wait"`
	WaitPlayers string `json:"waitPlayers"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Winner      string `json:"winner"`
	TeamWin     string `json:"teamWin"`
	NoWinner    string `json:"noWinner"`
	Killed      string `json:"killed"`
	KilledBy    string `json:"killedBy"`
	Died        string `json:"died"`
	Back        string `json:"back"`
	TimeLeft    string `json:"timeLeft"`
	OutMsg      string `json:"outMsg"`
	Level       string `json:"level"`
	Hill        string `json:"hill"`
	Protect     string `json:"protect"`
	Team1       string `json:"team1"`
	Team2       string `json:"team2"`
	YourTeam    string `json:"yourTeam"`
	SafeTitle   string `json:"safeTitle"`
	SafeIn      string `json:"safeIn"`
	SafeOut     string `json:"safeOut"`
	Next        string `json:"next"`
}

// modPlace is one arena of the rotation (DZM_Place).
type modPlace struct {
	Name     string     `json:"name"`
	Cx       float64    `json:"cx"`
	Cz       float64    `json:"cz"`
	R        float64    `json:"r"`
	Spawns   []modPoint `json:"spawns"`
	HasLobby bool       `json:"hasLobby"`
	Lx       float64    `json:"lx"`
	Lz       float64    `json:"lz"`
	Hx       float64    `json:"hx"`
	Hz       float64    `json:"hz"`
	Hr       float64    `json:"hr"`
}

type modArena struct {
	Enabled      bool       `json:"enabled"`
	Mode         string     `json:"mode"`
	Cx           float64    `json:"cx"`
	Cz           float64    `json:"cz"`
	R            float64    `json:"r"`
	Spawns       []modPoint `json:"spawns"`
	HasLobby     bool       `json:"hasLobby"`
	Lx           float64    `json:"lx"`
	Lz           float64    `json:"lz"`
	Hx           float64    `json:"hx"`
	Hz           float64    `json:"hz"`
	Hr           float64    `json:"hr"`
	RoundSec     int        `json:"roundSec"`
	WaitSec      int        `json:"waitSec"`
	FragLimit    int        `json:"fragLimit"`
	HillPoints   int        `json:"hillPoints"`
	Instant      bool       `json:"instant"`
	ProtectSec   int        `json:"protectSec"`
	Boundary     bool       `json:"boundary"`
	FriendlyFire bool       `json:"friendlyFire"`
	GunGame      []string   `json:"gunGame"`
	Armbands     []string   `json:"armbands"`
	Places       []modPlace `json:"places"`
	Rotate       string     `json:"rotate"`
	PerPlace     int        `json:"perPlace"`
	Texts        modTexts   `json:"texts"`
}

type modZone struct {
	Name     string  `json:"name"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	R        float64 `json:"r"`
	NoDamage bool    `json:"noDamage"`
}

type modSafe struct {
	SpawnProtect int       `json:"spawnProtect"`
	Notify       bool      `json:"notify"`
	Zones        []modZone `json:"zones"`
	Texts        modTexts  `json:"texts"`
}

// arenaTexts are the messages players read, in the panel's language.
func arenaTexts(lang string) modTexts {
	t := func(k string) string {
		if s := i18n.Text(lang, "arena.msg."+k); s != "" {
			return s
		}
		return i18n.Text("en", "arena.msg."+k)
	}
	return modTexts{Title: t("title"), Wait: t("wait"), WaitPlayers: t("waitPlayers"), Start: t("start"), End: t("end"),
		Winner: t("winner"), TeamWin: t("teamWin"), NoWinner: t("noWinner"), Killed: t("killed"), KilledBy: t("killedBy"),
		Died: t("died"), Back: t("back"), TimeLeft: t("timeLeft"), OutMsg: t("out"), Level: t("level"), Hill: t("hill"),
		Protect: t("protect"), Team1: t("team1"), Team2: t("team2"), YourTeam: t("yourTeam"),
		SafeTitle: t("safeTitle"), SafeIn: t("safeIn"), SafeOut: t("safeOut"), Next: t("next")}
}

// ArenaPlaceName is an arena's name for players: its own, else "Arena N".
func ArenaPlaceName(lang, name string, i int) string {
	if name != "" {
		return name
	}
	tpl := i18n.Text(lang, "arena.place.n")
	if tpl == "" {
		tpl = "Arena {n}"
	}
	return strings.ReplaceAll(tpl, "{n}", strconv.Itoa(i+1))
}

// WriteArenaFiles writes the mod's settings for the current config. The mod
// reads them again at every round (the arena) and every minute (the safe
// zones), so a change applies without a restart once the scripts are loaded.
func (a *App) WriteArenaFiles() error {
	cfg := a.Cfg()
	dir := a.ArenaFiles()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	texts := arenaTexts(cfg.Language)
	ar := DefaultArena()
	if cfg.Arena != nil {
		ar = *cfg.Arena
	}
	m := modArena{Enabled: ar.Enabled, Mode: ar.Mode, Cx: ar.CenterX, Cz: ar.CenterZ, R: ar.Radius,
		Spawns: []modPoint{}, Hx: ar.HillX, Hz: ar.HillZ, Hr: ar.HillRadius,
		RoundSec: ar.RoundMinutes * 60, WaitSec: ar.WaitSeconds, FragLimit: ar.FragLimit, HillPoints: ar.HillPoints,
		Instant: ar.Instant, ProtectSec: ar.Protect, Boundary: ar.Boundary, FriendlyFire: ar.FriendlyFire,
		GunGame: append([]string{}, ar.GunGame...), Armbands: []string{"Armband_Red", "Armband_Blue"}, Texts: texts}
	for _, p := range ar.Spawns {
		m.Spawns = append(m.Spawns, modPoint{X: p.X, Z: p.Z, Team: p.Team})
	}
	if ar.Lobby != nil {
		m.HasLobby, m.Lx, m.Lz = true, ar.Lobby.X, ar.Lobby.Z
	}
	// The rotation: every arena that is placed and not switched off, in order.
	m.Places, m.Rotate, m.PerPlace = []modPlace{}, ar.Rotate, ar.PerPlace
	if m.PerPlace < 1 {
		m.PerPlace = 1
	}
	for i, pl := range ar.PlaceList() {
		if pl.Off || (pl.CenterX == 0 && pl.CenterZ == 0) {
			continue
		}
		mp := modPlace{Name: ArenaPlaceName(cfg.Language, pl.Name, i), Cx: pl.CenterX, Cz: pl.CenterZ, R: pl.Radius,
			Spawns: []modPoint{}, Hx: pl.HillX, Hz: pl.HillZ, Hr: pl.HillRadius}
		for _, p := range pl.Spawns {
			mp.Spawns = append(mp.Spawns, modPoint{X: p.X, Z: p.Z, Team: p.Team})
		}
		if pl.Lobby != nil {
			mp.HasLobby, mp.Lx, mp.Lz = true, pl.Lobby.X, pl.Lobby.Z
		}
		m.Places = append(m.Places, mp)
	}
	s := modSafe{Zones: []modZone{}, Texts: texts}
	if cfg.Safe != nil {
		s.SpawnProtect, s.Notify = cfg.Safe.SpawnProtect, cfg.Safe.Notify
		for _, z := range cfg.Safe.Zones {
			s.Zones = append(s.Zones, modZone{Name: z.Name, X: z.X, Z: z.Z, R: z.Radius, NoDamage: z.NoDamage})
		}
	}
	for name, v := range map[string]interface{}{"arena.json": m, "safezones.json": s} {
		data, err := modJSON(v)
		if err != nil {
			return err
		}
		if err := writeFileAtomic(filepath.Join(dir, name), data); err != nil {
			return err
		}
	}
	return nil
}

// modJSON is a settings file for the mod's scripts. "&", "<" and ">" stay as
// they are ("Trader & Spawn", not "Trader & Spawn"): the game's JSON
// reader is not ours to bet on with \u escapes.
func modJSON(v interface{}) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ArenaWorldScript is the mod's 4_World script: the settings and score
// classes, the arena's rules, the safe zones and the damage hook.
const ArenaWorldScript = `// Generated by DayZ Server Manager - the panel rewrites this file before
// every server start. The settings are on its Arena and Safe zones pages and
// are read from $profile:DZM/arena.json and safezones.json: the arena's again
// at the start of every round, the safe zones' every minute.
//
// Arena: rounds of free-for-all, team deathmatch, last man standing, gun game
// or king of the hill on a circle of the map. With instant respawn a lethal
// hit is cancelled and the player is moved to a spawn point, healed and
// resupplied - no death screen, no body. Protection after a spawn (it ends
// with the first shot), a boundary, notifications on screen. Kills, rounds
// and the live score go to $profile:DZM for the panel.
// Safe zones: no player-versus-player damage inside (or none at all), and a
// fresh character protected for a few seconds.

class DZM_Point : Managed
{
	float x;
	float z;
	int team;
}

class DZM_Texts : Managed
{
	string title;
	string wait;
	string waitPlayers;
	string start;
	string end;
	string winner;
	string teamWin;
	string noWinner;
	string killed;
	string killedBy;
	string died;
	string back;
	string timeLeft;
	string outMsg;
	string level;
	string hill;
	string protect;
	string team1;
	string team2;
	string yourTeam;
	string safeTitle;
	string safeIn;
	string safeOut;
	string next;
}

class DZM_Place : Managed
{
	string name;
	float cx;
	float cz;
	float r;
	ref array<ref DZM_Point> spawns;
	bool hasLobby;
	float lx;
	float lz;
	float hx;
	float hz;
	float hr;
}

class DZM_ArenaConfig : Managed
{
	bool enabled;
	string mode;
	float cx;
	float cz;
	float r;
	ref array<ref DZM_Point> spawns;
	bool hasLobby;
	float lx;
	float lz;
	float hx;
	float hz;
	float hr;
	int roundSec;
	int waitSec;
	int fragLimit;
	int hillPoints;
	bool instant;
	int protectSec;
	bool boundary;
	bool friendlyFire;
	ref array<string> gunGame;
	ref array<string> armbands;
	ref array<ref DZM_Place> places;
	string rotate;
	int perPlace;
	ref DZM_Texts texts;
}

class DZM_SafeZone : Managed
{
	string name;
	float x;
	float z;
	float r;
	bool noDamage;
}

class DZM_SafeConfig : Managed
{
	int spawnProtect;
	bool notify;
	ref array<ref DZM_SafeZone> zones;
	ref DZM_Texts texts;
}

class DZM_ArenaPlayer : Managed
{
	string id;
	string name;
	int team;
	int kills;
	int deaths;
	int points;
	int level;
	bool eliminated;
	bool online;
}

class DZM_ArenaState : Managed
{
	string mode;
	int round;
	string phase;
	int timeLeft;
	int team1;
	int team2;
	string place;
	string updated;
	ref array<ref DZM_ArenaPlayer> players;
}

class DZM_Arena
{
	static const string DIR = "$profile:DZM";
	static ref DZM_ArenaConfig s_Cfg;
	static ref DZM_Texts s_NoTexts;
	static ref map<string, ref DZM_ArenaPlayer> s_Players;
	static ref DZM_ArenaState s_State;
	static string s_Phase;
	static float s_PhaseEnd;
	static int s_Round;
	static int s_Team1;
	static int s_Team2;
	static float s_NextSave;
	static int s_Said;
	static string s_HillHolder;
	static int s_Place;
	static int s_NextPlace;
	static int s_PlaceRounds;

	static bool Active()
	{
		if (!s_Cfg)
			return false;
		return s_Cfg.enabled;
	}

	static float Now()
	{
		return GetGame().GetTickTime();
	}

	static DZM_Texts Txt()
	{
		if (s_Cfg && s_Cfg.texts)
			return s_Cfg.texts;
		if (!s_NoTexts)
			s_NoTexts = new DZM_Texts();
		return s_NoTexts;
	}

	static void Init()
	{
		MakeDirectory(DIR);
		s_Players = new map<string, ref DZM_ArenaPlayer>();
		s_Phase = "wait";
		s_Round = 0;
		s_Said = -1;
		s_HillHolder = "";
		s_Place = 0;
		s_NextPlace = 0;
		s_PlaceRounds = 0;
		Load();
		ApplyPlace();
		if (!Active())
			return;
		s_PhaseEnd = Now() + Math.Max(s_Cfg.waitSec, 30);
		Log("server\t" + s_Cfg.mode);
	}

	static void Load()
	{
		DZM_ArenaConfig cfg;
		string err;
		if (!JsonFileLoader<DZM_ArenaConfig>.LoadFile(DIR + "/arena.json", cfg, err))
			return;
		if (!cfg)
			return;
		if (!cfg.spawns)
			cfg.spawns = new array<ref DZM_Point>();
		if (!cfg.gunGame)
			cfg.gunGame = new array<string>();
		if (!cfg.armbands)
			cfg.armbands = new array<string>();
		if (!cfg.places)
			cfg.places = new array<ref DZM_Place>();
		if (!cfg.texts)
			cfg.texts = new DZM_Texts();
		if (cfg.r < 10)
			cfg.r = 10;
		s_Cfg = cfg;
	}

	// ---- the rotation

	// The current arena's circle, spawn points, waiting place and hill
	// become the ones the rules use.
	static void ApplyPlace()
	{
		if (!s_Cfg || !s_Cfg.places || s_Cfg.places.Count() == 0)
			return;
		if (s_Place < 0 || s_Place >= s_Cfg.places.Count())
			s_Place = 0;
		DZM_Place pl = s_Cfg.places.Get(s_Place);
		if (!pl)
			return;
		s_Cfg.cx = pl.cx;
		s_Cfg.cz = pl.cz;
		s_Cfg.r = pl.r;
		if (s_Cfg.r < 10)
			s_Cfg.r = 10;
		if (pl.spawns)
			s_Cfg.spawns = pl.spawns;
		else
			s_Cfg.spawns = new array<ref DZM_Point>();
		s_Cfg.hasLobby = pl.hasLobby;
		s_Cfg.lx = pl.lx;
		s_Cfg.lz = pl.lz;
		s_Cfg.hx = pl.hx;
		s_Cfg.hz = pl.hz;
		s_Cfg.hr = pl.hr;
	}

	static string PlaceName()
	{
		if (!s_Cfg || !s_Cfg.places || s_Place < 0 || s_Place >= s_Cfg.places.Count())
			return "";
		DZM_Place cur = s_Cfg.places.Get(s_Place);
		if (!cur)
			return "";
		return cur.name;
	}

	// The arena after this one: the next in order, or another at random.
	static int NextPlace()
	{
		if (!s_Cfg || !s_Cfg.places)
			return 0;
		int n = s_Cfg.places.Count();
		if (n <= 1)
			return 0;
		if (s_Cfg.rotate == "random")
		{
			int pick = Math.RandomInt(0, n - 1);
			if (pick >= s_Place)
				pick++;
			return pick;
		}
		return (s_Place + 1) % n;
	}

	// ---- players

	static DZM_ArenaPlayer Get(PlayerBase p)
	{
		if (!p || !s_Players)
			return null;
		PlayerIdentity ident = p.GetIdentity();
		if (!ident)
			return null;
		return s_Players.Get(ident.GetId());
	}

	static DZM_ArenaPlayer JoinIdent(PlayerIdentity ident)
	{
		if (!ident || !s_Players)
			return null;
		string uid = ident.GetId();
		DZM_ArenaPlayer ap = s_Players.Get(uid);
		if (!ap)
		{
			ap = new DZM_ArenaPlayer();
			ap.id = uid;
			ap.team = PickTeam();
			ap.name = ident.GetName();
			s_Players.Set(uid, ap);
			Log("join\t" + Clean(uid) + "\t" + Clean(ap.name) + "\t" + ap.team.ToString());
			if (ap.team > 0)
				TellId(ident, Fill(Txt().yourTeam, "{team}", TeamName(ap.team)));
			if (s_Cfg.mode == "lms" && s_Phase == "round")
				ap.eliminated = true;
		}
		ap.name = ident.GetName();
		ap.online = true;
		return ap;
	}

	static int PickTeam()
	{
		if (!s_Cfg || s_Cfg.mode != "tdm")
			return 0;
		int n1 = 0;
		int n2 = 0;
		foreach (string tk, DZM_ArenaPlayer tp : s_Players)
		{
			if (!tp.online)
				continue;
			if (tp.team == 1)
				n1++;
			else if (tp.team == 2)
				n2++;
		}
		if (n2 < n1)
			return 2;
		return 1;
	}

	static string TeamName(int team)
	{
		if (team == 1)
			return Txt().team1;
		if (team == 2)
			return Txt().team2;
		return "";
	}

	static void OnLeave(string uid)
	{
		if (!Active() || !s_Players)
			return;
		DZM_ArenaPlayer lp = s_Players.Get(uid);
		if (!lp)
			return;
		lp.online = false;
		Log("leave\t" + Clean(uid) + "\t" + Clean(lp.name));
	}

	// ---- places

	// The spawn point farthest from the other players (a little at random),
	// of the player's team in team deathmatch; a random place in the circle
	// when there are no points.
	static vector SpawnPos(PlayerBase self, int team)
	{
		array<Man> men = new array<Man>();
		GetGame().GetPlayers(men);
		vector best = Vector(s_Cfg.cx, 0, s_Cfg.cz);
		float bestScore = -1;
		int count = s_Cfg.spawns.Count();
		for (int i = 0; i < count; i++)
		{
			DZM_Point pt = s_Cfg.spawns.Get(i);
			if (team != 0 && pt.team != 0 && pt.team != team)
				continue;
			float nearest = 100000;
			for (int j = 0; j < men.Count(); j++)
			{
				Man other = men.Get(j);
				if (!other || other == self || !other.IsAlive())
					continue;
				vector op = other.GetPosition();
				float dx = op[0] - pt.x;
				float dz = op[2] - pt.z;
				float dist = Math.Sqrt(dx * dx + dz * dz);
				if (dist < nearest)
					nearest = dist;
			}
			float score = nearest + Math.RandomFloat(0, 20);
			if (score > bestScore)
			{
				bestScore = score;
				best = Vector(pt.x, 0, pt.z);
			}
		}
		if (bestScore < 0)
		{
			float ang = Math.RandomFloat(0, Math.PI2);
			float rad = Math.RandomFloat(0, s_Cfg.r * 0.6);
			best = Vector(s_Cfg.cx + Math.Cos(ang) * rad, 0, s_Cfg.cz + Math.Sin(ang) * rad);
		}
		best[1] = GetGame().SurfaceY(best[0], best[2]);
		return best;
	}

	// Where the eliminated wait (last man standing): the lobby, or just
	// outside the circle.
	static vector LobbyPos()
	{
		vector lp = Vector(s_Cfg.cx + s_Cfg.r + 30, 0, s_Cfg.cz);
		if (s_Cfg.hasLobby)
			lp = Vector(s_Cfg.lx, 0, s_Cfg.lz);
		lp[1] = GetGame().SurfaceY(lp[0], lp[2]);
		return lp;
	}

	// Where a new character appears.
	static vector NewSpawnPos(PlayerIdentity ident, vector fallback)
	{
		if (!Active())
			return fallback;
		DZM_ArenaPlayer ap = JoinIdent(ident);
		if (!ap)
			return fallback;
		if (ap.eliminated)
			return LobbyPos();
		return SpawnPos(null, ap.team);
	}

	// ---- spawning

	// A new character, made with the server's spawn gear.
	static void OnSpawned(PlayerBase p)
	{
		if (!Active() || !p)
			return;
		DZM_ArenaPlayer ap = JoinIdent(p.GetIdentity());
		if (!ap)
			return;
		if (ap.eliminated)
		{
			p.DZM_Hold();
			return;
		}
		p.DZM_Protect(s_Cfg.protectSec);
		Outfit(p, ap);
	}

	// A character from the database: into the arena.
	static void OnReady(PlayerBase p)
	{
		if (!Active() || !p)
			return;
		DZM_ArenaPlayer ap = JoinIdent(p.GetIdentity());
		if (!ap)
			return;
		if (ap.eliminated)
		{
			p.SetPosition(LobbyPos());
			p.DZM_Hold();
			return;
		}
		p.SetPosition(SpawnPos(p, ap.team));
		p.DZM_Heal();
		p.DZM_Resupply();
		p.DZM_Protect(s_Cfg.protectSec);
		Outfit(p, ap);
	}

	// The team's armband; the gun game's weapon instead of any other.
	static void Outfit(PlayerBase p, DZM_ArenaPlayer ap)
	{
		if (s_Cfg.mode == "tdm" && ap.team > 0 && s_Cfg.armbands.Count() >= ap.team)
			p.m_DZM_BandAt = Now() + 0.5;
		if (s_Cfg.mode == "gungame" && s_Cfg.gunGame.Count() > 0)
		{
			StripGuns(p);
			p.m_DZM_GunAt = Now() + 0.5;
			p.m_DZM_GunTries = 0;
		}
	}

	static void StripGuns(PlayerBase p)
	{
		array<EntityAI> items = new array<EntityAI>();
		p.GetInventory().EnumerateInventory(InventoryTraversalType.PREORDER, items);
		foreach (EntityAI it : items)
		{
			if (!it || it == p || it.IsSetForDeletion())
				continue;
			if (it.IsInherited(Weapon_Base) || it.IsInherited(Magazine))
				it.DeleteSafe();
		}
	}

	// The weapon of the player's gun game level, in the hands (once they are
	// free) with a loaded magazine and two more.
	static void GiveGun(PlayerBase p)
	{
		DZM_ArenaPlayer ap = Get(p);
		if (!ap || s_Cfg.gunGame.Count() == 0)
		{
			p.m_DZM_GunAt = 0;
			return;
		}
		EntityAI held = p.GetEntityInHands();
		if (held && p.m_DZM_GunTries < 6)
		{
			if (!held.IsSetForDeletion())
				held.DeleteSafe();
			p.m_DZM_GunTries++;
			p.m_DZM_GunAt = Now() + 0.5;
			return;
		}
		p.m_DZM_GunAt = 0;
		int lvl = ap.level;
		if (lvl >= s_Cfg.gunGame.Count())
			lvl = s_Cfg.gunGame.Count() - 1;
		string cls = s_Cfg.gunGame.Get(lvl);
		EntityAI gun = null;
		if (!held)
			gun = p.GetHumanInventory().CreateInHands(cls);
		if (!gun)
			gun = p.GetInventory().CreateInInventory(cls);
		string shownName = cls;
		Weapon_Base wb = Weapon_Base.Cast(gun);
		if (wb)
		{
			shownName = wb.GetDisplayName();
			wb.SpawnAmmo("", WeaponWithAmmoFlags.CHAMBER);
			Magazine mag = wb.GetMagazine(wb.GetCurrentMuzzle());
			if (mag)
			{
				p.GetInventory().CreateInInventory(mag.GetType());
				p.GetInventory().CreateInInventory(mag.GetType());
			}
		}
		int shownLevel = lvl + 1;
		Tell(p, Fill(Fill(Txt().level, "{n}", shownLevel.ToString()), "{weapon}", shownName));
	}

	static void GiveBand(PlayerBase p)
	{
		p.m_DZM_BandAt = 0;
		DZM_ArenaPlayer ap = Get(p);
		if (!ap || ap.team < 1 || s_Cfg.armbands.Count() < ap.team)
			return;
		string want = s_Cfg.armbands.Get(ap.team - 1);
		EntityAI band = p.FindAttachmentBySlotName("Armband");
		if (band)
		{
			if (band.GetType() == want)
				return;
			if (!band.IsSetForDeletion())
				band.DeleteSafe();
			p.m_DZM_BandAt = Now() + 1;
			return;
		}
		p.GetInventory().CreateAttachment(want);
	}

	// Back at a spawn point after a cancelled lethal hit.
	static void Respawn(PlayerBase p, DZM_ArenaPlayer ap)
	{
		p.SetPosition(SpawnPos(p, ap.team));
		p.DZM_Heal();
		p.DZM_Resupply();
		p.DZM_Protect(s_Cfg.protectSec);
	}

	// ---- damage and deaths

	// Whether a hit on a player in the arena is applied. Outside a round
	// nobody is hurt; the eliminated neither take nor deal damage; team mates
	// do not hurt each other unless friendly fire is on. With instant respawn
	// a lethal hit is cancelled and becomes a death.
	static bool OnHit(PlayerBase victim, PlayerBase attacker, TotalDamageResult dr, string dmgZone, string ammo)
	{
		if (!Active())
			return true;
		DZM_ArenaPlayer v = Get(victim);
		if (!v)
			return true;
		if (s_Phase != "round" || v.eliminated)
			return false;
		if (attacker && attacker != victim)
		{
			DZM_ArenaPlayer a = Get(attacker);
			if (a && a.eliminated)
				return false;
			if (a && s_Cfg.mode == "tdm" && !s_Cfg.friendlyFire && a.team == v.team)
				return false;
			victim.m_DZM_LastAttacker = attacker;
			victim.m_DZM_LastHitAt = Now();
		}
		if (!s_Cfg.instant)
			return true;
		if (!IsLethal(victim, dr))
			return true;
		bool head = false;
		if (dmgZone == "Head" || dmgZone == "Brain")
			head = true;
		Died(victim, attacker, ammo, head);
		return false;
	}

	// The player's damage zones (characters_data config): global health 100,
	// the head dies below 10 % of its 33, any damage to the brain is fatal,
	// and blood below the fatal level kills.
	static bool IsLethal(PlayerBase p, TotalDamageResult dr)
	{
		if (!dr)
			return false;
		if (p.GetHealth("", "Health") - dr.GetDamage("", "Health") <= 1)
			return true;
		if (dr.GetDamage("Brain", "Health") > 0)
			return true;
		float hd = dr.GetDamage("Head", "Health");
		if (hd > 0 && p.GetHealth("Head", "Health") - hd <= p.GetMaxHealth("Head", "Health") * 0.1)
			return true;
		float bl = dr.GetDamage("", "Blood");
		if (bl > 0 && p.GetHealth("", "Blood") - bl < PlayerConstants.BLOOD_THRESHOLD_FATAL)
			return true;
		return false;
	}

	static void Died(PlayerBase victim, PlayerBase killer, string ammo, bool head)
	{
		DZM_ArenaPlayer v = Get(victim);
		if (!v)
			return;
		Score(victim, killer, ammo, head);
		AfterDeath(victim, v, true);
	}

	// A real death (instant respawn off, or a death it did not foresee).
	static void OnKilled(PlayerBase victim, Object killer)
	{
		if (!Active() || s_Phase != "round")
			return;
		DZM_ArenaPlayer v = Get(victim);
		if (!v || v.eliminated)
			return;
		PlayerBase kp = null;
		EntityAI ke = EntityAI.Cast(killer);
		if (ke)
			kp = PlayerBase.Cast(ke.GetHierarchyRootPlayer());
		Score(victim, kp, "", false);
		AfterDeath(victim, v, false);
	}

	// The kill (to the last attacker of the last 15 s when the death has no
	// killer: bleeding, a fall), the scores, the gun game's next weapon.
	static void Score(PlayerBase victim, PlayerBase killer, string weapon, bool head)
	{
		DZM_ArenaPlayer v = Get(victim);
		if (!v)
			return;
		PlayerBase k = killer;
		if ((!k || k == victim) && victim.m_DZM_LastAttacker && Now() - victim.m_DZM_LastHitAt < 15)
			k = victim.m_DZM_LastAttacker;
		victim.m_DZM_LastAttacker = null;
		v.deaths++;
		DZM_ArenaPlayer ka = null;
		if (k && k != victim)
			ka = Get(k);
		if (!ka)
		{
			Tell(victim, Txt().died);
			Log("death\t" + s_Round.ToString() + "\t" + Clean(v.id) + "\t" + Clean(v.name) + "\t" + Clean(weapon));
			return;
		}
		ka.kills++;
		string wpn = weapon;
		EntityAI inHands = k.GetEntityInHands();
		if (inHands)
			wpn = inHands.GetType();
		int dist = Math.Round(vector.Distance(victim.GetPosition(), k.GetPosition()));
		if (s_Cfg.mode == "tdm")
		{
			if (ka.team == 1)
				s_Team1++;
			else if (ka.team == 2)
				s_Team2++;
		}
		if (s_Cfg.mode == "gungame")
		{
			ka.level++;
			if (ka.level < s_Cfg.gunGame.Count())
			{
				k.m_DZM_GunAt = Now() + 0.3;
				k.m_DZM_GunTries = 0;
			}
		}
		Tell(k, Fill(Txt().killed, "{name}", v.name));
		Tell(victim, Fill(Txt().killedBy, "{name}", ka.name));
		string flag = "0";
		if (head)
			flag = "1";
		// Built in short steps: the script compiler refuses one long chain
		// of "+" ("Formula too complex").
		string kl = "kill\t" + s_Round.ToString() + "\t" + Clean(ka.id);
		kl = kl + "\t" + Clean(ka.name) + "\t" + Clean(v.id);
		kl = kl + "\t" + Clean(v.name) + "\t" + Clean(wpn);
		kl = kl + "\t" + dist.ToString() + "\t" + flag;
		Log(kl);
	}

	// After a death: out until the next round (last man standing) or back at
	// a spawn point; a limit reached ends the round.
	static void AfterDeath(PlayerBase victim, DZM_ArenaPlayer v, bool instant)
	{
		if (s_Cfg.mode == "lms")
		{
			v.eliminated = true;
			Tell(victim, Txt().outMsg);
			if (instant)
			{
				victim.SetPosition(LobbyPos());
				victim.DZM_Heal();
				victim.DZM_Hold();
			}
		}
		else if (instant)
		{
			Respawn(victim, v);
		}
		CheckEnd();
	}

	// ---- rounds

	static int RoundScore(DZM_ArenaPlayer ap)
	{
		if (s_Cfg.mode == "koth")
			return ap.points;
		if (s_Cfg.mode == "gungame")
			return ap.level;
		return ap.kills;
	}

	static void CheckEnd()
	{
		if (s_Phase != "round")
			return;
		if (s_Cfg.mode == "tdm")
		{
			if (s_Cfg.fragLimit > 0 && (s_Team1 >= s_Cfg.fragLimit || s_Team2 >= s_Cfg.fragLimit))
				EndRound();
			return;
		}
		if (s_Cfg.mode == "lms")
		{
			int alive = 0;
			foreach (string ck, DZM_ArenaPlayer cp : s_Players)
			{
				if (cp.online && !cp.eliminated)
					alive++;
			}
			if (alive <= 1)
				EndRound();
			return;
		}
		foreach (string gk, DZM_ArenaPlayer gp : s_Players)
		{
			if (s_Cfg.mode == "gungame" && gp.level >= s_Cfg.gunGame.Count())
			{
				EndRound();
				return;
			}
			if (s_Cfg.mode == "ffa" && s_Cfg.fragLimit > 0 && gp.kills >= s_Cfg.fragLimit)
			{
				EndRound();
				return;
			}
			if (s_Cfg.mode == "koth" && s_Cfg.hillPoints > 0 && gp.points >= s_Cfg.hillPoints)
			{
				EndRound();
				return;
			}
		}
	}

	static void StartRound()
	{
		Load();
		if (!Active())
			return;
		// The arena chosen when the last round ended (kept across Load).
		s_Place = s_NextPlace;
		ApplyPlace();
		array<Man> men = new array<Man>();
		GetGame().GetPlayers(men);
		if (s_Cfg.mode == "lms" && men.Count() < 2)
		{
			s_PhaseEnd = Now() + 15;
			TellAll(Txt().waitPlayers);
			return;
		}
		s_Round++;
		s_Team1 = 0;
		s_Team2 = 0;
		s_HillHolder = "";
		foreach (string rk, DZM_ArenaPlayer rp : s_Players)
		{
			rp.kills = 0;
			rp.deaths = 0;
			rp.points = 0;
			rp.level = 0;
			rp.eliminated = false;
			if (s_Cfg.mode != "tdm")
				rp.team = 0;
		}
		s_Phase = "round";
		s_PhaseEnd = 0;
		if (s_Cfg.roundSec > 0)
			s_PhaseEnd = Now() + s_Cfg.roundSec;
		s_Said = -1;
		for (int i = 0; i < men.Count(); i++)
		{
			PlayerBase p = PlayerBase.Cast(men.Get(i));
			if (!p || !p.IsAlive())
				continue;
			DZM_ArenaPlayer ap = JoinIdent(p.GetIdentity());
			if (!ap)
				continue;
			if (s_Cfg.mode == "tdm" && ap.team == 0)
				ap.team = PickTeam();
			p.DZM_Release();
			p.SetPosition(SpawnPos(p, ap.team));
			p.DZM_Heal();
			p.DZM_Resupply();
			p.DZM_Protect(s_Cfg.protectSec);
			Outfit(p, ap);
		}
		Log("round_start\t" + s_Round.ToString() + "\t" + s_Cfg.mode + "\t" + Clean(PlaceName()));
		string startMsg = Fill(Txt().start, "{n}", s_Round.ToString());
		if (s_Cfg.places.Count() > 1 && PlaceName() != "")
			startMsg = startMsg + " - " + PlaceName();
		TellAll(startMsg);
		SaveState();
	}

	static void EndRound()
	{
		if (s_Phase != "round")
			return;
		string winId = "";
		string winName = "";
		int winScore = -1;
		int winTeam = 0;
		if (s_Cfg.mode == "tdm")
		{
			if (s_Team1 > s_Team2)
			{
				winTeam = 1;
				winScore = s_Team1;
			}
			else if (s_Team2 > s_Team1)
			{
				winTeam = 2;
				winScore = s_Team2;
			}
		}
		else
		{
			foreach (string ek, DZM_ArenaPlayer ep : s_Players)
			{
				if (s_Cfg.mode == "lms" && ep.eliminated)
					continue;
				int sc = RoundScore(ep);
				if (sc > winScore)
				{
					winScore = sc;
					winId = ep.id;
					winName = ep.name;
				}
			}
		}
		string result = Txt().noWinner;
		if (winTeam > 0)
			result = Fill(Fill(Txt().teamWin, "{team}", TeamName(winTeam)), "{score}", winScore.ToString());
		else if (winName != "")
			result = Fill(Fill(Txt().winner, "{name}", winName), "{score}", winScore.ToString());
		TellAll(Fill(Txt().end, "{n}", s_Round.ToString()) + " " + result);
		// Built in short steps: the script compiler refuses one long chain
		// of "+" ("Formula too complex").
		string el = "round_end\t" + s_Round.ToString() + "\t" + s_Cfg.mode;
		el = el + "\t" + Clean(winId) + "\t" + Clean(winName);
		el = el + "\t" + winScore.ToString() + "\t" + winTeam.ToString();
		el = el + "\t" + s_Team1.ToString() + "\t" + s_Team2.ToString();
		el = el + "\t" + Clean(PlaceName());
		Log(el);
		// After its rounds on this arena, the next one: said now, used when
		// the next round starts.
		s_PlaceRounds++;
		int per = s_Cfg.perPlace;
		if (per < 1)
			per = 1;
		if (s_Cfg.places.Count() > 1 && s_PlaceRounds >= per)
		{
			s_PlaceRounds = 0;
			s_NextPlace = NextPlace();
			DZM_Place np = s_Cfg.places.Get(s_NextPlace);
			if (np && np.name != "")
				TellAll(Fill(Txt().next, "{name}", np.name));
		}
		s_Phase = "wait";
		s_PhaseEnd = Now() + s_Cfg.waitSec;
		s_Said = -1;
		SaveState();
	}

	// Every second: who is here, the pending weapon or armband, the
	// boundary, the hill, the clock.
	static void Tick()
	{
		if (!Active() || !s_Players)
			return;
		float now = Now();
		array<Man> men = new array<Man>();
		GetGame().GetPlayers(men);
		foreach (string ok, DZM_ArenaPlayer op : s_Players)
		{
			op.online = false;
		}
		int holders = 0;
		DZM_ArenaPlayer holder = null;
		for (int i = 0; i < men.Count(); i++)
		{
			PlayerBase p = PlayerBase.Cast(men.Get(i));
			if (!p || !p.IsAlive())
				continue;
			DZM_ArenaPlayer ap = JoinIdent(p.GetIdentity());
			if (!ap)
				continue;
			if (s_Phase == "wait")
				p.DZM_Protect(2);
			if (p.m_DZM_GunAt > 0 && now >= p.m_DZM_GunAt)
				GiveGun(p);
			if (p.m_DZM_BandAt > 0 && now >= p.m_DZM_BandAt)
				GiveBand(p);
			if (ap.eliminated)
				continue;
			// Bleeding out has no hit to cancel: it is a death too.
			if (s_Phase == "round" && s_Cfg.instant && (p.GetHealth("", "Blood") < PlayerConstants.BLOOD_THRESHOLD_FATAL + 250 || p.GetHealth("", "Health") < 5))
			{
				Died(p, null, "", false);
				continue;
			}
			vector pos = p.GetPosition();
			float dx = pos[0] - s_Cfg.cx;
			float dz = pos[2] - s_Cfg.cz;
			if (s_Cfg.boundary && dx * dx + dz * dz > s_Cfg.r * s_Cfg.r)
			{
				if (p.m_DZM_OutSince <= 0)
				{
					p.m_DZM_OutSince = now;
					Tell(p, Txt().back);
				}
				else if (now - p.m_DZM_OutSince >= 6)
				{
					p.m_DZM_OutSince = 0;
					p.SetPosition(SpawnPos(p, ap.team));
				}
			}
			else
			{
				p.m_DZM_OutSince = 0;
			}
			if (s_Phase == "round" && s_Cfg.mode == "koth")
			{
				float hx = pos[0] - s_Cfg.hx;
				float hz = pos[2] - s_Cfg.hz;
				if (hx * hx + hz * hz <= s_Cfg.hr * s_Cfg.hr)
				{
					holders++;
					holder = ap;
				}
			}
		}
		if (s_Phase == "wait")
		{
			int left = Math.Round(s_PhaseEnd - now);
			if (left < 0)
				left = 0;
			if (s_Said == -1 || (left != s_Said && (left == 10 || left == 5)))
			{
				s_Said = left;
				int next = s_Round + 1;
				TellAll(Fill(Fill(Txt().wait, "{n}", next.ToString()), "{s}", left.ToString()));
			}
			if (now >= s_PhaseEnd)
				StartRound();
		}
		else if (s_Phase == "round")
		{
			if (s_Cfg.mode == "koth" && holders == 1 && holder)
			{
				holder.points++;
				if (s_HillHolder != holder.id)
				{
					s_HillHolder = holder.id;
					TellAll(Fill(Txt().hill, "{name}", holder.name));
				}
			}
			if (s_Cfg.mode == "koth" || s_Cfg.mode == "lms")
				CheckEnd();
			if (s_Phase == "round" && s_PhaseEnd > 0)
			{
				int remain = Math.Round(s_PhaseEnd - now);
				if (remain != s_Said && (remain == 60 || remain == 10))
				{
					s_Said = remain;
					TellAll(Fill(Txt().timeLeft, "{s}", remain.ToString()));
				}
				if (now >= s_PhaseEnd)
					EndRound();
			}
		}
		if (now >= s_NextSave)
		{
			s_NextSave = now + 2;
			SaveState();
		}
	}

	// ---- for the panel

	static void SaveState()
	{
		if (!s_Cfg || !s_Players)
			return;
		if (!s_State)
			s_State = new DZM_ArenaState();
		s_State.mode = s_Cfg.mode;
		s_State.round = s_Round;
		s_State.phase = s_Phase;
		s_State.timeLeft = 0;
		if (s_PhaseEnd > 0)
			s_State.timeLeft = Math.Round(Math.Max(0, s_PhaseEnd - Now()));
		s_State.team1 = s_Team1;
		s_State.team2 = s_Team2;
		s_State.place = PlaceName();
		s_State.updated = Stamp();
		s_State.players = new array<ref DZM_ArenaPlayer>();
		foreach (string sk, DZM_ArenaPlayer sp : s_Players)
		{
			s_State.players.Insert(sp);
		}
		string err;
		JsonFileLoader<DZM_ArenaState>.SaveFile(DIR + "/arena_state.json", s_State, err);
	}

	static void Log(string line)
	{
		FileHandle fh = OpenFile(DIR + "/arena_events.log", FileMode.APPEND);
		if (fh == 0)
			return;
		FPrintln(fh, Stamp() + "\t" + line);
		CloseFile(fh);
	}

	// ---- text

	static void Tell(PlayerBase p, string text)
	{
		if (p)
			TellId(p.GetIdentity(), text);
	}

	static void TellId(PlayerIdentity ident, string text)
	{
		if (!ident || text == "")
			return;
		NotificationSystem.SendNotificationToPlayerIdentityExtended(ident, 4, Txt().title, text, "");
	}

	static void TellAll(string text)
	{
		if (text == "")
			return;
		NotificationSystem.SendNotificationToPlayerIdentityExtended(null, 6, Txt().title, text, "");
	}

	static string Fill(string tpl, string key, string val)
	{
		string filled = tpl;
		filled.Replace(key, val);
		return filled;
	}

	// A name or a class for one field of the log: no tab, no line break
	// (only the escapes the vanilla scripts use themselves).
	static string Clean(string v)
	{
		string cleaned = v;
		cleaned.Replace("\t", " ");
		cleaned.Replace("\n", " ");
		return cleaned;
	}

	static string Two(int v)
	{
		if (v < 10)
			return "0" + v.ToString();
		return v.ToString();
	}

	static string Stamp()
	{
		int yy;
		int mm;
		int dd;
		int hh;
		int mi;
		int ss;
		GetYearMonthDay(yy, mm, dd);
		GetHourMinuteSecond(hh, mi, ss);
		string date = yy.ToString() + "-" + Two(mm) + "-" + Two(dd);
		return date + " " + Two(hh) + ":" + Two(mi) + ":" + Two(ss);
	}
}

class DZM_Safe
{
	static ref DZM_SafeConfig s_Cfg;
	static float s_NextLoad;

	static void Load()
	{
		DZM_SafeConfig cfg;
		string err;
		if (!JsonFileLoader<DZM_SafeConfig>.LoadFile(DZM_Arena.DIR + "/safezones.json", cfg, err))
			return;
		if (!cfg)
			return;
		if (!cfg.zones)
			cfg.zones = new array<ref DZM_SafeZone>();
		if (!cfg.texts)
			cfg.texts = new DZM_Texts();
		s_Cfg = cfg;
	}

	static DZM_SafeZone ZoneAt(vector pos)
	{
		if (!s_Cfg)
			return null;
		foreach (DZM_SafeZone z : s_Cfg.zones)
		{
			float dx = pos[0] - z.x;
			float dz = pos[2] - z.z;
			if (dx * dx + dz * dz <= z.r * z.r)
				return z;
		}
		return null;
	}

	// Whether a hit on a player is cancelled: in a zone no player hurts
	// another (a "no damage" zone stops every kind of damage), and nobody
	// shoots out of one.
	static bool Blocks(PlayerBase victim, PlayerBase attacker)
	{
		if (!s_Cfg || s_Cfg.zones.Count() == 0)
			return false;
		DZM_SafeZone vz = ZoneAt(victim.GetPosition());
		if (vz && vz.noDamage)
			return true;
		if (!attacker || attacker == victim)
			return false;
		if (vz)
			return true;
		if (ZoneAt(attacker.GetPosition()))
			return true;
		return false;
	}

	static void Tell(PlayerBase p, string text)
	{
		if (!p || !s_Cfg || text == "")
			return;
		PlayerIdentity ident = p.GetIdentity();
		if (!ident)
			return;
		NotificationSystem.SendNotificationToPlayerIdentityExtended(ident, 4, s_Cfg.texts.safeTitle, text, "");
	}

	static void Tick()
	{
		float now = GetGame().GetTickTime();
		if (now >= s_NextLoad)
		{
			s_NextLoad = now + 60;
			Load();
		}
		if (!s_Cfg || !s_Cfg.notify || s_Cfg.zones.Count() == 0)
			return;
		array<Man> men = new array<Man>();
		GetGame().GetPlayers(men);
		foreach (Man m : men)
		{
			PlayerBase p = PlayerBase.Cast(m);
			if (!p || !p.IsAlive())
				continue;
			DZM_SafeZone z = ZoneAt(p.GetPosition());
			if (z && !p.m_DZM_InSafe)
			{
				p.m_DZM_InSafe = true;
				Tell(p, DZM_Arena.Fill(s_Cfg.texts.safeIn, "{name}", z.name));
			}
			else if (!z && p.m_DZM_InSafe)
			{
				p.m_DZM_InSafe = false;
				Tell(p, s_Cfg.texts.safeOut);
			}
		}
	}

	static void OnFreshSpawn(PlayerBase p)
	{
		if (!s_Cfg || !p || s_Cfg.spawnProtect <= 0)
			return;
		p.DZM_Protect(s_Cfg.spawnProtect);
		Tell(p, DZM_Arena.Fill(s_Cfg.texts.protect, "{s}", s_Cfg.spawnProtect.ToString()));
	}
}

modded class PlayerBase
{
	float m_DZM_ProtectUntil;
	bool m_DZM_Held;
	float m_DZM_LastHitAt;
	float m_DZM_GunAt;
	int m_DZM_GunTries;
	float m_DZM_BandAt;
	float m_DZM_OutSince;
	bool m_DZM_InSafe;
	PlayerBase m_DZM_LastAttacker;

	void DZM_Protect(float seconds)
	{
		if (seconds <= 0)
			return;
		float until = GetGame().GetTickTime() + seconds;
		if (until > m_DZM_ProtectUntil)
			m_DZM_ProtectUntil = until;
	}

	// Protected until released (waiting out a round).
	void DZM_Hold()
	{
		m_DZM_Held = true;
		m_DZM_ProtectUntil = GetGame().GetTickTime() + 1000000;
	}

	void DZM_Release()
	{
		if (!m_DZM_Held)
			return;
		m_DZM_Held = false;
		m_DZM_ProtectUntil = 0;
	}

	bool DZM_Protected()
	{
		return GetGame().GetTickTime() < m_DZM_ProtectUntil;
	}

	// A shot ends the protection after a spawn.
	void DZM_EndProtection()
	{
		if (!m_DZM_Held)
			m_DZM_ProtectUntil = 0;
	}

	void DZM_Heal()
	{
		DamageSystem.ResetAllZones(this);
		if (GetBleedingManagerServer())
			GetBleedingManagerServer().RemoveAllSources();
		if (GetBrokenLegs() != eBrokenLegs.NO_BROKEN_LEGS)
			SetBrokenLegs(eBrokenLegs.NO_BROKEN_LEGS);
		if (GetStaminaHandler())
			GetStaminaHandler().SetStamina(GameConstants.STAMINA_MAX);
		if (IsUnconscious())
			DayZPlayerSyncJunctures.SendPlayerUnconsciousness(this, false);
		if (GetStatWater())
			GetStatWater().Set(GetStatWater().GetMax());
		if (GetStatEnergy())
			GetStatEnergy().Set(GetStatEnergy().GetMax());
	}

	// Full magazines (not loose rounds) and repaired gear.
	void DZM_Resupply()
	{
		array<EntityAI> items = new array<EntityAI>();
		GetInventory().EnumerateInventory(InventoryTraversalType.PREORDER, items);
		foreach (EntityAI it : items)
		{
			Magazine mag = Magazine.Cast(it);
			if (mag && !mag.IsInherited(Ammunition_Base))
				mag.ServerSetAmmoCount(mag.GetAmmoMax());
		}
		FixAllInventoryItems();
	}

	override bool EEOnDamageCalculated(TotalDamageResult damageResult, int damageType, EntityAI source, int component, string dmgZone, string ammo, vector modelPos, float speedCoef)
	{
		if (!super.EEOnDamageCalculated(damageResult, damageType, source, component, dmgZone, ammo, modelPos, speedCoef))
			return false;
		if (!GetGame().IsServer())
			return true;
		if (DZM_Protected())
			return false;
		PlayerBase attacker = null;
		if (source)
			attacker = PlayerBase.Cast(source.GetHierarchyRootPlayer());
		if (DZM_Safe.Blocks(this, attacker))
			return false;
		return DZM_Arena.OnHit(this, attacker, damageResult, dmgZone, ammo);
	}

	override void EEKilled(Object killer)
	{
		super.EEKilled(killer);
		if (GetGame().IsServer())
			DZM_Arena.OnKilled(this, killer);
	}
}

modded class Weapon_Base
{
	override void EEFired(int muzzleType, int mode, string ammoType)
	{
		super.EEFired(muzzleType, mode, ammoType);
		if (!GetGame().IsServer())
			return;
		PlayerBase shooter = PlayerBase.Cast(GetHierarchyRootPlayer());
		if (shooter)
			shooter.DZM_EndProtection();
	}
}
`

// ArenaMissionScript is the mod's 5_Mission script: the mission's events.
const ArenaMissionScript = `// Generated by DayZ Server Manager - the panel rewrites this file before
// every server start. The mission's side of the arena and the safe zones
// (4_World/DZM_Arena.c): loading their settings, a tick every second, where
// a new character appears, a character from the database moved into the
// arena, a player who leaves.

modded class MissionServer
{
	float m_DZM_Acc;

	override void OnInit()
	{
		super.OnInit();
		DZM_Safe.Load();
		DZM_Arena.Init();
	}

	override void OnUpdate(float timeslice)
	{
		super.OnUpdate(timeslice);
		m_DZM_Acc += timeslice;
		if (m_DZM_Acc < 1.0)
			return;
		m_DZM_Acc = 0;
		DZM_Arena.Tick();
		DZM_Safe.Tick();
	}

	override PlayerBase OnClientNewEvent(PlayerIdentity identity, vector pos, ParamsReadContext ctx)
	{
		vector spot = DZM_Arena.NewSpawnPos(identity, pos);
		PlayerBase player = super.OnClientNewEvent(identity, spot, ctx);
		DZM_Arena.OnSpawned(player);
		DZM_Safe.OnFreshSpawn(player);
		return player;
	}

	override void OnClientReadyEvent(PlayerIdentity identity, PlayerBase player)
	{
		super.OnClientReadyEvent(identity, player);
		DZM_Arena.OnReady(player);
	}

	override void PlayerDisconnected(PlayerBase player, PlayerIdentity identity, string uid)
	{
		DZM_Arena.OnLeave(uid);
		super.PlayerDisconnected(player, identity, uid);
	}
}
`
