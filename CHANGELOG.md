# Changelog

**[English](#english) · [Русский](#русский) · [README](README.md)**

Every release of DayZ Server Manager, newest first. The panel shows the same
list under **What's new**; older versions are on the
[GitHub Releases](https://github.com/AristarhUcolov/DayZ-Server-Manager/releases) page.

---

# English

[Русская версия ↓](#русский)

## 1.3.0 — the New Year Update (2026-11-29)

**Files updated on 2026-12-03** — the same version; download it again if you
took 1.3.0 earlier:

- **A server with a safe zone or an arena starts again.** DayZ refused the
  panel's server mod with "Formula too complex" (dzm_arena.c) as soon as a
  safe zone or an arena was on. Every script the panel writes is now checked
  against DayZ's compiler limits (operators in one expression, no ternary, no
  variable declared twice in a method); starting the server once from the
  panel rewrites the mod.
- A server name or password with a quote in it no longer gains a quote at
  every save of serverDZ.cfg.
- A messages.xml comment always stays valid XML (no `--` inside).
- Arena and safe-zone names are written to the mod's files with `&`, `<` and
  `>` as typed, not as `\u0026`-style escapes.
- A custom types file with `&` in its name is registered in
  cfgeconomycore.xml escaped, and names the panel makes up never need it.
- The Validator's "Fix everything possible" counts only what it fixes.
- **The Types editor opens in the middle of the screen again**, wide, as
  many admins asked — not as a panel along the right edge.

**What 1.3.0 brings:**

- **Arena: several arenas in a rotation.** When a round ends the next one is
  played on the next arena of the list — or on another one at random, never
  the same twice in a row; a number sets how many rounds each arena gets.
  Every arena has its own circle, spawn points, waiting place and hill; the
  order is changed by dragging a row (or with the arrows), and an arena can be
  kept but left out of the rotation. Players read the next arena's name when
  a round ends; the page and Discord say which arena a round was played on.
- **Map clicks place things directly**: on the Arena page a click adds a spawn
  point to the arena being edited (the first click puts a new arena there and
  the map closes in on it); the tools for the centre, the waiting place and
  the hill place one thing and hand back. On Safe zones a click on the map
  adds a zone right there.
- **Logs: the crash reason.** When the server goes down the panel reads that
  run's logs — DayZ's crash report, the RPT, the script log — and says why:
  a script error, a memory access error, endless recursion, out of memory,
  scripts that did not compile, a missing addon, an error message, a closed
  window. The **mod** the script stack points at is named (a script path's
  start is the PBO prefix of the mod that ships it), with where it happened
  and the lines it is based on, and a button opens the crash report or that
  run's RPT. The current run's **script errors are counted by mod** — the mod
  that floods the log stands out. The crash message in Discord carries the
  cause and the mod too.
- **Validator: everything that got in twice is repaired.** New checks with
  Auto-fix: a file registered twice in cfgeconomycore.xml; a types file that
  is a copy of another ("X - Copy.xml", a copied types.xml — set aside, not
  deleted); an item, an event, a preset or a cfgspawnabletypes.xml entry
  repeated word for word — in one file, or in a later file of any folder; an
  item twice in one types file, merged into the entry DayZ uses; an event
  listed twice in cfgeventspawns.xml and the same point twice; a serverDZ.cfg
  setting set twice (the last value, the one the game uses, stays). Auto-fix
  never changes what the game ends up using: a later file that changes an
  item or an event is an override — the way mods change loot — and is only
  reported, and so are repeats with different contents. Every repaired file
  is backed up first.
- **Mods → Add mod loot takes only loot tables.** Files are judged by what
  they contain, whatever they are called: a .xml, .txt or .json holding a
  `<types>` list — or bare `<type>` entries meant for pasting, or several
  lists in one file, or a UTF-16 file — is installed as a clean types XML;
  JSON, other XML (events, spawnabletypes) and text are listed apart with the
  reason they cannot be. The dialog says how many items a file has, which are
  already in the mission's loot, and what an install would replace. The
  server checks it again: a JSON file can no longer end up registered as
  types.
- **Announcements moved to Server messages**: the panel's RCon announcements
  (at set times and every few minutes) now sit under the messages DayZ shows
  itself, saved as they are typed and editable while the server runs.
  Settings → Restarts & schedule keeps the restarts.
- The Server page opens at once the first time (the server program is no
  longer read whole to see which settings it knows).
- **Server updates**, a new page: the DayZ server itself installed and
  updated with the panel's SteamCMD (the same SteamCMD and Steam account as
  Mods → Direct download; Steam serves the server only to an account that owns
  DayZ). A folder without a server gets one — the first run of a manager put
  in an empty folder offers it — and **Servers → Add a server → Download with
  SteamCMD** makes a fresh server in a new folder, on free ports, already in
  the panel. Updates come by hand (**Update now** with the server stopped, or
  **Update at a restart** after the usual countdown) or by themselves: **Tell
  me** checks Steam and says when a new build is out — on the page, the
  dashboard and in Discord — and waits for you (a big patch can need new
  mission files and mods first); **Install automatically** restarts with the
  countdown and installs the build while the server is down. The stable or
  the experimental branch. **Your edited files are kept**: before each update
  the panel takes serverDZ.cfg, the missions, dayzsetting.xml and the other
  configs aside, puts back every one you had edited, and keeps Bohemia's new
  version beside it — **Compare** it and **Take** it over when you want its
  changes; files you never edited get the new version. World saves are never
  touched.
- The **Guide** has nineteen chapters: new ones for installing and updating
  the server, globals and gameplay, server messages, and the arena with the
  safe zones. The RCon chapter got its own picture, Attachments shows a weapon
  drawn with its slots and Player loadout the survivor figure again.
- **Compare** (backups and updates) shows changes far apart in a big file —
  an edited types.xml beside Bohemia's new one — instead of "too large".
- **Arena (deathmatch)**, a new page: rounds on a circle of the map in five
  modes — free for all, team deathmatch (Red and Blue, with armbands of their
  colour), last man standing, gun game and king of the hill. The circle, the
  spawn points (each team's own in team deathmatch), the waiting place and the
  hill are set on the map; the round's length, the countdown, the kills or
  points that win, the protection after spawning (it ends with the first shot)
  and the boundary in the form. **Instant respawn**: a lethal hit is cancelled
  and the player is back at a spawn point at once — healed, magazines full, no
  death screen and no body. Kits come from the Player loadout page, notices
  appear on players' screens, the page shows the live score, the last rounds
  and kills, and the round results go to Discord. One click writes what an
  arena server wants (no respawn delay, no login timers, no infected). It all
  runs in the panel's own server-side mod: players download nothing.
- **Safe zones**, a new page: circles on the map where players cannot hurt
  each other (or nothing hurts anyone), with a notice on entering and leaving,
  and a fresh character protected for a few seconds against spawn killing.
- **SteamCMD on Linux signs in again.** A working saved sign-in was reported
  as "no saved login": SteamCMD colours its output on Linux even into a pipe,
  and the colour codes hid the `OK` from the panel. The output is cleaned
  before it is read (thanks for the detailed report). A failed *download* is
  no longer taken for a failed *sign-in*; a Linux without SteamCMD's 32-bit
  libraries is told what to install (`lib32gcc-s1`); a panel run as a service
  without a home folder can use SteamCMD too.
- **Sign in from a terminal on the server.** A panel opened over plain HTTP
  from another device never takes the Steam password, so the card gives the
  command to run on the server — the password and the Steam Guard code are
  typed there — and then checks the sign-in by the account name. The way for
  headless Linux servers.
- **The SteamCMD card, reworked**: set up, SteamCMD and the account fit into
  one line; buttons keep their size and wrap on phones; typing is no longer
  interrupted while a download runs and pasted links survive the page
  redrawing; an update no longer shows 100 % before it starts; several mods
  show "N of M ready" with the total size; errors come in the panel's
  language; "Forget" no longer waits for a running download.
- **Every map drawn, modded ones included.** The world is looked for in every
  mod folder — also folders of @mods such as `!Workshop` and mods loaded from
  elsewhere — and found whatever its terrain file is called. The **Missions**
  page draws the maps of all installed missions (not only the active one) in
  the background; each tile updates itself when its map is ready, can draw
  its map again, and says when a world is not found.
- **Player loadout: worn means worn.** DayZ counts everything above 70 %
  health as pristine, and the panel's *Worn* was 70–90 % — worn clothes came
  out new. Worn is now 55–65 %, Damaged 35–45 %, the menu shows the
  percentages, and a loadout saved by an earlier version says so when it
  opens, with one click to correct it (the validator offers it too). Nothing
  is changed behind your back: 45–65 % is also vanilla's own range for fresh
  spawns.
- **Chat history**, a new page: everything players wrote, searched across all
  days at once — by words, player, channel and dates — with who wrote the
  most and a CSV export. Chat lines a server writes into the admin log come
  in too, never twice. The dashboard's recent events show the latest chat
  again.
- **Discord channels**: a webhook for each kind of message — for players
  (online, restarts, wipes, the live status message), alerts, connections,
  kill feed, in-game chat, moderation — each with a Test button; an empty
  channel passes its messages on, any event can go to any channel, and the
  preview shows where. New: the **daily summary** — most players online, who
  played and how many were new, kills and the top killer, uptime.
- **Pictures in their places**: Gameplay's temperature chart heads both rows
  of months and fits a phone, the stamina chart sits beside the stamina
  numbers, the hit indicator's master switch comes first and dims what it
  governs; on the Server page voice chat and the login queue stand beside
  their settings; mission tiles are tidy on phones.
- **Faster**: a parsed `types.xml` / `cfgspawnabletypes.xml` is kept until the
  file changes, so Attachments, Vehicles, Zones, Types, Economy and the
  loadout catalog open several times faster; the mission is validated in the
  background after start, so the Validator and Health open at once.
- **DayZ's worker threads**: `dayzsetting.xml` decides how many the server
  uses (`maxcores − reservedcores`) and ships with a single one on any
  machine. Server → Performance shows the count, recommends what fits the
  cores DayZ may use (at most 8 — the engine uses no more) and writes it.
- **More of serverDZ.cfg on the Server page**, checked against the server's
  own program and scripts: `respawnTime`, `maxPing`, `pingWarning` /
  `pingCritical` / `serverFpsWarning`, `enableDebugMonitor`, `BattlEye`,
  `speedhackDetection`, `shotValidation`, `allowFilePatching`,
  `multithreadedReplication`, `simulatedPlayersBatch`, the `networkRange*`
  bubble, `defaultVisibility` / `defaultObjectViewDistance`,
  `timeStampFormat`, `logFile` and, for servers without cfggameplay.json,
  `disableBaseDamage` / `disableContainerDamage` / `disableRespawnDialog` —
  each with its explanation; “default” takes a line out of the file again.
- **Phones**: the top bar keeps the server's name readable (the status shows
  as its coloured dot), bars with a button wrap, and two pictures to choose
  from sit side by side.
- All 23 languages updated.
- **Server messages** — a new page for `messages.xml`: a welcome after
  joining, reminders on a timer and DayZ's own restart countdown, with the
  variables (`#name`, `#tmin`) and what players will read; advanced: the
  schedule of one restart cycle, every message with all its settings, checks
  and the XML. When the countdown shuts the server down the panel starts it
  again and logs a restart, not a crash, and it warns when the panel's own
  restarts would fight it. `motd[]` is on the Server page too, and the two
  pages point to each other. A save keeps the file's comments where they are
  and its line ends; text typed in the XML tab counts as unsaved, and Save
  writes it as typed.
- **Globals, redone — in two views**: *Visual* (pick a feel — Vanilla,
  Chilled PvE, Fast PvP, Hardcore — and see what it changes before it is
  applied; infected and animals as crowds; the loot condition as one bar with
  two handles; how long things stay on a time scale; the join/leave timers;
  the territory flag as a timeline) and *All variables*, the full list, where
  a search goes. The choice is remembered. The "changed" count and "All to
  defaults" follow the values as they are (they needed a reload), and a save
  changes only the values — comments and the file's layout stay (it used to
  rewrite the whole file). `TimeHopping` and `TimePenalty` were explained the
  wrong way round — fixed.
