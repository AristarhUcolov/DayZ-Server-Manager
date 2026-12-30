/*
  DayZ Server Manager — page layout: the Server page (map choice, serverDZ.cfg,
  launch parameters, performance) and Settings split into tabs.
  Copyright (c) 2026 Aristarh Ucolov. All rights reserved.

  Loaded after app.js / features.js / access.js and sharing their globals.
  Everything that configures the DayZ server itself lives on the Server page;
  everything about the manager lives in Settings, one topic per tab.
*/
'use strict';

// ---------------------------------------------------------------- shared

// configForm wires an auto-saving form for manager.json fields. Controls
// registered on F save 600 ms after the last change by posting ONLY their own
// keys — the backend merges, so a page can never reset fields it does not own.
// onSaved (optional) runs after each successful save, once State.config is fresh.
function configForm(onSaved) {
  const F = {};
  const savedNote = h('span', { class: 'saved-note', i18n: 'settings.saved' });
  const read = (el) => {
    if (el.type === 'checkbox') return el.checked;
    if (el.type !== 'number') return el.value; // text/select + the custom list/radio getters
    // A field cleared mid-edit must not auto-save as 0 (serverPort 0 600 ms
    // after select-all-delete); omitting it keeps the old value.
    const v = String(el.value).trim();
    return v === '' || Number.isNaN(Number(v)) ? undefined : Number(v);
  };
  // What every field held before the first touch, later what was saved. Only
  // what differs is sent: a page left open in another browser must not put its
  // old values over what has been changed since.
  const held = {};
  const hold = () => { for (const [k, el] of Object.entries(F)) if (!(k in held)) held[k] = JSON.stringify(read(el)); };
  // A control can change without being touched first (speech control, a script,
  // autofill): then the stored settings say what it held.
  // (The server leaves out what is empty.)
  const empty = (v) => v == null || v === '' || (typeof v === 'object' && !Object.keys(v).length);
  const same = (k, v) => {
    if (k in held) return JSON.stringify(v) === held[k];
    const was = (State.config || {})[k];
    return (empty(v) && empty(was)) || JSON.stringify(v) === JSON.stringify(was);
  };
  const gather = () => {
    const next = {};
    for (const [k, el] of Object.entries(F)) {
      const v = read(el);
      if (v !== undefined && !same(k, v)) next[k] = v;
    }
    return next;
  };
  const noted = () => {
    savedNote.classList.add('show');
    clearTimeout(save._t); save._t = setTimeout(() => savedNote.classList.remove('show'), 1500);
  };
  const save = async () => {
    const next = gather();
    if (!Object.keys(next).length) { noted(); return; }
    const langChanged = 'language' in next && next.language !== State.config.language;
    try {
      const r = await api.post('/api/config', next);
      // Who may open the panel (and HTTPS) applies at once: the answer says
      // whether the listener moved.
      const access = r && r.accessChange;
      if (access) delete r.accessChange;
      State.config = r;
      for (const k of Object.keys(next)) held[k] = JSON.stringify(next[k]);
      if (access) announceAccess(access);
      noted();
      if (langChanged) {
        await loadI18n(next.language);
        const ls = document.getElementById('lang-switch'); if (ls) ls.value = next.language;
      }
      if (onSaved) onSaved();
    } catch (e) { handleErr(e); }
  };
  let timer = 0;
  const autoSave = () => { clearTimeout(timer); timer = setTimeout(save, 600); };
  const body = h('div', { class: 'section-body' });
  for (const ev of ['pointerdown', 'focusin', 'keydown']) body.addEventListener(ev, hold, true);
  body.addEventListener('change', (e) => {
    if (e.target && e.target.matches('input, select, textarea')) autoSave();
  });
  return { F, body, save, autoSave, savedNote };
}

// announceAccess tells the admin what an access change did: where other
// devices open the panel now, or why the old address was kept.
function announceAccess(a) {
  if (a.error) { toast(t('settings.exposure.failed').replace('{error}', a.error), 'error'); return; }
  if (a.bind !== '') { toast(t('settings.exposure.applied'), 'ok'); return; }
  api.get('/api/network/addresses').then(d => {
    let url = (d.urls || [])[0];
    if (url && a.https) url = url.replace(/^http:/, 'https:');
    toast(url ? t('settings.exposure.appliedLan').replace('{url}', url) : t('settings.exposure.applied'), 'ok');
  }).catch(() => toast(t('settings.exposure.applied'), 'ok'));
}

const isLoopbackHost = (host) => ['127.0.0.1', 'localhost', '::1', '[::1]'].includes(String(host || '').toLowerCase());

// cardTitle: a card heading with an icon from the sprite, in the sidebar's style.
function cardTitle(icon, key, helpKey) {
  const t3 = h('h3', { class: 'card-title' }, [
    h('span', { class: 'card-title-icon', html: svgIcon(icon, 16) }),
    h('span', { i18n: key }),
  ]);
  return helpKey ? withHelp(t3, helpKey) : t3;
}

function field(labelKey, el, hintKey) {
  const id = assocId(el);
  return h('div', { class: 'field' }, [
    h('label', id ? { i18n: labelKey, for: id } : { i18n: labelKey }),
    el,
    hintKey ? h('small', { class: 'hint', i18n: hintKey }) : null,
  ].filter(Boolean));
}

function switchRow(el, labelKey, helpKey) {
  return h('label', { class: 'switch-row' }, [el, h('span', { i18n: labelKey }), helpKey ? help(helpKey) : null].filter(Boolean));
}

// ---------------------------------------------------------------- map thumbnails

// mapThumb draws a small, label-free picture of a world from its built-in
// schematic (land, relief, lakes, rivers) — or a neutral tile with the
// world's initial for maps without one.
function mapThumb(key, size, name, imageVer) {
  const shape = (typeof MAP_SHAPES !== 'undefined' && key) ? MAP_SHAPES[key] : null;
  // The world's own picture (drawn from its files, or uploaded), small. It
  // lies over the schematic, which shows until it is loaded, or if it cannot be.
  if (imageVer && key) {
    const under = mapThumb(key, size, name);
    const img = h('img', { class: 'map-thumb-img', alt: '', loading: 'lazy', decoding: 'async' });
    img.onload = () => img.classList.add('in');
    img.onerror = () => img.remove();
    img.src = srvUrl('/api/map/image?map=' + encodeURIComponent(key) + '&thumb=1&v=' + imageVer);
    under.append(img);
    return under;
  }
  const wrap = h('div', { class: 'map-thumb' });
  if (!shape) {
    wrap.classList.add('placeholder');
    wrap.append(h('span', { class: 'map-thumb-initial', text: String(name || '?').trim().charAt(0).toUpperCase() || '?' }));
    return wrap;
  }
  const S = 100, sz = size > 0 ? size : 15360;
  const pt = (p) => (p[0] / sz * S).toFixed(1) + ' ' + (S - p[1] / sz * S).toFixed(1);
  const poly = (pts) => pts.map((p, i) => (i ? 'L' : 'M') + pt(p)).join(' ') + ' Z';
  const line = (pts) => pts.map((p, i) => (i ? 'L' : 'M') + pt(p)).join(' ');
  const svg = svgEl('svg', { viewBox: '0 0 100 100', preserveAspectRatio: 'xMidYMid slice', class: 'map-thumb-svg' + (shape.arid ? ' arid' : ''), 'aria-hidden': 'true', focusable: 'false' });
  const coast = shape.coast !== false;
  svgEl('rect', { x: 0, y: 0, width: S, height: S, class: coast ? 'mt-water' : 'mt-land' }, svg);
  if (shape.land) svgEl('path', { d: poly(shape.land), class: 'mt-land' }, svg);
  for (const isl of (shape.islands || [])) svgEl('path', { d: poly(isl), class: 'mt-land' }, svg);
  const bands = (shape.terrain || []).slice().sort((a, b) => (a.level || 1) - (b.level || 1));
  for (const b of bands) svgEl('path', { d: poly(b.poly), class: 'mt-hi' + (b.level || 1) }, svg);
  for (const lake of (shape.lakes || [])) svgEl('path', { d: poly(lake), class: 'mt-water' }, svg);
  for (const r of (shape.rivers || [])) svgEl('path', { d: line(r), class: 'mt-river' }, svg);
  wrap.append(svg);
  return wrap;
}

// mapCard — which map the server runs: every mission in mpmissions as a tile,
// the active one first; one click makes another one active.
function mapCard(full) {
  const list = (full && full.missions) || [];
  const card = h('div', { class: 'card map-card' }, [
    h('div', { class: 'card-head' }, [
      cardTitle('i-missions', 'server.map.title', 'server.mission'),
      h('a', { class: 'btn-link', href: '#missions', i18n: 'server.map.manage' }),
    ]),
    h('p', { class: 'hint', i18n: 'server.map.hint' }),
  ]);
  if (!list.length) {
    card.append(h('p', { class: 'warning-bar', i18n: 'server.map.empty' }));
    return card;
  }
  const sorted = list.slice().sort((a, b) => (b.active - a.active) || a.name.localeCompare(b.name));
  card.append(h('div', { class: 'map-grid' }, sorted.map(m => missionTile(m, { route: 'server' }))));
  if (list.some(m => m.mapState === 'drawing' || m.mapState === 'searching')) watchMissionMaps(card);
  return card;
}

// missionThumb is a mission's picture with what is happening to it: drawn
// right now, its world looked for in the mods, or not found.
function missionThumb(key, size, name, imageVer, state) {
  const th = mapThumb(key, size, name, imageVer);
  Object.assign(th.dataset, { world: key || '', size: String(size || 0), name: name || '', ver: String(imageVer || 0), state: state || '' });
  if (state === 'drawing' || state === 'searching') {
    th.append(h('div', { class: 'map-thumb-note busy', role: 'status', text: t('missions.map.' + state) }));
  } else if (state === 'notfound') {
    th.append(h('div', { class: 'map-thumb-note', text: t('missions.map.notfound'), title: t('missions.map.notfoundHint') }));
  }
  return th;
}

