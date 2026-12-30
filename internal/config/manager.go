// Copyright (c) 2026 Aristarh Ucolov.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"dayzmanager/internal/util"
)

// Manager is the manager's own configuration (stored next to the exe under
// .dayz-manager/manager.json). Distinct from the DayZ server.cfg.
type Manager struct {
	FirstRunDone bool   `json:"firstRunDone"`
	Language     string `json:"language"` // "ru" | "en"

	// Path to the *client* DayZ install that owns the Steam !Workshop folder.
	// Used to pull mods into the server dir on demand.
	VanillaDayZPath string `json:"vanillaDayZPath"`

	// Where mods come from. "client" (default): the !Workshop folder of the
	// client install above. "folder": ModsFolderPath — any folder holding @Mod
	// folders, or SteamCMD's workshop/content/221100 (<id> folders), for hosts
	// with no game client. "server": no source at all — mods are uploaded into
	// the server directory by hand, and auto-update is unavailable.
	ModSource      string `json:"modSource,omitempty"`
	ModsFolderPath string `json:"modsFolderPath,omitempty"`

	// Launch params (mirror the reference .bat file).
	ServerName   string   `json:"serverName"`
	ServerPort   int      `json:"serverPort"`
	ServerCfg    string   `json:"serverCfg"`
	CPUCount     int      `json:"cpuCount"`
	DoLogs       bool     `json:"doLogs"`
	AdminLog     bool     `json:"adminLog"`
	NetLog       bool     `json:"netLog"`
	FreezeCheck  bool     `json:"freezeCheck"`
	FilePatching bool     `json:"filePatching"`
	BEPath       string   `json:"bePath"`      // absolute or relative to server dir
	ProfilesDir  string   `json:"profilesDir"` // absolute or relative
	Mods         []string `json:"mods"`        // mod folder names, e.g. "@CF"
	ServerMods   []string `json:"serverMods"`  // mods only loaded server-side

	// Scheduling.
	AutoRestartSeconds int  `json:"autoRestartSeconds"` // 0 = disabled
	AutoRestartEnabled bool `json:"autoRestartEnabled"`

	// Mod auto-update.
	// AutoUpdateModsOnRestart: before any auto/scheduled restart, copy newer
	// mod files from the client !Workshop into the server dir (done in the
	// restart down-window while file locks are clear). No extra restarts.
	// AutoUpdateCheckMinutes: when > 0, poll the local !Workshop on this cadence
	// and, if any active mod is newer than the server copy, run an update +
	// restart-with-countdown. 0 disables the poller.
	AutoUpdateModsOnRestart bool `json:"autoUpdateModsOnRestart"`
	AutoUpdateCheckMinutes  int  `json:"autoUpdateCheckMinutes"`

	// AutoInstallMissions: when a mod is installed, updated or synced from the
	// panel, copy any map mission it carries (a folder or a .zip inside the
	// mod) into mpmissions. Existing missions are never overwritten and
	// nothing is activated automatically.
	AutoInstallMissions bool `json:"autoInstallMissions"`

	// AutoModVehiclesOff turns off adding modded vehicles by themselves: by
	// default, when a mod is switched on (or installed/updated while on), the
	// vehicles it ships server files for are added to the mission, and
	// switching the mod off switches them off. Inverted so that existing
	// settings files (without the field) get the automatic behaviour.
	AutoModVehiclesOff bool `json:"autoModVehiclesOff,omitempty"`

	// StartServerOnLaunch starts this DayZ server when the manager starts
	// (for instance after the computer restarted and the manager came up with
	// it). A server that is already running is adopted, never started twice.
	StartServerOnLaunch bool `json:"startServerOnLaunch,omitempty"`

	// SetupDismissed hides the dashboard's "Getting started" checklist for
	// good (Settings → General brings it back). Panel-wide.
	SetupDismissed bool `json:"setupDismissed,omitempty"`

	// Exposure mode: "local" (127.0.0.1 only) vs "lan"/"internet" (bind
	// 0.0.0.0 so other devices on the network — e.g. a phone — can reach the
	// panel). Applied through the address the panel listens on; a change is
	// applied at once (web.Server.ApplyAccess re-opens the listener).
	Exposure string `json:"exposure"` // "local" | "lan" | "internet"

	// BattlEye RCon settings. Port defaults to ServerPort+1 per DayZ
	// convention. Password is cached here so the panel can re-connect after
	// a server restart without asking the user.
	RConPort     int    `json:"rconPort"`
	RConPassword string `json:"rconPassword"`

	// Scheduled daily restarts ("HH:MM" local time, 24h). Runs in addition
	// to AutoRestartSeconds — both can be enabled.
	ScheduledRestarts []string `json:"scheduledRestarts"`
	// ScheduledRestartDays limits a time of the list to weekdays (0 = Sunday
	// … 6 = Saturday); a time that is not in it is for every day.
	ScheduledRestartDays map[string][]int `json:"scheduledRestartDays,omitempty"`

	// Minutes before a scheduled/auto restart to broadcast via RCon.
	// Default [5, 3, 1]. Set empty to disable warnings.
	RestartWarnMinutes []int `json:"restartWarnMinutes"`

	// RestartWarnMessage is the in-game countdown text; "{m}" is replaced by the
	// minutes left. Empty = the built-in English default, so servers can
	// announce in their players' language.
	RestartWarnMessage string `json:"restartWarnMessage,omitempty"`

	// Kick-before-restart: RestartKickSeconds before a scheduled/auto restart
	// the server is locked (RestartLock, BattlEye "#lock") and every player is
	// kicked with RestartKickMessage — and anyone who reconnects inside that
	// window is kicked again. Players' characters save on disconnect, so this
	// also avoids rollbacks. 0 = off.
	RestartKickSeconds int    `json:"restartKickSeconds"`
	RestartLock        bool   `json:"restartLock"`
	RestartKickMessage string `json:"restartKickMessage,omitempty"`

	// GracefulStopSeconds: on Stop/Restart, first ask the server to shut down
	// cleanly over RCon (#shutdown — it saves the world and players), and only
	// force-kill if it is still running after this many seconds. 0 = always
	// force-kill immediately (the old behaviour, same as the reference .bat).
	GracefulStopSeconds int `json:"gracefulStopSeconds"`

	// CPU affinity (logical core indexes, 0-based; empty = all cores) and
	// process priority ("" = leave as the OS starts it; else one of
	// util.PriorityLevels) applied to DayZServer right after every start.
	CPUAffinity     []int  `json:"cpuAffinity"`
	ProcessPriority string `json:"processPriority,omitempty"`

	// Scheduled RCon broadcasts — "say all" messages pushed on a daily
	// schedule. Useful for rules reminders, discord links, event pings.
	ScheduledAnnouncements []ScheduledAnnouncement `json:"scheduledAnnouncements"`

	// Interval RCon broadcasts — "say all" messages repeated every N minutes
	// while the server is running (e.g. every 30 min: "Join our Discord").
	IntervalAnnouncements []IntervalAnnouncement `json:"intervalAnnouncements"`

	// JoinAnnouncements go over RCon to a player who has joined, to them only.
	JoinAnnouncements []JoinAnnouncement `json:"joinAnnouncements"`

	// MessagesBy says who shows the messages of the mission's messages.xml:
	// "game" DayZ, "panel" the panel over RCon, "" DayZ where it does so — its
	// Linux server (1.30) reads the file and stays silent, the panel steps in.
	MessagesBy string `json:"messagesBy,omitempty"`

	// Config-profile swaps on a daily schedule (applied inside a restart).
	ScheduledProfiles []ScheduledProfile `json:"scheduledProfiles"`

	// Wipes on a schedule, each inside a restart of its own (or one that
	// comes within ten minutes of it). WipeWarnMessage is the countdown text
	// of such a restart ("{m}": the minutes left; empty: the English default).
	// WipeKeep is how many wiped worlds stay in .dayz-manager/wipes after a
	// scheduled wipe, the newest first; 0 = all of them.
	ScheduledWipes  []ScheduledWipe `json:"scheduledWipes"`
	WipeWarnMessage string          `json:"wipeWarnMessage,omitempty"`
	WipeKeep        int             `json:"wipeKeep,omitempty"`

	// Seasons are the holidays (internal/season): which ones are on, or on
	// which days of the year they come by themselves.
	Seasons []SeasonPlan `json:"seasons"`
	// ProfileDropEdits: switching to another config profile leaves what was
	// changed since out of the profile that was active. By default those
	// edits are saved into it first (its state before that is kept).
	ProfileDropEdits bool `json:"profileDropEdits,omitempty"`
	// LockWhileRunning: the configuration can be edited only with the server
	// stopped. Off (the default): edits are saved at any time and apply at the
	// next restart, which is how DayZ reads its files anyway.
	LockWhileRunning bool `json:"lockWhileRunning,omitempty"`

	// Saved quick broadcast messages ("announcement presets") — one-click sends
	// from the RCon page. Persisted here so they survive a manager restart.
	BroadcastPresets []string `json:"broadcastPresets"`

	// World-size overrides for the interactive map, keyed by world (e.g. a modded
	// map whose edge length differs from the 15360 default). Metres.
	MapSizes map[string]int `json:"mapSizes,omitempty"`

	// Workshop mod collection URLs users can re-import in one click.
	// Stored as raw URLs or bare IDs.
	WorkshopCollections []string `json:"workshopCollections"`

	// Crash watchdog: when the DayZ process exits WITHOUT the manager asking
	// it to (crash), start it again after a short grace period. Crash-loop
	// protection (3 exits / 5 min) still pauses everything.
	RestartOnCrash bool `json:"restartOnCrash"`

	// Smart restarts (item F). RestartOnlyWhenEmpty defers a scheduled/interval
	// restart while players are online, re-checking until the server empties, so
	// nobody is kicked mid-session. RestartEmptyMaxWaitMinutes caps that wait (0 =
	// wait indefinitely) — past it, the restart proceeds with the normal RCon
	// countdown. RestartOnHighMem cycles the server when the DayZServer process
	// RSS passes RestartMemThresholdMB (memory creep on long uptimes); the same
	// empty-server rule then applies to that restart too.
	RestartOnlyWhenEmpty       bool `json:"restartOnlyWhenEmpty"`
	RestartEmptyMaxWaitMinutes int  `json:"restartEmptyMaxWaitMinutes"`
	RestartOnHighMem           bool `json:"restartOnHighMem"`
	RestartMemThresholdMB      int  `json:"restartMemThresholdMB"`

	// Automatic backups: write the same zip the manual "Download backup"
	// produces into .dayz-manager/backups/ every N hours (0 = off), keeping
	// the newest BackupKeep files.
	BackupIntervalHours int `json:"backupIntervalHours"`
	BackupKeep          int `json:"backupKeep"`

	// World backups: the mission's storage_<instanceId> folder (players,
	// bases, vehicles) zipped into world-backups/ while the server is down
	// for a restart — at most every WorldBackupHours (0 = each restart),
	// keeping the newest WorldBackupKeep (0 = 5).
	WorldBackupOnRestart bool `json:"worldBackupOnRestart"`
	WorldBackupHours     int  `json:"worldBackupHours"`
	WorldBackupKeep      int  `json:"worldBackupKeep"`

	// Discord notifications: POST server lifecycle events (started, crashed,
	// restarts, mod updates, backups) to a webhook URL.
	DiscordWebhookURL string `json:"discordWebhookURL"`
	DiscordEnabled    bool   `json:"discordEnabled"`
	// DiscordEvents switches single events on or off; an event missing here
	// uses its default (app.DiscordCatalog). DiscordPlayersWebhookURL is an
	// optional second channel for player activity (joins, kills, chat).
	// DiscordMention is pinged on alerts (crash, failed restart, crash loop):
	// "" nobody, "here", "everyone", or a role / user ID. DiscordUsername and
	// DiscordAvatarURL override the webhook's own name and picture.
	// DiscordLanguage is the messages' language ("" = the panel's).
	// DiscordStatus keeps one message in the channel up to date with the
	// server's state instead of posting new ones.
	DiscordEvents            map[string]bool `json:"discordEvents,omitempty"`
	DiscordPlayersWebhookURL string          `json:"discordPlayersWebhookURL,omitempty"`
	DiscordMention           string          `json:"discordMention,omitempty"`
	DiscordUsername          string          `json:"discordUsername,omitempty"`
	DiscordAvatarURL         string          `json:"discordAvatarURL,omitempty"`
	DiscordLanguage          string          `json:"discordLanguage,omitempty"`
	DiscordStatus            bool            `json:"discordStatus,omitempty"`
	// DiscordChannels: more webhooks, one per kind of message (a channel each
	// in Discord) — "public" (what players see: online, restarts, wipes, the
	// status message), "alerts" (crashes), "kills", "chat", "admin" (bans,
	// kicks, backups, mod updates); the players channel is
	// DiscordPlayersWebhookURL. An empty one falls back (kills and chat to the
	// players channel, every channel to the main webhook). DiscordRoutes sends
	// single events to another channel than their own (event key → channel).
	DiscordChannels map[string]string `json:"discordChannels,omitempty"`
	DiscordRoutes   map[string]string `json:"discordRoutes,omitempty"`
	// MapCalib places an uploaded map picture on the world: the world square
	// it covers, [x0, z0, x1, z1] in metres (a picture with margins, or not
	// north-west aligned). Drawn pictures are exact and never use it.
	MapCalib map[string][]float64 `json:"mapCalib,omitempty"`

	// DiscordDailyHour is the hour (0-23, local time) the daily summary is
	// posted at, when that event is on.
	DiscordDailyHour int `json:"discordDailyHour"`

	// LimitFPS caps the server simulation rate (-limitFPS=N). 0 = DayZ's own
	// default (no parameter passed).
	LimitFPS int `json:"limitFPS"`
	// ExtraLaunchParams are additional DayZServer parameters appended verbatim
	// after the managed ones (e.g. "-scrAllowFileWrite"), for flags the panel
	// has no dedicated field for.
	ExtraLaunchParams string `json:"extraLaunchParams,omitempty"`

	// ChatKeepDays is how long the chat archive keeps day files (0 = forever).
	ChatKeepDays int `json:"chatKeepDays"`

	// PanelHTTPS serves the panel over HTTPS as well (same port; plain HTTP
	// from other devices is redirected). Uses .dayz-manager/tls/cert.pem +
	// key.pem when present, otherwise a generated self-signed certificate.
	// Applied at once, like Exposure: the panel re-opens its listener.
	PanelHTTPS bool `json:"panelHTTPS"`

	// UPnPPanel / UPnPGame ask the router (UPnP IGD) to forward the panel port
	// (TCP) and the game ports (UDP game port..+3 and the Steam query port).
	UPnPPanel bool `json:"upnpPanel"`
	UPnPGame  bool `json:"upnpGame"`

	// RemoteWatch re-checks the public (internet) address every 15 minutes —
	// one request to a what-is-my-IP service each time, which is why it is a
	// choice — so the panel always shows the current address for a phone and
	// a change (a router restart often brings a new one) is noticed.
	RemoteWatch bool `json:"remoteWatch,omitempty"`

	// SteamUser is the Steam account SteamCMD downloads Workshop mods with
	// (Mods → Direct download). Only the name: SteamCMD keeps its own login
	// token, the panel never stores the password.
	SteamUser string `json:"steamUser,omitempty"`

	// The DayZ server itself through the same SteamCMD (the Server updates
	// page). ServerUpdateMode "" checks nothing; "notify" checks and says
	// when Bohemia releases a new build — the admin updates when the server
	// is ready for it (a big patch can need new mission files and mods
	// first); "auto" installs it in a restart with the usual countdown.
	ServerUpdateMode string `json:"serverUpdateMode,omitempty"`
	// ServerBranch: "" the stable server (Steam app 223350), "experimental"
	// the experimental one (app 1042420).
	ServerBranch string `json:"serverBranch,omitempty"`
	// ServerUpdateCheckMinutes: how often the check runs while the server is
	// up (0: every 60 minutes).
	ServerUpdateCheckMinutes int `json:"serverUpdateCheckMinutes,omitempty"`

	// KeepAwake keeps Windows (or a systemd Linux) from putting the computer
	// to sleep: "" while a DayZ server runs (the default), "always" while the
	// manager runs (for reaching the panel from a phone), "never" to leave
	// the power plan alone. A sleeping PC takes the server and the panel
	// with it — users saw that as the manager closing after 15-30 minutes.
	KeepAwake string `json:"keepAwake,omitempty"`

	// NoGuardian turns off the guardian: the small second copy of the
	// program that starts the manager again when it ends in any way but a
	// normal exit (a crash, the process killed from outside).
	NoGuardian bool `json:"noGuardian,omitempty"`

	// SteamCMDContent is the panel's SteamCMD download folder for DayZ
	// (…/steamcmd/steamapps/workshop/content/221100) — the mod source while
	// ModSource is "steamcmd". Kept up to date by the panel.
	SteamCMDContent string `json:"steamcmdContent,omitempty"`

	// VehicleTweaks set how full the tank (and the radiator) of vehicles the
	// economy spawns is. Vanilla DayZ fills a random 0–35 % of the tank in
	// script, so the panel applies these with a small server-side mod it
	// generates before each server start (see app.SyncServerTweaks).
	VehicleTweaks []VehicleTweak `json:"vehicleTweaks,omitempty"`

	// SpawnStats set how fed, watered and warm a fresh character starts (the
	// Player loadout page). Vanilla sets them in script too, so the same
	// server-side mod applies them. nil: the game's own start values.
	SpawnStats *SpawnStats `json:"spawnStats,omitempty"`

	// Unchambered are the weapon classes (lower case) a fresh character's
	// spawn gear loads without a round in the chamber: the magazine goes in,
	// the player chambers a round. DayZ always chambers one, so the same mod
	// changes that.
	Unchambered []string `json:"unchambered,omitempty"`

	// Arena is the deathmatch mode the same mod runs (the Arena page;
	// internal/app/arena.go); nil until it is set up.
	Arena *Arena `json:"arena,omitempty"`

	// Safe is the safe zones and the protection of a fresh character, run by
	// the same mod (the Safe zones page); nil until set up.
	Safe *SafeZones `json:"safeZones,omitempty"`

	// Admin is the Admin panel page's link with the running game, scripts of
	// the same mod (internal/app/admin.go); nil until it is set up.
	Admin *AdminPanel `json:"admin,omitempty"`
}

