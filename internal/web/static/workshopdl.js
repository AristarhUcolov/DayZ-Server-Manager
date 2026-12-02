// Copyright (c) 2026 Aristarh Ucolov.
//
// Mods → Direct download: Steam Workshop mods straight onto the server with
// Valve's SteamCMD — no DayZ client, no download folder. Three steps: get
// SteamCMD, sign in once with a Steam account that owns DayZ (the password
// goes to SteamCMD only; it keeps its own login token), paste Workshop links.
// The backend is internal/web/workshop_dl.go.

// What was pasted into the links box: kept when the page redraws itself
// after a download (the Mods table shows the new mods).
let wsdlDraft = '';

function workshopDownloadCard() {
  const card = h('div', { class: 'card wsdl', id: 'workshop-download' }, [
    cardTitle('i-mods', 'wsdl.title', 'wsdl'),
    h('p', { class: 'hint', i18n: 'wsdl.hint' }),
  ]);
  const body = h('div', { class: 'wsdl-body' });
  // The Workshop mods on this server, with their SteamCMD copies.
  const instHost = h('div', { class: 'wsdl-installed' });
  card.append(body, instHost);
  let instLoaded = false;
  async function loadInstalled() {
    if (!st || !st.installed) { instHost.replaceChildren(); return; }
    let d;
    try { d = await api.get('/api/workshop/dl/installed'); } catch { return; }
    instLoaded = true;
    const rows = d.mods || [];
    instHost.replaceChildren();
    if (!rows.length) return;
    const list = h('div', { class: 'wsdl-inst-list' });
    for (const r of rows) {
      list.append(h('div', { class: 'wsdl-inst-row' }, [
        h('div', { class: 'wsdl-inst-main' }, [
          h('b', { text: r.mod }),
          h('span', { class: 'hint mono', text: r.id + ' · ' + bytes(r.size || 0) + (r.download ? ' · ' + t('wsdl.inst.copy').replace('{size}', bytes(r.dlSize || 0)) : '') }),
        ]),
        h('span', { class: 'badge ' + (r.enabled ? 'ok' : 'mute'), text: t('wsdl.inst.' + (r.enabled || 'off')) }),
        h('button', { type: 'button', class: 'secondary small', i18n: 'wsdl.inst.update', disabled: !st.installed,
          onclick: (e) => withBusy(e.currentTarget, () => card._update([r.id])) }),
        h('button', { type: 'button', class: 'secondary small danger-text', i18n: 'action.uninstall',
          onclick: () => uninstallModFlow(r.mod) }),
      ]));
    }
    instHost.append(h('details', { class: 'wsdl-inst', open: rows.length <= 8 }, [
      h('summary', {}, [h('span', { i18n: 'wsdl.inst.title' }), h('span', { class: 'badge mute', text: String(rows.length) })]),
      h('p', { class: 'hint', i18n: 'wsdl.inst.hint' }),
      list,
    ]));
    applyI18n();
  }
  let st = null;
  let poll = 0;
  let found = [];       // looked-up items
  const picked = new Set();

  // The fields live across redraws (the card redraws every 1.5 s while
  // SteamCMD works): what was typed, the caret and the focus stay put.
  const links = h('textarea', { rows: '3', class: 'mono', placeholder: t('wsdl.links.ph'), 'aria-label': t('wsdl.links.ph') });
  links.value = wsdlDraft;
  links.addEventListener('input', () => { wsdlDraft = links.value; });
  const serverSide = h('input', { type: 'checkbox', class: 'switch' });

  // A failed item in the page's language (SteamCMD's and the installer's
  // words otherwise come through as they are).
  const ERRS = [
    [/^login$/i, 'wsdl.err.login'],
    [/server running/i, 'wsdl.err.running'],
    [/not a dayz mod/i, 'wsdl.err.notamod'],
    [/timeout/i, 'wsdl.err.timeout'],
    [/access denied|no access/i, 'wsdl.err.access'],
    [/file not found|not found/i, 'wsdl.err.notfound'],
    [/no connection|service unavailable/i, 'wsdl.login.err.network'],
    [/^no result$/i, 'wsdl.err.noresult'],
    [/^failure$|^download failed$/i, 'wsdl.err.failure'],
  ];
  const itemErr = (e) => { for (const [re, k] of ERRS) if (re.test(e)) return t(k); return e; };

  async function load() {
    try { st = await api.get('/api/workshop/dl/status'); }
    catch (e) { body.textContent = e.message; return; }
    render();
    const running = st.job && st.job.state === 'running';
    // The installed list: once, and again when a job has finished.
    if (!instLoaded || (!running && card._watching)) loadInstalled();
    clearTimeout(poll);
    if (running && card.isConnected) poll = setTimeout(load, 1500);
    // A finished download: the mods table above shows the new mods.
    if (!running && st.job && (st.job.kind === 'download' || st.job.kind === 'sync') && card._watching) {
      card._watching = false;
      const ok = (st.job.items || []).filter(i => i.state === 'done').length;
      if (st.job.kind === 'sync' && !(st.job.items || []).length && !st.job.error) toast(t('wsdl.updates.none'), 'ok');
      else if (st.job.kind === 'sync' && ok) { toast(tn('wsdl.updatedN', { n: ok }), 'ok'); setTimeout(() => navigate('mods'), 600); }
      else if (ok) { toast(tn('wsdl.installedN', { n: ok }), 'ok'); setTimeout(() => navigate('mods'), 600); }
    }
    if (!running && st.job && (st.job.kind === 'login' || st.job.kind === 'check') && card._watching) {
      card._watching = false;
      acct.jobDone(st.job);
      render();
    }
  }
  const watch = async (p) => {
    try { await p; card._watching = true; await load(); }
    catch (e) { handleErr(e); }
  };
  // The Steam account (steamauth.js): the same SteamCMD sign-in the Server
  // updates page uses.
  const acct = steamSignIn({ watch, render: () => render(), reload: () => load() });

  const step = (n, key, state, content) => h('div', { class: 'wsdl-step ' + state }, [
    h('span', { class: 'wsdl-n', text: state === 'ok' ? '✓' : String(n) }),
    h('div', { class: 'wsdl-step-main' }, [h('div', { class: 'wsdl-step-title', i18n: key }), ...content]),
  ]);

  function render() {
    const act = document.activeElement;
    let keep = null;
    if (act && body.contains(act) && (act.tagName === 'INPUT' || act.tagName === 'TEXTAREA')) {
      keep = { el: act, s: null, e: null };
      try { keep.s = act.selectionStart; keep.e = act.selectionEnd; } catch (e) { /* no caret */ }
    }
    body.innerHTML = '';
    const job = st.job || null;
    const busy = job && job.state === 'running';
    const fmtB = (n) => (n ? bytes(n) : '—');

    // 1 — SteamCMD itself.
    const s1 = [];
    if (st.installed) s1.push(h('div', { class: 'hint', text: t('wsdl.tool.ok').replace('{dir}', st.dir) }));
    else {
      s1.push(h('p', { class: 'hint', i18n: 'wsdl.tool.need' }));
      s1.push(h('button', { class: 'primary', i18n: 'wsdl.tool.install', disabled: busy,
        onclick: (e) => withBusy(e.currentTarget, () => watch(api.post('/api/workshop/dl/setup', {}))) }));
    }
    if (job && job.kind === 'setup') {
      if (busy) s1.push(h('div', { class: 'wsdl-progress', i18n: 'wsdl.tool.installing' }));
      if (job.state === 'error') {
        // lib32: a Linux without the 32-bit libraries SteamCMD needs.
        s1.push(h('div', { class: 'warning-bar err-bar', text: job.error === 'lib32' ? t('wsdl.tool.lib32') : t('wsdl.tool.failed').replace('{err}', job.error || '') }));
      }
    }
    const toolStep = step(1, 'wsdl.step.tool', st.installed ? 'ok' : 'todo', s1);

    // 2 — the Steam account (steamauth.js).
    const signedIn = acct.signedIn(st);
    const s2 = [...acct.view(st, busy), ...acct.jobLines(job, busy)];
    // SteamCMD busy with the DayZ server itself (Server updates).
    if (busy && (job.kind === 'server' || job.kind === 'appinfo')) {
      body.append(h('div', { class: 'info-bar' }, [h('span', { i18n: 'wsdl.busyServer' }), ' ',
        h('a', { href: '#serverupdate', i18n: 'nav.serverupdate' })]));
    }
    // Both set up: one line instead of two finished steps — the links are
    // what the card is for from then on.
    const setupJob = job && busy && (job.kind === 'setup' || job.kind === 'login' || job.kind === 'check');
    const ready = st.installed && signedIn && !acct.codeNeed && !setupJob;
    if (ready) {
      body.append(h('div', { class: 'wsdl-ready' }, [
        h('span', { class: 'wsdl-ready-item', title: st.dir }, [h('span', { class: 'wsdl-ready-ok', text: '✓' }), h('span', { text: 'SteamCMD' })]),
        h('span', { class: 'wsdl-ready-item' }, [h('span', { class: 'wsdl-ready-ok', text: '✓' }), ...s2]),
      ]));
    } else {
      body.append(toolStep, step(2, 'wsdl.step.login', signedIn ? 'ok' : 'todo', s2));
    }

    // 3 — the mods.
    const s3 = [];
    s3.push(links, h('div', { class: 'row wsdl-row' }, [
      h('button', { i18n: 'wsdl.links.lookup', disabled: busy, onclick: (e) => withBusy(e.currentTarget, async () => {
        try {
          const r = await api.post('/api/workshop/dl/lookup', { text: links.value });
          found = r.items || [];
          picked.clear();
          for (const it of found) if (it.found && it.dayz && !it.installed) picked.add(it.id);
          render();
        } catch (err) { handleErr(err); }
      }) }),
      h('button', { class: 'secondary', i18n: 'wsdl.updates', disabled: busy, onclick: (e) => withBusy(e.currentTarget, async () => {
        try {
          const r = await api.post('/api/workshop/dl/updates', {});
          found = (r.mods || []).map(m => ({ id: m.id, title: m.title, size: m.size, updated: m.updated, found: true, dayz: true,
            installed: m.mod, newer: m.newer, copy: m.copy }));
          picked.clear();
          for (const it of found) if (it.newer || it.copy) picked.add(it.id);
          if (!found.some(f => f.newer || f.copy)) toast(t('wsdl.updates.none'), 'ok');
          render();
        } catch (err) { handleErr(err); }
      }) }),
    ]));
    if (found.length) {
      const titleOf = new Map(found.map(f => [f.id, f.title || f.id]));
      const list = h('div', { class: 'wsdl-list' });
      for (const it of found) {
        const cb = h('input', { type: 'checkbox', disabled: !it.found || !it.dayz });
        cb.checked = picked.has(it.id);
        cb.onchange = () => { if (cb.checked) picked.add(it.id); else picked.delete(it.id); render(); };
        // Required by a pasted mod: it would not load without this one.
        const needs = (it.requiredBy || []).map(id => titleOf.get(id) || id);
        const missing = (it.requires || []).filter(id => { const f = found.find(x => x.id === id); return f && !f.installed; });
        list.append(h('label', { class: 'wsdl-item' + (!it.found || !it.dayz ? ' bad' : '') + (needs.length ? ' needed' : '') }, [
          cb,
          h('span', { class: 'wsdl-item-main' }, [
            h('b', { text: it.found ? it.title : t('wsdl.item.notFound') }),
            h('span', { class: 'hint mono', text: it.id + (it.size ? ' · ' + fmtB(it.size) : '') + (it.updated ? ' · ' + fmtDateTime(it.updated) : '') }),
            needs.length ? h('span', { class: 'wsdl-item-note', text: t('wsdl.item.neededBy').replace('{mods}', needs.join(', ')) }) : null,
            missing.length ? h('span', { class: 'wsdl-item-note', text: tn('wsdl.item.needs', { n: missing.length }) }) : null,
          ]),
          it.collection ? h('span', { class: 'badge info wsdl-col', text: it.collection, title: t('wsdl.item.collection') }) : null,
          it.installed ? h('span', { class: 'badge ' + (it.newer || it.copy ? 'warn' : 'mute'),
            text: (it.newer ? t('wsdl.item.newer') + ' · ' : it.copy ? t('wsdl.item.copy') + ' · ' : '') + it.installed }) : null,
          it.found && !it.dayz ? h('span', { class: 'badge err', i18n: 'wsdl.item.notDayz' }) : null,
        ]));
      }
      s3.push(list);
      const total = found.filter(f => picked.has(f.id)).reduce((s, f) => s + (f.size || 0), 0);
      const sel = found.filter(f => picked.has(f.id));
      // Installed mods update in their own folders (and keep their place in
      // the mod lists); new ones are downloaded and switched on.
      const onlyInstalled = sel.length && sel.every(f => f.installed);
      s3.push(h('div', { class: 'row wsdl-row' }, [
        onlyInstalled ? h('span') : h('label', { class: 'inline-switch' }, [serverSide, h('span', { i18n: 'wsdl.serverSide' })]),
        h('span', { class: 'grow' }),
        h('button', { class: 'linkish', i18n: 'wsdl.list.clear', disabled: busy, onclick: () => { found = []; picked.clear(); render(); } }),
        h('button', { class: 'primary', disabled: busy || !picked.size || !signedIn || st.running,
          text: (onlyInstalled ? tn('wsdl.updateN', { n: picked.size }) : tn('wsdl.download', { n: picked.size })) + (total ? ' · ' + bytes(total) : ''),
          onclick: (e) => withBusy(e.currentTarget, () => watch(onlyInstalled
            ? api.post('/api/workshop/dl/update', { ids: sel.map(f => f.id) })
            : api.post('/api/workshop/dl/download', {
              items: sel.map(f => ({ id: f.id, title: f.title, size: f.size })),
              serverSide: serverSide.checked,
            }))) }),
      ]));
      if (!signedIn) s3.push(h('small', { class: 'hint', i18n: 'wsdl.needLogin' }));
      if (st.running) s3.push(h('small', { class: 'hint warn-text', i18n: 'wsdl.stopFirst' }));
    }
    // The download in progress (or just finished).
    if (job && (job.kind === 'download' || job.kind === 'sync')) {
      if (job.kind === 'sync') s3.push(h('div', { class: 'wsdl-progress' + (busy ? '' : ' done'), i18n: busy ? 'wsdl.sync.running' : 'wsdl.sync.done' }));
      const rows = h('div', { class: 'wsdl-job' });
      // The list is a report of the last download: rows go once read, and a
      // mod deleted from the server since can be installed again.
      const clear = (id) => withBusyAll(async () => {
        try { await api.post('/api/workshop/dl/clear', id ? { id } : {}); await load(); } catch (err) { handleErr(err); }
      });
      const again = (it) => withBusyAll(() => watch(api.post('/api/workshop/dl/download', {
        items: [{ id: it.id, title: it.title, size: it.size }], serverSide: serverSide.checked })));
      const items = job.items || [];
      if (items.length > 1) {
        const ready = items.filter(i => i.state === 'done').length;
        const size = items.reduce((s, i) => s + (i.size || 0), 0);
        const got = items.reduce((s, i) => s + (i.state === 'done' ? (i.size || i.bytes || 0) : Math.min(i.bytes || 0, i.size || i.bytes || 0)), 0);
        rows.append(h('div', { class: 'wsdl-job-sum' }, [
          h('b', { text: t('wsdl.job.progress').replace('{done}', ready).replace('{n}', items.length) }),
          size ? h('span', { class: 'hint mono', text: bytes(got) + ' / ' + bytes(size) }) : null,
          size ? h('div', { class: 'progress' }, h('div', { class: 'progress-bar', style: { width: Math.min(100, Math.round(got * 100 / size)) + '%' } })) : null,
        ]));
      }
      for (const it of items) {
        const pct = it.size ? Math.min(100, Math.round((it.bytes || 0) * 100 / it.size)) : (it.state === 'done' ? 100 : 0);
        const state = it.gone ? t('wsdl.state.gone').replace('{mod}', it.mod)
          : t('wsdl.state.' + it.state) + (it.mod ? ' → ' + it.mod : '') + (it.error ? ' · ' + itemErr(it.error) : '');
        rows.append(h('div', { class: 'wsdl-job-row ' + it.state + (it.gone ? ' gone' : '') }, [
          h('span', { class: 'wsdl-job-name', text: it.title || it.id }),
          h('span', { class: 'wsdl-job-state', text: state }),
          it.gone ? h('button', { class: 'secondary small wsdl-job-bar', i18n: 'wsdl.again', disabled: busy || !signedIn || st.running, onclick: () => again(it) })
            : h('div', { class: 'progress wsdl-job-bar' }, h('div', { class: 'progress-bar', style: { width: (it.state === 'done' ? 100 : pct) + '%' } })),
          h('span', { class: 'hint mono wsdl-job-bytes', text: fmtB(it.bytes) + (it.size ? ' / ' + fmtB(it.size) : '') }),
          busy ? h('span', { class: 'wsdl-job-x' }) : h('button', { class: 'icon-x wsdl-job-x', text: '×', title: t('wsdl.list.remove'), 'aria-label': t('wsdl.list.remove') + ': ' + (it.title || it.id), onclick: () => clear(it.id) }),
        ]));
      }
      if (!busy && (job.items || []).length) {
        rows.append(h('div', { class: 'wsdl-job-foot' }, [h('span', { class: 'grow' }),
          h('button', { class: 'linkish', i18n: 'wsdl.list.clearAll', onclick: () => clear('') })]));
      }
      if (job.error === 'login') rows.append(h('div', { class: 'warning-bar err-bar', i18n: 'wsdl.loginLost' }));
      if (busy && (job.log || []).length) rows.append(h('pre', { class: 'wsdl-log', text: job.log.join('\n') }));
      s3.push(rows);
    }
    body.append(ready
      ? h('div', { class: 'wsdl-mods' }, [h('div', { class: 'wsdl-step-title', i18n: 'wsdl.step.mods' }), ...s3])
      : step(3, 'wsdl.step.mods', 'todo', s3));
    applyI18n();
    if (keep && keep.el.isConnected && document.activeElement !== keep.el) {
      keep.el.focus({ preventScroll: true });
      try { if (keep.s != null) keep.el.setSelectionRange(keep.s, keep.e); } catch (e) { /* no caret */ }
    }
  }

  // "Install & update mods" of the Steam Workshop source.
  card._sync = () => watch(api.post('/api/workshop/dl/sync', {}));
  // The Mods table's Update button: these installed mods, now.
  card._update = (ids) => watch(api.post('/api/workshop/dl/update', { ids }));
  load();
  return card;
}