// watchMissionMaps follows the drawings of the worlds shown in root: each
// picture appears in its tiles as soon as it is drawn.
function watchMissionMaps(root) {
  if (!root || root._mapWatch) return;
  root._mapWatch = true;
  const tick = async () => {
    if (!root.isConnected) { root._mapWatch = false; return; }
    let r = null;
    try { r = await api.get('/api/missions/maps'); } catch { /* try again */ }
    if (!root.isConnected) { root._mapWatch = false; return; }
    let pending = !r;
    for (const [key, s] of Object.entries((r && r.maps) || {})) {
      if (s.state === 'drawing' || s.state === 'searching') pending = true;
      root.querySelectorAll('.map-thumb[data-world]').forEach(th => {
        if (th.dataset.world !== key) return;
        if (Number(th.dataset.ver || 0) === (s.imageVer || 0) && (th.dataset.state || '') === (s.state || '')) return;
        th.replaceWith(missionThumb(key, Number(th.dataset.size || 0), th.dataset.name, s.imageVer, s.state));
      });
    }
    if (pending) setTimeout(tick, 4000); else root._mapWatch = false;
  };
  setTimeout(tick, 3000);
}

// drawMissionMap draws (again) the picture of m's world from the server's
// files; an uploaded picture is replaced only when the admin agrees.
async function drawMissionMap(m, btn) {
  if (m.imageVer && !m.drawn && !(await confirmModal(t('map.terrain.replaceConfirm'), { okText: t('map.terrain.draw') }))) return;
  await withBusy(btn, async () => {
    try {
      const r = await api.post('/api/map/terrain/draw', { mission: m.name });
      const state = r && r.searching ? 'searching' : 'drawing';
      toast(t(state === 'searching' ? 'missions.map.searching' : 'missions.map.started'), 'ok');
      const tile = btn.closest('.map-tile');
      const th = tile && tile.querySelector('.map-thumb');
      if (th) th.replaceWith(missionThumb(m.worldKey, m.worldSize, m.world, m.imageVer, state));
      watchMissionMaps(btn.closest('.card') || document.getElementById('view'));
    } catch (err) { handleErr(err); }
  });
}

// missionTile is one installed mission as a tile: thumbnail, world, folder
// name, size, badges, then Activate / Duplicate and any opts.extra buttons.
// Shared by the Server page's map card and the Missions page (opts.route is
// the page re-rendered after a change).
function missionTile(m, opts = {}) {
  const locked = editLocked();
  const route = opts.route || 'server';
  const badges = [];
  // Chosen while the server runs: this map loads at its next restart.
  const staged = ((State.serverStatus || {}).staged || {}).mission || '';
  const next = !!staged && staged.toLowerCase() === m.name.toLowerCase();
  if (m.active) badges.push(h('span', { class: 'badge ok', i18n: 'missions.active' }));
  if (next) badges.push(h('span', { class: 'badge warn', i18n: 'missions.staged' }));
  if (!m.valid) badges.push(h('span', { class: 'badge warn', i18n: 'missions.invalid' }));
  if (m.fromMod && !m.modActive) badges.push(h('span', { class: 'badge warn', text: t('missions.modOff').replace('{mod}', m.fromMod) }));
  const actions = h('div', { class: 'map-tile-actions' });
  if (next) {
    actions.append(h('button', { type: 'button', class: 'secondary wide', i18n: 'pending.cancel', onclick: (e) => withBusy(e.currentTarget, async () => {
      try { await api.post('/api/staged/cancel', { what: 'mission' }); await refreshStatus(); await navigate(route); } catch (err) { handleErr(err); }
    }) }));
  } else if (!m.active) {
    actions.append(h('button', { type: 'button', class: 'primary', i18n: 'missions.activate', disabled: locked,
      onclick: (e) => activateMission(m, e.currentTarget, route) }));
  }
  actions.append(h('button', { type: 'button', class: 'secondary', i18n: 'missions.duplicate', disabled: locked, onclick: async () => {
    const tgt = await promptModal(t('missions.duplicate.prompt'), { title: t('missions.duplicate'), value: m.name + '_copy' });
    if (!tgt) return;
    try {
      const r = await api.post('/api/missions/duplicate', { source: m.name, target: tgt.trim() });
      toast(t(r.freshWorld ? 'missions.duplicated.fresh' : 'msg.duplicated'), 'ok');
      await navigate(route);
    } catch (err) { handleErr(err); }
  } }));
  if (m.valid && m.worldKey) {
    actions.append(h('button', { type: 'button', class: 'secondary icon-only', html: svgIcon('i-refresh', 14),
      title: t('missions.map.draw'), 'aria-label': t('missions.map.draw') + ': ' + (m.world || m.name),
      disabled: m.mapState === 'drawing', onclick: (e) => drawMissionMap(m, e.currentTarget) }));
  }
  for (const b of (opts.extra || [])) if (b) actions.append(b);
  return h('div', { class: 'map-tile' + (m.active ? ' active' : '') + (m.valid ? '' : ' invalid') }, [
    missionThumb(m.worldKey, m.worldSize, m.world, m.imageVer, m.mapState),
    h('div', { class: 'map-tile-body' }, [
      h('div', { class: 'map-tile-world', text: m.world || m.name }),
      h('div', { class: 'map-tile-name mono', text: m.name, title: m.name }),
      h('div', { class: 'map-tile-meta', text: bytes(m.size) + (m.fromMod ? ' · ' + m.fromMod : '') }),
      badges.length ? h('div', { class: 'map-tile-badges' }, badges) : null,
      actions,
    ].filter(Boolean)),
  ]);
}

// activateMission makes m the active mission. A community map whose mod is
// switched off would not start, so that case asks first and offers Mods.
async function activateMission(m, btn, route) {
  if (m.fromMod && !m.modActive) {
    const choice = await modOffChoice(m);
    if (choice === 'mods') { navigate('mods'); return; }
    if (choice !== 'go') return;
  }
  await withBusy(btn, async () => {
    try {
      const r = await api.post('/api/missions/activate', { name: m.name });
      toast(tn(r.status === 'staged' ? 'missions.stagedToast' : 'missions.activated', { name: m.name }), 'ok');
      await refreshStatus();
      await navigate(route);
    } catch (err) { handleErr(err); }
  });
}

// modOffChoice resolves to 'mods' (open the Mods page), 'go' (activate
// anyway) or null (cancelled).
function modOffChoice(m) {
  return new Promise((resolve) => {
    let result = null;
    const md = openModal({ title: t('missions.activate') + ' ' + m.name, onClose: () => resolve(result) });
    const done = (v) => { result = v; md.close(); };
    const cancel = h('button', { type: 'button', i18n: 'action.cancel', onclick: () => done(null) });
    md.body.append(
      h('p', { text: t('missions.modOff.confirm').replace('{mod}', m.fromMod) }),
      h('div', { class: 'actions' }, [
        h('button', { type: 'button', class: 'primary', i18n: 'missions.modOff.openMods', onclick: () => done('mods') }),
        h('button', { type: 'button', class: 'danger', i18n: 'missions.modOff.anyway', onclick: () => done('go') }),
        cancel,
      ]),
    );
    setTimeout(() => cancel.focus(), 0);
  });
}

// ---------------------------------------------------------------- serverDZ.cfg