// AdminPanel switches the game's side of the Admin panel on. Chat lets the
// Admins (Steam64 IDs) type commands in the game chat; Quiet stops telling
// players what an admin did to them.
type AdminPanel struct {
	Enabled bool        `json:"enabled"`
	Chat    bool        `json:"chat"`
	Quiet   bool        `json:"quiet"`
	Admins  []AdminUser `json:"admins"`
}

// AdminUser is one admin of the game chat commands.
type AdminUser struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ArenaPoint is a place on the map in metres; Team 1 or 2 is a team's spawn
// point in team deathmatch, 0 anyone's.
type ArenaPoint struct {
	X    float64 `json:"x"`
	Z    float64 `json:"z"`
	Team int     `json:"team,omitempty"`
}

// Arena modes.
const (
	ArenaFFA     = "ffa"     // everyone against everyone
	ArenaTDM     = "tdm"     // two teams
	ArenaLMS     = "lms"     // last man standing: one life a round
	ArenaGunGame = "gungame" // a kill gives the next weapon of the list
	ArenaKOTH    = "koth"    // points for holding the hill alone
)

// Arena is a game of rounds on a circle of the map.
type Arena struct {
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode"`
	// The circle players stay in.
	CenterX float64 `json:"centerX"`
	CenterZ float64 `json:"centerZ"`
	Radius  float64 `json:"radius"`
	// Where players appear (none: anywhere in the inner part of the circle).
	Spawns []ArenaPoint `json:"spawns,omitempty"`
	// Where the eliminated wait (last man standing); nil: outside the circle.
	Lobby *ArenaPoint `json:"lobby,omitempty"`
	// The hill (king of the hill).
	HillX      float64 `json:"hillX,omitempty"`
	HillZ      float64 `json:"hillZ,omitempty"`
	HillRadius float64 `json:"hillRadius,omitempty"`
	// A round's length in minutes (0: no end), the countdown before each
	// round, the kills that end it (free-for-all, team deathmatch; 0: none)
	// and the points that win the hill (a point a second).
	RoundMinutes int `json:"roundMinutes"`
	WaitSeconds  int `json:"waitSeconds"`
	FragLimit    int `json:"fragLimit"`
	HillPoints   int `json:"hillPoints,omitempty"`
	// Instant: a lethal hit is cancelled and the player is back at a spawn
	// point at once (no death screen). Protect: seconds of protection after
	// a spawn (it ends with the first shot). Boundary: players who leave the
	// circle are brought back. FriendlyFire: team mates hurt each other.
	Instant      bool `json:"instant"`
	Protect      int  `json:"protect"`
	Boundary     bool `json:"boundary"`
	FriendlyFire bool `json:"friendlyFire,omitempty"`
	// The gun game's weapons, in order (class names).
	GunGame []string `json:"gunGame,omitempty"`

	// Places are the arenas the rounds move between, in their order: each
	// has its own circle, spawn points, waiting place and hill. The circle
	// fields above repeat the first one's (a config without places is one
	// arena: those fields). Rotate "" plays the places in order, "random"
	// picks another one each time; PerPlace is how many rounds are played on
	// a place before the next (0 or 1: one).
	Places   []ArenaPlace `json:"places,omitempty"`
	Rotate   string       `json:"rotate,omitempty"`
	PerPlace int          `json:"perPlace,omitempty"`
}

