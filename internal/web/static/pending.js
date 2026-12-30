/*
  DayZ Server Manager — editing while the server runs.
  Copyright (c) 2026 Aristarh Ucolov.

  DayZ reads its configuration when it starts, so files are saved at any time
  and apply at the next restart. The bar under the top bar says how many saved
  changes the running server has not read yet, and which profile, map or mod
  versions go in when it goes down. The backend is internal/web/runinfo.go and
  profilestate.go.
*/

// editLocked: "Lock the settings while the server runs" (Settings → General)
// is on and the server is up — the backend refuses every edit then.
function editLocked() {
  const s = State.serverStatus || {};
  return !!(s.running && s.locked);
}

// runningBanner is what a page with settings says at its top while the server
// runs: when the edits apply, or that they are locked.
function runningBanner() {
  if (editLocked()) return h('div', { class: 'warning-bar', i18n: 'guard.serverRunning' });
  return h('div', { class: 'live-note' }, [h('span', { class: 'live-note-icon', html: svgIcon('i-clock', 15) }), h('span', { i18n: 'pending.note' })]);
}

// stagedParts names what goes in at the next restart, shortest first.
function stagedParts(st) {
  const out = [];
  if (!st) return out;
  if (st.profile) out.push(tn('pending.staged.profile', { name: st.profile.name || st.profile.slug }));
  if (st.mission) out.push(tn('pending.staged.mission', { name: st.mission }));
  if (st.wipe) out.push(t('pending.staged.wipe.' + st.wipe));
  if ((st.mods || []).length) out.push(tn('pending.staged.modsN', { n: st.mods.length }));
  return out;
}

const RESTART_REASONS = ['interval', 'scheduled', 'memory', 'modupdate', 'profile', 'serverupdate', 'changes', 'manual', 'messages', 'wipe'];
// planWipe: what a restart wipes, "with a wipe — World only".
const planWipe = (plan) => t(plan.reason === 'wipe' ? 'restart.reason.wipe' : 'restart.withWipe') + ' — ' + t('wipe.mode.' + plan.wipe);
const restartReason = (r) => RESTART_REASONS.includes(r) ? t('restart.reason.' + r) : r;