// The serverDZ.cfg keys the form edits, grouped by topic. kind: text | secret |
// number | bool (0/1 switch) | select (fixed values). help → hover-help key.
const CFG_GROUPS = [
  { id: 'general', icon: 'i-server', fields: [
    { k: 'hostname', kind: 'text', help: 'server.hostname', wide: true },
    { k: 'description', kind: 'text', wide: true },
    { k: 'password', kind: 'secret', help: 'server.password' },
    { k: 'passwordAdmin', kind: 'secret', help: 'server.passwordAdmin' },
    { k: 'maxPlayers', kind: 'number', min: 1, max: 127, help: 'server.maxPlayers' },
    // A port a second server must not share (the game port is a launch
    // parameter below, RCon has its own page).
    { k: 'steamQueryPort', kind: 'number', min: 1, max: 65535, help: 'server.steamQueryPort' },
  ] },
  // Day/night lives on the Weather & time page (planner, presets, checks):
  // here only a summary with a link, so the two pages can't fight.
  { id: 'time', icon: 'i-weather', link: 'weather', fields: [] },
  { id: 'gameplay', icon: 'i-gameplay', fields: [
    // DayZ 1.30 replaced disable3rdPerson by thirdPersonView (1 on, 0 off,
    // 2 in vehicles only): the one the server reads is shown (features).
    { k: 'thirdPersonView', kind: 'select', options: ['1', '0', '2'], needs: 'thirdPersonView' },
    { k: 'disable3rdPerson', kind: 'bool', help: 'server.thirdPerson', unless: 'thirdPersonView' },
    { k: 'disableCrosshair', kind: 'bool' },
    { k: 'disablePersonalLight', kind: 'bool', gameplay: true },
    // 2 and 3 load the Sakhal and Nasdara lighting (WorldLighting.c).
    { k: 'lightingConfig', kind: 'select', options: ['0', '1', '2', '3'], gameplay: true },
    { k: 'disableVoN', kind: 'bool', help: 'server.von' },
    { k: 'vonCodecQuality', kind: 'number', min: 0, max: 30 },
    // cfggameplay.json has the same three, and its copy wins while it is on.
    { k: 'disableBaseDamage', kind: 'bool', gameplay: true },
    { k: 'disableContainerDamage', kind: 'bool', gameplay: true },
    { k: 'disableRespawnDialog', kind: 'bool', gameplay: true },
  ] },
  // What a player meets: the respawn delay, the ping limits, the debug window.
  { id: 'players', icon: 'i-players', fields: [
    { k: 'respawnTime', kind: 'number', min: 0, help: 'server.respawnTime', ph: 'cfg.default.ph' },
    { k: 'pingWarning', kind: 'number', min: 0, help: 'server.pingWarning', ph: 'cfg.default.ph' },
    { k: 'pingCritical', kind: 'number', min: 0, help: 'server.pingWarning', ph: 'cfg.default.ph' },
    { k: 'maxPing', kind: 'number', min: 0, help: 'server.maxPing', ph: 'cfg.default.ph' },
    { k: 'serverFpsWarning', kind: 'number', min: 0, help: 'server.pingWarning', ph: 'cfg.default.ph' },
    { k: 'enableDebugMonitor', kind: 'bool', help: 'server.debugMonitor' },
    // Lines shown in the chat one after another, motdInterval seconds
    // apart (the Server messages page does timed messages too).
    { k: 'motd', kind: 'lines', wide: true, help: 'server.motd', note: 'server.motd.note', noteLink: 'messages' },
    { k: 'motdInterval', kind: 'number', min: 1, phv: '1' },
  ] },
  { id: 'security', icon: 'i-battleye', fields: [
    { k: 'verifySignatures', kind: 'select', options: ['2', '0'], help: 'server.verifySignatures' },
    { k: 'forceSameBuild', kind: 'bool', help: 'server.forceSameBuild' },
    { k: 'enableWhitelist', kind: 'bool', help: 'server.whitelist' },
    // BattlEye is on unless the file turns it off.
    { k: 'BattlEye', kind: 'bool', def: 1, help: 'server.battlEye' },
    { k: 'speedhackDetection', kind: 'number', min: 1, max: 10, step: 'any', phv: '1', help: 'server.speedhack' },
    { k: 'shotValidation', kind: 'tri', help: 'server.shotValidation' },
    { k: 'allowFilePatching', kind: 'bool', help: 'server.allowFilePatching' },
  ] },
  { id: 'storage', icon: 'i-missiondb', fields: [
    { k: 'instanceId', kind: 'number', min: 0, help: 'server.instanceId' },
    { k: 'storageAutoFix', kind: 'bool', help: 'server.storageAutoFix' },
    { k: 'shardId', kind: 'text' },
    { k: 'loginQueueConcurrentPlayers', kind: 'number', min: 1, help: 'server.loginQueue' },
    { k: 'loginQueueMaxPlayers', kind: 'number', min: 1, help: 'server.loginQueue' },
    { k: 'steamProtocolMaxDataSize', kind: 'number', min: 0 },
  ] },
  // How far the server sends what a player sees, and how it spreads the work
  // (the worker threads themselves: Performance below, dayzsetting.xml).
  { id: 'perf', icon: 'i-dashboard', hint: 'server.perf.hint', adv: true, fields: [
    { k: 'multithreadedReplication', kind: 'tri', help: 'server.mtReplication' },
    { k: 'simulatedPlayersBatch', kind: 'number', min: 1, phv: '20', help: 'server.simulatedPlayersBatch' },
    { k: 'networkRangeClose', kind: 'number', min: 0, phv: '20', help: 'server.networkRange' },
    { k: 'networkRangeNear', kind: 'number', min: 0, phv: '150', help: 'server.networkRange' },
    { k: 'networkRangeFar', kind: 'number', min: 0, phv: '1000', help: 'server.networkRange' },
    { k: 'networkRangeDistantEffect', kind: 'number', min: 0, phv: '4000', help: 'server.networkRange' },
    { k: 'defaultVisibility', kind: 'number', min: 0, phv: '1375', help: 'server.visibility' },
    { k: 'defaultObjectViewDistance', kind: 'number', min: 0, phv: '1375', help: 'server.visibility' },
  ] },
  // How the server streams objects to players (DayZ's own defaults shown):
  // the knobs for a busy server whose players see bases pop in late.
  { id: 'netbatch', icon: 'i-servers', hint: 'server.netbatch.hint', adv: true, fields: [
    { k: 'networkObjectBatchSendCreate', kind: 'number', min: 1, phv: '10' },
    { k: 'networkObjectBatchSendDelete', kind: 'number', min: 1, phv: '10' },
    { k: 'networkObjectBatchCompute', kind: 'number', min: 1, phv: '1000' },
    { k: 'networkObjectBatchBandwidthLimit', kind: 'number', min: 0, step: 'any', phv: '0.8' },
    { k: 'networkObjectBatchLogSlow', kind: 'number', min: 0, phv: '5' },
    { k: 'networkObjectBatchEnforceBandwidthLimits', kind: 'bool', def: 1 },
    { k: 'networkObjectBatchUseEstimatedBandwidth', kind: 'bool' },
    { k: 'networkObjectBatchUseDynamicMaximumBandwidth', kind: 'bool', def: 1 },
  ] },
  // Written into the .RPT log every N seconds (needs -doLogs); the dashboard
  // reads the server FPS from it.
  { id: 'logs', icon: 'i-logs', hint: 'server.logs.hint', fields: [
    { k: 'logAverageFps', kind: 'number', min: 0, ph: 'cfg.logs.ph' },
    { k: 'logMemory', kind: 'number', min: 0, ph: 'cfg.logs.ph' },
    { k: 'logPlayers', kind: 'number', min: 0, ph: 'cfg.logs.ph' },
    // What goes into the admin log (.ADM). The player list is what keeps
    // the live map current.
    { k: 'adminLogPlayerList', kind: 'bool', help: 'server.adminLogPlayerList' },
    { k: 'adminLogPlayerHitsOnly', kind: 'bool', help: 'server.adminLogPlayerHitsOnly' },
    { k: 'adminLogPlacement', kind: 'bool', help: 'server.adminLogPlacement' },
    { k: 'adminLogBuildActions', kind: 'bool', help: 'server.adminLogBuildActions' },
    { k: 'timeStampFormat', kind: 'select', options: ['Short', 'Full'] },
    { k: 'logFile', kind: 'text', phv: 'server_console.log', help: 'server.logFile' },
  ] },
];