// ArenaPlace is one arena of the rotation.
type ArenaPlace struct {
	Name       string       `json:"name,omitempty"`
	CenterX    float64      `json:"centerX"`
	CenterZ    float64      `json:"centerZ"`
	Radius     float64      `json:"radius"`
	Spawns     []ArenaPoint `json:"spawns,omitempty"`
	Lobby      *ArenaPoint  `json:"lobby,omitempty"`
	HillX      float64      `json:"hillX,omitempty"`
	HillZ      float64      `json:"hillZ,omitempty"`
	HillRadius float64      `json:"hillRadius,omitempty"`
	// Off: kept, but left out of the rotation.
	Off bool `json:"off,omitempty"`
}

// PlaceList is the arenas of the rotation: Places, or the one circle of a
// config made before there were places (none when nothing is placed yet).
func (a *Arena) PlaceList() []ArenaPlace {
	if a == nil {
		return nil
	}
	if len(a.Places) > 0 {
		return a.Places
	}
	if a.CenterX == 0 && a.CenterZ == 0 {
		return nil
	}
	return []ArenaPlace{{CenterX: a.CenterX, CenterZ: a.CenterZ, Radius: a.Radius, Spawns: a.Spawns, Lobby: a.Lobby,
		HillX: a.HillX, HillZ: a.HillZ, HillRadius: a.HillRadius}}
}