- **Gameplay**: still one form, with pictures where they help — the
  mission's own map beside the map switches, the year's temperatures as a
  chart you edit (colder, warmer, vanilla), and a line under switches saying
  what they mean for players.
- **Types, table first**: one line of numbers above the table (the charts —
  nominal by category, the tier spread, click to filter — open from it),
  problem/changed filters with counts, a quick boost (×1.5–×10) of the ticked
  rows in the bottom bar, undo/redo, Import (a file, or `<type>` entries
  pasted, with a preview), export, the editor in the middle of the screen
  (it opens wide, with the item's numbers, where it spawns and its flags in
  sections). An edit
  changes only its own lines of the entry — a number, a usage or tier added
  or removed, the flags, the category — so comments inside an entry (a
  commented-out usage, a note) survive any edit. On laptop screens the tier
  and restock columns step aside (both stay in the editor).
- **Contaminated zones**: loot picked like the player loadout, each item with
  its condition and how full it spawns ("map-wide": they belong to the item).
  Leaving with unsaved loot asks first and Ctrl+S saves it too — it used to be
  lost without a word; saving the loot no longer reloads the page.
- **SteamCMD**: removing a downloaded mod asks whether its download goes too;
  the card lists the installed Workshop mods; a removed mod is no longer
  offered for reinstall.
- **Maps**: the land outline draws the coastline over a picture instead of
  covering it; an uploaded picture can be lined up with the Buildings layer.
- **Validator**: event spawns without positions and events defined by mods
  are no longer called errors; a hint when DayZ gets one worker thread.
- **World backups**: the world save (players, bases, vehicles) zipped while
  the server is down for a restart, with a one-click restore. Each backup is
  named after its mission (`dayzOffline.chernarusplus-storage_1-…`), so
  another map's world is never restored over this one, and "Keep" thins out
  only the automatic backups — the ones made by hand stay. "How often" and
  "Keep" rest while it is off; before the server's first run the panel says
  there is nothing to back up yet.
- **Server page**: object streaming (`networkObjectBatch…`) and the network
  range under one closed *Advanced* block that says how many of its values
  the file sets; the ping limits in the order they bite (warning, critical,
  kick); the Steam query port with the general settings; one note on the
  group when cfggameplay.json overrides settings, instead of a link on each.
- **Mods**: without a mod source, "Install and update mods" is disabled and
  the page asks for a source once, not twice.
- **Saves change only what you edited**: a zone's loot condition is written
  into that item's own `<damage>` line of cfgspawnabletypes.xml (the whole
  entry was rewritten — spaces in a tab-indented file, its comments gone —
  and clearing it removed every entry of that name); commented-out `motd[]`
  lines stay comments; a variable defined twice in globals.xml keeps the
  edit; saving all of types.xml at once takes a second instead of a minute,
  and a pasted entry whose name differs only in case replaces the file's
  instead of adding a second one.
- **Fixes**: Ctrl+S in a field saves what was just typed (it saved without
  it); toasts no longer cover the Save bar; locked fields look locked; RCon's
  "show password" button no longer jumps; "Show the first steps again" works
  again; the Zones page fits a phone in every language; the guide no longer
  says an item without a usage cannot spawn (it is only never placed in
  buildings — infected, cargo and events still bring it); an emptied Server
  field whose hint says "default" takes the line out of the file (it kept the
  old value), an emptied number DayZ needs is refused instead of reported as
  saved, and ping limits out of order get a word; Stop in the 10 seconds
  after the restart countdown calls the restart off; uninstalling a mod with
  its download while SteamCMD is busy is refused before anything is removed;
  "Forget" clears the Steam sign-in wherever SteamCMD keeps it, and a
  password starting with "+" (SteamCMD reads it as a command) points to the
  terminal sign-in; the chat CSV no longer lets a message run as a formula in
  Excel; Undo and Redo work with any keyboard layout, a type deleted in the
  editor no longer comes back with Undo, and Ctrl+S in an editor saves the
  editor; a small new zone can be dragged (its resize handle sat on it);
  picking an item's own range again on Zones restores it; the message cards
  and the advanced list show the same numbers; toasts sit above the Save bar
  instead of over the page header. Every section was clicked through by a
  script, the save flows were tested end to end.

## 1.2.1 — every map drawn (2026-11-09)

- **Sakhal and Nasdara are drawn too.** Their world files come encrypted (the
  DLC maps ship as `.ebo`, which the panel never opens), so they are drawn
  from what the server has in the open: the **navigation mesh** the AI walks
  on — relief, sea depths, rivers and ponds, the floor of every building —
  and the **mission's files** — forests from the stumps and fallen trees of
  `mapgroupcluster*.xml`, gravel and dirt roads from its road pieces, land
  from `areaflags.map`. No asphalt roads or place names on these maps: they
  exist only inside the encrypted world.
- **Modded maps**: a terrain file of a version the panel cannot read falls
  back to the navigation mesh, so every map with one gets its drawing by
  itself; a modded map with tree models of its own gets its forests from the
  mission's clusters.
- Audit: the whole code base passes Go's race detector (`go test -race`); a
  launcher test no longer depends on how fast a helper process starts.

## 1.2.0 — “The November Update” (2026-11-09)

### Maps drawn from your server's own files

- **Every map page shows the real world**: relief with contour lines, sea
  depths, lakes and rivers, forests, roads by class, railways, power lines and
  the outline of every building — with the world's place names (towns,
  villages, hills, bays) in the panel's language.
- It is drawn **once, on this computer, by itself** the first time a map page
  opens (about 15 seconds), from the world file the server loads anyway; a
  game update draws it again. Nothing is downloaded, shared or shipped with
  the panel. The layers panel has “Draw again”, and your own picture still
  replaces it if you prefer one.
- Works for Chernarus, Livonia and modded maps that come as normal PBOs;
  encrypted DLC worlds (Sakhal, Nasdara) keep the mission's land and buildings
  layers. Mission cards on the Server and Missions pages show the drawn map.

### Steam Workshop and SteamCMD

- **SteamCMD keeps its sign-in for real.** After the panel restarted it asked
  for the password — and a Steam Guard code — again, although SteamCMD still
  had the login; the saved sign-in now counts, so downloads and updates just
  run. The panel asks again only if Steam ends that sign-in.