function serverCfgCard(data) {
  const values = { ...((data && data.values) || {}) };
  const feats = (data && data.features) || {};
  // A config from before 1.30 has only disable3rdPerson: the new field
  // starts from it (and is written only when changed).
  if (feats.thirdPersonView && (values.thirdPersonView ?? '') === '') {
    values.thirdPersonView = String(values.disable3rdPerson ?? '').trim() === '1' ? '0' : '1';
  }
  const bag = {};
  // The backend saves into whatever file is configured at request time, so the
  // card must never save once the config file it was loaded from has changed.
  const loadedCfg = State.config.serverCfg || 'serverDZ.cfg';
  const card = h('div', { class: 'card', id: 'srv-cfg' }, [
    h('div', { class: 'card-head' }, [
      cardTitle('i-files', 'server.cfg.title'),
      loadedCfg.toLowerCase() === 'serverdz.cfg' ? null : h('span', { class: 'mono hint', text: loadedCfg }),
    ].filter(Boolean)),
    h('p', { class: 'hint', i18n: 'server.cfg.hint' }),
  ]);
  // With cfggameplay.json on, its copy of a few settings is the one DayZ
  // uses: say so on those fields and link there.
  const gameplayOn = String(values.enableCfgGameplayFile ?? '').trim() === '1';
  const overrideTag = (f) => (gameplayOn && f.gameplay) ? h('span', { class: 'badge warn cfg-override', title: t('server.cfg.overridden.hint'), text: t('server.cfg.overridden') }) : null;
  // The network range and object streaming knobs: rarely touched, so one
  // closed block; it says how many of them the file sets.
  let adv = null;
  const advBlock = () => {
    if (adv) return adv;
    const advKeys = CFG_GROUPS.filter(g => g.adv).flatMap(g => g.fields.map(f => f.k));
    const set = advKeys.filter(k => String(values[k] ?? '').trim() !== '').length;
    adv = h('details', { class: 'cfg-adv' }, [
      h('summary', { class: 'cfg-adv-sum' }, [
        h('span', { class: 'card-title-icon', html: svgIcon('i-sliders', 15) }),
        h('span', { class: 'cfg-adv-t', i18n: 'server.group.adv' }),
        h('span', { class: 'badge mute', text: set ? tn('server.adv.set', { n: set }) : t('server.adv.none') }),
        h('span', { class: 'grow' }),
        h('span', { class: 'cfg-adv-chev', 'aria-hidden': 'true', html: svgIcon('i-chevron', 15) }),
      ]),
    ]);
    return adv;
  };
  for (const g of CFG_GROUPS) {
    if (g.link) {
      // Summary + link (see CFG_GROUPS): the time settings drawn.
      card.append(h('section', { class: 'cfg-group' }, [
        h('h4', { class: 'cfg-group-title' }, [h('span', { class: 'card-title-icon', html: svgIcon(g.icon, 15) }), h('span', { i18n: 'server.group.' + g.id })]),
        timeSummary(values, g.link),
      ]));
      continue;
    }
    // Inputs first, then the on/off switches as their own block — mixing the
    // two in one grid made rows of uneven height.
    const grid = h('div', { class: 'cfg-grid' });
    const bools = h('div', { class: 'cfg-bools' });
    for (const f of g.fields) {
      if ((f.needs && !feats[f.needs]) || (f.unless && feats[f.unless])) continue;
      const raw = values[f.k] ?? '';
      let input, cell;
      const keyTag = h('code', { class: 'cfg-key', text: f.k, title: f.k });
      if (f.kind === 'bool') {
        input = h('input', { type: 'checkbox', class: 'switch', 'data-key': f.k });
        // Not in the file: what DayZ does then (BattlEye is on by default).
        input.checked = String(raw).trim() === '' ? !!f.def : (String(raw).trim() === '1' || String(raw).trim().toLowerCase() === 'true');
        bag[f.k] = { read: () => (input.checked ? 1 : 0) };
        bools.append(h('label', { class: 'cfg-bool' }, [
          input,
          h('span', { class: 'cfg-bool-text' }, [
            h('span', { class: 'cfg-bool-label' }, [h('span', { i18n: 'cfg.' + f.k }), f.help ? help(f.help) : null].filter(Boolean)),
            keyTag,
            overrideTag(f),
          ].filter(Boolean)),
        ]));
        continue;
      } else {
        if (f.kind === 'tri') {
          // Unset (DayZ decides), on or off — unset removes the line.
          input = h('select', { 'data-key': f.k }, [
            h('option', { value: '', text: t('cfg.tri.default') }),
            h('option', { value: '1', text: '1 — ' + t('cfg.tri.on') }),
            h('option', { value: '0', text: '0 — ' + t('cfg.tri.off') }),
          ]);
          const cur = String(raw).trim();
          if (cur && cur !== '0' && cur !== '1') input.append(h('option', { value: cur, text: cur }));
          input.value = cur;
        } else if (f.kind === 'lines') {
          // An array setting (motd[]): one line each.
          input = h('textarea', { 'data-key': f.k, rows: '3', class: 'cfg-lines', spellcheck: 'false', placeholder: t('cfg.' + f.k + '.ph') });
          input.value = ((data && data.arrays && (data.arrays[f.k] || data.arrays[Object.keys(data.arrays).find(x => x.toLowerCase() === f.k.toLowerCase())])) || []).join('\n');
        } else if (f.kind === 'select') {
          input = h('select', { 'data-key': f.k }, f.options.map(o => h('option', { value: o, text: o + ' — ' + t('cfg.' + f.k + '.' + o) })));
          const cur = String(raw).trim();
          if (cur && !f.options.includes(cur)) input.append(h('option', { value: cur, text: cur }));
          input.value = cur || f.options[0];
        } else {
          input = h('input', {
            type: f.kind === 'number' ? 'number' : (f.kind === 'secret' ? 'password' : 'text'),
            value: raw, 'data-key': f.k, autocomplete: 'off', spellcheck: 'false',
            placeholder: f.phv || (f.ph ? t(f.ph) : ''),
          });
          if (f.min !== undefined) input.min = String(f.min);
          if (f.max !== undefined) input.max = String(f.max);
          if (f.step) input.step = f.step;
        }
        // dflt: emptied, the setting goes back to DayZ's own default (the
        // placeholder says which) — its line is removed from the file.
        bag[f.k] = f.kind === 'lines'
          ? { read: () => JSON.stringify(input.value.split('\n').map(s => s.trim()).filter(Boolean)), kind: f.kind }
          : { read: () => input.value.trim(), kind: f.kind, dflt: f.kind === 'tri' || !!(f.ph || f.phv), el: input };
        const id = assocId(input);
        const label = h('label', { for: id, i18n: 'cfg.' + f.k });
        let control = input;
        if (f.kind === 'secret') {
          control = h('div', { class: 'secret-wrap' }, [input, eyeBtn(input)]);
        }
        cell = h('div', { class: 'cfg-field' + (f.wide ? ' wide' : '') }, [
          h('div', { class: 'cfg-label' }, [f.help ? withHelp(label, f.help) : label, keyTag]),
          control,
          overrideTag(f),
          f.note ? h('small', { class: 'hint cfg-note' }, [h('span', { i18n: f.note }), ' ',
            h('button', { type: 'button', class: 'linkish', i18n: 'nav.' + f.noteLink, onclick: () => navigate(f.noteLink) })]) : null,
        ].filter(Boolean));
      }
      grid.append(cell);
    }
    const overridden = gameplayOn ? g.fields.filter(f => f.gameplay).length : 0;
    (g.adv ? advBlock() : card).append(h('section', { class: 'cfg-group', 'data-group': g.id }, [
      h('h4', { class: 'cfg-group-title' }, [h('span', { class: 'card-title-icon', html: svgIcon(g.icon, 15) }), h('span', { i18n: 'server.group.' + g.id })]),
      g.hint ? h('p', { class: 'hint cfg-group-hint', i18n: g.hint }) : null,
      overridden ? h('div', { class: 'info-bar cfg-override-note' }, [
        h('span', { class: 'grow', text: tn('server.cfg.overridden.group', { n: overridden }) }),
        h('button', { type: 'button', class: 'secondary small', onclick: () => navigate('gameplay') }, [h('span', { html: svgIcon('i-gameplay', 14) }), h('span', { i18n: 'nav.gameplay' })]),
      ]) : null,
      grid.childElementCount ? grid : null,
      bools.childElementCount ? bools : null,
    ].filter(Boolean)));
  }
  // The advanced block goes last, after the logs.
  if (adv) card.append(adv);
  // Pictures for the camera, crosshair, nights, voice chat and the login
  // queue (visuals.js), tied to the fields above.
  if (typeof srvVisuals === 'function') {
    for (const sec of card.querySelectorAll('section.cfg-group[data-group]')) srvVisuals(card, sec.dataset.group, sec, gameplayOn);
  }
  const NUMERIC = new Set(CFG_GROUPS.flatMap(g => g.fields.filter(f => f.kind !== 'text' && f.kind !== 'secret' && f.kind !== 'lines').map(f => f.k)));
  // What the file holds now — edits are what differs from it.
  let saved = {};
  const snapshot = () => { saved = {}; for (const [k, b] of Object.entries(bag)) saved[k] = String(b.read()); };
  snapshot();
  const changedKeys = () => Object.keys(bag).filter(k => String(bag[k].read()) !== saved[k]);
  const saveCfg = async () => {
    // Another file was selected since this card loaded: its values belong to
    // the old file, so rebuild the page from the new one instead of saving.
    if ((State.config.serverCfg || 'serverDZ.cfg') !== loadedCfg) { await navigate('server'); return; }
    const keys = changedKeys();
    if (!keys.length) { toast(t('msg.saved'), 'ok'); return; }
    // Only what was changed here: a page open in another tab (or the Weather
    // page) must not be reverted to this page's old values.
    const patch = {};
    for (const k of keys) {
      const v = bag[k].read();
      // A number DayZ needs (maxPlayers, the query port, instanceId…) has no
      // default to fall back to: emptied, it is not saved — say so.
      if (v === '' && NUMERIC.has(k) && !bag[k].dflt) {
        toast(t('cfg.needValue').replace('{key}', k), 'error');
        if (bag[k].el) bag[k].el.focus();
        return;
      }
      // Coerce ONLY numeric keys — a numeric hostname or password must stay a string.
      patch[k] = (NUMERIC.has(k) && v !== '' && !isNaN(Number(v))) ? Number(v) : v;
      // Emptied with a default: back to DayZ's own (the line goes). A
      // password, hostname or description stays settable to "".
      if (v === '' && bag[k].dflt) patch[k] = null;
      if (bag[k].kind === 'lines') { delete patch[k]; patch[k + '[]'] = JSON.parse(v); }
    }
    // The ping limits work in one order: the warning, then critical, then
    // the kick (maxPing). Saved as typed, with a word when they are not.
    const pingOf = (k) => { const x = bag[k] ? String(bag[k].read()).trim() : ''; return x === '' ? NaN : Number(x); };
    const [pw, pc, pm] = ['pingWarning', 'pingCritical', 'maxPing'].map(pingOf);
    const pingOdd = (pw > pc) || (pc > pm) || (pw > pm);
    try {
      await api.post('/api/servercfg', patch); snapshot(); updateBar(); toast(t('msg.saved'), 'ok');
      if (pingOdd && keys.some(k => /ping/i.test(k))) toast(t('cfg.ping.order').replace('{w}', isNaN(pw) ? '—' : pw).replace('{c}', isNaN(pc) ? '—' : pc).replace('{m}', isNaN(pm) ? '—' : pm), 'warn');
    }
    catch (e) { handleErr(e); }
  };
  const discard = () => navigate('server');
  // Sticky bar while something is unsaved — the Save button is far below.
  const barText = h('span');
  const bar = h('div', { class: 'sticky-save', hidden: true }, [
    barText,
    h('span', { class: 'grow' }),
    h('button', { class: 'secondary small', i18n: 'action.discard', onclick: discard }),
    h('button', { class: 'primary small', i18n: 'action.save', disabled: editLocked(), onclick: (e) => withBusy(e.currentTarget, saveCfg) }),
  ]);
  const updateBar = () => {
    const n = changedKeys().length;
    bar.hidden = n === 0;
    barText.textContent = t('server.cfg.unsaved').replace('{n}', n);
  };
  card.addEventListener('input', updateBar);
  card.addEventListener('change', updateBar);
  card.append(h('div', { class: 'actions' }, [
    h('button', { class: 'primary', i18n: 'action.save', disabled: editLocked(), onclick: (e) => withBusy(e.currentTarget, saveCfg) }),
  ]), bar);
  card._save = saveCfg;
  card._isDirty = () => changedKeys().length > 0;
  return card;
}

// launchCard — how the manager starts DayZServer: port, config file, cores,
// folders, launch flags, the server FPS limit and extra parameters. Manager
// settings (manager.json), auto-saved.
function launchCard(c, F) {
  const num = (k, v, extra) => { F[k] = h('input', Object.assign({ type: 'number', value: v ?? '' }, extra || {})); return F[k]; };
  const txt = (k, v, extra) => { F[k] = h('input', Object.assign({ type: 'text', value: v ?? '', spellcheck: 'false' }, extra || {})); return F[k]; };
  const sw = (k) => { F[k] = h('input', { type: 'checkbox', class: 'switch' }); F[k].checked = !!c[k]; return F[k]; };
  return h('div', { class: 'card', id: 'srv-launch' }, [
    cardTitle('i-rcon', 'server.launch.title'),
    h('p', { class: 'hint', i18n: 'server.launch.hint' }),
    h('div', { class: 'grid-3' }, [
      field('settings.serverPort', num('serverPort', c.serverPort, { min: '1', max: '65535' })),
      field('settings.limitFps', num('limitFPS', c.limitFPS || 0, { min: '0', max: '1000', step: '1' }), 'settings.limitFps.hint'),
      field('settings.serverCfg', txt('serverCfg', c.serverCfg)),
      field('settings.bepath', txt('bePath', c.bePath)),
      field('settings.profilesDir', txt('profilesDir', c.profilesDir)),
    ]),
    h('h4', { class: 'sub-title', i18n: 'settings.flags' }),
    h('div', { class: 'grid-3 flags-grid' }, [
      switchRow(sw('doLogs'), 'settings.flag.dologs'),
      switchRow(sw('adminLog'), 'settings.flag.adminlog', 'settings.adminlog'),
      switchRow(sw('netLog'), 'settings.flag.netlog'),
      switchRow(sw('freezeCheck'), 'settings.flag.freezecheck'),
      switchRow(sw('filePatching'), 'settings.flag.filePatching'),
    ]),
    field('settings.extraParams', txt('extraLaunchParams', c.extraLaunchParams, { placeholder: '-scrAllowFileWrite' }), 'settings.extraParams.hint'),
  ]);
}

Views.server = async (root) => {
  const myNav = _navSeq;
  const shownCfg = State.config.serverCfg;
  // A new "Server config file" leaves the serverDZ.cfg card showing (and able
  // to save) the old file's values — redraw the page from the new file.
  const form = configForm(() => {
    if (myNav === _navSeq && State.config.serverCfg !== shownCfg) { navigate('server'); return; }
    // The header's "Saved" note is far above the launch and CPU cards.
    if (window.scrollY > 400) toast(t('msg.saved'), 'ok');
  });
  root.append(pageHeader('nav.server', 'server.subtitle', [form.savedNote, revealBtn(() => ({ path: State.config.serverCfg || 'serverDZ.cfg' }))]));
  if (State.serverStatus.running) root.append(runningBanner());
  // A missing or unreadable config file must not take the whole page down: the
  // field that selects it lives here too.
  const [data, full] = await Promise.all([
    api.get('/api/servercfg').catch(e => ({ error: String(e && e.message || e) })),
    api.get('/api/missions/full').catch(() => ({ missions: [] })),
  ]);
  if (myNav !== _navSeq) return;
  const c = State.config;
  const cfgCard = data.error
    ? h('div', { class: 'card' }, [
      cardTitle('i-files', 'server.cfg.title'),
      h('p', { class: 'hint', text: data.error }),
    ])
    : serverCfgCard(data);
  const mc = mapCard(full);
  mc.id = 'srv-map';
  const pc = performanceCard(c, form.F);
  pc.id = 'srv-perf';
  // A long page: a bar of shortcuts to its parts.
  root.append(pageAnchors([['srv-map', 'server.anchor.map'], ['srv-cfg', 'server.anchor.cfg'], ['srv-launch', 'server.anchor.launch'], ['srv-perf', 'server.anchor.perf']]));
  form.body.append(mc, cfgCard, launchCard(c, form.F), pc);
  // The serverDZ.cfg card saves on its own button; keep its edits out of the
  // manager.json auto-save.
  cfgCard.addEventListener('change', (e) => e.stopPropagation());
  root.append(form.body);
  // The card saves first, while serverCfg still names the file it came from.
  root._save = async () => { if (cfgCard._save) await cfgCard._save(); await form.save(); };
  root._isDirty = () => !!(cfgCard._isDirty && cfgCard._isDirty());
};