// SafeZone is a circle where players cannot hurt each other (NoDamage:
// nothing hurts anyone inside).
type SafeZone struct {
	Name     string  `json:"name"`
	X        float64 `json:"x"`
	Z        float64 `json:"z"`
	Radius   float64 `json:"radius"`
	NoDamage bool    `json:"noDamage,omitempty"`
}

// SafeZones is the safe zones and the protection of a fresh character.
type SafeZones struct {
	Zones []SafeZone `json:"zones,omitempty"`
	// Seconds a fresh character cannot be hurt (it ends with its first shot).
	SpawnProtect int `json:"spawnProtect,omitempty"`
	// Players are told when they enter or leave a zone.
	Notify bool `json:"notify,omitempty"`
}

// Active reports whether anything is set.
func (s *SafeZones) Active() bool {
	return s != nil && (len(s.Zones) > 0 || s.SpawnProtect > 0)
}

// SpawnStats is a fresh character's food, water and warmth, each a fraction
// (0..1) of the most the game allows; nil keeps the game's start value.
type SpawnStats struct {
	Food   *float64 `json:"food,omitempty"`
	Water  *float64 `json:"water,omitempty"`
	Warmth *float64 `json:"warmth,omitempty"`
}

// Active reports whether any value is set.
func (s *SpawnStats) Active() bool {
	return s != nil && (s.Food != nil || s.Water != nil || s.Warmth != nil)
}

