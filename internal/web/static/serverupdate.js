// Copyright (c) 2026 Aristarh Ucolov.
//
// Server updates: the DayZ server itself installed and updated with the
// panel's SteamCMD — the Steam account of Mods → Direct download
// (steamauth.js). By hand (with the server stopped, or in a restart with the
// usual countdown), or by the check loop: "notify" tells the admin about a
// new build and waits, "auto" installs it in a restart. The admin's edited
// files (serverDZ.cfg, the missions…) are put back after every update and
// Bohemia's new versions kept beside them to compare and take over.
// The backend is internal/web/serverupdate.go and internal/app/serverupdate.go.

// isoSec turns a Go time (RFC 3339; the zero time is year 1) into unix seconds.
function isoSec(v) {
  const ms = Date.parse(v || '');
  return ms > 86400000 ? Math.floor(ms / 1000) : 0;
}

Views.serverupdate = async (root) => {
  root.append(pageHeader('nav.serverupdate', 'srvupd.subtitle'));
  const statusCard = h('div', { class: 'card srvupd-card' });
  const reportCard = h('div', { class: 'card srvupd-report hidden' });
  const modeCard = h('div', { class: 'card srvupd-mode' });
  const steamCard = h('div', { class: 'card srvupd-steam' });
  root.append(statusCard, reportCard, newDayzCard(), modeCard, steamCard);

  let st = null;
  let poll = 0;
  let watching = false;
  let modeDraft = null; // the settings form while it is being changed
  const watch = async (p) => {
    try { await p; watching = true; await load(); }
    catch (e) { handleErr(e); }
  };
  const acct = steamSignIn({ watch, render: () => renderSteam(), reload: () => load() });

  async function load() {
    let d;
    try { d = await api.get('/api/serverupdate/status'); } catch (e) { statusCard.textContent = e.message; return; }
    st = d;
    const job = (st.steam && st.steam.job) || null;
    const running = !!job && job.state === 'running';
    if (!running && watching && job) {
      watching = false;
      if (job.kind === 'login' || job.kind === 'check') acct.jobDone(job);
      if (job.kind === 'appinfo' && job.state !== 'error') {
        toast(st.available ? t('srvupd.check.newer') : t('srvupd.check.same'), 'ok');
      }
      if (job.kind === 'server' && job.server) {
        const r = job.server.report;
        if (job.state === 'error') toast(t('srvupd.job.failed'), 'error');
        else if (r && r.upToDate) toast(t('srvupd.job.upToDate'), 'ok');
        else if (job.server.install) toast(t('srvupd.job.installed'), 'ok');
        else toast(t('srvupd.job.updated'), 'ok');
      }
    }
    renderAll();
    clearTimeout(poll);
    if (root.isConnected) poll = setTimeout(load, running ? 1500 : 15000);
  }
  root._teardown = () => clearTimeout(poll);

  // The page asks every few seconds. A card is drawn anew only when it has
  // something else to say: an opened list stays open, a button stays where it
  // is, and nothing typed is lost.
  const said = {};
  function changed(card, says) {
    const now = JSON.stringify(says);
    if (said[card] === now) return false;
    said[card] = now;
    return true;
  }
  function renderAll() {
    const { reports, steam, free, checked, ...server } = st;
    if (changed('status', [server, server.exe ? '' : bytes(free || 0), checked && fmtAge(Date.now() / 1000 - checked), steamReady(), jobOf()])) renderStatus();
    if (changed('report', [reports, st.running])) renderReport();
    if (changed('mode', [st.mode, st.branch, st.every, st.exe])) renderMode();
    if (changed('steam', [steam, acct.codeNeed])) renderSteam();
    applyI18n();
  }

  const steamReady = () => !!st.steam && st.steam.installed && acct.signedIn(st.steam) && !acct.codeNeed;
  const jobOf = () => (st.steam && st.steam.job) || null;
  const busy = () => { const j = jobOf(); return !!j && j.state === 'running'; };

  // ---- the server: what is installed, what Steam has, the buttons.
  function renderStatus() {
    statusCard.innerHTML = '';
    statusCard.append(cardTitle('i-download', 'srvupd.server.title', 'srvupd'));
    const job = jobOf();
    const isBusy = busy();
    const branch = st.branch === 'experimental' ? t('srvupd.branch.exp') : t('srvupd.branch.stable');

    if (!st.exe) {
      // No DayZ server here yet: install it.
      statusCard.append(
        h('div', { class: 'srvupd-empty' }, [
          h('div', { class: 'srvupd-empty-icon', html: svgIcon('i-download', 30) }),
          h('div', {}, [
            h('b', { i18n: 'srvupd.none.title' }),
            h('p', { class: 'hint', text: t('srvupd.none.hint').replace('{dir}', st.dir) }),
            h('p', { class: 'hint', text: t('srvupd.none.size') + (st.free ? ' ' + t('srvupd.free').replace('{size}', bytes(st.free)) : '') }),
          ]),
        ]),
        h('div', { class: 'actions srvupd-actions' }, [
          h('span', { class: 'badge mute', text: branch + ' · ' + st.app }),
          h('span', { class: 'grow' }),
          h('button', { class: 'primary', i18n: 'srvupd.install', disabled: isBusy || !steamReady(),
            onclick: (e) => withBusy(e.currentTarget, () => watch(api.post('/api/serverupdate/run', {}))) }),
        ]),
      );
      if (!steamReady()) statusCard.append(h('p', { class: 'hint warn-text', i18n: 'srvupd.needSteam' }));
    } else {
      const inst = st.installed || null;
      const latest = st.latest || null;
      const rows = h('div', { class: 'srvupd-grid' });
      const cell = (labelKey, main, sub, plain) => h('div', { class: 'srvupd-cell' }, [
        h('span', { class: 'srvupd-label', i18n: labelKey }),
        h('b', { class: plain ? '' : 'mono', text: main }),
        sub ? h('span', { class: 'hint', text: sub }) : null,
      ]);
      rows.append(cell('srvupd.installed', inst ? inst.build : '—',
        inst ? (inst.complete ? t('srvupd.installedAt').replace('{when}', fmtDateTime(isoSec(inst.time))) : t('srvupd.incomplete'))
          : t('srvupd.unmanaged')));
      rows.append(cell('srvupd.latest', latest ? latest.build : '—',
        latest ? t('srvupd.releasedAt').replace('{when}', fmtDateTime(isoSec(latest.time)))
          : (st.checkErr ? st.checkErr : t('srvupd.notChecked'))));
      rows.append(cell('srvupd.branch', branch, 'Steam app ' + st.app, true));
      statusCard.append(rows);

      // The state in one line.
      let badge;
      if (!inst) badge = h('div', { class: 'info-bar', i18n: 'srvupd.state.unmanaged' });
      else if (!inst.complete) badge = h('div', { class: 'warning-bar', i18n: 'srvupd.state.incomplete' });
      else if (st.available && st.failed && latest && st.failed === latest.build) badge = h('div', { class: 'warning-bar err-bar', text: t('srvupd.state.failed').replace('{build}', latest.build) });
      else if (st.available) badge = h('div', { class: 'warning-bar', text: t('srvupd.state.available').replace('{build}', latest.build) });
      else if (latest) badge = h('div', { class: 'srvupd-ok', i18n: 'srvupd.state.current' });
      if (badge) statusCard.append(badge);
      if (st.plan) {
        statusCard.append(h('div', { class: 'info-bar', text: t('srvupd.state.planned').replace('{when}', fmtDateTime(isoSec(st.plan.at))) }));
      }

      const acts = h('div', { class: 'actions srvupd-actions' });
      acts.append(h('button', { class: 'secondary', i18n: 'srvupd.check', disabled: isBusy || !(st.steam && st.steam.installed),
        onclick: (e) => withBusy(e.currentTarget, () => watch(api.post('/api/serverupdate/check', {}))) }));
      if (st.checked) acts.append(h('span', { class: 'hint', text: t('srvupd.checkedAgo').replace('{ago}', fmtAge(Date.now() / 1000 - st.checked)) }));
      acts.append(h('span', { class: 'grow' }));
      if (st.running) {
        acts.append(h('button', { class: 'primary', i18n: 'srvupd.updateAtRestart', disabled: isBusy || !steamReady() || !!st.plan,
          onclick: (e) => withBusy(e.currentTarget, async () => {
            if (!(await confirmModal(t('srvupd.restart.confirm'), { okText: t('srvupd.updateAtRestart') }))) return;
            try { await api.post('/api/serverupdate/restart', {}); toast(t('srvupd.restart.started'), 'ok'); await load(); } catch (err) { handleErr(err); }
          }) }));
      } else {
        acts.append(h('button', { class: 'secondary', i18n: 'srvupd.validate', disabled: isBusy || !steamReady(),
          onclick: (e) => withBusy(e.currentTarget, async () => {
            if (!(await confirmModal(t('srvupd.validate.confirm'), { okText: t('srvupd.validate') }))) return;
            await watch(api.post('/api/serverupdate/run', { validate: true }));
          }) }));
        acts.append(h('button', { class: 'primary', i18n: inst ? 'srvupd.updateNow' : 'srvupd.firstUpdate', disabled: isBusy || !steamReady(),
          onclick: (e) => withBusy(e.currentTarget, async () => {
            if (!inst && !(await confirmModal(t('srvupd.first.confirm'), { okText: t('srvupd.firstUpdate') }))) return;
            await watch(api.post('/api/serverupdate/run', {}));
          }) }));
      }
      statusCard.append(acts);
      if (st.running) statusCard.append(h('p', { class: 'hint', i18n: 'srvupd.running.hint' }));
      if (!steamReady()) statusCard.append(h('p', { class: 'hint warn-text', i18n: 'srvupd.needSteam' }));
    }

    // The install or update in progress (or how the last one ended).
    if (job && (job.kind === 'server' || job.kind === 'appinfo') && job.server) {
      const sj = job.server;
      const box = h('div', { class: 'srvupd-job' + (isBusy ? '' : ' done') });
      if (sj.name) box.append(h('div', { class: 'hint', text: t('srvupd.job.newServer').replace('{name}', sj.name).replace('{dir}', sj.dir) }));
      if (isBusy) {
        const p = sj.progress || null;
        let line = t('srvupd.phase.' + (sj.phase || 'prepare'));
        if (sj.phase === 'download' && p) {
          line = t('srvupd.phase.steam.' + (/verif/.test(p.phase) ? 'verify' : /commit/.test(p.phase) ? 'commit' : /prealloc/.test(p.phase) ? 'alloc' : 'download'));
        }
        box.append(h('div', { class: 'wsdl-progress', text: line }));
        if (p && p.total > 0) {
          box.append(h('div', { class: 'progress' }, h('div', { class: 'progress-bar', style: { width: Math.min(100, p.percent) + '%' } })),
            h('div', { class: 'hint mono', text: decimals(p.percent, 1) + ' % · ' + bytes(p.done) + ' / ' + bytes(p.total) }));
        } else if (sj.bytes) {
          box.append(h('div', { class: 'hint mono', text: bytes(sj.bytes) }));
        }
        if ((job.log || []).length) box.append(h('pre', { class: 'wsdl-log', text: job.log.join('\n') }));
      } else if (job.state === 'error') {
        const reason = job.error === 'login' ? t('wsdl.loginLost')
          : /nosub/.test(job.error || '') ? t('srvupd.err.nosub')
          : /^disk/.test(job.error || '') ? t('srvupd.err.disk')
          : job.error === 'lib32' ? t('wsdl.tool.lib32')
          : t('srvupd.job.failed') + ' ' + (job.error || '');
        box.append(h('div', { class: 'warning-bar err-bar', text: reason }));
      }
      statusCard.append(box);
    }
  }

  // ---- what the last install or update did with the files.
  function renderReport() {
    reportCard.innerHTML = '';
    const r = (st.reports || [])[0];
    if (!r) { reportCard.classList.add('hidden'); return; }
    reportCard.classList.remove('hidden');
    reportCard.append(cardTitle('i-history', 'srvupd.report.title'));
    const when = fmtDateTime(r.finished || r.started);
    let head;
    if (!r.ok) head = t('srvupd.report.failed').replace('{when}', when);
    else if (r.install) head = t('srvupd.report.installed').replace('{build}', r.to || '—').replace('{when}', when);
    else if (r.upToDate) head = t('srvupd.report.upToDate').replace('{when}', when);
    else head = t('srvupd.report.updated').replace('{from}', r.from || '—').replace('{to}', r.to || '—').replace('{when}', when);
    reportCard.append(h('p', { class: r.ok ? '' : 'warn-text', text: head }));
    if (r.error) reportCard.append(h('p', { class: 'hint mono', text: r.error }));
    if (r.first) reportCard.append(h('div', { class: 'info-bar', i18n: 'srvupd.report.first' }));
    const kept = r.kept || [];
    if (kept.length) {
      reportCard.append(h('h4', { class: 'sub-title', text: tn('srvupd.report.kept', { n: kept.length }) }),
        h('p', { class: 'hint', i18n: 'srvupd.report.kept.hint' }));
      const list = h('div', { class: 'srvupd-files' });
      const taken = new Set(r.taken || []);
      const dropped = new Set(r.dropped || []);
      for (const f of kept) {
        const acts = [];
        if (dropped.has(f)) acts.push(h('span', { class: 'hint', i18n: 'srvupd.report.dropped' }));
        else if (taken.has(f)) acts.push(h('span', { class: 'badge ok', i18n: 'srvupd.report.taken' }));
        else {
          acts.push(h('button', { class: 'secondary small', i18n: 'srvupd.compare', onclick: () => openUpdateDiff(r.id, f) }));
          acts.push(h('button', { class: 'secondary small', i18n: 'srvupd.take', disabled: st.running,
            title: st.running ? t('guard.serverRunning') : '',
            onclick: (e) => withBusy(e.currentTarget, async () => {
              if (!(await confirmModal(t('srvupd.take.confirm').replace('{file}', f), { okText: t('srvupd.take') }))) return;
              try { await api.post('/api/serverupdate/take', { id: r.id, file: f }); toast(t('srvupd.take.done'), 'ok'); await load(); } catch (err) { handleErr(err); }
            }) }));
        }
        list.append(h('div', { class: 'srvupd-file' }, [h('code', { class: 'srvupd-path', text: f }), h('span', { class: 'grow' }), ...acts]));
      }
      reportCard.append(list);
    }
    const more = (key, files) => {
      if (!files || !files.length) return;
      reportCard.append(h('details', { class: 'srvupd-more' }, [
        h('summary', { text: tn(key, { n: files.length }) }),
        h('div', { class: 'srvupd-files' }, files.slice(0, 300).map(f => h('div', { class: 'srvupd-file' }, h('code', { class: 'srvupd-path', text: f })))),
      ]));
    };
    more('srvupd.report.updatedN', r.updated);
    more('srvupd.report.addedN', r.added);
    if (r.ok && !kept.length && !(r.updated || []).length && !r.install && !r.upToDate) {
      reportCard.append(h('p', { class: 'hint', i18n: 'srvupd.report.noFiles' }));
    }
  }

  // ---- how updates come: off, told, or installed in a restart.
  function renderMode() {
    modeCard.innerHTML = '';
    const d = modeDraft || { mode: st.mode || '', branch: st.branch || '', every: st.every || 60 };
    // What was typed or picked before goes along with the next choice.
    const choose = (what) => { modeDraft = Object.assign({}, modeDraft || d, what); };
    modeCard.append(cardTitle('i-refresh', 'srvupd.mode.title', 'srvupd.mode'));
    const opts = h('div', { class: 'source-opts srvupd-modes' });
    for (const [v, key] of [['', 'off'], ['notify', 'notify'], ['auto', 'auto']]) {
      const inp = h('input', { type: 'radio', name: 'srvupd-mode', value: v });
      inp.checked = d.mode === v;
      inp.onchange = () => { choose({ mode: v }); redrawMode('input:checked'); };
      opts.append(h('label', { class: 'source-opt' + (d.mode === v ? ' active' : '') }, [inp, h('span', {}, [
        h('b', { i18n: 'srvupd.mode.' + key }), h('small', { class: 'hint', i18n: 'srvupd.mode.' + key + '.desc' })])]));
    }
    modeCard.append(opts);
    const every = h('input', { type: 'number', min: '10', max: '1440', step: '5', value: d.every ? String(d.every) : '' });
    every.oninput = () => { choose({ every: Number(every.value) || 0 }); paint(); };
    const branch = h('select', {}, [h('option', { value: '', i18n: 'srvupd.branch.stable' }), h('option', { value: 'experimental', i18n: 'srvupd.branch.exp' })]);
    branch.value = d.branch || '';
    branch.onchange = () => { choose({ branch: branch.value }); redrawMode('select'); };
    modeCard.append(h('div', { class: 'grid-2' }, [
      field('srvupd.every', every, 'srvupd.every.hint'),
      field('srvupd.branch', branch, 'srvupd.branch.hint'),
    ]));
    if ((d.branch || '') !== (st.branch || '') && st.exe) modeCard.append(h('div', { class: 'warning-bar', i18n: 'srvupd.branch.switch' }));
    if (d.mode === 'auto') modeCard.append(h('p', { class: 'hint', i18n: 'srvupd.mode.auto.note' }));
    const drop = h('button', { class: 'linkish', i18n: 'action.cancel', onclick: () => { modeDraft = null; redrawMode(); } });
    const save = h('button', { class: 'primary', i18n: 'action.save', onclick: (e) => withBusy(e.currentTarget, async () => {
      const dd = modeDraft || d;
      const ev = Number(dd.every);
      if (!(ev >= 10 && ev <= 1440)) { toast(t('srvupd.every.bad'), 'error'); every.focus(); return; }
      try {
        await api.post('/api/serverupdate/settings', { mode: dd.mode, branch: dd.branch, every: ev === 60 ? 0 : ev });
        modeDraft = null;
        toast(t('msg.saved'), 'ok');
        await load();
        redrawMode();
      } catch (err) { handleErr(err); }
    }) });
    onEnter(save, every);
    const paint = () => {
      const other = !!modeDraft && (modeDraft.mode !== (st.mode || '') || modeDraft.branch !== (st.branch || '') || Number(modeDraft.every) !== Number(st.every || 60));
      save.disabled = !other;
      drop.hidden = !other;
    };
    paint();
    modeCard.append(h('div', { class: 'actions' }, [h('span', { class: 'grow' }), drop, save]));
  }
  // redrawMode draws the settings with what was just chosen in them, which
  // keeps the focus.
  function redrawMode(chosen) {
    renderMode();
    applyI18n();
    const el = chosen && modeCard.querySelector(chosen);
    if (el) el.focus({ preventScroll: true });
  }

  // ---- SteamCMD and the Steam account (the Mods page's too).
  function renderSteam() { keepTyping(steamCard, drawSteam); }
  function drawSteam() {
    steamCard.innerHTML = '';
    if (!st || !st.steam) return;
    const s = st.steam;
    const job = jobOf();
    const isBusy = busy();
    steamCard.append(cardTitle('i-mods', 'srvupd.steam.title'), h('p', { class: 'hint', i18n: 'srvupd.steam.hint' }));
    if (s.installed && acct.signedIn(s) && !acct.codeNeed && !(job && isBusy && (job.kind === 'login' || job.kind === 'check' || job.kind === 'setup'))) {
      steamCard.append(h('div', { class: 'wsdl-ready' }, [
        h('span', { class: 'wsdl-ready-item', title: s.dir }, [h('span', { class: 'wsdl-ready-ok', text: '✓' }), h('span', { text: 'SteamCMD' })]),
        h('span', { class: 'wsdl-ready-item' }, [h('span', { class: 'wsdl-ready-ok', text: '✓' }), ...acct.view(s, isBusy)]),
      ]));
      applyI18n();
      return;
    }
    const step = (n, key, state, content) => h('div', { class: 'wsdl-step ' + state }, [
      h('span', { class: 'wsdl-n', text: state === 'ok' ? '✓' : String(n) }),
      h('div', { class: 'wsdl-step-main' }, [h('div', { class: 'wsdl-step-title', i18n: key }), ...content]),
    ]);
    const s1 = [];
    if (s.installed) s1.push(h('div', { class: 'hint', text: t('wsdl.tool.ok').replace('{dir}', s.dir) }));
    else {
      s1.push(h('p', { class: 'hint', i18n: 'wsdl.tool.need' }));
      s1.push(h('button', { class: 'primary', i18n: 'wsdl.tool.install', disabled: isBusy,
        onclick: (e) => withBusy(e.currentTarget, () => watch(api.post('/api/workshop/dl/setup', {}))) }));
    }
    if (job && job.kind === 'setup') {
      if (isBusy) s1.push(h('div', { class: 'wsdl-progress', i18n: 'wsdl.tool.installing' }));
      if (job.state === 'error') s1.push(h('div', { class: 'warning-bar err-bar', text: job.error === 'lib32' ? t('wsdl.tool.lib32') : t('wsdl.tool.failed').replace('{err}', job.error || '') }));
    }
    const s2 = [...acct.view(s, isBusy), ...acct.jobLines(job, isBusy)];
    steamCard.append(step(1, 'wsdl.step.tool', s.installed ? 'ok' : 'todo', s1),
      step(2, 'wsdl.step.login', acct.signedIn(s) && !acct.codeNeed ? 'ok' : 'todo', s2));
    applyI18n();
  }

  await load();
};