// pageAnchors is a row of shortcuts to the cards of a long page.
function pageAnchors(items) {
  return h('nav', { class: 'page-anchors', 'aria-label': t('a11y.sections') }, items.map(([id, key]) =>
    h('button', { type: 'button', class: 'anchor-chip', i18n: key, onclick: () => {
      const el = document.getElementById(id);
      if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' });
    } })));
}

// ---------------------------------------------------------------- settings tabs

const SETTINGS_TABS = [
  { id: 'general', icon: 'i-settings', key: 'settings.tab.general' },
  { id: 'access', icon: 'i-shield', key: 'settings.tab.access' },
  { id: 'restarts', icon: 'i-clock', key: 'settings.tab.restarts' },
  { id: 'backups', icon: 'i-archive', key: 'settings.tab.backups' },
  { id: 'discord', icon: 'i-chat', key: 'settings.tab.discord' },
];

function settingsTabBar(active) {
  const bar = h('nav', { class: 'section-tabs', role: 'tablist' }, SETTINGS_TABS.map(tb => h('a', {
    href: '#settings' + (tb.id === 'general' ? '' : '/' + tb.id),
    role: 'tab',
    class: 'section-tab' + (tb.id === active ? ' active' : ''),
    'aria-selected': String(tb.id === active),
    onclick: (e) => { e.preventDefault(); navigate(tb.id === 'general' ? 'settings' : 'settings/' + tb.id); },
  }, [h('span', { class: 'section-tab-icon', html: svgIcon(tb.icon, 15) }), h('span', { i18n: tb.key })])));
  // On a phone the bar scrolls sideways — keep the open tab in view. Only the
  // strip scrolls: scrollIntoView also shifted the whole window sideways.
  const reveal = (tries) => {
    if (!bar.isConnected) { if (tries > 0) setTimeout(() => reveal(tries - 1), 50); return; }
    const cur = bar.querySelector('.section-tab.active');
    if (cur && bar.scrollWidth > bar.clientWidth) {
      const br = bar.getBoundingClientRect(), cr = cur.getBoundingClientRect();
      bar.scrollLeft += (cr.left + cr.width / 2) - (br.left + br.width / 2);
    }
  };
  requestAnimationFrame(() => reveal(10));
  return bar;
}

function generalTab(c, form) {
  const { F } = form;
  F.language = h('select', { 'aria-label': t('settings.language') });
  fillLangSelect(F.language, c.language, false);
  const themeSel = h('select', { 'aria-label': t('settings.theme') }, [
    h('option', { value: 'dark', i18n: 'settings.theme.dark' }),
    h('option', { value: 'light', i18n: 'settings.theme.light' }),
    h('option', { value: 'auto', i18n: 'settings.theme.auto' }),
  ]);
  themeSel.value = localStorage.getItem('theme') || 'dark';
  // A per-browser preference, not manager config: keep it out of the auto-save.
  themeSel.addEventListener('change', (e) => { e.stopPropagation(); setTheme(themeSel.value); });

  F.vanillaDayZPath = h('input', { type: 'text', value: c.vanillaDayZPath || '', 'aria-label': t('settings.vanillaPath') });
  F.modsFolderPath = h('input', { type: 'text', value: c.modsFolderPath || '', placeholder: '…/steamapps/workshop/content/221100', 'aria-label': t('settings.modsFolder') });
  const detectBtn = h('button', { type: 'button', i18n: 'settings.detectDayZ', onclick: async () => {
    try {
      const d = await api.get('/api/steam/detect');
      const installs = d.installs || [];
      if (!installs.length) { toast(t('settings.detectDayZ.none')); return; }
      const hit = installs.find(i => i.hasWorkshop) || installs[0];
      F.vanillaDayZPath.value = hit.path;
      F.vanillaDayZPath.dispatchEvent(new Event('change', { bubbles: true }));
      toast(hit.path, 'ok');
    } catch (e) { handleErr(e); }
  } });

  const sw = (k) => { F[k] = h('input', { type: 'checkbox', class: 'switch' }); F[k].checked = !!c[k]; return F[k]; };
  F.autoUpdateCheckMinutes = h('input', { type: 'number', min: '0', value: c.autoUpdateCheckMinutes ?? 0 });

  // The dashboard's "Getting started" list, once removed, comes back here.
  const setupBack = c.setupDismissed ? h('div', { class: 'actions' }, h('button', { type: 'button', class: 'secondary small', i18n: 'setup.restore',
    onclick: async (e) => {
      // Read the button now: after an await the event's currentTarget is null.
      const row = e.currentTarget.closest('.actions');
      try {
        State.config = await api.post('/api/config', { setupDismissed: false });
        if (row) row.remove();
        toast(t('setup.restored'), 'ok');
      } catch (err) { handleErr(err); }
    } })) : null;
  return [
    h('div', { class: 'card' }, [
      cardTitle('i-settings', 'settings.title'),
      h('div', { class: 'grid-2' }, [field('settings.language', F.language), field('settings.theme', themeSel)]),
      festiveRow(),
      setupBack,
    ].filter(Boolean)),
    modSourceCard(c, F, detectBtn),
    h('div', { class: 'card' }, [
      cardTitle('i-refresh', 'settings.live.title'),
      switchRow(sw('lockWhileRunning'), 'settings.live.lock'),
      h('small', { class: 'hint', i18n: 'settings.live.lock.hint' }),
    ]),
    modUpdatesCard(c, F, sw),
    startupCard(c, F),
    managerCard(),
  ];
}

// modUpdatesCard: the automatic check for newer mods, with what it is doing,
// and what happens to mods at a restart. The hints speak of the mod source in
// use: with SteamCMD there is no !Workshop folder and no Steam client.
function modUpdatesCard(c, F, sw) {
  const steamcmd = (src) => src === 'steamcmd';
  const every = h('small', { class: 'hint' });
  const atRestart = h('small', { class: 'hint' });
  const strip = modCheckStrip(null);
  const paint = (src) => {
    every.textContent = t(steamcmd(src) ? 'settings.autoupdate.check.hint.steamcmd' : 'settings.autoupdate.check.hint');
    atRestart.textContent = t(steamcmd(src) ? 'settings.autoupdate.onRestart.hint.steamcmd' : 'settings.autoupdate.onRestart.hint');
  };
  paint(c.modSource);
  const card = h('div', { class: 'card', id: 'settings-modupdates' }, [
    cardTitle('i-mods', 'settings.autoupdate.title'),
    field('settings.autoupdate.check', F.autoUpdateCheckMinutes),
    every,
    strip,
    switchRow(sw('autoUpdateModsOnRestart'), 'settings.autoupdate.onRestart'),
    atRestart,
    switchRow(sw('autoInstallMissions'), 'settings.autoInstallMissions'),
    h('small', { class: 'hint', i18n: 'settings.autoInstallMissions.hint' }),
    switchRow(autoVehiclesSwitch(c, F), 'settings.autoModVehicles'),
    h('small', { class: 'hint', i18n: 'settings.autoModVehicles.hint' }),
  ]);
  // The mod source card above: its choice changes what the hints say.
  document.addEventListener('dzm:modsource', function on(e) {
    if (!card.isConnected) { document.removeEventListener('dzm:modsource', on); return; }
    paint(e.detail);
  });
  return card;
}

// startupCard: the manager starting together with the computer (an entry in
// the operating system, for the whole panel) and this DayZ server starting
// with the manager (its own setting) — together they bring a server back by
// itself after the computer restarts.
function startupCard(c, F) {
  F.startServerOnLaunch = h('input', { type: 'checkbox', class: 'switch' });
  F.startServerOnLaunch.checked = !!c.startServerOnLaunch;
  const osSwitch = h('input', { type: 'checkbox', class: 'switch', disabled: true });
  const osHint = h('small', { class: 'hint' });
  const systemdHost = h('div');
  async function load() {
    let d;
    try { d = await api.get('/api/app/autostart'); } catch { return; }
    osSwitch.checked = !!d.enabled;
    // A login entry never runs on a Linux machine without a desktop session.
    const usable = !!d.supported && (d.desktop || d.enabled);
    osSwitch.disabled = !usable;
    osHint.textContent = !d.supported ? t('settings.startup.unsupported')
      : !usable ? t('settings.startup.noDesktop')
      : t(d.kind === 'registry' ? 'settings.startup.withSystem.win' : 'settings.startup.withSystem.linux');
    systemdHost.innerHTML = '';
    if (d.systemd) {
      systemdHost.append(h('details', { class: 'startup-systemd', open: !d.desktop }, [
        h('summary', { i18n: 'settings.startup.systemd' }),
        h('p', { class: 'hint', i18n: 'settings.startup.systemd.hint' }),
        h('pre', { class: 'mono startup-unit', text: d.systemd }),
        h('pre', { class: 'mono startup-unit', text: 'sudo nano /etc/systemd/system/dayz-server-manager.service\nsudo systemctl daemon-reload\nsudo systemctl enable --now dayz-server-manager' }),
      ]));
    }
    applyI18n();
  }
  // An operating-system entry, not manager.json: kept out of the auto-save.
  osSwitch.addEventListener('change', async (e) => {
    e.stopPropagation();
    const on = osSwitch.checked;
    osSwitch.disabled = true;
    try {
      await api.post('/api/app/autostart', { enabled: on });
      toast(t(on ? 'settings.startup.on' : 'settings.startup.off'), 'ok');
    } catch (err) { osSwitch.checked = !on; handleErr(err); }
    await load();
  });
  load();
  // Keep the computer awake: a panel-wide choice with its own endpoint, so
  // it stays out of this server's auto-save too.
  const awakeSel = h('select', { 'aria-label': t('settings.awake.title') }, [
    h('option', { value: '', i18n: 'settings.awake.server' }),
    h('option', { value: 'always', i18n: 'settings.awake.always' }),
    h('option', { value: 'never', i18n: 'settings.awake.never' }),
  ]);
  const awakeNow = h('small', { class: 'hint' });
  // The guardian starts the manager again if it ever stops unexpectedly.
  const guardSwitch = h('input', { type: 'checkbox', class: 'switch' });
  const showAwake = (d) => {
    awakeSel.value = d.mode || '';
    awakeNow.textContent = t(d.awake ? 'settings.awake.nowOn' : 'settings.awake.nowOff');
    guardSwitch.checked = d.guardian !== false;
  };
  guardSwitch.addEventListener('change', async (e) => {
    e.stopPropagation();
    try {
      showAwake(await api.post('/api/app/keepawake', { guardian: guardSwitch.checked }));
      toast(t('msg.saved'), 'ok');
    } catch (err) { guardSwitch.checked = !guardSwitch.checked; handleErr(err); }
  });
  api.get('/api/app/keepawake').then(showAwake).catch(() => {});
  awakeSel.addEventListener('change', async (e) => {
    e.stopPropagation();
    try {
      showAwake(await api.post('/api/app/keepawake', { mode: awakeSel.value }));
      toast(t('msg.saved'), 'ok');
      // The manager re-checks within 15 s.
      setTimeout(() => api.get('/api/app/keepawake').then(showAwake).catch(() => {}), 16000);
    } catch (err) { handleErr(err); }
  });
  return h('div', { class: 'card', id: 'settings-startup' }, [
    cardTitle('i-refresh', 'settings.startup.title'),
    switchRow(osSwitch, 'settings.startup.withSystem'),
    osHint,
    systemdHost,
    switchRow(F.startServerOnLaunch, 'settings.startup.server'),
    h('small', { class: 'hint', i18n: 'settings.startup.server.hint' }),
    h('div', { class: 'awake-row' }, [
      h('label', { for: assocId(awakeSel), i18n: 'settings.awake.title' }), awakeSel,
    ]),
    h('small', { class: 'hint', i18n: 'settings.awake.hint' }),
    State.info.os === 'windows' ? h('small', { class: 'hint', i18n: 'settings.awake.lid' }) : null,
    awakeNow,
    switchRow(guardSwitch, 'settings.guardian'),
    h('small', { class: 'hint', i18n: 'settings.guardian.hint' }),
  ]);
}