// FluidRange is a fill level range, 0..1 of the capacity.
type FluidRange struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

// VehicleTweak is the spawn condition of one vehicle event's classes; a nil
// range keeps the game's default.
type VehicleTweak struct {
	Event   string      `json:"event"`
	Classes []string    `json:"classes"`
	Fuel    *FluidRange `json:"fuel,omitempty"`
	Coolant *FluidRange `json:"coolant,omitempty"`
}

// ScheduledAnnouncement fires at Time (HH:MM, local) when Enabled: every day,
// or on Days (0 = Sunday … 6 = Saturday).
type ScheduledAnnouncement struct {
	Time    string `json:"time"` // "HH:MM"
	Message string `json:"message"`
	Enabled bool   `json:"enabled"`
	Days    []int  `json:"days,omitempty"`
}

// IntervalAnnouncement repeats Message every IntervalMinutes while the server
// is running and Enabled (e.g. every 30 minutes).
type IntervalAnnouncement struct {
	IntervalMinutes int    `json:"intervalMinutes"`
	Message         string `json:"message"`
	Enabled         bool   `json:"enabled"`
}

// JoinAnnouncement goes to a player DelayMinutes after they appeared in the
// world.
type JoinAnnouncement struct {
	Enabled      bool   `json:"enabled"`
	DelayMinutes int    `json:"delayMinutes"`
	Message      string `json:"message"`
}