- **A pasted link downloads that mod — not others.** The panel took every item
  linked on a mod's page (its required items, the author's other mods) as if
  the page were a collection, so pasting one mod could download a different
  one. Steam's own API now says what a collection is.
- **Required items come along**: CF and other mods a mod needs are added to
  the list, marked “needed by …”. Links copied from the Steam app
  (`steam://url/CommunityFilePage/…`) work too.
- **“Outdated” means outdated.** The update check compares Steam's content id,
  which changes only with the files, with what Steam, SteamCMD and the panel
  noted when the mod was downloaded and installed. An edited description or a
  slow upload no longer flags a mod that is current.
- **Updates land in the right folder**: the folder the server already has for
  that mod (`@CF` stays `@CF`) instead of a second copy nothing loads; a
  different mod with the same name is never overwritten. Big downloads that
  time out are tried again.
- **Update from the mods table**: with the Steam Workshop source, Update on a
  Workshop mod downloads its current version with SteamCMD and installs it in
  place. “Check Steam” also says when a newer copy is already downloaded.

### Mods

- **Loaded both ways**: a mod can be loaded for players (`-mod`) and by the
  server (`-serverMod`) when it asks for that. Switching one on asks whether
  to move the mod or keep both; such mods carry a “mod + server mod” tag, and
  the validator no longer calls them duplicates.

### Contaminated zones (new page under Maps)

- The gas zones of `cfgeffectarea.json` on the map: click to add, drag to
  move, drag the edge to resize, every setting of a zone editable (fields the
  page does not know are kept).
- Safe positions — where a player who logs in inside a zone is moved to.
- The dynamic gas zones: their event (how many, how long) and their spots.
- The loot inside the zones: the items with the `ContaminatedArea` usage, how
  many of each, added or removed.

### Vehicles and wipes

- **The numbers explained** as they are typed: the economy keeps “On the map”
  of each vehicle, “Respawn below” only says when it tops up (lowering it
  removes nothing), and the colours' Min and Max must leave room — with a
  warning when they contradict each other.
- **Wipe → World only**: bases, vehicles, tents and loot reset while players
  keep their characters (`players.db` stays). Cars already spawned stay until
  destroyed — this applies new vehicle numbers at once. Undo works for it too.

### Desktop window

- A page that stops responding (a white window) is reloaded, then the window
  is replaced by a new one, by itself.
- The tray icon comes back after Windows Explorer restarts — a window hidden
  in the tray used to be lost with it. The tray menu has “Reload the window”.

### Server and Gameplay

- **DayZ 1.30 third person**: the game replaced `disable3rdPerson` with
  `thirdPersonView`, which adds a third choice — third person in vehicles
  only. The panel offers and writes the new setting when the server knows it,
  and removes the old one so the two never disagree.
- **Pictures**: the camera (third person, first person, vehicles only), the
  crosshair, the nights, voice chat with its quality slider and the login
  queue are drawings on the Server page; Gameplay draws the year's
  temperatures as a chart and how long a player sprints carrying 0–30 kg.
- **Validator**: `cfggameplay.json` settings DayZ does not read — a typo, a
  retired key (Bohemia's own template has one) — are listed with the setting
  meant. The list comes from the server's own game scripts, so it follows
  every game update.
- Map pages load faster: pictures are no longer compressed a second time on
  their way to the browser.
- All 23 languages updated.

## 1.1.0 — “The Halloween Update” (2026-10-29)

### Vehicles, attachments and presets — like the player loadout

- **Vehicles** works like the player loadout: a tab per vehicle, the car drawn
  from above with a tile per part (wheels, doors, hood, trunk lid, lights,
  battery, plugs, radiator), a tab per colour, and the settings beside it.
  A click on a part opens it in a dialog; empty slots add parts from the game's
  own list; “All colours” sets how complete every colour spawns; “Fill empty
  slots” puts the right part in each. **What's in the trunk** is edited the same
  way, and a weapon in the trunk gets attachments just like in the loadout: the
  “Attachments” button on its row edits the weapon's own entry, which DayZ uses
  wherever that weapon spawns. Boats, trucks and motorbikes have their own
  drawings.
- **Attachments** draws the item with its slots too, and every group — on the
  item and inside it — is a list of rows with the item's icon, name and class,
  its weight and real chance, added and swapped from the catalog instead of
  typing class names. Helmet visors and mouth guards light up on the drawing;
  slots it has no picture for show as dots under it.
- **Presets** edits its items with the same rows.

### Player loadout

- **Attachments no longer spawn ruined**: the panel saved the parts on a
  weapon or a vest without a condition, and DayZ made them ruined. Every item
  now has its own — pristine and full unless you choose otherwise — and
  loadouts saved earlier are fixed by themselves before the next server start
  (with a backup; the validator lists them too).
- **Hotbar keys for nested items**: a pistol in a vest's holster (or anything
  attached to clothing) can sit on a hotbar key — DayZ sets keys at any depth.
- **Loaded weapons**: a weapon with a magazine spawns loaded, a round in the
  chamber — nobody presses R. A Load button and “loaded / empty” marks show it.
- **Round in the chamber — your choice**: a switch under every loaded weapon.
  Off, the magazine goes in full and the player chambers a round with R. It
  applies to that weapon in every loadout, through the panel's server-side mod.
- **DayZ's attachment rules**: a bayonet and a suppressor or muzzle brake
  exclude each other, and a weapon light needs a handguard with a rail. The
  editor warns on the tile, offers to replace or to add the rail handguard, and
  saves parts in the order DayZ needs (handguard before its light).
- **Fresh character: food, water, warmth** — set how every new character
  starts (fed, watered, warmed up), applied by the panel's server-side mod.

### Stability and mods

- **The manager comes back by itself**: a small guardian starts it again (in
  the tray) if it stops without being closed — at most three times in
  15 minutes; the dashboard says so, with Windows' own crash record when there
  is one. It can be turned off in Settings → General.
- **Mods from !Workshop install again**: mods the DayZ Launcher links as
  junctions showed 0 B and failed with “copy mod: read …: Incorrect function”.
- **Steam Workshop download list**: remove rows, clear the list, and install a
  mod again after it was deleted from the server.
- **Choosing Steam Workshop as the mod source** no longer fails with
  “unknown mod source "steamcmd"”.

### Also new

- **Globals — “At a glance”**: sliders with pictures for the main numbers —
  infected and animals on the map, the condition loot spawns in, how far from
  players infected appear, how long a character stays after leaving, how often
  a base flag must be raised. The field below follows the slider.
- **Gameplay → Interface** is picked from pictures too: the hit indicator's
  look and behaviour (in the colour you set), the map (full screen or in the
  hands) and the glow around players.
- **Night lighting** on the Gameplay page is picked from four pictures of the
  same night, a candle showing how dark each one is.
- **Time of day** on the Server page is drawn: the sky at the start time, how
  long a day and a night last in real time.
- Neater forms: the loadout's first step and the weather smoothness row line up.
- All 23 languages updated.

### Earlier in 1.1

- **The manager no longer “closes by itself”**: most often that was Windows
  going to sleep. While a DayZ server runs the manager keeps the computer awake
  (Settings → General), remembers how it was closed and says so on the
  Dashboard; a crash writes the exact error to `crash.log`.
- **Steam Workshop as a mod source**: choose “Steam Workshop (direct
  download)” and update checks, “Install & update mods” and the update before
  restarts all go through SteamCMD.
- **Attachments in the player loadout**: the item is drawn with its slots
  (optics, muzzle, buttstock, magazine, a vest's pouches) offering the parts
  that fit according to the game files; characters are named; the page opens
  at once.
- **Weather**: the day animation can be stopped and the white marker dragged to
  any moment; manual weather is drawn as a scene with wind, rain, snow and fog.
- **Validator** in your language, with proper plural forms and a new auto-fix
  for repeated `cfgspawnabletypes.xml` entries.
- **Presets, Types, Attachments and Loot economy** share one style: tables,
  category colours and icons, chance bars, and a forecast when scaling loot.
- **Direct mod download from the Steam Workshop**: Mods → Direct download
  fetches mods straight onto the server with Valve's SteamCMD — no DayZ client
  and no download folder. Sign in once with a Steam account that owns DayZ (the
  password goes only to SteamCMD and is never stored; Steam Guard codes work).
  It also checks installed mods for updates.
- **New player loadout editor**: a survivor with every slot, an item picker
  built from the server's game files and mods, items in the hands and on the
  hotbar (1–0), condition, amount and contents per item, several kits.
- **Day & Night**: the sky, sunrise and sunset for the map, real-time day and
  night length including restarts, ready-made feels.
- **Vehicles**: drawings of the cars and fuel/coolant at spawn (a tiny
  server-side mod the panel generates; players need nothing).
- **Maps**: a ruler and shared admin markers on every map; the Heatmap adds
  building, raids and stashes from the admin log; the Live map shows trails.
- **Players**: message everyone, kick everyone and lock joining; CSV export;
  profiles list accounts from the same IP and their base-building history.
- **Phone access after the PC restarts** comes back by itself (the UPnP
  forward follows the new address; the public address is remembered and
  checked).
- **Player loadout without surprises**: “Enable” reconnects the loadout files
  after a server update (no more “fresh_spawn.json already exists”), the page
  shows unconnected files and broken entries, and the condition of carried
  items really applies.
- **After a DayZ server update** the manager puts back the RCon password, the
  mod-vehicle registration and the loadouts before the next start; the
  validator reports such cases with a Fix button.
- **Live map**: everyone's position every 5 minutes (the `adminLogPlayerList`
  switch), no logged-out or dead players, the map sized to the window.