let _pendingKey = '';
let _pendingTimer = 0;
function renderPendingBar() {
  const bar = document.getElementById('pending-bar');
  if (!bar) return;
  const s = State.serverStatus || {};
  const staged = stagedParts(s.staged);
  const count = s.running ? (s.pending || 0) : 0;
  // (One that waits for an empty server has no time to count down to.)
  const plan = s.nextRestart && !s.nextRestart.waitingEmpty && (s.nextRestart.active || s.nextRestart.postponed) ? s.nextRestart : null;
  const show = !!(count || staged.length || s.stagedError || plan);
  // Redrawn only when it says something else: the status poll runs every few
  // seconds, and a button must not vanish under the pointer.
  const key = JSON.stringify([State.lang, s.running, s.stopping, count, staged, s.stagedError, plan && plan.at, plan && plan.reason, plan && plan.wipe, plan && plan.active, plan && plan.kicking]);
  if (key === _pendingKey) return;
  // The profile page counts the same edits: made elsewhere, they show there too.
  const view = document.getElementById('view');
  if (_pendingKey && _route === 'cfgprofiles' && view && view._reloadProfiles) view._reloadProfiles();
  _pendingKey = key;
  clearInterval(_pendingTimer);
  bar.hidden = !show;
  bar.replaceChildren();
  if (!show) return;
  bar.classList.toggle('counting', !!plan);
  const text = h('div', { class: 'pending-text' });
  if (plan) {
    const left = h('b', { class: 'pending-left' });
    const tick = () => {
      const sec = Math.max(0, Math.round((plan.at - Date.now() - (State.clockSkew || 0)) / 1000));
      left.textContent = Math.floor(sec / 60) + ':' + String(sec % 60).padStart(2, '0');
    };
    tick();
    _pendingTimer = setInterval(tick, 1000);
    text.append(h('span', { i18n: 'pending.counting' }), ' ', left,
      plan.wipe && plan.reason === 'wipe' ? '' : h('span', { class: 'hint', text: restartReason(plan.reason) }),
      plan.wipe ? h('span', { class: 'badge err', text: planWipe(plan) }) : '',
      plan.postponed && !plan.active ? h('span', { class: 'badge info', i18n: 'restart.postponed' }) : '');
  }
  if (count || staged.length) {
    const what = [];
    if (count) what.push(tn('pending.changesN', { n: count }));
    what.push(...staged);
    text.append(h('span', { class: 'pending-what', text: (s.running ? t('pending.atRestart') : t('pending.atStart')) + ' ' + what.join(' · ') }));
  }
  if (s.stagedError) text.append(h('span', { class: 'pending-error', text: tn('pending.failed', { what: s.stagedError }) }));
  bar.append(h('span', { class: 'pending-icon', html: svgIcon(plan ? 'i-clock' : 'i-refresh', 16) }), text);
  const acts = h('div', { class: 'pending-actions' });
  if (plan && !plan.kicking) acts.append(h('button', { type: 'button', class: 'secondary small', i18n: 'restart.order', onclick: () => openRestartOrder() }));
  if (count || staged.length) acts.append(h('button', { type: 'button', class: 'secondary small', i18n: 'pending.show', onclick: () => openPendingDialog() }));
  if (s.stagedError && !staged.length) {
    acts.append(h('button', { type: 'button', class: 'secondary small', i18n: 'action.close', onclick: (e) => withBusy(e.currentTarget, async () => {
      try { await api.post('/api/staged/cancel', {}); await refreshStatus(); } catch (err) { handleErr(err); }
    }) }));
  }
  bar.append(acts);
}