// autoVehiclesSwitch: "add vehicles from mods automatically" — stored inverted
// (autoModVehiclesOff), so the switch reads the way the admin thinks of it.
function autoVehiclesSwitch(c, F) {
  const cb = h('input', { type: 'checkbox', class: 'switch' });
  cb.checked = !c.autoModVehiclesOff;
  F.autoModVehiclesOff = { type: 'inverted', get value() { return !cb.checked; } };
  return cb;
}

function accessTab(c, form) {
  const { F } = form;
  F.exposure = h('select', {}, [
    h('option', { value: 'local', i18n: 'settings.exposure.local' }),
    h('option', { value: 'lan', i18n: 'settings.exposure.lan' }),
    h('option', { value: 'internet', i18n: 'settings.exposure.internet' }),
  ]);
  F.exposure.value = c.exposure || 'local';
  // Internet exposure needs a panel login first — say so instead of letting
  // the auto-save bounce off the server.
  F.exposure.addEventListener('change', (e) => {
    if (F.exposure.value === 'internet' && !(State.info && State.info.auth && State.info.auth.enabled)) {
      e.stopPropagation();
      F.exposure.value = State.config.exposure || 'local';
      toast(t('auth.err.internetNeedsLogin'), 'error');
      const card = document.getElementById('auth-card');
      if (card) { card.scrollIntoView({ behavior: 'smooth', block: 'center' }); card.classList.add('flash-target'); setTimeout(() => card.classList.remove('flash-target'), 1600); }
    } else if (F.exposure.value === 'local' && !isLoopbackHost(location.hostname)) {
      // The change applies at once: from a phone, "Local only"
      // would cut this very device off — ask first.
      e.stopPropagation();
      const want = F.exposure.value;
      F.exposure.value = State.config.exposure || 'lan';
      confirmModal(t('settings.exposure.leaveConfirm'), { danger: true, okText: t('action.continue') }).then(ok => {
        if (!ok) return;
        F.exposure.value = want;
        form.save();
      });
    }
  });
  const id = assocId(F.exposure);
  return [
    h('div', { class: 'card', id: 'settings-exposure' }, [
      cardTitle('i-livemap', 'settings.exposure', 'settings.exposure'),
      h('label', { for: id, class: 'sr-only', i18n: 'settings.exposure' }),
      F.exposure,
      h('small', { class: 'hint', i18n: 'settings.exposure.hint' }),
    ]),
    authCard(),
    remoteAccessCard(c, F),
  ];
}

// hoursMinutes edits a number of seconds as hours and minutes. A value set in
// seconds elsewhere stays exact until one of the two is changed.
function hoursMinutes(secs, label) {
  let value = Math.max(0, Number(secs) || 0);
  const num = (v, max, unit) => h('input', { type: 'number', min: '0', max: String(max), value: String(v), 'aria-label': label + ', ' + t(unit) });
  const total = Math.round(value / 60);
  const hh = num(Math.floor(total / 60), 168, 'unit.h'), mm = num(total % 60, 59, 'unit.min');
  const read = (el) => Math.max(0, Math.floor(Number(el.value) || 0));
  for (const el of [hh, mm]) el.addEventListener('input', () => { value = read(hh) * 3600 + read(mm) * 60; });
  return { type: 'seconds', get value() { return value; },
    el: h('span', { class: 'hm' }, [hh, h('span', { i18n: 'unit.h' }), mm, h('span', { i18n: 'unit.min' })]) };
}

function restartsTab(c, form) {
  const { F, autoSave } = form;
  const sw = (k) => { F[k] = h('input', { type: 'checkbox', class: 'switch' }); F[k].checked = !!c[k]; return F[k]; };
  const every = hoursMinutes(c.autoRestartSeconds, t('settings.autorestart'));
  F.autoRestartSeconds = every;
  F.restartEmptyMaxWaitMinutes = h('input', { type: 'number', min: '0', value: c.restartEmptyMaxWaitMinutes ?? 60 });
  F.restartMemThresholdMB = h('input', { type: 'number', min: '0', value: c.restartMemThresholdMB ?? 8000 });
  return [
    h('div', { class: 'card' }, [
      cardTitle('i-refresh', 'settings.autorestart.title', 'settings.restart'),
      switchRow(sw('autoRestartEnabled'), 'settings.autorestart.enable'),
      h('div', { class: 'under-switch' }, [
        h('div', { class: 'every-row' }, [h('span', { i18n: 'settings.autorestart' }), every.el]),
        h('small', { class: 'hint', i18n: 'settings.autorestart.hint' }),
      ]),
      switchRow(sw('restartOnCrash'), 'settings.watchdog', 'settings.watchdog'),
      h('small', { class: 'hint', i18n: 'settings.watchdog.hint' }),
      h('h4', { class: 'sub-title', i18n: 'settings.smartrestart.title' }),
      switchRow(sw('restartOnlyWhenEmpty'), 'settings.smartrestart.empty'),
      h('small', { class: 'hint', i18n: 'settings.smartrestart.empty.hint' }),
      h('div', { class: 'under-switch narrow' }, field('settings.smartrestart.maxwait', F.restartEmptyMaxWaitMinutes)),
      switchRow(sw('restartOnHighMem'), 'settings.smartrestart.mem'),
      h('small', { class: 'hint', i18n: 'settings.smartrestart.mem.hint' }),
      h('div', { class: 'under-switch narrow' }, field('settings.smartrestart.memthresh', F.restartMemThresholdMB)),
    ]),
    scheduledRestartsCard(c, F, autoSave),
    restartBehaviourCard(c, F, autoSave),
    scheduledProfilesCard(c, F, autoSave),
    // The RCon announcements live on the Server messages page now, next to
    // the messages DayZ shows itself.
    h('div', { class: 'info-bar ann-moved' }, [h('span', { class: 'grow', i18n: 'settings.ann.moved' }),
      h('button', { type: 'button', class: 'secondary small', i18n: 'settings.ann.open', onclick: () => { State.msgsTab = 'panel'; navigate('messages'); } })]),
  ];
}

function backupsTab(c, form) {
  const { F } = form;
  F.backupIntervalHours = h('input', { type: 'number', min: '0', value: c.backupIntervalHours ?? 0 });
  F.backupKeep = h('input', { type: 'number', min: '1', value: c.backupKeep || 10 });
  return [
    h('div', { class: 'card' }, [
      cardTitle('i-archive', 'settings.autobackup.title', 'settings.backup'),
      h('p', { class: 'hint', i18n: 'settings.autobackup.hint' }),
      h('div', { class: 'grid-2' }, [field('settings.autobackup.every', F.backupIntervalHours), field('settings.autobackup.keep', F.backupKeep)]),
      h('div', { class: 'actions' }, [
        h('button', { i18n: 'settings.autobackup.now', onclick: (e) => withBusy(e.currentTarget, async () => {
          try { const r = await api.post('/api/backup/run', {}); toast(`${t('msg.saved')} — ${r.path}`, 'ok'); }
          catch (err) { handleErr(err); }
        }) }),
      ]),
    ]),
    worldBackupCard(c, F),
    backupCard(),
  ];
}

