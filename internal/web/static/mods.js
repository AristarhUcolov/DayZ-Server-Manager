/*
  DayZ Server Manager — the Mods page.
  Copyright (c) 2026 Aristarh Ucolov.

  Installing, updating or switching a mod changes its row where it stands: the
  page keeps its place, the search and the filter (it used to draw itself again
  from the top, and the mod had to be found once more to switch it on).
*/

// refreshMods brings the Mods page up to date in place — or opens it, from
// anywhere else. opts.flash: mods to point out.
async function refreshMods(opts) {
  const root = document.getElementById('view');
  if (_route === 'mods' && root && root._reloadMods) return root._reloadMods(opts || {});
  return navigate('mods');
}

// ------------------------------------------------------- the automatic check

// modCheckView says what the automatic mod check is doing (ModCheck in
// internal/server/modcheck.go): { cls, text, more[], paused }.
function modCheckView(a) {
  const clock = (sec) => (sec ? fmtTime(sec * 1000).replace(/:\d\d(?=\s|$)/, '') : '');
  const names = (list) => (list || []).map(u => u.name).join(', ');
  const more = [];
  let cls = 'mute', text;
  switch (a.state) {
    case 'off': text = t('modauto.off'); break;
    case 'wait':
      cls = a.reason === 'crashloop' || a.reason === 'nosource' ? 'warn' : 'mute';
      text = t('modauto.wait.' + a.reason);
      break;
    case 'checking': cls = 'info'; text = t('modauto.checking'); break;
    case 'downloading': cls = 'info'; text = tn('modauto.downloading', { mods: names(a.found) }); break;
    case 'restart': cls = 'warn'; text = tn('modauto.restart', { mods: names(a.found) }); break;
    case 'error':
      cls = 'err';
      text = tn(a.stage === 'check' ? 'modauto.err.check' : 'modauto.err.update', { err: a.error || '', next: clock(a.next) });
      break;
    default:
      cls = 'ok';
      text = a.last ? tn('modauto.idle', { n: a.checked || 0, at: clock(a.last), next: clock(a.next) }) : a.next ? tn('modauto.first', { next: clock(a.next) }) : t('modauto.soon');
  }
  if (a.updatedAt && (a.updated || []).length) more.push(tn('modauto.updated', { when: fmtDateTime(a.updatedAt), mods: a.updated.join(', ') }));
  if (a.updateError && a.state !== 'error') more.push(tn('modauto.updateError', { err: a.updateError }));
  return { cls, text, more, paused: a.state === 'wait' && a.reason === 'crashloop' };
}

// modCheckStrip is that as a line with its buttons, kept current while shown.
// opts.settings: also a way to the settings.
function modCheckStrip(auto, opts = {}) {
  const box = h('div', { class: 'modauto' });
  let a = auto || null, timer = 0;
  const draw = () => {
    if (!a) return;
    const v = modCheckView(a);
    const main = h('div', { class: 'modauto-text' }, [
      h('div', { class: 'modauto-head' }, [h('b', { i18n: 'modauto.title' }), a.every ? h('span', { class: 'hint', text: tn('modauto.every', { n: a.every }) }) : null]),
      h('div', { class: 'modauto-line ' + v.cls, text: v.text }),
      ...v.more.map(m => h('div', { class: 'hint', text: m })),
    ]);
    const busy = ['checking', 'downloading', 'restart'].includes(a.state);
    const acts = h('div', { class: 'modauto-actions' });
    if (v.paused) {
      acts.append(h('button', { type: 'button', class: 'secondary small', i18n: 'action.resume', onclick: (e) => withBusy(e.currentTarget, async () => {
        try { await api.post('/api/server/clear-crash-loop', {}); await poll(); } catch (err) { handleErr(err); }
      }) }));
    }
    if (a.state !== 'off') {
      acts.append(h('button', { type: 'button', class: 'secondary small', i18n: 'modauto.now', disabled: busy || (a.state === 'wait' && a.reason !== 'crashloop'), onclick: (e) => withBusy(e.currentTarget, async () => {
        try { a = await api.post('/api/mods/auto/check', {}); draw(); setTimeout(poll, 1500); } catch (err) { handleErr(err); }
      }) }));
    }
    if (opts.settings) acts.append(h('button', { type: 'button', class: 'secondary small', i18n: a.state === 'off' ? 'modauto.turnOn' : 'modauto.settings', onclick: () => navigate('settings/restarts') }));
    box.className = 'modauto ' + v.cls;
    box.replaceChildren(h('span', { class: 'modauto-dot', 'aria-hidden': 'true' }), main, acts);
    applyI18n();
  };
  const poll = async () => {
    clearTimeout(timer);
    if (!box.isConnected) return;
    const was = a && a.updatedAt;
    try { a = await api.get('/api/mods/auto', { timeout: 10000 }); } catch { timer = setTimeout(poll, 20000); return; }
    draw();
    if (opts.onUpdate && a.updatedAt !== was) opts.onUpdate();
    timer = setTimeout(poll, ['checking', 'downloading'].includes(a.state) ? 2500 : 15000);
  };
  draw();
  timer = setTimeout(poll, a ? 5000 : 0);
  box._set = (v) => { if (v) { a = v; draw(); } };
  return box;
}