// MessagesByPanel reports whether the panel has to show the messages of
// messages.xml.
func (m *Manager) MessagesByPanel() bool { return messagesByPanel(m.MessagesBy, runtime.GOOS) }

func messagesByPanel(by, goos string) bool {
	switch by {
	case "panel":
		return true
	case "game":
		return false
	}
	return goos != "windows"
}

// ScheduledProfile applies a saved config profile at an HH:MM time, every day
// or on Days (0 = Sunday … 6 = Saturday). The swap runs inside a restart
// (announced with the usual countdown), so it only fires while the server is
// running — e.g. a "Weekend" profile Friday evening.
type ScheduledProfile struct {
	Time    string `json:"time"`    // "HH:MM"
	Profile string `json:"profile"` // profile slug (see /api/config-profiles)
	Enabled bool   `json:"enabled"`
	Days    []int  `json:"days,omitempty"`
}

// How often a scheduled wipe comes.
const (
	WipeOnce     = "once"     // on Date
	WipeWeekly   = "week"     // every Weekday
	WipeTwoWeeks = "2weeks"   // every other week, counted from Date
	WipeMonthly  = "month"    // the 1st … 4th or last (5) Weekday of a month
	WipeMonthDay = "monthday" // on Day of a month, or its last day if it is shorter
)

// SeasonPlan is how the admin wants one holiday.
type SeasonPlan struct {
	ID   string `json:"id"`
	Mode string `json:"mode"`           // "" off, "on", "days": every year from From to To
	From string `json:"from,omitempty"` // "12-15"
	To   string `json:"to,omitempty"`
	// Amount is how many things it puts on the map, in percent; 0 – the usual.
	Amount int      `json:"amount,omitempty"`
	Off    []string `json:"off,omitempty"` // parts left out
}

// ScheduledWipe takes the saved world away at Time (HH:MM, local) on the days
// Repeat tells. Mode "all": everything; "world": the players keep their
// characters.
type ScheduledWipe struct {
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode"`
	Repeat  string `json:"repeat"`
	Time    string `json:"time"`
	Weekday int    `json:"weekday"`        // 0 = Sunday … 6 = Saturday
	Week    int    `json:"week,omitempty"` // 1 … 4, 5 = the last one
	Day     int    `json:"day,omitempty"`  // 1 … 31
	Date    string `json:"date,omitempty"` // "2027-01-31"
}

func defaultManager() *Manager {
	return &Manager{
		FirstRunDone:       false,
		Language:           "en",
		ServerName:         "DayZ Local Server",
		ServerPort:         2302,
		ServerCfg:          "serverDZ.cfg",
		CPUCount:           4,
		DoLogs:             true,
		AdminLog:           true,
		NetLog:             true,
		FreezeCheck:        true,
		FilePatching:       false,
		BEPath:             "battleye",
		ProfilesDir:        "profiles",
		Mods:               []string{},
		ServerMods:         []string{},
		AutoRestartSeconds: 14390,
		AutoRestartEnabled: false,
		Exposure:           "local",

		RestartWarnMinutes:  []int{5, 3, 1},
		RestartLock:         true,
		AutoInstallMissions: true,
		GracefulStopSeconds: 30,

		RestartEmptyMaxWaitMinutes: 60,
		RestartMemThresholdMB:      8000,

		ChatKeepDays: 90,
	}
}