// worldBackupCard: the world save (storage_N: players, bases, vehicles)
// zipped while the server is down for a restart, the backups made, and
// putting one back (internal/app/worldbackup.go).
function worldBackupCard(c, F) {
  F.worldBackupOnRestart = h('input', { type: 'checkbox', class: 'switch' });
  F.worldBackupOnRestart.checked = !!c.worldBackupOnRestart;
  // An interval set in manager.json that is not in the list is offered too,
  // or the page's auto-save would turn it into "every restart".
  const hours = [0, 6, 12, 24, 48];
  const cur = Number(c.worldBackupHours) > 0 ? Math.round(Number(c.worldBackupHours)) : 0;
  if (!hours.includes(cur)) hours.push(cur), hours.sort((a, b) => a - b);
  const every = h('select', { 'aria-label': t('wb.every') }, hours.map(n => h('option', { value: String(n), text: n ? tn('wb.everyH', { n }) : t('wb.each') })));
  every.value = String(cur);
  F.worldBackupHours = { get value() { return Number(every.value); } }; // sent as a number
  F.worldBackupKeep = h('input', { type: 'number', min: '1', max: '100', value: c.worldBackupKeep || 5 });
  const list = h('div', { class: 'wb-list' });
  const where = h('p', { class: 'hint mono wb-where' });
  // Before the server's first run there is no world save to back up.
  const noSave = h('p', { class: 'hint', i18n: 'wb.noSave', hidden: true });
  const nowBtn = h('button', { type: 'button', i18n: 'wb.now', onclick: (e) => withBusy(e.currentTarget, async () => {
    try { const r = await api.post('/api/world-backups/run', {}); toast(t('msg.saved') + ' — ' + r.name, 'ok'); await load(); }
    catch (err) { handleErr(err); }
  }) });
  const draw = (d) => {
    where.textContent = d.storage ? d.storage : (d.storageError || '');
    noSave.hidden = d.storageExists !== false;
    nowBtn.disabled = d.storageExists === false;
    const items = d.items || [];
    list.replaceChildren(...(items.length ? items.map(b => h('div', { class: 'wb-row' }, [
      h('span', { class: 'wb-ico', html: svgIcon('i-archive', 15) }),
      h('div', { class: 'wb-main' }, [h('b', { class: 'mono', text: b.name }), h('span', { class: 'hint', text: new Date(b.time).toLocaleString(uiLocale()) + ' · ' + bytes(b.size) })]),
      h('button', { type: 'button', class: 'secondary small', text: t('wb.restore'), onclick: async (e) => {
        const btn = e.currentTarget;
        if (!(await confirmModal(t('wb.restore.confirm').replace('{name}', b.name), { danger: true, okText: t('wb.restore') }))) return;
        await withBusy(btn, async () => {
          try { await api.post('/api/world-backups/act', { name: b.name, action: 'restore' }); toast(t('wb.restored'), 'ok'); }
          catch (err) { handleErr(err); }
        });
      } }),
      h('button', { type: 'button', class: 'icon-btn', title: t('action.delete'), 'aria-label': t('action.delete') + ' ' + b.name, html: svgIcon('i-trash', 15), onclick: async () => {
        if (!(await confirmModal(t('confirm.delete').replace('{name}', b.name), { danger: true, okText: t('action.delete') }))) return;
        try { draw({ ...d, items: (await api.post('/api/world-backups/act', { name: b.name, action: 'delete' })).items }); }
        catch (err) { handleErr(err); }
      } }),
    ])) : [h('p', { class: 'hint', text: t('wb.none') })]));
  };
  const load = () => api.get('/api/world-backups').then(draw).catch(() => {});
  load();
  // How often and how many only matter while the switch is on.
  const syncOn = () => { every.disabled = F.worldBackupKeep.disabled = !F.worldBackupOnRestart.checked; };
  F.worldBackupOnRestart.addEventListener('change', syncOn);
  syncOn();
  return h('div', { class: 'card' }, [
    cardTitle('i-missiondb', 'wb.title'),
    h('p', { class: 'hint', i18n: 'wb.hint' }),
    switchRow(F.worldBackupOnRestart, 'wb.enable'),
    h('div', { class: 'grid-2' }, [field('wb.every', every), field('wb.keep', F.worldBackupKeep)]),
    where,
    noSave,
    h('div', { class: 'actions' }, [nowBtn]),
    h('h4', { class: 'sub-title', i18n: 'wb.list' }),
    list,
  ]);
}

// discordTab: notifications to Discord — the main webhook and a channel per
// kind of message (players' announcements, alerts, joins, kill feed, chat,
// moderation), which events go where, who is pinged on alerts, the bot's name
// and language, the live status message.
const DC_CHANNEL_ICON = { main: 'i-objects', public: 'i-messages', alerts: 'i-siren', players: 'i-players', kills: 'i-skull', chat: 'i-chat', admin: 'i-shield' };
const dcChannelIcon = (id) => h('span', { class: 'dc-ch-ico ' + id, 'aria-hidden': 'true', html: svgIcon(DC_CHANNEL_ICON[id] || 'i-chat', 18) });