// ------------------------------------------------------------------ the page

Views.mods = async (root) => {
  // Heavy fetch ahead — remember which navigation we are. If the user
  // switches section while it runs, we must not append into their new page.
  const myNav = _navSeq;
  let d = await api.get('/api/mods');
  if (myNav !== _navSeq) return;
  const wsSource = d.modSource === 'steamcmd';
  const running = () => !!(State.serverStatus || {}).running;
  const same = (a, b) => String(a).toLowerCase() === String(b).toLowerCase();
  const has = (list, name) => (list || []).some(x => same(x, name));

  root.append(pageHeader('nav.mods', 'mods.subtitle', [revealBtn({ kind: 'server' }, { label: 'folders.server' }),
    d.sourceDir ? revealBtn({ kind: 'modsource' }, { label: 'folders.modsource' }) : null].filter(Boolean)));
  const wrap = h('div');
  if (running()) wrap.append(runningBanner());
  if (!d.sourceDir && d.modSource !== 'steamcmd') {
    // No mod source: server-only hosting (deliberate) or nothing configured yet.
    const serverOnly = d.modSource === 'server';
    wrap.append(h('div', { class: (serverOnly ? 'info-bar' : 'warning-bar') + ' bar-action' }, [
      h('span', { class: 'bar-text', text: t(serverOnly ? 'mods.serverOnly' : 'mods.noSource') }),
      h('button', { i18n: 'mods.chooseSource', onclick: () => navigate('settings') }),
    ]));
  }
  const autoStrip = d.modSource === 'server' ? null : modCheckStrip(d.auto, { settings: true, onUpdate: () => reload().catch(() => {}) });
  if (autoStrip) wrap.append(autoStrip);

  // ---- rows
  const rows = new Map(); // mod name → { m, tr, parts }
  const pinned = new Set(); // shown whatever the state filter says: just changed
  const tbody = h('tbody');
  let steam = {}; // Workshop id → row of the comparison

  const isLoaded = (m) => has(d.loaded, m.name);
  const isWaiting = (m) => has(d.waiting, m.name);
  const steamOf = (m) => (m.publishedId ? steam[m.publishedId] : null);
  const behind = (m) => { const s = steamOf(m); return m.installedInServer && !isWaiting(m) && (m.updateAvailable || !!(s && (s.status === 'outdated' || s.status === 'update'))); };

  // statusBadge: one badge with the truth — the source copy, the Workshop and
  // the running server taken together.
  function statusBadge(m) {
    const s = steamOf(m);
    const checked = d.steam && d.steam.at ? ' · ' + tn('mods.steam.checkedAt', { at: fmtDateTime(d.steam.at / 1000) }) : '';
    if (!m.installedInServer) return h('span', { class: 'badge mute', i18n: 'mods.st.notInstalled' });
    if (isWaiting(m)) return h('span', { class: 'badge info', i18n: 'mods.st.waiting', title: t('mods.st.waiting.hint') });
    if (s && s.status === 'outdated') {
      let ago = '';
      if (s.localUpdated && s.remoteUpdated) {
        const ms = new Date(s.remoteUpdated) - new Date(s.localUpdated);
        if (ms > 0) ago = ' (~' + Math.max(1, Math.round(ms / 86400000)) + ' ' + t('unit.days') + ')';
      }
      return h('span', { class: 'badge warn', text: t('mods.st.steamNewer'), title: t('mods.st.steamNewer') + ago + '. ' + t(wsSource ? 'mods.st.steamNewer.ws' : 'mods.st.steamNewer.client') + checked });
    }
    if (m.updateAvailable || (s && s.status === 'update')) return h('span', { class: 'badge warn', i18n: 'mods.updateAvailable', title: t('mods.st.update.hint') });
    if (s && s.status === 'missing') return h('span', { class: 'badge err', i18n: 'mods.st.gone', title: t('mods.steam.missing') });
    return h('span', { class: 'badge ok', i18n: 'mods.upToDate', title: (s && s.status === 'ok' ? t('mods.steam.ok') + checked : t('mods.st.local')) });
  }

  function paintStatus(r) {
    r.parts.status.replaceChildren(statusBadge(r.m));
    if (r.parts.update) r.parts.update.classList.toggle('primary', behind(r.m));
    const on = has(d.activeMods, r.m.name), srv = has(d.serverMods, r.m.name);
    if (r.parts.active) r.parts.active.checked = on;
    if (r.parts.server) r.parts.server.checked = srv;
    r.parts.both.hidden = !(on && srv);
    // Switched since the start: the running server does not know it yet.
    r.parts.later.hidden = !(running() && r.m.installedInServer && (on || srv) !== isLoaded(r.m));
    r.tr.dataset.state = [on ? 'on' : '', srv ? 'server' : '', behind(r.m) ? 'update' : '', isWaiting(r.m) ? 'waiting' : '',
      r.m.installedInServer ? '' : 'notinstalled', r.m.installedInServer && !on && !srv ? 'off' : ''].filter(Boolean).join(' ');
  }

  // toggle switches a mod on or off for the players or for the server alone.
  // One that is not installed yet is installed first.
  async function toggle(m, box, serverSide) {
    const prev = !box.checked;
    const own = serverSide ? 'serverMods' : 'activeMods', other = serverSide ? 'activeMods' : 'serverMods';
    let keepOther = false;
    if (box.checked && has(d[other], m.name)) {
      // Loaded the other way already: move it, or load it both ways (some
      // mods ask for -mod and -serverMod).
      const v = await choiceModal(t(serverSide ? 'mods.serverMod.both.ask' : 'mods.clientMod.both.ask').replace('{mod}', m.name), [
        { value: 'move', text: t(serverSide ? 'mods.serverMod.only' : 'mods.clientMod.only'), cls: 'primary' },
        { value: 'both', text: t('mods.both') },
      ]);
      if (!v) { box.checked = prev; return; }
      keepOther = v === 'both';
    } else if (box.checked && serverSide && !(await confirmModal(t('mods.serverMod.confirm'), { danger: true, okText: t('action.save') }))) {
      box.checked = prev;
      return;
    }
    const want = box.checked, had = document.activeElement === box;
    let installed = null;
    box.disabled = true;
    try {
      if (want && !m.installedInServer) {
        toast(tn('mods.installing', { mod: m.name }));
        installed = await api.post('/api/mods/install', { mod: m.name });
        pinned.add(m.name);
      }
      const r = await api.post('/api/mods/enable', { mod: m.name, enabled: want, serverSide, keepOther });
      // Kept in sync so a later config POST can never send a stale list back.
      State.config.mods = d.activeMods = r.active || [];
      State.config.serverMods = d.serverMods = r.server || [];
      pinned.add(m.name);
      if (installed) await reload({ anchor: m.name, flash: [m.name] });
      else { for (const x of rows.values()) paintStatus(x); renderChips(); renderOrder(); }
      if (installed) { toast(tn('mods.installedOn', { mod: m.name }), 'ok'); reportModMissions(Object.assign({}, installed, { vehicles: r.vehicles })); }
      else reportModVehicles(r);
      refreshStatus();
    } catch (e) {
      handleErr(e);
      box.checked = prev && has(d[own], m.name);
      if (installed) await reload({ anchor: m.name }).catch(() => {}); // it is there now, only not switched on
    } finally {
      box.disabled = false;
      if (had && box.isConnected && noFocus()) box.focus({ preventScroll: true });
    }
  }

  // copy installs or updates a mod from the source and leaves the page where
  // it is.
  const copy = (m, update) => (e) => withBusy(e.currentTarget, async () => {
    try {
      const r = await api.post(update ? '/api/mods/update' : '/api/mods/install', { mod: m.name });
      pinned.add(m.name);
      await reload({ anchor: m.name, flash: [m.name] });
      refreshStatus();
      if (r.status === 'staged') toast(tn('mods.stagedToast', { mod: m.name }), 'ok');
      else if (update) toast(t('msg.updated'), 'ok');
      else if (!has(d.activeMods, m.name) && !has(d.serverMods, m.name)) {
        toastAction(tn('mods.installedAsk', { mod: m.name }), 'ok', t('mods.enableNow'), () => {
          const row = rows.get(m.name);
          if (row && row.parts.active && !row.parts.active.checked) row.parts.active.click();
        });
      } else toast(t('msg.installed'), 'ok');
      reportModMissions(r);
    } catch (err) { handleErr(err); }
  });

  function buildRow(m) {
    const parts = { status: h('td'), both: h('span', { class: 'badge info mods-both', i18n: 'mods.both.tag', title: t('mods.both.hint') }),
      later: h('span', { class: 'mods-later', i18n: 'mods.later', title: t('mods.toggleRunning') }) };
    const locked = editLocked();
    const canInstall = !m.installedInServer && m.availableInWorkshop;
    const sw = (serverSide) => {
      if (!m.installedInServer && !canInstall) return h('span', { class: 'lock-indicator', title: t('mods.installFirst'), html: svgIcon('i-lock', 16) });
      const cb = h('input', { type: 'checkbox', class: 'switch', disabled: locked,
        'aria-label': m.name + ' — ' + t(serverSide ? 'col.serverMod' : 'mods.col.on'),
        title: locked ? t('guard.serverRunning') : canInstall ? t('mods.switchInstalls') : '' });
      cb.onchange = () => toggle(m, cb, serverSide);
      parts[serverSide ? 'server' : 'active'] = cb;
      return cb;
    };
    const actions = h('div', { class: 'actions mods-actions' });
    if (canInstall) actions.append(h('button', { type: 'button', class: 'primary', i18n: 'action.install', disabled: locked, onclick: copy(m, false) }));
    // With the Steam Workshop source an installed Workshop mod updates
    // straight from Steam: SteamCMD downloads the current version and it is
    // copied over the server's folder (progress in the Direct download card).
    const viaSteam = wsSource && m.installedInServer && !!m.publishedId;
    if (viaSteam || (m.installedInServer && m.availableInWorkshop)) {
      parts.update = h('button', { type: 'button', i18n: 'action.update', disabled: locked, title: viaSteam ? t('mods.update.viaSteam') : '',
        onclick: viaSteam ? () => { wsCard._update([m.publishedId]); wsCard.scrollIntoView({ behavior: 'smooth', block: 'start' }); } : copy(m, true) });
      actions.append(parts.update);
    }
    if (m.installedInServer) {
      actions.append(h('button', { type: 'button', i18n: 'modtypes.scan', onclick: (e) => withBusy(e.currentTarget, async () => {
        try {
          const s = await api.get('/api/mods/scan-types?mod=' + encodeURIComponent(m.name));
          if (!(s.files || []).length) { toast(t('modtypes.none')); return; }
          await openModTypesDialog(m.name, s.files, null, s.moded);
        } catch (err) { handleErr(err); }
      }) }), revealBtn({ kind: 'mod', mod: m.name }, { iconOnly: true }),
      // Uninstall also offers to remove a map mod's mission from mpmissions.
      // (An icon: with the word the buttons did not fit in one line on a laptop.)
      h('button', { type: 'button', class: 'danger mods-del', 'data-i18n-title': 'action.uninstall', title: t('action.uninstall'), 'aria-label': t('action.uninstall') + ': ' + m.name,
        disabled: locked, html: svgIcon('i-trash', 15), onclick: (ev) => {
        if (isLoaded(m)) { toast(t('mods.err.loaded'), 'warn'); return; }
        uninstallModFlow(m.name, ev.currentTarget);
      } }));
    }
    const tr = h('tr', {}, [
      h('td', { class: 'mods-cell-name' }, [
        h('div', { class: 'mods-name' }, [h('b', { text: m.name }), parts.both, parts.later]),
        m.displayName && !same('@' + m.displayName, m.name) ? h('div', { class: 'hint', text: m.displayName }) : null,
        h('div', { class: 'hint mods-facts' }, [
          m.publishedId ? h('a', { href: `https://steamcommunity.com/sharedfiles/filedetails/?id=${m.publishedId}`, target: '_blank', rel: 'noopener', text: `id: ${m.publishedId}` }) : null,
          !m.installedInServer ? null : m.keyCount ? h('span', { text: tn('mods.keysN', { n: m.keyCount }) })
            : h('span', { class: 'warn-text', i18n: 'mods.noKey', title: t('mods.noKey.hint') }),
          m.installedInServer && !m.availableInWorkshop && !wsSource && d.sourceDir ? h('span', { i18n: 'mods.notInSource', title: t('mods.notInSource.hint') }) : null,
          h('span', { class: 'mods-size-sm', text: bytes(m.sizeBytes) }),
        ]),
        // Linux: names the server would not load as they are.
        (m.caseProblems || []).length ? h('div', { class: 'warn-text', text: m.caseProblems.join(', ') }) : null,
      ]),
      parts.status,
      h('td', { class: 'nowrap', text: bytes(m.sizeBytes) }),
      h('td', { 'data-label': t('mods.col.on') }, sw(false)),
      h('td', { 'data-label': t('col.serverMod') }, sw(true)),
      h('td', {}, actions),
    ]);
    tr.dataset.mod = m.name;
    tr.dataset.search = [m.name, m.displayName || '', m.publishedId || ''].join(' ').toLowerCase();
    return { m, tr, parts };
  }

  // The panel's own server-side mod: created and connected automatically.
  function buildManaged(m) {
    const tr = h('tr', { class: 'mod-managed' }, [
      h('td', { class: 'mods-cell-name' }, h('div', { class: 'mods-name' }, h('b', { text: m.name }))),
      h('td', {}, h('span', { class: 'badge info', i18n: 'mods.managed' })),
      h('td', { class: 'nowrap', text: bytes(m.sizeBytes) }),
      h('td', {}, h('span', { class: 'badge mute', text: '—' })),
      h('td', {}, h('span', { class: 'badge ok', text: '✓', title: t('mods.managed.hint') })),
      h('td', {}, h('div', { class: 'mods-managed' }, [
        h('div', { class: 'hint', i18n: 'mods.managed.hint' }),
        // What it does now: the pages that set it up.
        h('div', { class: 'mods-uses' }, (d.managedFor || []).map(r => h('button', { type: 'button', class: 'secondary small', onclick: () => navigate(r) }, icoText('i-' + r, t('nav.' + r), 13)))),
      ])),
    ]);
    tr.dataset.search = m.name.toLowerCase();
    tr.dataset.state = 'server';
    return tr;
  }

  function renderRows() {
    steam = {};
    for (const s of ((d.steam || {}).results || [])) steam[s.publishedId] = s;
    rows.clear();
    const managed = new Set(d.managed || []);
    const out = [];
    for (const m of d.mods || []) {
      if (managed.has(m.name)) { out.push(buildManaged(m)); continue; }
      const r = buildRow(m);
      paintStatus(r);
      rows.set(m.name, r);
      out.push(r.tr);
    }
    // A fresh setup with zero mods otherwise renders a bare header row with no
    // explanation of what to do next.
    tbl.classList.toggle('is-empty', !out.length);
    if (!out.length) {
      out.push(h('tr', {}, h('td', { colspan: '6' }, h('div', { class: 'empty-state' }, [
        h('div', { class: 'es-title', i18n: 'mods.empty.title' }), h('div', { class: 'es-hint', i18n: 'mods.syncAll.empty.hint' })]))));
    }
    tbody.replaceChildren(...out);
  }

  const tbl = h('table', { class: 'mods-table' }, [
    h('thead', {}, h('tr', {}, [
      h('th', { i18n: 'col.mod' }), h('th', { i18n: 'col.status' }), h('th', { i18n: 'col.size' }), h('th', { i18n: 'mods.col.on' }),
      h('th', {}, [h('span', { i18n: 'col.serverMod' }), help('mods.serverSide')]), h('th', { text: '' }),
    ])), tbody]);

  // ---- toolbar, search and filter
  const wsCard = wsSource ? workshopDownloadCard() : null;
  const toolbar = h('div', { class: 'toolbar' });
  const steamLine = h('span', { class: 'hint mods-steamline' });
  const locked = editLocked();
  const syncBtn = wsSource
    // Steam Workshop source: download what is newer on the Workshop with
    // SteamCMD and install it (progress in the Direct download card).
    ? h('button', { class: 'primary', title: t('mods.wsSource.sync.hint'), disabled: locked,
      onclick: () => { wsCard._sync(); wsCard.scrollIntoView({ behavior: 'smooth', block: 'start' }); } }, h('span', { i18n: 'mods.syncAll' }))
    // No source yet: nothing to install from (the bar at the top says where
    // to choose one).
    : h('button', { class: 'primary', i18n: 'mods.syncAll', disabled: locked || !d.sourceDir, title: d.sourceDir ? '' : t('mods.noSource'), onclick: () => openSyncAllPicker(d) });
  const updateAllCount = h('span');
  const updateAllBtn = h('button', { onclick: (e) => withBusy(e.currentTarget, async () => {
    try {
      const r = await api.post('/api/mods/update-all');
      const later = (r.later || []).length;
      if (r.count || !later) toast(tn('msg.modsUpdated', { n: r.count || 0 }), 'ok');
      if (later) toast(tn('mods.stagedN', { n: later }), 'ok');
      if (r.failed) toast(r.failed, 'error');
      await reload({ flash: (r.updated || []).concat(r.later || []) });
      refreshStatus();
      reportModMissions(r);
    } catch (err) { handleErr(err); }
  }) }, [h('span', { i18n: 'action.updateAll' }), updateAllCount]);
  const checkBtn = h('button', { i18n: 'mods.checkSteam', onclick: (e) => withBusy(e.currentTarget, () => askSteam(true)) });
  toolbar.append(syncBtn, updateAllBtn, checkBtn,
    h('button', { i18n: 'mods.refreshList', title: t('mods.refreshList.hint'), onclick: (e) => withBusy(e.currentTarget, () => reload().catch(handleErr)) }),
    h('button', { i18n: 'action.syncKeys', onclick: (e) => withBusy(e.currentTarget, async () => { try { await api.post('/api/mods/sync-keys'); toast(t('msg.keysSynced'), 'ok'); } catch (err) { handleErr(err); } }) }),
    steamLine);

  // askSteam compares the mods with the Workshop now; loud: say the result.
  async function askSteam(loud) {
    let r;
    try { r = await api.post('/api/mods/check-updates', {}); } catch (e) { if (loud) handleErr(e); return; }
    if (myNav !== _navSeq) return;
    d.steam = r;
    steam = {};
    for (const s of r.results || []) steam[s.publishedId] = s;
    for (const x of rows.values()) paintStatus(x);
    renderChips();
    if (!loud) return;
    const n = [...rows.values()].filter(x => behind(x.m)).length;
    if (r.error) toast(r.error, 'error');
    else toast(n ? tn('mods.checkSteam.outdatedN', { n }) : t('mods.checkSteam.allOk'), n ? 'warn' : 'ok');
  }

  // Find a mod among dozens: a search box and state chips with counts.
  const search = h('input', { type: 'search', placeholder: t('mods.search.ph'), 'aria-label': t('mods.search.ph') });
  const chips = h('div', { class: 'pills mods-chips' });
  const FILTERS = [['all', ''], ['on', 'on'], ['off', 'off'], ['update', 'update'], ['waiting', 'waiting'], ['notinstalled', 'notinstalled'], ['server', 'server']];
  let filter = 'all';
  const inState = (tr, state) => (' ' + (tr.dataset.state || '') + ' ').includes(' ' + state + ' ');
  function applyFilter() {
    const q = search.value.trim().toLowerCase();
    const want = (FILTERS.find(f => f[0] === filter) || FILTERS[0])[1];
    for (const tr of tbody.querySelectorAll('tr[data-search]')) {
      const ok = !want || inState(tr, want) || pinned.has(tr.dataset.mod);
      tr.hidden = !(ok && (!q || tr.dataset.search.includes(q)));
    }
  }
  function renderChips() {
    const all = [...tbody.querySelectorAll('tr[data-search]')];
    chips.replaceChildren();
    for (const [key, state] of FILTERS) {
      const n = state ? all.filter(tr => inState(tr, state)).length : all.length;
      if (!n && key !== 'all' && key !== filter) continue;
      chips.append(h('button', { type: 'button', class: 'pill' + (filter === key ? ' active' : ''), 'aria-pressed': String(filter === key),
        onclick: () => { filter = key; pinned.clear(); renderChips(); applyFilter(); } },
      [h('span', { text: t('mods.filter.' + key) }), h('span', { class: 'pill-count', text: String(n) })]));
    }
    const n = [...rows.values()].filter(x => behind(x.m)).length;
    const local = [...rows.values()].filter(x => x.m.updateAvailable && !isWaiting(x.m)).length;
    updateAllBtn.hidden = wsSource || !local;
    updateAllCount.textContent = ` (${local})`;
    if (wsSource) syncBtn.replaceChildren(h('span', { i18n: 'mods.syncAll' }), document.createTextNode(n ? ` (${n})` : ''));
    steamLine.textContent = d.steam && d.steam.at ? tn('mods.steam.checkedAt', { at: fmtDateTime(d.steam.at / 1000) }) : '';
    findRow.hidden = all.length <= 5;
  }
  search.oninput = () => { pinned.clear(); applyFilter(); };
  const findRow = h('div', { class: 'players-toolbar mods-find' }, [search, chips]);

  // reload fetches the list again and redraws the rows where they stand.
  // anchor: the mod that must stay under the pointer; flash: mods to show.
  async function reload(opts = {}) {
    const old = opts.anchor && rows.get(opts.anchor);
    const top = old ? old.tr.getBoundingClientRect().top : null;
    const next = await api.get('/api/mods');
    if (myNav !== _navSeq) return;
    d = next;
    State.config.mods = d.activeMods || [];
    State.config.serverMods = d.serverMods || [];
    for (const n of opts.flash || []) pinned.add(n);
    renderRows();
    renderChips();
    applyFilter();
    renderOrder();
    if (autoStrip) autoStrip._set(d.auto);
    applyI18n();
    const now = opts.anchor && rows.get(opts.anchor);
    if (now && top != null) window.scrollBy(0, now.tr.getBoundingClientRect().top - top);
    // Its old buttons are gone: the keyboard goes on from this mod's switch.
    if (now && now.parts.active && noFocus()) now.parts.active.focus({ preventScroll: true });
    for (const n of opts.flash || []) {
      const r = rows.get(n);
      if (r) { r.tr.classList.add('row-flash'); setTimeout(() => r.tr.classList.remove('row-flash'), 2600); }
    }
    if ((d.steam || {}).stale) askSteam(false);
  }
  root._reloadMods = reload;

  // ---- a Workshop collection
  // Users paste a `steamcommunity.com/.../?id=...` link, we fetch the public
  // collection page and match child IDs against the mod source by meta.cpp.
  function collectionCard() {
    const input = h('input', { type: 'text', placeholder: 'https://steamcommunity.com/sharedfiles/filedetails/?id=...', 'aria-label': t('mods.collection.title') });
    const results = h('div', { class: 'hint', style: { marginTop: '8px' } });
    const activate = (ok) => (e) => withBusy(e.currentTarget, async () => {
      // Found in the mod source is not installed on the server: copy the
      // missing ones over first, then switch every one on — and report what
      // really happened.
      const installed = new Set((d.mods || []).filter(x => x.installedInServer).map(x => x.name));
      const toInstall = ok.map(m => m.modName).filter(n => !installed.has(n));
      let synced = null;
      if (toInstall.length) {
        try { synced = await api.post('/api/mods/sync-all', { only: toInstall }); }
        catch (err) { handleErr(err); return; }
      }
      const vehicles = [], failed = [], done = [];
      for (const m of ok) {
        try {
          const r = await api.post('/api/mods/enable', { mod: m.modName, enabled: true });
          done.push(m.modName);
          vehicles.push(...((r && r.vehicles) || []));
        } catch (err) { failed.push(m.modName + ' — ' + (err.message || err)); }
      }
      await reload({ flash: done });
      refreshStatus();
      reportModVehicles({ vehicles });
      if (synced) reportModMissions(synced);
      if (failed.length) toast(tn('mods.collection.partial', { done: done.length, total: ok.length }) + ': ' + failed.slice(0, 3).join('; '), 'warn');
      else toast(tn('mods.collection.enabledN', { n: done.length }), 'ok');
    });
    const resolve = (e) => withBusy(e.currentTarget, async () => {
      const url = input.value.trim();
      if (!url) return;
      try {
        const r = await api.post('/api/mods/collection/resolve', { url, save: true });
        const ok = r.resolved || [], missing = r.missing || [];
        results.replaceChildren(h('div', { text: t('mods.collection.summary').replace('{id}', r.collectionId).replace('{ok}', ok.length).replace('{missing}', missing.length) }));
        if (ok.length) {
          results.append(h('ul', {}, ok.map(m => h('li', { text: `${m.modName}${m.displayName ? ' — ' + m.displayName : ''} (id ${m.publishedId})` }))),
            h('button', { class: 'primary', style: { marginTop: '8px' }, i18n: 'mods.collection.activate', disabled: editLocked(), onclick: activate(ok) }));
        }
        if (missing.length) {
          results.append(h('div', { style: { marginTop: '8px' } }, [h('div', { i18n: 'mods.collection.missing' }),
            ...missing.map(id => h('div', {}, h('a', { href: `https://steamcommunity.com/sharedfiles/filedetails/?id=${id}`, target: '_blank', rel: 'noopener', text: t('mods.collection.subscribe').replace('{id}', id) })))]));
        }
      } catch (err) { handleErr(err); }
    });
    return h('div', { class: 'card' }, [
      h('h3', { i18n: 'mods.collection.title' }),
      h('p', { class: 'hint', i18n: 'mods.collection.hint' }),
      h('div', { class: 'toolbar' }, [input, onEnter(h('button', { class: 'primary', i18n: 'mods.collection.resolve', onclick: resolve }), input)]),
      results,
    ]);
  }

  // ---- load order (drag, or the arrows): the mods loaded for the players
  const orderList = h('div', { class: 'order-list' });
  let order = [];
  // applyMove persists a reorder; on failure the previous order is restored so
  // the UI never silently diverges from what the server actually launches.
  async function applyMove(from, to) {
    if (isNaN(from) || isNaN(to) || from === to || to < 0 || to >= order.length) return;
    const before = [...order];
    order.splice(to, 0, order.splice(from, 1)[0]);
    drawOrder();
    try {
      const r = await api.post('/api/mods/order', { mods: order, serverSide: false });
      State.config.mods = d.activeMods = r.active || order;
      toast(t('msg.saved'), 'ok');
      refreshStatus();
    } catch (err) { handleErr(err); order = before; drawOrder(); }
  }
  function drawOrder() {
    orderList.replaceChildren(...order.map((name, i) => {
      // Up/down buttons work everywhere HTML5 drag-and-drop doesn't: touch
      // screens and keyboards.
      const row = h('div', { class: 'order-row', draggable: locked ? 'false' : 'true' }, [
        h('span', { class: 'drag-handle', text: '⋮⋮', 'aria-hidden': 'true' }),
        h('span', { text: `${i + 1}. ${name}` }),
        h('span', { class: 'order-arrows' }, [
          h('button', { type: 'button', text: '↑', 'aria-label': t('order.up') + ': ' + name, disabled: locked || !i, onclick: () => applyMove(i, i - 1) }),
          h('button', { type: 'button', text: '↓', 'aria-label': t('order.down') + ': ' + name, disabled: locked || i === order.length - 1, onclick: () => applyMove(i, i + 1) }),
        ]),
      ]);
      row.addEventListener('dragstart', e => { row.classList.add('dragging'); e.dataTransfer.setData('text/plain', String(i)); e.dataTransfer.effectAllowed = 'move'; });
      row.addEventListener('dragend', () => row.classList.remove('dragging'));
      row.addEventListener('dragover', e => { e.preventDefault(); e.dataTransfer.dropEffect = 'move'; });
      row.addEventListener('drop', e => { e.preventDefault(); applyMove(parseInt(e.dataTransfer.getData('text/plain'), 10), i); });
      return row;
    }));
    if (!order.length) orderList.append(h('p', { class: 'hint', text: '—' }));
  }
  function renderOrder() { order = [...(d.activeMods || [])]; drawOrder(); }

  // ---- put together
  renderRows();
  renderChips();
  renderOrder();
  wrap.append(pendingModMissionsBanner());
  // Steam Workshop source: downloading is how mods arrive, so its card comes
  // first; collections are pasted there too.
  if (wsCard) wrap.append(wsCard);
  wrap.append(h('div', { class: 'card' }, [toolbar, findRow, h('div', { class: 'table-scroll-narrow' }, tbl)]));
  if (!wsCard) {
    wrap.append(collectionCard());
    // The Workshop tip only beside a working source: without one, the bar at
    // the top already asks for a source.
    if (d.sourceDir) wrap.append(h('div', { class: 'info-bar mods-ws-tip' }, [
      h('span', { class: 'grow', i18n: 'mods.wsSource.tip' }),
      h('button', { type: 'button', class: 'secondary small', i18n: 'mods.chooseSource', onclick: () => navigate('settings') }),
    ]));
  }
  wrap.append(h('div', { class: 'card' }, [
    withHelp(h('h3', { i18n: 'mods.loadOrder' }), 'mods.order'),
    h('p', { class: 'hint', i18n: 'mods.loadOrder.hint' }),
    orderList,
  ]));
  root.append(wrap);
  if ((d.steam || {}).stale) askSteam(false);
};