func LoadManager(path string) (*Manager, error) {
	data, err := util.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		c := defaultManager()
		if err := SaveManager(path, c); err != nil {
			return nil, err
		}
		return c, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read manager config: %w", err)
	}
	// Notepad and PowerShell 5.1 save "UTF-8 with BOM"; encoding/json rejects
	// the BOM, which would treat a valid hand-edited file as corrupt and reset
	// every setting to defaults.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	c := defaultManager()
	if err := json.Unmarshal(data, c); err != nil {
		// A broken manager.json (hand edit, disk trouble) must not keep the
		// manager from starting at all: set the file aside for recovery and
		// start with defaults. The caller logs the RecoveredError.
		backup := path + ".corrupt-" + time.Now().Format("20060102-150405")
		if rerr := util.Rename(path, backup); rerr != nil {
			return nil, fmt.Errorf("parse manager config: %w", err)
		}
		c = defaultManager()
		if serr := SaveManager(path, c); serr != nil {
			return nil, serr
		}
		return c, &RecoveredError{Backup: backup, Cause: err}
	}
	return c, nil
}

// RecoveredError reports that manager.json could not be parsed and the
// manager started with default settings; the broken file is at Backup.
type RecoveredError struct {
	Backup string
	Cause  error
}

func (e *RecoveredError) Error() string {
	return fmt.Sprintf("manager.json was unreadable (%v) — started with default settings; the broken file was kept as %s", e.Cause, e.Backup)
}