function discordTab(c, form) {
  const { F } = form;
  F.discordEnabled = h('input', { type: 'checkbox', class: 'switch' });
  F.discordEnabled.checked = !!c.discordEnabled;
  F.discordWebhookURL = h('input', { type: 'text', value: c.discordWebhookURL || '', placeholder: 'https://discord.com/api/webhooks/…', spellcheck: 'false', 'aria-label': t('settings.discord.url') });
  F.discordPlayersWebhookURL = h('input', { type: 'text', value: c.discordPlayersWebhookURL || '', placeholder: 'https://discord.com/api/webhooks/…', spellcheck: 'false', 'aria-label': t('discord.ch.players') });
  F.discordMention = h('input', { type: 'text', value: c.discordMention || '', placeholder: 'here / everyone / 123456789012345678', spellcheck: 'false', 'aria-label': t('discord.mention') });
  F.discordUsername = h('input', { type: 'text', maxlength: '80', value: c.discordUsername || '', placeholder: 'DayZ Server', 'aria-label': t('discord.username') });
  F.discordAvatarURL = h('input', { type: 'text', value: c.discordAvatarURL || '', placeholder: 'https://…/logo.png', spellcheck: 'false', 'aria-label': t('discord.avatar') });
  F.discordLanguage = h('select', { 'aria-label': t('discord.language') });
  F.discordLanguage.append(h('option', { value: '', i18n: 'discord.language.panel' }));
  for (const l of (State.languages || [])) F.discordLanguage.append(h('option', { value: l.code, text: l.name }));
  F.discordLanguage.value = c.discordLanguage || '';
  F.discordStatus = h('input', { type: 'checkbox', class: 'switch' });
  F.discordStatus.checked = !!c.discordStatus;
  // The hour of the daily summary (the "Daily summary" event).
  const dailySel = h('select', { 'aria-label': t('discord.dailyHour') },
    Array.from({ length: 24 }, (_, i) => h('option', { value: String(i), text: String(i).padStart(2, '0') + ':00' })));
  dailySel.value = String(c.discordDailyHour || 0);
  F.discordDailyHour = { get value() { return Number(dailySel.value); } }; // sent as a number

  // Channels: one webhook per kind of message ("players" keeps its own
  // field from before; the rest live in discordChannels).
  const chInputs = {};
  const chSaved = Object.assign({}, c.discordChannels || {});
  F.discordChannels = { type: 'map', get value() {
    if (!Object.keys(chInputs).length) return undefined;
    // Every channel, empty ones too: the server merges maps, so a cleared
    // webhook must be sent as "" to go.
    const out = {};
    for (const [id, inp] of Object.entries(chInputs)) if (id !== 'players') out[id] = inp.value.trim();
    return out;
  } };
  // Events: on/off and, when not their own, the channel they go to.
  const events = Object.assign({}, c.discordEvents || {});
  const routes = Object.assign({}, c.discordRoutes || {});
  const boxes = {};
  const routeSel = {};
  F.discordEvents = { type: 'map', get value() {
    // Not loaded yet: send nothing, so a quick edit elsewhere keeps the
    // saved switches instead of resetting them to the defaults.
    if (!Object.keys(boxes).length) return undefined;
    const out = {};
    for (const [k, cb] of Object.entries(boxes)) out[k] = cb.checked;
    return out;
  } };
  F.discordRoutes = { type: 'map', get value() {
    if (!Object.keys(routeSel).length) return undefined;
    const out = {};
    for (const [k, sel] of Object.entries(routeSel)) out[k] = sel.value; // "" = its own channel
    return out;
  } };

  let channels = [];          // [{id, fallback}] from the catalog
  const chName = (id) => t('discord.ch.' + id);
  const hasHook = (id) => {
    const inp = id === 'main' ? F.discordWebhookURL : id === 'players' ? F.discordPlayersWebhookURL : chInputs[id];
    return !!(inp && inp.value.trim());
  };
  // Where a channel's messages end up now: itself, or down its fallbacks.
  const resolve = (id) => {
    for (let i = 0; id && i < 4; i++) {
      if (hasHook(id)) return id;
      const ch = channels.find(x => x.id === id);
      id = ch ? ch.fallback : '';
    }
    return '';
  };
  const repaint = [];
  const paintAll = () => repaint.forEach(fn => fn());

  // What the pointed-at event's message looks like in the channel: its
  // emoji, colour, title, the ping on alerts, the footer — and where it goes.
  const preview = h('div', { class: 'dc-preview' });
  const previewWrap = h('div', { class: 'dc-preview-wrap' }, [
    h('div', { class: 'dc-preview-label' }, [h('span', { i18n: 'discord.preview' }), h('small', { class: 'hint', i18n: 'discord.preview.hint' })]),
    preview,
  ]);
  const sample = {
    join: () => t('discord.line.join').replace('{name}', 'Survivor'),
    leave: () => t('discord.line.leave').replace('{name}', 'Survivor'),
    watch: () => t('discord.line.watch').replace('{name}', 'Survivor'),
    kill: () => t('discord.line.kill').replace('{killer}', 'Survivor').replace('{victim}', 'Bandit') + ' (M4A1, 212 m)',
    chat: () => '`Global` **Survivor**: hello',
    restartplanned: () => t('discord.restartplanned.in').replace('{m}', '5'),
    daily: () => [t('discord.daily.peak').replace('{n}', '37 / 60'), t('discord.daily.players').replace('{n}', '112').replace('{new}', '9'),
      t('discord.daily.kills').replace('{n}', '54'), t('discord.daily.top').replace('{name}', 'Survivor').replace('{n}', '7'),
      t('discord.daily.uptime').replace('{pct}', '98%')].join(String.fromCharCode(10)),
  };
  let shown = null;
  const showPreview = (ev) => {
    shown = ev;
    const name = F.discordUsername.value.trim() || 'DayZ Server';
    const avatar = F.discordAvatarURL.value.trim();
    const ping = ev.alert ? F.discordMention.value.trim() : '';
    const srv = (Srv.current && Srv.current()) ? Srv.current().name : '';
    const at = new Date().toLocaleTimeString(uiLocale(), { hour: '2-digit', minute: '2-digit' });
    const dest = resolve((routeSel[ev.key] && routeSel[ev.key].value) || ev.channel || 'main');
    preview.style.setProperty('--dc', ev.color || 'var(--accent)');
    preview.replaceChildren(...[
      h('div', { class: 'dc-pv-channel', text: dest ? '# ' + t('discord.ch.' + dest).toLowerCase().replace(/\s+/g, '-') : t('discord.route.nowhere') }),
      h('div', { class: 'dc-pv-msg' }, [
        /^https:\/\//.test(avatar)
          ? h('img', { class: 'dc-pv-avatar', src: avatar, alt: '', referrerpolicy: 'no-referrer', onerror: (e) => { e.currentTarget.replaceWith(h('span', { class: 'dc-pv-avatar', text: name.charAt(0).toUpperCase() })); } })
          : h('span', { class: 'dc-pv-avatar', 'aria-hidden': 'true', text: name.charAt(0).toUpperCase() }),
        h('div', { class: 'dc-pv-body' }, [
          h('div', { class: 'dc-pv-head' }, [h('b', { text: name }), h('span', { class: 'dc-pv-bot', text: 'APP' }), h('span', { class: 'dc-pv-time', text: at })]),
          ping ? h('div', { class: 'dc-pv-ping', text: /^\d+$/.test(ping) ? '@role' : '@' + ping.replace(/^@/, '') }) : null,
          h('div', { class: 'dc-pv-embed' }, [
            h('div', { class: 'dc-pv-title', text: t('discord.' + ev.key) }),
            sample[ev.key] ? h('div', { class: 'dc-pv-desc', text: sample[ev.key]() }) : null,
            h('div', { class: 'dc-pv-foot', text: (srv ? srv + ' · ' : '') + 'DayZ Server Manager' }),
          ].filter(Boolean)),
        ].filter(Boolean)),
      ]),
    ]);
  };
  repaint.push(() => { if (shown) showPreview(shown); });

  const testBtn = (key, input) => h('button', { class: 'secondary small', i18n: key, onclick: (e) => withBusy(e.currentTarget, async () => {
    const url = input.value.trim();
    if (!url) { toast(t('discord.needUrl'), 'error'); return; }
    try {
      await api.post('/api/discord/test', { url, mention: F.discordMention.value.trim(), username: F.discordUsername.value.trim(),
        avatar: F.discordAvatarURL.value.trim(), language: F.discordLanguage.value });
      toast(t('msg.sent'), 'ok');
    } catch (err) { handleErr(err); }
  }) });

  const channelsHost = h('div', { class: 'dc-channels' }, h('p', { class: 'hint', i18n: 'msg.loading' }));
  const eventsHost = h('div', { class: 'dc-events' }, h('p', { class: 'hint', i18n: 'msg.loading' }));
  (async () => {
    let cat;
    try { cat = await api.get('/api/discord/catalog'); } catch (e) { eventsHost.textContent = e.message; channelsHost.textContent = ''; return; }
    channels = cat.channels || [];

    // ---- the channels
    channelsHost.innerHTML = '';
    for (const ch of channels) {
      const inp = ch.id === 'players' ? F.discordPlayersWebhookURL
        : h('input', { type: 'text', value: chSaved[ch.id] || '', placeholder: 'https://discord.com/api/webhooks/…', spellcheck: 'false', 'aria-label': t('discord.ch.' + ch.id) });
      chInputs[ch.id] = inp;
      const state = h('span', { class: 'dc-ch-state' });
      repaint.push(() => {
        const own = hasHook(ch.id);
        const to = own ? ch.id : resolve(ch.fallback);
        // Nothing set up yet: everything heads for the main channel anyway.
        state.className = 'dc-ch-state' + (own ? ' own' : '');
        state.textContent = own ? t('discord.ch.own') : t('discord.ch.to').replace('{ch}', chName(to || 'main'));
      });
      inp.addEventListener('input', paintAll);
      channelsHost.append(h('div', { class: 'dc-ch' }, [
        dcChannelIcon(ch.id),
        h('div', { class: 'dc-ch-main' }, [
          h('div', { class: 'dc-ch-head' }, [h('b', { i18n: 'discord.ch.' + ch.id }), state]),
          h('small', { class: 'hint', i18n: 'discord.ch.' + ch.id + '.hint' }),
          h('div', { class: 'dc-ch-row' }, [inp, testBtn('discord.test.short', inp)]),
        ]),
      ]));
    }
    F.discordWebhookURL.addEventListener('input', paintAll);

    // ---- the events
    eventsHost.innerHTML = '';
    // Server's long list on the left; players, moderation and the preview
    // stacked on the right, so the two columns end about level.
    const cols = [h('div', { class: 'dc-col' }), h('div', { class: 'dc-col' })];
    eventsHost.append(...cols);
    const groupIcon = { server: 'i-server', players: 'i-players', admin: 'i-shield' };
    for (const group of ['server', 'players', 'admin']) {
      const items = (cat.events || []).filter(e => e.group === group);
      const count = h('span', { class: 'dc-count' });
      const recount = () => {
        const on = items.filter(ev => boxes[ev.key].checked).length;
        count.textContent = on + '/' + items.length;
        count.classList.toggle('none', on === 0);
      };
      const col = h('div', { class: 'dc-group' }, [h('div', { class: 'dc-group-head' }, [
        h('span', { class: 'card-title-icon', html: svgIcon(groupIcon[group], 15) }),
        h('h4', { class: 'sub-title', i18n: 'discord.group.' + group }), count,
      ])]);
      for (const ev of items) {
        const cb = h('input', { type: 'checkbox', class: 'switch', onchange: recount, 'aria-label': t('discord.ev.' + ev.key) });
        cb.checked = (ev.key in events) ? !!events[ev.key] : !!ev.default;
        boxes[ev.key] = cb;
        // Where it goes: its own channel ("auto"), or one the admin picks.
        const sel = h('select', { class: 'dc-route', 'aria-label': t('discord.route') + ': ' + t('discord.ev.' + ev.key) });
        const autoOpt = h('option', { value: '' });
        sel.append(autoOpt, ...['main', ...channels.map(x => x.id)].map(id => h('option', { value: id, text: chName(id) })));
        sel.value = routes[ev.key] || '';
        routeSel[ev.key] = sel;
        repaint.push(() => {
          const to = resolve(ev.channel || 'main');
          autoOpt.textContent = t('discord.route.auto').replace('{ch}', chName(to || 'main'));
          sel.classList.toggle('moved', !!sel.value);
        });
        sel.addEventListener('change', () => { paintAll(); showPreview(ev); });
        const row = h('div', { class: 'dc-ev', style: { '--dc': ev.color || 'var(--accent)' },
          onmouseenter: () => showPreview(ev), onfocusin: () => showPreview(ev) }, [
          h('span', { class: 'dc-ico', 'aria-hidden': 'true', text: ev.icon || '•' }),
          h('label', { class: 'dc-ev-name' }, [h('span', { i18n: 'discord.ev.' + ev.key }),
            ev.alert ? h('span', { class: 'badge warn dc-tag', i18n: 'discord.alertTag', title: t('discord.mention.hint') }) : null].filter(Boolean)),
          sel,
          cb,
        ]);
        col.append(row);
      }
      recount();
      cols[group === 'server' ? 0 : 1].append(col);
    }
    cols[1].append(previewWrap);
    const first = (cat.events || [])[0];
    paintAll();
    if (first) showPreview(first);
    applyI18n();
  })();
  for (const inp of [F.discordUsername, F.discordAvatarURL, F.discordMention]) inp.addEventListener('input', () => { if (shown) showPreview(shown); });

  return [
    h('div', { class: 'card' }, [
      cardTitle('i-chat', 'settings.discord.title'),
      h('p', { class: 'hint', i18n: 'settings.discord.hint' }),
      switchRow(F.discordEnabled, 'settings.discord.enable'),
      h('div', { class: 'dc-ch dc-ch-main-hook' }, [
        dcChannelIcon('main'),
        h('div', { class: 'dc-ch-main' }, [
          h('div', { class: 'dc-ch-head' }, [h('b', { i18n: 'discord.ch.main' })]),
          h('small', { class: 'hint', i18n: 'discord.ch.main.hint' }),
          h('div', { class: 'dc-ch-row' }, [F.discordWebhookURL, testBtn('discord.test.short', F.discordWebhookURL)]),
        ]),
      ]),
    ]),
    h('div', { class: 'card' }, [
      cardTitle('i-layers', 'discord.channels'),
      h('p', { class: 'hint', i18n: 'discord.channels.hint' }),
      channelsHost,
    ]),
    h('div', { class: 'card' }, [
      cardTitle('i-events', 'discord.events'),
      h('p', { class: 'hint', i18n: 'discord.events.hint2' }),
      eventsHost,
    ]),
    h('div', { class: 'card' }, [
      cardTitle('i-settings', 'discord.look'),
      h('div', { class: 'grid-2' }, [
        field('discord.mention', F.discordMention, 'discord.mention.hint'),
        field('discord.language', F.discordLanguage),
        field('discord.username', F.discordUsername),
        field('discord.avatar', F.discordAvatarURL, 'discord.avatar.hint'),
      ]),
    ]),
    h('div', { class: 'card' }, [
      cardTitle('i-dashboard', 'discord.status'),
      switchRow(F.discordStatus, 'discord.status.enable'),
      h('small', { class: 'hint', i18n: 'discord.status.hint2' }),
      h('div', { class: 'grid-2 dc-daily' }, [field('discord.dailyHour', dailySel, 'discord.dailyHour.hint')]),
      serverClockNote(),
    ]),
  ];
}

// settingsScope says what a settings tab applies to when the panel runs more
// than one server: the server this tab manages, or the whole panel.
function settingsScope(tab) {
  if (!Srv.list || Srv.list.length < 2) return null;
  const cur = Srv.current();
  const name = cur ? cur.name : '';
  if (tab === 'access') return h('div', { class: 'scope-note panel', i18n: 'settings.scope.panel' });
  const key = tab === 'general' ? 'settings.scope.mixed' : 'settings.scope.server';
  return h('div', { class: 'scope-note' }, [h('span', { text: t(key).replace('{name}', name) })]);
}

async function renderSettings(root, tab) {
  const c = State.config;
  const form = configForm();
  root.append(pageHeader('nav.settings', 'settings.tab.' + tab + '.subtitle', [form.savedNote]));
  root.append(settingsTabBar(tab));
  const scope = settingsScope(tab);
  if (scope) root.append(scope);
  const build = { general: generalTab, access: accessTab, restarts: restartsTab, backups: backupsTab, discord: discordTab }[tab] || generalTab;
  form.body.append(...build(c, form).filter(Boolean));
  root.append(form.body);
  root._save = form.save; // Ctrl+S saves immediately
}

Views.settings = (root) => renderSettings(root, 'general');
for (const tb of SETTINGS_TABS) {
  if (tb.id !== 'general') Views['settings/' + tb.id] = (root) => renderSettings(root, tb.id);
}