- **Nasdara**: a drawing of the new map, its size and lighting; the Gameplay
  page knows the new DayZ 1.29 settings.
- **Panel access and HTTPS** apply at once, without restarting the manager.
- **Autostart** with Windows/Linux and starting the server with the manager;
  a ready systemd service for Linux without a desktop.
- **Mod vehicles** can be deleted; redesigned Types, Globals, Events and
  Presets pages; “Getting started” can be removed for good.
- **`dayz-manager-windows.zip`** — both Windows programs in one archive.

## 1.0.0 — “The October Update” (2026-10-14)

- **Multi-server**: several DayZ servers in one panel. The **Servers** page
  adds a server folder you have, or creates a new server as a copy of an
  existing one (free ports, a fresh world), and shows state, players, ports and
  port conflicts ("Assign free ports"). The server menu in the top bar switches
  the panel; each server keeps its own settings, mods, players, bans, chat,
  backups, schedule and Discord, while the login, remote access and language
  are shared.
- **Players**: tabs for all players (search, sorting), online now (ping, IP,
  GUID; message, kick, ban), bans (list with history, ban by Steam64 / ID /
  GUID / IP) and the kill feed; a profile with IDs, the current ban and the
  moderation history.
- **Bans that work**: from 1 hour to 30 days, permanent or custom, with a
  reason; the ban goes into the server's own `ban.txt` by player ID (takes
  effect at once) and into BattlEye by GUID; timed bans end automatically.
- **Discord**: embeds with the server's name, a choice of events (online,
  restarts with the reason, crashes, mods, backups, wipes, joins/leaves, PvP,
  chat, bans and kicks), a role ping on crashes, a separate player-activity
  channel, the bot's name/picture/language and a live status message.
- **Two builds** — a desktop app in its own window (`dayz-manager-panel`) and a
  browser build (`dayz-manager-web`), both for Windows and Linux.
- **Linux**: mod names lowercased automatically, Steam / SteamCMD / Flatpak /
  Snap libraries detected, the whole process group stopped cleanly.
- **Mod source of your choice**: the game client, any folder of `@mods` or
  SteamCMD's `workshop/content/221100`, or server-only (hosting without the game).
- **Restarts**: the countdown comes from the server (players and the panel see
  the same time), kick everyone N seconds before a restart and lock the server,
  your own warning text, a clean `#shutdown` that saves the world; restarting
  the manager picks the running server up again. CPU affinity and priority.
- **Real maps from your own mission**: terrain (`areaflags.map`), loot tiers,
  buildings, contaminated areas, territories; world size detected automatically.
- **Event spawn editor** with exact X / Y / Z (height included) and pasting a
  list of coordinates; new **Vehicles** and **Missions** pages. A map mission
  carried inside a mod (a folder or a .zip) is copied into `mpmissions`
  automatically when the mod is installed or updated; missions can also be
  imported from a .zip or a folder.
- **Validator 2.0** — grouped by problem, with a one-click fix for each.
- **RCon without "authentication failed"**: the panel logs in with the password
  BattlEye loaded at start (`beserver_x64_active_*.cfg`) and says plainly when
  a new password is waiting for a restart.
- **Pages rebuilt** — Events, Gameplay (readable names, descriptions and DayZ's
  default values), Vehicles, Weather & time, Loot economy, Types, Logs, Admin
  log, Players, Chat, the Discord settings (icons and a message preview) and
  more — after an audit from screenshots, with phone layouts.
- **Plurals in every language**: "1 point / 4 points", "1 точка / 4 точки / 5 точек".
- **The app feels installed**: on Windows, Start menu and desktop shortcuts and a
  window that remembers its size and place; on Linux, its own window (WebKitGTK).
- A getting-started checklist, "listed in the server browser" status via the
  Steam query, Types filtered by item kind, "Open folder" and Refresh buttons.

---

# Русский