func SaveManager(path string, c *Manager) error {
	if path == "" {
		// Otherwise a stray ".tmp" would appear in the working directory.
		return errors.New("manager.json: no path to save to")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return util.WriteFile(path, data, 0o644)
}

// Clone returns a deep copy: no slice or map is shared with m. The app hands
// out clones as read snapshots and mutates a clone before committing, so a
// handler editing (say) MapSizes can never write a map another goroutine is
// reading — Go aborts the whole process on that ("concurrent map read and
// map write"), it is not a recoverable panic. nil stays nil and empty stays
// empty, so the JSON the panel sees does not change.
func (m Manager) Clone() Manager {
	c := m
	c.Mods = cloneSlice(m.Mods)
	c.ServerMods = cloneSlice(m.ServerMods)
	c.ScheduledRestarts = cloneSlice(m.ScheduledRestarts)
	c.RestartWarnMinutes = cloneSlice(m.RestartWarnMinutes)
	c.CPUAffinity = cloneSlice(m.CPUAffinity)
	c.ScheduledAnnouncements = cloneSlice(m.ScheduledAnnouncements)
	c.IntervalAnnouncements = cloneSlice(m.IntervalAnnouncements)
	c.JoinAnnouncements = cloneSlice(m.JoinAnnouncements)
	c.ScheduledProfiles = cloneSlice(m.ScheduledProfiles)
	c.ScheduledWipes = cloneSlice(m.ScheduledWipes)
	c.Seasons = cloneSlice(m.Seasons)
	for i := range c.Seasons {
		c.Seasons[i].Off = cloneSlice(c.Seasons[i].Off)
	}
	for i := range c.ScheduledProfiles {
		c.ScheduledProfiles[i].Days = cloneSlice(c.ScheduledProfiles[i].Days)
	}
	for i := range c.ScheduledAnnouncements {
		c.ScheduledAnnouncements[i].Days = cloneSlice(c.ScheduledAnnouncements[i].Days)
	}
	if m.ScheduledRestartDays != nil {
		c.ScheduledRestartDays = make(map[string][]int, len(m.ScheduledRestartDays))
		for k, v := range m.ScheduledRestartDays {
			c.ScheduledRestartDays[k] = cloneSlice(v)
		}
	}
	c.BroadcastPresets = cloneSlice(m.BroadcastPresets)
	c.WorkshopCollections = cloneSlice(m.WorkshopCollections)
	if m.VehicleTweaks != nil {
		c.VehicleTweaks = make([]VehicleTweak, len(m.VehicleTweaks))
		for i, vt := range m.VehicleTweaks {
			vt.Classes = cloneSlice(vt.Classes)
			if vt.Fuel != nil {
				f := *vt.Fuel
				vt.Fuel = &f
			}
			if vt.Coolant != nil {
				f := *vt.Coolant
				vt.Coolant = &f
			}
			c.VehicleTweaks[i] = vt
		}
	}
	if m.SpawnStats != nil {
		st := *m.SpawnStats
		for _, f := range []**float64{&st.Food, &st.Water, &st.Warmth} {
			if *f != nil {
				v := **f
				*f = &v
			}
		}
		c.SpawnStats = &st
	}
	if m.Unchambered != nil {
		c.Unchambered = append([]string(nil), m.Unchambered...)
	}
	if m.Arena != nil {
		ar := *m.Arena
		ar.Spawns = cloneSlice(m.Arena.Spawns)
		ar.GunGame = cloneSlice(m.Arena.GunGame)
		if m.Arena.Lobby != nil {
			lb := *m.Arena.Lobby
			ar.Lobby = &lb
		}
		if m.Arena.Places != nil {
			ar.Places = make([]ArenaPlace, len(m.Arena.Places))
			for i, p := range m.Arena.Places {
				p.Spawns = cloneSlice(p.Spawns)
				if p.Lobby != nil {
					lb := *p.Lobby
					p.Lobby = &lb
				}
				ar.Places[i] = p
			}
		}
		c.Arena = &ar
	}
	if m.Safe != nil {
		sz := *m.Safe
		sz.Zones = cloneSlice(m.Safe.Zones)
		c.Safe = &sz
	}
	if m.Admin != nil {
		ad := *m.Admin
		ad.Admins = cloneSlice(m.Admin.Admins)
		c.Admin = &ad
	}
	if m.MapSizes != nil {
		c.MapSizes = make(map[string]int, len(m.MapSizes))
		for k, v := range m.MapSizes {
			c.MapSizes[k] = v
		}
	}
	if m.DiscordEvents != nil {
		c.DiscordEvents = make(map[string]bool, len(m.DiscordEvents))
		for k, v := range m.DiscordEvents {
			c.DiscordEvents[k] = v
		}
	}
	if m.MapCalib != nil {
		c.MapCalib = make(map[string][]float64, len(m.MapCalib))
		for k, v := range m.MapCalib {
			c.MapCalib[k] = append([]float64(nil), v...)
		}
	}
	if m.DiscordChannels != nil {
		c.DiscordChannels = make(map[string]string, len(m.DiscordChannels))
		for k, v := range m.DiscordChannels {
			c.DiscordChannels[k] = v
		}
	}
	if m.DiscordRoutes != nil {
		c.DiscordRoutes = make(map[string]string, len(m.DiscordRoutes))
		for k, v := range m.DiscordRoutes {
			c.DiscordRoutes[k] = v
		}
	}
	return c
}

func cloneSlice[T any](s []T) []T {
	if s == nil {
		return nil
	}
	return append(make([]T, 0, len(s)), s...)
}

// Mod source modes (see Manager.ModSource).
const (
	ModSourceClient = "client" // the DayZ client install's !Workshop folder
	ModSourceFolder = "folder" // any folder holding @Mods or SteamCMD <id> folders
	ModSourceServer = "server" // no source: mods are placed in the server dir by hand
	// ModSourceSteamCMD: the panel's own SteamCMD downloads Workshop mods
	// straight into the server (Mods → Direct download); its download folder
	// is the source (SteamCMDContent).
	ModSourceSteamCMD = "steamcmd"
)

// Server update modes and branches (Manager.ServerUpdateMode, ServerBranch).
const (
	ServerUpdateOff    = ""
	ServerUpdateNotify = "notify"
	ServerUpdateAuto   = "auto"

	ServerBranchStable       = ""
	ServerBranchExperimental = "experimental"
)

// ServerApp is the Steam app of the DayZ server branch this server runs:
// 223350 the stable server, 1042420 the experimental one.
func (m Manager) ServerApp() string {
	if m.ServerBranch == ServerBranchExperimental {
		return "1042420"
	}
	return "223350"
}

// ServerUpdateEvery is how often the update check runs while the server is
// up, when the update mode checks at all.
func (m Manager) ServerUpdateEvery() int {
	if m.ServerUpdateCheckMinutes > 0 {
		return m.ServerUpdateCheckMinutes
	}
	return 60
}

// EffectiveModSource returns the configured mod source, defaulting to the
// client !Workshop (the only mode that existed before v1.0.0).
func (m Manager) EffectiveModSource() string {
	switch m.ModSource {
	case ModSourceFolder, ModSourceServer, ModSourceSteamCMD:
		return m.ModSource
	}
	return ModSourceClient
}

// ModSourceDir is the folder mods are installed/updated FROM: the client's
// !Workshop, a custom mods folder, or "" when there is no source (server-only
// hosting — mods are uploaded by hand and auto-update is unavailable).
func (m Manager) ModSourceDir() string {
	switch m.EffectiveModSource() {
	case ModSourceFolder:
		return m.ModsFolderPath
	case ModSourceServer:
		return ""
	case ModSourceSteamCMD:
		return m.SteamCMDContent
	}
	if m.VanillaDayZPath == "" {
		return ""
	}
	return filepath.Join(m.VanillaDayZPath, "!Workshop")
}