// Which page edits a file, by its name in the configuration set. The first
// match wins.
const PENDING_FILES = [
  [/^(serverDZ\.cfg|dayzsetting\.xml)$/i, 'server', 'nav.server'],
  [/^priority\.txt$/i, 'players', 'nav.players'],
  [/^mission\/db\/types\.xml$/i, 'types', 'nav.types'],
  [/^mission\/db\/events\.xml$/i, 'events', 'nav.events'],
  [/^mission\/db\/globals\.xml$/i, 'globals', 'nav.globals'],
  [/^mission\/db\/messages\.xml$/i, 'messages', 'nav.messages'],
  [/^mission\/db\//i, 'missiondb', 'nav.missionDb'],
  [/^mission\/cfggameplay\.json$/i, 'gameplay', 'nav.gameplay'],
  [/^mission\/cfgweather\.xml$/i, 'weather', 'nav.weather'],
  [/^mission\/cfgspawnabletypes\.xml$/i, 'attachments', 'nav.attach'],
  [/^mission\/cfgrandompresets\.xml$/i, 'randompresets', 'nav.randompresets'],
  [/^mission\/cfgplayerspawnpoints\.xml$/i, 'spawnpoints', 'nav.spawnpoints'],
  [/^mission\/cfgeventspawns\.xml$/i, 'eventmap', 'nav.eventmap'],
  [/^mission\/cfgeffectarea\.json$/i, 'zones', 'nav.zones'],
  [/^mission\/custom\/.*\.json$/i, 'objects', 'nav.objects'],
  [/^mission\/moded_types\//i, 'moded', 'nav.modedTypes'],
  [/^mission\/dzm_vehicles\//i, 'vehicles', 'nav.vehicles'],
];

function pendingFileRow(name) {
  const hit = PENDING_FILES.find(([re, route]) => re.test(name) && Views[route]);
  const path = name.replace(/^mission\//, '');
  return h('div', { class: 'pending-row' }, [
    hit ? h('a', { href: '#' + hit[1], class: 'pending-page', i18n: hit[2] }) : h('span', { class: 'pending-page hint', i18n: 'files.title' }),
    h('span', { class: 'mono pending-path', text: path }),
  ]);
}

// launchLabel names a launch setting (config-profiles/diff, pending-restart).
const LAUNCH_LABEL = {
  mods: 'nav.mods', serverCfg: 'settings.serverCfg', cpuCount: 'settings.cpuCount', limitFPS: 'settings.limitFps',
  extraLaunchParams: 'settings.extraParams', doLogs: 'settings.flag.dologs', adminLog: 'settings.flag.adminlog',
  netLog: 'settings.flag.netlog', freezeCheck: 'settings.flag.freezecheck', filePatching: 'settings.flag.filePatching',
  serverPort: 'settings.serverPort', bePath: 'settings.bepath', profilesDir: 'settings.profilesDir',
};
function launchChangeRow(c) {
  let val;
  if (c.key === 'mods' || c.key === 'serverMods') {
    const a = c.from ? c.from.split(';') : [], b = c.to ? c.to.split(';') : [];
    const add = b.filter(x => !a.includes(x)), del = a.filter(x => !b.includes(x));
    val = (add.length || del.length)
      ? [...add.map(x => h('span', { class: 'diff-plus', text: '+' + x })), ...del.map(x => h('span', { class: 'diff-minus', text: '−' + x }))]
      : [h('span', { class: 'hint', i18n: 'cfgProfiles.diff.order' })];
  } else {
    const fmt = (v) => v === 'true' ? t('cfgProfiles.on') : v === 'false' ? t('cfgProfiles.off') : (v || '—');
    val = [h('span', { text: fmt(c.from) + ' → ' + fmt(c.to) })];
  }
  return h('div', { class: 'cfgp-diff-row' }, [
    LAUNCH_LABEL[c.key] ? h('span', { class: 'cfgp-diff-key', i18n: LAUNCH_LABEL[c.key] }) : h('code', { class: 'cfgp-diff-key', text: '-serverMod' }),
    h('span', { class: 'cfgp-diff-val' }, val),
  ]);
}

// Settings of the panel's own server mod, by the name the backend gives them.
const GAME_LABEL = {
  admin: ['nav.admin', 'admin'], arena: ['nav.arena', 'arena'], safeZones: ['nav.safezones', 'safezones'], spawnStats: ['lo.stats.title', 'loadout'],
  unchambered: ['li.chamber', 'loadout'], vehicleTweaks: ['nav.vehicles', 'vehicles'], messages: ['nav.messages', 'messages'],
};
function gameChangeRow(k) {
  const [key, route] = GAME_LABEL[k] || [k, ''];
  return h('div', { class: 'cfgp-diff-row' }, [
    route && Views[route] ? h('a', { class: 'cfgp-diff-key', href: '#' + route, i18n: key }) : h('span', { class: 'cfgp-diff-key', i18n: key }),
    h('span', { class: 'cfgp-diff-val hint', i18n: 'pending.game' }),
  ]);
}

// restartChoices are the ways to restart now: with the usual warnings, or at
// once. done runs after either.
function restartChoices(done) {
  const c = State.config || {};
  const warn = (c.restartWarnMinutes || []).filter(m => m > 0).sort((a, b) => b - a);
  const go = (path, ok) => (e) => withBusy(e.currentTarget, async () => {
    try { await api.post(path, {}); toast(t(ok), 'ok'); await refreshStatus(); if (done) done(); } catch (err) { handleErr(err); }
  });
  return {
    note: h('p', { class: 'hint', text: warn.length ? tn('pending.warnAt', { list: warn.join(', ') }) : t('pending.noWarn') }),
    buttons: [
      h('button', { type: 'button', class: 'primary', i18n: 'pending.restart.countdown', onclick: go('/api/server/restart-countdown', 'pending.restart.counting') }),
      h('button', { type: 'button', class: 'secondary', i18n: 'pending.restart.now', onclick: go('/api/server/restart', 'msg.restarting') }),
    ],
  };
}

// whenOptions asks when something that needs a stopped server happens while it
// runs: at the next restart, after a countdown, or at once.
function whenOptions(name, value, onChange) {
  const warn = ((State.config || {}).restartWarnMinutes || []).filter(x => x > 0).sort((a, b) => b - a);
  const opts = h('div', { class: 'when-options', role: 'radiogroup' });
  for (const [v, hint] of [['restart', t('when.restart.hint')],
    ['countdown', warn.length ? tn('pending.warnAt', { list: warn.join(', ') }) : t('pending.noWarn')],
    ['now', t('when.now.hint')]]) {
    const r = h('input', { type: 'radio', name, value: v });
    r.checked = v === value;
    r.onchange = () => onChange(v);
    opts.append(h('label', { class: 'when-option' }, [r, h('span', {}, [h('b', { i18n: 'when.' + v }), h('small', { class: 'hint', text: hint })])]));
  }
  return opts;
}

// openRestartOrder moves the restart that is counting down, or calls it off.
// What the players are told is remembered for the next time.
function openRestartOrder() {
  const plan = (State.serverStatus || {}).nextRestart;
  if (!plan) return;
  const m = openModal({ title: t('restart.order.title'), cls: 'restart-order' });
  const said = (kind) => { try { return localStorage.getItem('dzm-restart-' + kind) || ''; } catch { return ''; } };
  const give = (btn, kind, minutes, input) => withBusy(btn, async () => {
    const text = input.value.trim();
    try { if (text === t('restart.' + kind + '.template')) localStorage.removeItem('dzm-restart-' + kind); else localStorage.setItem('dzm-restart-' + kind, text); } catch {}
    try {
      await api.post('/api/server/restart-order', { minutes, message: text.replaceAll('{m}', String(minutes)) });
      toast(minutes ? tn('restart.postpone.done', { n: minutes }) : t('restart.cancel.done'), 'ok');
      m.close();
      setTimeout(refreshStatus, 1200); // the countdown notices it within a second
    } catch (e) { handleErr(e); }
  });
  const later = h('input', { type: 'text', value: said('postpone') || t('restart.postpone.template') });
  const off = h('input', { type: 'text', value: said('cancel') || t('restart.cancel.template') });
  let min = 10;
  const go = h('button', { type: 'button', class: 'primary' });
  const pills = h('div', { class: 'seg', role: 'group', 'aria-label': t('restart.postpone') });
  const paint = () => {
    for (const b of pills.children) { const on = Number(b.dataset.min) === min; b.classList.toggle('active', on); b.setAttribute('aria-pressed', String(on)); }
    go.textContent = tn('restart.postpone.by', { n: min });
  };
  for (const n of [5, 10, 15, 30, 60, 120]) {
    pills.append(h('button', { type: 'button', class: 'seg-btn', 'data-min': String(n), text: tn('restart.minutes', { n }), onclick: () => { min = n; paint(); } }));
  }
  paint();
  go.onclick = () => give(go, 'postpone', min, later);
  const stop = h('button', { type: 'button', class: 'danger', i18n: 'restart.cancel', onclick: () => give(stop, 'cancel', 0, off) });
  const say = (input) => h('div', { class: 'field' }, [h('label', { i18n: 'restart.order.say', for: assocId(input) }), input]);
  m.body.append(
    h('p', {}, h('b', { text: [plan.wipe && plan.reason === 'wipe' ? '' : restartReason(plan.reason), plan.wipe ? planWipe(plan) : '', plan.waitingEmpty ? t('restart.waitingEmpty') : ''].filter(Boolean).join(' · ') })),
    h('h4', { class: 'sub-title', i18n: 'restart.postpone' }), pills, say(later), h('div', { class: 'actions' }, [go]),
    h('h4', { class: 'sub-title', i18n: 'restart.cancel.title' }),
    h('p', { class: 'hint', text: t(!plan.wipe ? 'restart.cancel.hint' : ((State.serverStatus || {}).staged || {}).wipe ? 'restart.cancel.hint.staged' : 'restart.cancel.hint.wipe') }), say(off),
    h('div', { class: 'actions' }, [stop, h('button', { type: 'button', i18n: 'action.close', onclick: () => m.close() })]));
  applyI18n();
}

async function openPendingDialog() {
  let d;
  try { d = await api.get('/api/pending-restart'); } catch (e) { handleErr(e); return; }
  const running = !!d.running;
  const m = openModal({ title: t(running ? 'pending.title' : 'pending.title.start'), wide: true });
  const p = d.pending || { files: [], launch: [], game: [] };
  const body = [];
  if (running) body.push(h('p', { class: 'hint', i18n: 'pending.explain' }));
  const st = d.staged || {};
  const drop = (what) => h('button', { type: 'button', class: 'secondary small', i18n: 'pending.cancel', onclick: (e) => withBusy(e.currentTarget, async () => {
    try { await api.post('/api/staged/cancel', { what }); m.close(); await refreshStatus(); toast(t('pending.cancelled'), 'ok'); } catch (err) { handleErr(err); }
  }) });
  const staged = [];
  if (st.profile) staged.push([tn('pending.staged.profile', { name: st.profile.name || st.profile.slug }), 'profile']);
  if (st.mission) staged.push([tn('pending.staged.mission', { name: st.mission }), 'mission']);
  if (st.wipe) staged.push([t('pending.staged.wipe.' + st.wipe), 'wipe']);
  if ((st.mods || []).length) staged.push([tn('pending.staged.mods', { list: st.mods.join(', ') }), 'mods']);
  if (staged.length) {
    body.push(h('h4', { class: 'sub-title', i18n: running ? 'pending.sec.staged' : 'pending.sec.start' }),
      h('div', { class: 'cfgp-diff' }, staged.map(([text, what]) => h('div', { class: 'cfgp-diff-row pending-staged' }, [h('span', { text }), drop(what)]))));
  }
  if (p.launch.length) body.push(h('h4', { class: 'sub-title', i18n: 'server.launch.title' }), h('div', { class: 'cfgp-diff' }, p.launch.map(launchChangeRow)));
  if (p.game.length) body.push(h('h4', { class: 'sub-title', i18n: 'pending.sec.game' }), h('div', { class: 'cfgp-diff' }, p.game.map(gameChangeRow)));
  if (p.files.length) body.push(h('h4', { class: 'sub-title', i18n: 'files.title' }), h('div', { class: 'cfgp-diff' }, p.files.map(pendingFileRow)));
  if (!staged.length && !p.launch.length && !p.game.length && !p.files.length) body.push(h('p', { class: 'hint', i18n: 'pending.none' }));
  if (running) {
    const next = (State.serverStatus || {}).nextRestart;
    if (next && !next.active) body.push(h('p', { class: 'hint', text: tn('pending.nextPlanned', { when: fmtDateTime(next.at / 1000), why: restartReason(next.reason) + (next.waitingEmpty ? ' · ' + t('restart.waitingEmpty') : '') }) }));
    const r = restartChoices(() => m.close());
    body.push(r.note, h('div', { class: 'actions' }, [...r.buttons, h('button', { type: 'button', i18n: 'action.close', onclick: () => m.close() })]));
  } else {
    body.push(h('div', { class: 'actions' }, [
      h('button', { type: 'button', class: 'primary', i18n: 'action.start', onclick: (e) => withBusy(e.currentTarget, async () => {
        try { await api.post('/api/server/start'); toast(t('msg.starting'), 'ok'); m.close(); await refreshStatus(); } catch (err) { handleErr(err); }
      }) }),
      h('button', { type: 'button', i18n: 'action.close', onclick: () => m.close() }),
    ]));
  }
  m.body.append(...body);
  // A link to a page leaves the dialog.
  m.body.addEventListener('click', (e) => { if (e.target.closest('a[href^="#"]')) m.close(); });
  applyI18n();
}