// openUpdateDiff shows how Bohemia's new version of a file differs from the
// admin's own (the one the update kept).
async function openUpdateDiff(id, file) {
  const m = openModal({ title: file, wide: true });
  m.body.append(h('p', { class: 'hint', i18n: 'srvupd.diff.hint' }));
  const host = h('div');
  m.body.append(host);
  applyI18n();
  let d;
  try { d = await api.get('/api/serverupdate/diff?id=' + encodeURIComponent(id) + '&file=' + encodeURIComponent(file)); } catch (e) { handleErr(e); return; }
  const r = d.diff || {};
  if (r.identical) { host.append(h('p', { class: 'hint', i18n: 'srvupd.diff.same' })); applyI18n(); return; }
  host.append(h('div', { class: 'diff-stat' }, [
    h('span', { class: 'diff-plus', text: '+' + (r.added || 0) }),
    h('span', { class: 'diff-minus', text: '-' + (r.removed || 0) }),
    h('span', { class: 'hint', i18n: 'srvupd.diff.legend' }),
  ]));
  if (r.truncated) { host.append(h('p', { class: 'hint', i18n: 'backup.diff.truncated' })); applyI18n(); return; }
  const pre = h('div', { class: 'diff-view' });
  for (const op of r.ops || []) {
    pre.append(h('div', { class: 'diff-row d' + (op.kind === '+' ? 'add' : op.kind === '-' ? 'del' : 'ctx') }, [
      h('span', { class: 'diff-num', text: op.oldLine ? String(op.oldLine) : '' }),
      h('span', { class: 'diff-num', text: op.newLine ? String(op.newLine) : '' }),
      h('span', { class: 'diff-sign', text: op.kind }),
      h('span', { class: 'diff-text', text: op.text }),
    ]));
  }
  host.append(pre);
  applyI18n();
}