[English version ↑](#english)

## 1.3.0 — Новогоднее обновление (29.11.2026)

**Файлы обновлены 03.12.2026** — версия та же; скачайте заново, если брали
1.3.0 раньше:

- **Сервер с безопасной зоной или ареной снова запускается.** DayZ отклонял
  серверный мод панели с ошибкой «Formula too complex» (dzm_arena.c), как
  только включалась безопасная зона или арена. Теперь каждый скрипт, который
  пишет панель, проверяется на ограничения компилятора DayZ (число операторов
  в одном выражении, без тернарного оператора, без повторного объявления
  переменной в методе); один запуск сервера из панели переписывает мод.
- Имя сервера или пароль с кавычкой больше не получают лишнюю кавычку при
  каждом сохранении serverDZ.cfg.
- Комментарий в messages.xml всегда остаётся правильным XML (без `--`).
- Названия арен и безопасных зон записываются в файлы мода с `&`, `<` и `>`
  как набраны, а не escape-последовательностями вида `\u0026`.
- Свой файл types с `&` в имени регистрируется в cfgeconomycore.xml
  экранированным, а имена, которые придумывает панель, в этом не нуждаются.
- «Исправить всё возможное» в Валидаторе считает только то, что исправит.
- **Редактор Types снова открывается по центру экрана** — широким окном, как
  просили многие админы, а не панелью у правого края.

**Что принёс 1.3.0:**

- **Арена: несколько арен в ротации.** Когда раунд заканчивается, следующий
  играется на следующей арене списка — или на случайной другой, не два раза
  подряд; число задаёт, сколько раундов идёт на каждой арене. У каждой арены
  свой круг, точки появления, место ожидания и высота; порядок меняется
  перетаскиванием строки (или стрелками), арену можно оставить, но вывести из
  ротации. Игроки видят название следующей арены в конце раунда; страница и
  Discord показывают, на какой арене прошёл раунд.
- **Щелчок по карте сразу ставит точку**: на странице «Арена» щелчок
  добавляет точку появления в редактируемую арену (первый щелчок ставит новую
  арену, и карта приближается к ней); инструменты центра, места ожидания и
  высоты ставят одну вещь и возвращаются обратно. В «Безопасных зонах» щелчок
  по карте сразу добавляет зону.
- **Логи: причина сбоя.** Когда сервер падает, панель читает логи этого
  запуска — отчёт DayZ о сбое, RPT, лог скриптов — и говорит, почему: ошибка
  скрипта, ошибка доступа к памяти, бесконечная рекурсия, нехватка памяти,
  нескомпилированные скрипты, недостающий аддон, сообщение об ошибке,
  закрытое окно. Называется **мод**, на который указывает стек скрипта
  (начало пути скрипта — префикс PBO мода), где это случилось и строки, на
  которых основан вывод; кнопки открывают отчёт о сбое или RPT того запуска.
  **Ошибки скриптов текущего запуска посчитаны по модам** — сразу видно, какой
  мод засыпает лог. Сообщение о падении в Discord тоже несёт причину и мод.
- **Валидатор: исправляет всё, что попало дважды.** Новые проверки с
  автоисправлением: файл, дважды зарегистрированный в cfgeconomycore.xml;
  файл types — копия другого («X - Copy.xml», скопированный types.xml —
  откладывается, не удаляется); предмет, событие, пресет или запись
  cfgspawnabletypes.xml, повторённые слово в слово, — в одном файле или в более
  позднем файле любой папки; предмет дважды в одном файле types — сводится в
  запись, которую использует DayZ; событие дважды в cfgeventspawns.xml и одна
  точка дважды; параметр serverDZ.cfg, заданный дважды (остаётся последнее
  значение — то, что читает игра). Автоисправление никогда не меняет того, что
  в итоге использует игра: более поздний файл, который меняет предмет или
  событие, — это переопределение (так моды меняют лут), оно только
  показывается, как и повторы с разным содержимым. Перед исправлением каждый
  файл копируется в резерв.
- **«Моды → Добавить лут мода» принимает только таблицы лута.** Файл
  проверяется по содержимому, как бы он ни назывался: .xml, .txt или .json со
  списком `<types>` — или «голыми» записями `<type>` для вставки, или
  несколькими списками в одном файле, или в UTF-16 — устанавливается как
  чистый XML types; JSON, другой XML (events, spawnabletypes) и текст
  показываются отдельно с причиной, почему нельзя. Диалог показывает,
  сколько в файле предметов, какие уже есть в луте миссии и что заменит
  установка. Сервер проверяет ещё раз: JSON больше не может оказаться
  зарегистрированным как types.
- **Анонсы переехали в «Сообщения сервера»**: объявления панели через RCon (в
  заданное время и каждые несколько минут) теперь под сообщениями, которые
  показывает сама DayZ, сохраняются сразу и меняются при работающем сервере.
  В «Настройки → Рестарты и расписание» остались рестарты.
- Страница «Сервер» открывается сразу и в первый раз (программа сервера
  больше не читается целиком, чтобы узнать, какие параметры она знает).
- **Обновление сервера** — новая страница: сам сервер DayZ устанавливается
  и обновляется через SteamCMD панели (тот же SteamCMD и аккаунт Steam, что в
  «Моды → Прямая загрузка»; Steam отдаёт сервер только аккаунту, у которого
  есть DayZ). Папка без сервера получает его — первый запуск менеджера в
  пустой папке это предлагает, — а **«Серверы → Добавить сервер → Скачать
  через SteamCMD»** создаёт чистый сервер в новой папке, на свободных портах,
  сразу в панели. Обновления — вручную (**«Обновить сейчас»** при
  остановленном сервере или **«Обновить при рестарте»** после обычного
  отсчёта) или сами: **«Только уведомлять»** проверяет Steam и сообщает о
  новой сборке — на странице, на Панели и в Discord — и ждёт вас (крупному
  патчу сначала могут понадобиться новые файлы миссии и моды); **«Устанавливать
  автоматически»** перезапускает сервер с отсчётом и ставит сборку, пока он
  выключен. Стабильная или экспериментальная ветка. **Ваши правки в файлах
  сохраняются**: перед каждым обновлением панель откладывает serverDZ.cfg,
  миссии, dayzsetting.xml и другие конфиги, возвращает каждый, который вы
  меняли, и оставляет рядом новую версию от Bohemia — **«Сравнить»** и
  **«Взять версию Bohemia»**, когда нужны её изменения; файлы, которые вы не
  трогали, получают новую версию. Сохранения мира не трогаются никогда.
- В **Инструкции** девятнадцать глав: новые — об установке и обновлении
  сервера, о глобальных переменных и геймплее, о сообщениях сервера и об арене
  с безопасными зонами. У главы про RCon своя картинка, в «Обвесах» снова
  видно оружие со слотами, в «Наборе игрока» — фигуру персонажа.
- **Сравнение** (бэкапов и обновлений) показывает изменения, далеко
  разнесённые по большому файлу, — отредактированный types.xml рядом с новым
  от Bohemia, — а не «слишком большая разница».
- **Арена (Deathmatch)** — новая страница: раунды на круге карты в пяти
  режимах — каждый сам за себя, командный бой (Красные и Синие, с повязками
  своего цвета), последний выживший, Gun Game и Царь горы. Круг, точки
  появления (в командном бою — свои у каждой команды), место ожидания и
  высота ставятся на карте; длина раунда, отсчёт, убийства или очки для
  победы, защита после появления (снимается первым выстрелом) и граница — в
  форме. **Мгновенный респавн**: смертельное попадание отменяется, и игрок
  сразу на точке появления — вылечен, магазины полные, без экрана смерти и
  без трупа. Наборы берутся со страницы «Набор игрока», уведомления
  появляются у игроков на экране, на странице — счёт в реальном времени,
  последние раунды и убийства, итоги раундов уходят в Discord. Одним щелчком
  записывается то, что нужно серверу с ареной (без задержки возрождения, без
  таймеров входа, без заражённых). Всё работает через собственный серверный
  мод панели: игрокам ничего скачивать не нужно.
- **Безопасные зоны** — новая страница: круги на карте, где игроки не могут
  ранить друг друга (или где вообще ничто не наносит урона), с уведомлением
  при входе и выходе, и защита свежего персонажа на несколько секунд — против
  убийств на спавне.
- **SteamCMD на Linux снова входит.** Рабочий сохранённый вход панель
  называла «нет сохранённого входа»: на Linux SteamCMD раскрашивает вывод
  даже в канал, и коды цветов прятали от панели `OK`. Теперь вывод очищается
  перед разбором (спасибо за подробный отчёт). Неудачная *загрузка* больше не
  принимается за неудачный *вход*; Linux без 32-битных библиотек SteamCMD
  получает подсказку, что установить (`lib32gcc-s1`); панель, запущенная
  службой без домашней папки, тоже может пользоваться SteamCMD.
- **Вход через терминал на сервере.** Панель, открытая по обычному HTTP с
  другого устройства, пароль Steam не принимает, поэтому карточка показывает
  команду для сервера — пароль и код Steam Guard вводятся там, — а затем
  проверяет вход по имени аккаунта. Это путь для серверов на Linux без
  рабочего стола.
- **Карточка SteamCMD переделана**: когда всё настроено, SteamCMD и аккаунт
  помещаются в одну строку; кнопки не растягиваются и переносятся на
  телефоне; ввод не сбивается во время загрузки, а вставленные ссылки
  переживают перерисовку страницы; обновление не показывает 100 % до начала;
  при нескольких модах видно «готово N из M» и общий размер; ошибки — на
  языке панели; «Выйти» больше не ждёт конца загрузки.
- **Рисуются все карты, и модовые тоже.** Мир ищется во всех папках модов —
  в том числе в папках с @модами вроде `!Workshop` и в модах, подключённых из
  других мест, — и находится, как бы ни назывался файл рельефа. Страница
  **«Миссии»** в фоне рисует карты всех установленных миссий (а не только
  активной); плитка обновляется сама, когда карта готова, умеет перерисовать
  её и сообщает, если мир не найден.
- **Набор игрока: поношенное — значит поношенное.** DayZ считает всё выше
  70 % здоровья новым, а «Изношенное» в панели было 70–90 % — поношенная
  одежда выходила новой. Теперь «Изношенное» — 55–65 %, «Повреждённое» —
  35–45 %, в меню видны проценты, а набор, сохранённый прежней версией, при
  открытии говорит об этом и исправляется одним щелчком (это предлагает и
  валидатор). Сам по себе ничего не меняется: 45–65 % — это и собственный
  диапазон ванили для новых персонажей.
- **История чата** — новая страница: всё, что писали игроки, с поиском сразу
  по всем дням — по словам, игроку, каналу и датам, — кто писал больше всех и
  выгрузка в CSV. Сообщения, которые сервер пишет в админ-лог, тоже попадают
  сюда, без повторов. В последних событиях на панели управления снова видны
  последние сообщения чата.
- **Каналы Discord**: свой вебхук для каждого типа сообщений — для игроков
  (онлайн, рестарты, вайпы, живое сообщение статуса), тревоги, подключения,
  килфид, чат из игры, модерация — у каждого кнопка «Проверить»; пустой канал
  передаёт сообщения дальше, любое событие можно отправить в любой канал, а
  превью показывает куда. Новое: **итоги дня** — пик онлайна, сколько играло
  и сколько новых, убийства и лучший по ним, аптайм.
- **Картинки на своих местах**: в «Геймплее» график температур стоит над
  обеими строками месяцев и подстраивается под телефон, график выносливости —
  рядом с её числами, главный переключатель индикатора попаданий стоит первым
  и приглушает зависимые настройки; на странице «Сервер» голосовой чат и
  очередь входа — рядом со своими настройками; плитки миссий аккуратны на
  телефоне.
- **Быстрее**: разобранный `types.xml` / `cfgspawnabletypes.xml` хранится, пока
  файл не изменится, поэтому «Обвесы», «Транспорт», «Заражённые зоны»,
  «Типы», «Экономика» и каталог набора игрока открываются в несколько раз
  быстрее; миссия проверяется в фоне после запуска, и «Валидатор» со
  «Здоровьем» открываются сразу.
- **Рабочие потоки DayZ**: сколько потоков использует сервер, решает
  `dayzsetting.xml` (`maxcores − reservedcores`), а поставляется он с одним
  потоком на любой машине. «Сервер» → «Производительность» показывает их
  число, советует подходящее под ядра, доступные DayZ (не больше 8 — больше
  движок не использует), и записывает его.
- **Больше serverDZ.cfg на странице «Сервер»**, сверено с программой и
  скриптами самого сервера: `respawnTime`, `maxPing`, `pingWarning` /
  `pingCritical` / `serverFpsWarning`, `enableDebugMonitor`, `BattlEye`,
  `speedhackDetection`, `shotValidation`, `allowFilePatching`,
  `multithreadedReplication`, `simulatedPlayersBatch`, сетевой пузырь
  `networkRange*`, `defaultVisibility` / `defaultObjectViewDistance`,
  `timeStampFormat`, `logFile`, а для серверов без cfggameplay.json —
  `disableBaseDamage` / `disableContainerDamage` / `disableRespawnDialog`;
  у каждого есть пояснение, а «по умолчанию» снова убирает строку из файла.
- **Телефоны**: в верхней панели читается имя сервера (статус — цветной
  точкой), полосы с кнопкой переносятся, две картинки для выбора стоят рядом.
- Обновлены все 23 языка.
- **Сообщения сервера** — новая страница для `messages.xml`: приветствие
  после входа, напоминания по таймеру и встроенный в DayZ отсчёт до рестарта,
  с переменными (`#name`, `#tmin`) и тем, что увидят игроки; в расширенных
  настройках — расписание одного цикла, все сообщения со всеми параметрами,
  проверки и XML. Когда отсчёт выключает сервер, панель запускает его снова и
  пишет «рестарт», а не «падение», и предупреждает, если её собственные
  рестарты будут мешать. `motd[]` — тоже на странице «Сервер», и страницы
  ссылаются друг на друга. Сохранение оставляет комментарии файла на своих
  местах и его переводы строк; текст, набранный во вкладке XML, считается
  несохранённым, и «Сохранить» записывает его как есть.
- **Globals переделаны — в двух видах**: «Наглядно» (выбор стиля — Ваниль,
  Спокойный PvE, Быстрый PvP, Хардкор — с показом того, что он изменит, до
  применения; заражённые и животные толпой; состояние лута — полоса с двумя
  ползунками; «сколько всё лежит» на шкале времени; таймеры входа и выхода;
  флаг территории на линии времени) и «Все переменные» — полный список, куда
  ведёт поиск. Выбор вида запоминается. Счётчик «изменено» и «Всё по
  умолчанию» следят за значениями (раньше требовали перезагрузки), а
  сохранение меняет только значения — комментарии и вид файла остаются
  (раньше файл переписывался целиком). `TimeHopping` и `TimePenalty` были
  описаны наоборот — исправлено.
- **«Геймплей»**: по-прежнему одна форма, а картинки — там, где помогают:
  карта самой миссии рядом с переключателями карты, температуры по месяцам
  графиком, который можно править (холоднее, теплее, ваниль), и строка под
  переключателями о том, что это значит для игроков.
- **Типы — снова таблица в центре**: над ней одна строка цифр (графики —
  nominal по категориям и тиры, клик — фильтр — открываются из неё), фильтры
  «Проблемы» и «Изменённые» со счётчиками, быстрый буст (×1.5–×10) отмеченных
  строк в нижней панели, отмена и повтор, «Импорт» (файл или вставленные
  записи `<type>` с предпросмотром), экспорт, редактор по центру экрана
  (широкое окно: числа предмета, где он появляется и флаги — разделами).
  Правка меняет
  только свои строки записи — число, добавленный или убранный usage или тир,
  флаги, категорию, — поэтому комментарии внутри записи (закомментированный
  usage, заметка) переживают любую правку. На экранах ноутбуков колонки тиров
  и restock уступают место (обе есть в редакторе).
- **Заражённые зоны**: лут подбирается как в «Наборе игрока», у каждого
  предмета — состояние и наполненность («на всей карте»: они относятся к
  предмету). Уход со страницы с несохранённым лутом теперь спрашивает, а
  Ctrl+S сохраняет и его — раньше он молча терялся; сохранение лута больше не
  перезагружает страницу.
- **SteamCMD**: при удалении скачанного мода панель спрашивает, удалить ли и
  загрузку; в карточке — список установленных модов; удалённый мод больше не
  предлагается установить снова.
- **Карты**: контур суши рисует берег поверх картинки, а не закрывает её;
  загруженную картинку можно подогнать под слой «Здания».
- **Валидатор**: точки событий без координат и события из модов больше не
  ошибки; подсказка, если у DayZ один рабочий поток.
- **Бэкапы мира**: сохранение мира (игроки, базы, техника) архивируется, пока
  сервер выключен на рестарт; восстановление в один клик. Каждый бэкап назван
  по своей миссии (`dayzOffline.chernarusplus-storage_1-…`), поэтому мир
  другой карты никогда не восстановится поверх этого, а «Хранить» прореживает
  только автоматические бэкапы — сделанные вручную остаются. «Как часто» и
  «Хранить» неактивны, пока бэкап выключен; до первого запуска сервера панель
  говорит, что сохранять пока нечего.
- **Страница «Сервер»**: передача объектов (`networkObjectBatch…`) и дальность
  сети — в одном свёрнутом блоке «Расширенные», который показывает, сколько
  его значений задано в файле; лимиты пинга по порядку срабатывания
  (предупреждение, красное, кик); порт Steam-запросов — в общих настройках;
  одна пометка на группу, когда настройки берутся из cfggameplay.json, вместо
  ссылки у каждой.
- **Моды**: без источника модов «Установить и обновить моды» неактивна, а
  просьба выбрать источник показывается один раз, а не два.
- **Сохранение меняет только то, что правили**: состояние лута зоны пишется
  в собственную строку `<damage>` предмета в cfgspawnabletypes.xml (раньше
  запись переписывалась целиком — пробелы в файле с табами, без её
  комментариев, — а сброс удалял все записи с этим именем);
  закомментированные строки `motd[]` остаются комментариями; переменная,
  заданная в globals.xml дважды, сохраняет правку; сохранение всего
  types.xml разом занимает секунду, а не минуту, а вставленная запись, имя
  которой отличается только регистром, заменяет запись файла, а не добавляет
  вторую.
- **Исправления**: Ctrl+S в поле сохраняет только что введённое (раньше
  сохранялось без него); уведомления не закрывают панель «Сохранить»;
  заблокированные поля выглядят заблокированными; кнопка «показать пароль» в
  RCon не прыгает; «Показать первые шаги снова» работает; страница «Зоны»
  помещается на телефоне на любом языке; инструкция больше не утверждает, что
  предмет без usage не может появиться (он лишь не кладётся в здания — его
  приносят заражённые, груз и события); очищенное поле на странице «Сервер» с
  подсказкой «по умолчанию» убирает строку из файла (раньше оставалось старое
  значение), очищенное число, без которого DayZ не обойдётся, не сохраняется —
  панель так и говорит, а не пишет «Сохранено», — а пороги пинга не по порядку
  получают предупреждение; «Стоп» в те 10 секунд после отсчёта до рестарта
  отменяет рестарт; удаление мода вместе с загрузкой, пока SteamCMD занят,
  отклоняется до того, как что-то удалено; «Выйти» стирает вход Steam везде,
  где его хранит SteamCMD, а пароль, начинающийся с «+» (SteamCMD считает его
  командой), отправляет ко входу через терминал; в CSV чата сообщение больше
  не может выполниться в Excel как формула; отмена и повтор работают на любой
  раскладке, тип, удалённый в редакторе, не возвращается отменой, а Ctrl+S в
  редакторе сохраняет редактор; маленькую новую зону можно перетащить (на ней
  лежала ручка радиуса); повторный выбор исходного диапазона предмета в
  «Зонах» возвращает его; карточки сообщений и расширенный список показывают
  одни и те же числа; уведомления появляются над панелью «Сохранить», а не
  поверх шапки страницы. Все разделы прокликаны скриптом, сохранения
  проверены от начала до конца.

## 1.2.1 — все карты рисуются (09.11.2026)

- **Сахал и Насдара тоже рисуются.** Их файлы мира зашифрованы (карты DLC
  поставляются как `.ebo`, панель их никогда не открывает), поэтому они
  рисуются по тому, что у сервера открыто: по **навигационной сетке**, по
  которой ходит ИИ, — рельеф, глубины моря, реки и пруды, пол каждого
  здания, — и по **файлам миссии**: леса по пням и поваленным деревьям из
  `mapgroupcluster*.xml`, гравийные и грунтовые дороги по их участкам, суша по
  `areaflags.map`. Асфальтовых дорог и названий мест на таких картах нет: они
  есть только внутри зашифрованного мира.
- **Модовые карты**: если файл рельефа в версии, которую панель не читает,
  карта рисуется по навигационной сетке — так свой рисунок сам получает
  каждый мир, у которого она есть; модовая карта со своими моделями деревьев
  получает леса по кластерам миссии.
- Аудит: весь код проходит детектор гонок Go (`go test -race`); тест запуска
  браузера больше не зависит от скорости старта вспомогательного процесса.

## 1.2.0 — «Ноябрьское обновление» (09.11.2026)

### Карты, нарисованные по файлам самого сервера

- **На каждой странице с картой — настоящий мир**: рельеф с горизонталями,
  глубины моря, озёра и реки, леса, дороги по классам, железные дороги, ЛЭП и
  контур каждого здания — с названиями мест мира (города, деревни, высоты,
  заливы) на языке панели.
- Карта рисуется **один раз, на этом компьютере, сама** при первом открытии
  страницы с картой (около 15 секунд) — по файлу мира, который сервер и так
  загружает; после обновления игры рисуется заново. Ничего не скачивается, не
  отправляется и не поставляется с панелью. В панели слоёв есть «Нарисовать
  заново», а свою картинку по-прежнему можно поставить вместо неё.
- Работает для Черноруси, Ливонии и модовых карт в обычных PBO; зашифрованные
  миры DLC (Сахал, Насдара) остаются со слоями суши и зданий из миссии.
  Карточки миссий на страницах «Сервер» и «Миссии» показывают нарисованную
  карту.

### Steam Workshop и SteamCMD

- **SteamCMD по-настоящему помнит вход.** После перезапуска панели он снова
  спрашивал пароль — и код Steam Guard, — хотя вход у SteamCMD был сохранён;
  теперь сохранённый вход засчитывается, и загрузки с обновлениями просто
  идут. Панель спросит снова, только если Steam завершит этот вход.

- **Ссылка скачивает именно этот мод, а не другие.** Панель принимала все
  предметы, на которые ссылается страница мода (обязательные предметы, другие
  моды автора), за коллекцию — поэтому ссылка на один мод могла скачать
  другой. Теперь, что является коллекцией, говорит API самого Steam.
- **Обязательные предметы добавляются вместе с модом**: CF и другие нужные
  моду моды попадают в список с пометкой «нужен для …». Ссылки, скопированные
  из приложения Steam (`steam://url/CommunityFilePage/…`), тоже работают.
- **«Устарел» значит устарел.** Проверка обновлений сравнивает идентификатор
  содержимого в Steam — он меняется только вместе с файлами — с тем, что
  записали Steam, SteamCMD и панель при скачивании и установке. Правка описания
  или долгая загрузка больше не помечают актуальный мод.
- **Обновления ставятся в нужную папку** — туда, где мод уже лежит на сервере
  (`@CF` остаётся `@CF`), а не во вторую копию, которую никто не загружает;
  другой мод с таким же именем никогда не перезаписывается. Большие загрузки,
  оборвавшиеся по таймауту, повторяются.
- **Обновление прямо из таблицы модов**: с источником Steam Workshop кнопка
  «Обновить» у мода из мастерской скачивает его актуальную версию через
  SteamCMD и ставит на место. «Проверить Steam» также показывает, когда новая
  версия уже скачана.

### Моды

- **Двумя способами**: мод можно загружать и для игроков (`-mod`), и сервером
  (`-serverMod`), если ему это нужно. При включении панель спрашивает,
  перенести мод или оставить оба варианта; такие моды помечены «мод +
  серверный», и валидатор больше не считает их дубликатами.

### Заражённые зоны (новая страница в разделе «Карты»)

- Газовые зоны из `cfgeffectarea.json` на карте: клик добавляет, перетаскивание
  двигает, край меняет размер, все настройки зоны редактируются (поля, которых
  страница не знает, сохраняются).
- Безопасные точки — куда переносит игрока, зашедшего в игру внутри зоны.
- Динамические газовые зоны: их событие (сколько, как долго) и точки.
- Лут внутри зон: предметы с использованием `ContaminatedArea`, сколько
  каждого, добавить или убрать.

### Транспорт и вайпы

- **Числа объяснены** прямо при вводе: экономика держит «На карте» каждой
  машины, «Досоздавать ниже» говорит лишь, когда досоздавать (его снижение
  ничего не убирает), а «Мин.» и «Макс.» цветов должны оставлять место, — с
  предупреждением, когда числа противоречат друг другу.
- **Вайп → «Только мир»**: сбрасываются базы, машины, палатки и лут, а игроки
  сохраняют персонажей (`players.db` остаётся). Машины, которые уже появились,
  остаются, пока их не уничтожат, — так новые числа транспорта действуют сразу.
  Отмена работает и для него.

### Окно приложения

- Страница, которая перестала отвечать (белое окно), сама перезагружается, а
  затем окно заменяется новым.
- Значок в трее возвращается после перезапуска Проводника Windows — раньше
  вместе с ним терялось спрятанное в трей окно. В меню трея есть
  «Перезагрузить окно».

### Сервер и геймплей

- **Третье лицо в DayZ 1.30**: игра заменила `disable3rdPerson` на
  `thirdPersonView` с третьим вариантом — третье лицо только в транспорте.
  Панель показывает и пишет новый параметр, когда сервер его знает, и убирает
  старый, чтобы они не спорили.
- **Картинки**: камера (третье лицо, первое лицо, только в транспорте), прицел,
  ночи, голосовой чат с ползунком качества и очередь входа на странице
  «Сервер» — рисунками; «Геймплей» рисует температуру по месяцам и сколько
  игрок бежит с грузом 0–30 кг.
- **Валидатор**: настройки `cfggameplay.json`, которые DayZ не читает, —
  опечатка или устаревший ключ (такой есть даже в шаблоне Bohemia), —
  показываются с подсказкой нужной. Список берётся из скриптов самой игры на
  сервере, поэтому сам следует за обновлениями.
- Страницы с картами открываются быстрее: картинки больше не сжимаются второй
  раз по пути в браузер.
- Обновлены все 23 языка.

## 1.1.0 — «Хэллуинское обновление» (29.10.2026)

### Транспорт, обвесы и пресеты — как «Набор игрока»

- **Транспорт** устроен как «Набор игрока»: вкладка на каждую машину, машина
  нарисована сверху с плиткой на каждую деталь (колёса, двери, капот, крышка
  багажника, фары, аккумулятор, свечи, радиатор), вкладка на каждый цвет и
  настройки рядом. Клик по детали открывает её в окне; пустые слоты добавляют
  детали из списка самой игры; «Все цвета» задаёт комплектность всех цветов
  сразу; «Заполнить пустые слоты» ставит подходящую деталь в каждый. **Что в
  багажнике** редактируется так же, а оружию в багажнике обвесы задаются как в
  наборе игрока: кнопка «Обвесы» в его строке открывает собственную запись
  оружия, которую DayZ применяет везде, где это оружие появляется. У лодок,
  грузовиков и мотоциклов свои рисунки.
- **Обвесы** тоже рисуют предмет со слотами, а каждая группа — на предмете и
  внутри него — это строки с иконкой, названием и классом, весом и реальным
  шансом; вещи добавляются и заменяются из каталога, а не вводом классов.
  Визор и капа шлема подсвечиваются на рисунке; слоты без картинки
  показываются точками под ней.
- **Пресеты** редактируют свои предметы теми же строками.

### Набор игрока

- **Обвесы больше не появляются испорченными**: панель сохраняла детали на
  оружии и жилете без состояния, и DayZ создавал их испорченными. Теперь у
  каждой вещи своё состояние — новое и полное, если не выбрано другое, — а
  сохранённые раньше наборы исправляются сами перед следующим запуском сервера
  (с резервной копией; валидатор тоже их показывает).
- **Клавиши для вложенных вещей**: пистолет в кобуре бронежилета (и всё, что
  висит на одежде) можно назначить на клавишу — DayZ ставит их на любой
  глубине.
- **Заряженное оружие**: оружие с магазином появляется заряженным, с патроном
  в патроннике, — нажимать R не нужно. Кнопка «Зарядить» и отметки
  «заряжено / не заряжено».
- **Патрон в патроннике — на выбор**: переключатель у каждого заряженного
  оружия. Если выключить, магазин вставлен полным, а патрон игрок досылает сам
  (R). Действует для этого оружия во всех наборах, через серверный мод панели.
- **Правила обвесов DayZ**: штык-нож и глушитель или дульное устройство
  исключают друг друга, а фонарю нужно цевьё с планкой. Редактор предупреждает
  на плитке, предлагает заменить или поставить цевьё с планкой и сохраняет
  детали в нужном DayZ порядке (цевьё раньше фонаря).
- **Новый персонаж: сытость, вода, тепло** — с чем начинает каждый новый
  персонаж (сытым, без жажды, согретым); применяет серверный мод панели.

### Стабильность и моды

- **Менеджер поднимается сам**: небольшой сторож снова запускает его (в трее),
  если он остановился, не будучи закрытым, — не чаще трёх раз за 15 минут;
  панель сообщает об этом вместе с записью Windows о сбое, если она есть.
  Отключается в Настройках → Общие.
- **Моды из !Workshop снова устанавливаются**: моды, которые лаунчер DayZ
  связывает «junction»-ссылками, показывали 0 B и падали с ошибкой
  «copy mod: read …: Incorrect function».
- **Список загрузок Steam Workshop**: строки можно убрать, список — очистить,
  а удалённый с сервера мод — установить снова.
- **Выбор Steam Workshop источником модов** больше не даёт ошибку
  «unknown mod source "steamcmd"».

### Ещё

- **«Глобальные» — блок «Наглядно»**: ползунки с рисунками для главных чисел —
  заражённые и животные на карте, состояние появляющегося лута, на каком
  расстоянии от игроков появляются заражённые, сколько персонаж остаётся в мире
  после выхода, как часто поднимать флаг базы. Поле ниже меняется вместе с
  ползунком.
- **«Геймплей» → «Интерфейс»** тоже выбирается по картинкам: вид и поведение
  индикатора попаданий (в заданном цвете), карта (на весь экран или в руках) и
  свечение вокруг игрока.
- **Освещение ночью** в «Геймплее» выбирается по четырём картинкам одной и
  той же ночи — свеча показывает, насколько темно в каждом режиме.
- **Время суток** на странице «Сервер» нарисовано: небо в момент старта,
  длительность дня и ночи в реальном времени.
- Аккуратнее формы: первый шаг набора и строка плавности погоды выровнены.
- Обновлены все 23 языка.

### Ранее в 1.1

- **Менеджер больше не «закрывается сам»**: чаще всего это был спящий режим
  Windows. Пока работает сервер DayZ, менеджер не даёт компьютеру уснуть
  (Настройки → Общие), запоминает, как был закрыт, и показывает это на Панели;
  при сбое точная ошибка пишется в `crash.log`.
- **Steam Workshop как источник модов**: выберите «Steam Workshop (прямая
  загрузка)» — и проверка обновлений, «Установить и обновить моды» и
  автообновление перед рестартами работают через SteamCMD.
- **Обвесы в наборе игрока**: вещь нарисована, вокруг — слоты (прицел,
  дульное, приклад, магазин, подсумки разгрузки) с подходящими по файлам игры
  деталями; персонажи подписаны по именам; раздел открывается сразу.
- **Погода**: анимацию дня можно остановить, белую метку — тянуть к любому
  моменту; ручная погода нарисована сценой с ветром, дождём, снегом и туманом.
- **Валидатор** на вашем языке, с правильными формами чисел и новым
  авто-исправлением повторов в `cfgspawnabletypes.xml`.
- **Пресеты, Types, Обвесы и Экономика лута** — в едином стиле: таблицы,
  цвета и иконки категорий, шкалы шанса, прогноз при масштабировании лута.
- **Прямая загрузка модов из Steam Workshop**: Моды → Прямая загрузка
  скачивает моды прямо на сервер через SteamCMD от Valve — без клиента DayZ и
  без папки для загрузок. Достаточно один раз войти аккаунтом Steam, у которого
  есть DayZ (пароль уходит только в SteamCMD и нигде не хранится; поддерживаются
  коды Steam Guard). Там же проверка обновлений установленных модов.
- **Новый редактор набора игрока**: выживший со всеми слотами, выбор вещей из
  файлов игры и модов сервера, вещи в руках и на панели быстрого доступа
  (1–0), состояние, количество и содержимое каждой вещи, несколько наборов.
- **День и ночь**: небо, восход и закат для карты, длина дня и ночи в реальном
  времени с учётом рестартов, готовые варианты.
- **Транспорт**: рисунки машин и бензин/антифриз при появлении (маленький
  серверный мод, который создаёт панель; игрокам ничего не нужно).
- **Карты**: линейка и общие метки администраторов на всех картах; на тепловой
  карте — стройка, рейды и схроны из админ-лога; на живой — следы игроков.
- **Игроки**: сообщение всем, кик всех и закрытие входа; экспорт в CSV; в
  профиле — аккаунты с того же IP и история строительства.
- **Доступ с телефона после перезагрузки ПК** восстанавливается сам (UPnP
  переезжает на новый адрес, внешний адрес запоминается и проверяется).
- **Набор игрока без сюрпризов**: «Включить» снова подключает файлы наборов
  после обновления сервера (ошибки «fresh_spawn.json already exists» больше
  нет), страница показывает неподключённые файлы и сломанные записи, а
  состояние вещей в инвентаре теперь действительно применяется.
- **После обновления сервера DayZ** менеджер перед запуском сам возвращает
  пароль RCon, регистрацию транспорта из модов и наборы игрока; валидатор
  показывает такие случаи с кнопкой «Исправить».
- **Живая карта**: позиции всех игроков каждые 5 минут (переключатель
  `adminLogPlayerList`), без вышедших и погибших, карта по размеру окна.
- **Nasdara**: рисунок новой карты, её размер и освещение; страница Геймплей
  знает новые настройки DayZ 1.29.
- **Доступ к панели и HTTPS** применяются сразу, без перезапуска менеджера.
- **Автозапуск** вместе с Windows/Linux и запуск сервера вместе с менеджером;
  для Linux без рабочего стола — готовая служба systemd.
- **Транспорт из модов** можно удалить; обновлены разделы Types, Глобальные,
  События и Пресеты; «Первые шаги» можно убрать насовсем.
- **`dayz-manager-windows.zip`** — обе программы для Windows одним архивом.

## 1.0.0 — «Октябрьское обновление» (14.10.2026)

- **Мульти-сервер**: несколько серверов DayZ в одной панели. Страница
  **Серверы** добавляет существующую папку сервера или создаёт новый сервер
  копией существующего (со свободными портами и чистым миром), показывает
  состояние, игроков, порты и конфликты портов («Назначить свободные порты»).
  Меню сервера в верхней строке переключает панель; у каждого сервера свои
  настройки, моды, игроки, баны, чат, бэкапы, расписание и Discord, а вход,
  удалённый доступ и язык — общие.
- **Игроки**: вкладки «Все игроки» (поиск, сортировка), «Сейчас онлайн» (пинг,
  IP, GUID; сообщение, кик, бан), «Баны» (список с историей, бан по Steam64 /
  ID / GUID / IP) и килфид; профиль с ID, текущим баном и историей модерации.
- **Баны, которые работают**: срок от 1 часа до 30 дней, навсегда или свой,
  с причиной; бан пишется в собственный `ban.txt` сервера по ID игрока
  (действует сразу) и в BattlEye по GUID, временные снимаются автоматически.
- **Discord**: embed-сообщения с именем сервера, выбор событий (онлайн,
  рестарты с причиной, падения, моды, бэкапы, вайпы, входы/выходы, PvP,
  чат, баны и кики), пинг роли при падениях, отдельный канал для игроков,
  имя/картинка/язык бота и живое сообщение статуса.
- **Две сборки** — приложение в своём окне (`dayz-manager-panel`) и браузерная
  (`dayz-manager-web`), обе для Windows и Linux.
- **Linux**: автоматическое приведение имён модов к нижнему регистру, поиск
  Steam / SteamCMD / Flatpak / Snap, корректная остановка всей группы процессов.
- **Источник модов на выбор**: клиент игры, любая папка с `@модами` или
  `workshop/content/221100` от SteamCMD, либо «только сервер» (хостинг без игры).
- **Рестарты**: отсчёт берётся с сервера (игроки и панель видят одно время),
  кик всех за N секунд до рестарта с закрытием сервера, свой текст
  предупреждений, корректный `#shutdown` с сохранением мира; повторный запуск
  менеджера подхватывает уже работающий сервер. Привязка к ядрам CPU и приоритет.
- **Настоящие карты из вашей миссии**: рельеф (`areaflags.map`), тиры лута,
  постройки, заражённые зоны, территории; размер мира определяется сам.
- **Редактор точек спавна событий** с точными X / Y / Z (включая высоту) и
  вставкой списка координат; страницы **Транспорт** и **Миссии**. Миссия карты,
  лежащая внутри мода (папкой или .zip), сама копируется в `mpmissions` при
  установке/обновлении мода; импорт миссии из .zip или папки.
- **Вход в панель по логину и паролю** (по желанию — выбирается при первой
  настройке или в «Настройки → Доступ и безопасность»): пароли хранятся как солёные
  хеши PBKDF2, вход запоминается на устройстве, перебор паролей блокируется,
  список устройств со входом и выход с любого из них. Забыли пароль —
  запустите менеджер с `-reset-login`.
- **Удалённый доступ** («Настройки → Доступ и безопасность»): объясняет, почему
  телефон «уходит в оффлайн» вне дома, и проверяет каждый шаг — режим
  «Интернет» (только со входом), автоматический проброс портов на роутере
  (UPnP), правило брандмауэра Windows, HTTPS на том же порту, проверка белого
  IP / CGNAT с точным адресом для входа снаружи. Может пробросить и игровые порты.
- **Чат**: сообщения из менеджера (свои, личные, объявления, предупреждения о
  рестарте) видны в ленте, а каждый день сохраняется в архив с поиском и
  выгрузкой в .txt.
- **Страница «Сервер»**: миссии из `mpmissions` карточками карт (активная —
  в один клик), `serverDZ.cfg` по группам с переключателями, параметры запуска
  с ограничением FPS сервера (`-limitFPS`) и полем для любых дополнительных
  параметров DayZServer.
- **Настройки по вкладкам**: Общие, Доступ и безопасность, Рестарты и
  расписание, Бэкапы, Discord.
- **Модовый транспорт в «Транспорте»**: события из всех файлов, подключённых в
  `cfgeconomycore.xml`, распознавание машин по запчастям, сохранение в «свой»
  файл; транспорт, для которого мод приносит серверные файлы, добавляется в один
  клик (копируется в папку миссии `dzm_vehicles`).
- **Linux**: окно панели или браузер открываются и при запуске от root/sudo, со
  snap/flatpak-браузерами; в терминале — адрес панели, а на сервере без рабочего
  стола — инструкция (SSH-туннель) и флаги `-set-login`/`-exposure`.
- **FPS сервера на панели** — из строки «Average server FPS» в логе `.RPT`
  (интервал `logAverageFps` задаётся в группе «Лог сервера» на странице «Сервер»,
  нужен флаг `-dologs`).
- **Validator 2.0** — группировка по проблемам и исправление в один клик.
- **RCon без «authentication failed»**: панель входит с паролем, который BattlEye
  загрузил при старте (`beserver_x64_active_*.cfg`), и честно говорит, если
  новый пароль ждёт рестарта.
- **Переделаны страницы** «События», «Геймплей» (понятные названия, описания и
  значения DayZ по умолчанию), «Транспорт», «Погода и время», «Экономика лута»,
  «Types», «Логи», «Админ-лог», «Игроки», «Чат», настройки Discord (иконки и
  предпросмотр сообщений) и другие — по итогам аудита со скриншотами, с
  раскладкой для телефона.
- **Множественное число на всех языках**: «1 точка / 4 точки / 5 точек».
- **Приложение как программа**: в Windows — ярлыки в «Пуск» и на рабочем столе,
  окно запоминает размер и место; в Linux — собственное окно (WebKitGTK).
- Чек-лист «Первые шаги», статус «в списке серверов» через Steam-запрос,
  фильтр Types по типу предметов, кнопки «Открыть папку» и «Обновить».
