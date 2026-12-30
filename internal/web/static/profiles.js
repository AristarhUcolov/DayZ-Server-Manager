/*
  DayZ Server Manager — configuration profiles: which one the live files belong
  to (the chip beside the server's name, on every page), a quick switch, and the
  Profiles page.
  Copyright (c) 2026 Aristarh Ucolov.

  The active profile is the one saved or applied last: the live files are its
  working copy. The backend is internal/web/config_profiles.go, configset.go
  and profilestate.go.
*/

// ------------------------------------------------------------------ weekdays

// weekdayName: 0 = Sunday … 6 = Saturday, as the backend counts them.
function weekdayName(d, style = 'short') {
  try { return new Date(Date.UTC(2023, 0, 1 + d)).toLocaleDateString(uiLocale(), { weekday: style, timeZone: 'UTC' }); }
  catch { return ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'][d] || String(d); }
}
const WEEK = [1, 2, 3, 4, 5, 6, 0];
function weekdayList(days) {
  const list = WEEK.filter(d => (days || []).includes(d));
  return !list.length || list.length === 7 ? t('days.every') : list.map(d => weekdayName(d)).join(', ');
}

// weekdayPicker: seven small toggles; none (or all) pressed = every day.
function weekdayPicker(days, onChange) {
  const on = new Set((days || []).filter(d => d >= 0 && d <= 6));
  if (!on.size) WEEK.forEach(d => on.add(d));
  const value = () => (on.size === 7 ? [] : WEEK.filter(d => on.has(d)).sort((a, b) => a - b));
  const box = h('div', { class: 'weekdays', role: 'group', 'aria-label': t('days.label') });
  for (const d of WEEK) {
    const b = h('button', { type: 'button', class: 'weekday' + (on.has(d) ? ' on' : ''), text: weekdayName(d), title: weekdayName(d, 'long'), 'aria-pressed': String(on.has(d)) });
    b.onclick = () => {
      if (on.has(d)) on.delete(d); else on.add(d);
      if (!on.size) on.add(d); // no day at all would never run
      b.classList.toggle('on', on.has(d));
      b.setAttribute('aria-pressed', String(on.has(d)));
      onChange(value());
    };
    box.append(b);
  }
  return box;
}

// ------------------------------------------------------------------ the chip

function updateProfileChip() {
  const btn = document.getElementById('prof-switch');
  if (!btn) return;
  const s = State.serverStatus || {};
  const active = s.profile, next = s.staged && s.staged.profile;
  btn.hidden = !(active || next || s.profiles);
  document.getElementById('prof-switch-name').textContent = active ? (active.name || active.slug) : t('cfgProfiles.chip.none');
  const after = document.getElementById('prof-switch-next');
  after.hidden = !next;
  after.textContent = next ? '→ ' + (next.name || next.slug) : '';
  btn.classList.toggle('none', !active);
  btn.title = t('cfgProfiles.chip.title') + (next ? ' · ' + t('cfgProfiles.staged') : '');
}

let _profMenu = null;
function closeProfileMenu() {
  if (!_profMenu) return;
  _profMenu.remove();
  _profMenu = null;
  const btn = document.getElementById('prof-switch');
  if (btn) btn.setAttribute('aria-expanded', 'false');
}

// profileChanged runs after a profile was saved, switched to or deleted: the
// chip, and the page when it is the one showing profiles.
async function profileChanged() {
  await refreshStatus();
  try { State.config = await api.get('/api/config'); } catch {}
  const root = document.getElementById('view');
  if (_route === 'cfgprofiles' && root && root._reloadProfiles) await root._reloadProfiles();
}

async function toggleProfileMenu(btn) {
  if (_profMenu) { closeProfileMenu(); return; }
  closeServerMenu();
  const menu = h('div', { class: 'srv-menu prof-menu', role: 'menu' }, h('div', { class: 'srv-menu-head', i18n: 'cfgProfiles.chip.head' }));
  _profMenu = menu;
  btn.setAttribute('aria-expanded', 'true');
  document.body.append(menu);
  const place = () => {
    const r = btn.getBoundingClientRect();
    menu.style.top = (r.bottom + 6) + 'px';
    menu.style.left = Math.max(10, Math.min(r.left, window.innerWidth - menu.offsetWidth - 10)) + 'px';
  };
  place();
  let d;
  try { d = await api.get('/api/config-profiles'); } catch (e) { closeProfileMenu(); handleErr(e); return; }
  if (_profMenu !== menu) return;
  const active = d.active || null, staged = d.staged && d.staged.profile;
  const list = h('div', { class: 'prof-menu-list' });
  for (const p of d.profiles || []) {
    const cur = active && active.slug === p.slug;
    const sub = [cur ? (active.changed ? tn('cfgProfiles.changedN', { n: active.changed }) : t('cfgProfiles.unchanged')) : '',
      staged && staged.slug === p.slug ? t('cfgProfiles.staged') : '', p.world || ''].filter(Boolean).join(' · ');
    list.append(h('button', { type: 'button', class: 'srv-menu-item' + (cur ? ' current' : ''), role: 'menuitemradio', 'aria-checked': String(!!cur),
      onclick: () => { closeProfileMenu(); if (cur && !active.changed) navigate('cfgprofiles'); else switchProfileFlow(p, d); } }, [
      h('span', { class: 'srv-menu-text' }, [h('span', { class: 'srv-menu-name', text: p.name }), sub ? h('span', { class: 'srv-menu-sub', text: sub }) : null]),
      cur ? h('span', { class: 'srv-menu-check', text: '✓' }) : null,
    ]));
  }
  menu.append(list, h('div', { class: 'srv-menu-sep' }));
  const link = (key, icon, fn) => h('button', { type: 'button', class: 'srv-menu-item srv-menu-link', role: 'menuitem', onclick: (e) => fn(e) }, [
    h('span', { class: 'srv-menu-icon', html: svgIcon(icon, 15) }), h('span', { text: key })]);
  const activeRow = active && (d.profiles || []).find(p => p.slug === active.slug);
  if (activeRow && active.changed) {
    menu.append(link(tn('cfgProfiles.saveInto', { name: activeRow.name }), 'i-download', (e) => withBusy(e.currentTarget, async () => {
      try {
        await api.post('/api/config-profiles/save', { name: activeRow.name, note: activeRow.note || '', slug: activeRow.slug });
        toast(t('cfgProfiles.saved'), 'ok');
        closeProfileMenu();
        await profileChanged();
      } catch (err) { handleErr(err); }
    })));
  }
  menu.append(link(t('cfgProfiles.manage'), 'i-cfgprofiles', () => { closeProfileMenu(); navigate('cfgprofiles'); }));
  applyI18n();
  place();
}

function setupProfileSwitcher() {
  const btn = document.getElementById('prof-switch');
  if (!btn) return;
  btn.onclick = (e) => { e.stopPropagation(); toggleProfileMenu(btn); };
  updateProfileChip();
}
document.addEventListener('click', (e) => { if (_profMenu && !_profMenu.contains(e.target)) closeProfileMenu(); });
document.addEventListener('keydown', (e) => { if (e.key === 'Escape') closeProfileMenu(); });
window.addEventListener('resize', closeProfileMenu);

// ------------------------------------------------------------------ switching

// switchProfileFlow shows what switching to a profile (or putting the active
// one back to its saved state) changes, asks what to do with the edits made
// since and — while the server runs — when, then does it. list is the answer
// of /api/config-profiles. True when something was done.
async function switchProfileFlow(p, list) {
  let d;
  try { d = await api.get('/api/config-profiles/diff?slug=' + encodeURIComponent(p.slug)); } catch (e) { handleErr(e); return false; }
  const running = !!(State.serverStatus || {}).running;
  const files = d.files || [], launch = d.launch || [], game = d.game || [];
  const nothing = !files.length && !launch.length && !game.length && !d.mission;
  return new Promise((resolve) => {
    let done = false;
    const m = openModal({ title: tn(d.active ? 'cfgProfiles.putBackTitle' : 'cfgProfiles.applyTitle', { name: p.name }), wide: true, onClose: () => resolve(done) });
    const body = [];
    if (nothing) body.push(h('p', { class: 'hint', i18n: 'cfgProfiles.diff.none' }));
    if (d.mission) {
      body.push(h('div', { class: 'info-bar cfgp-map' }, [h('b', { i18n: 'cfgProfiles.map' }), h('span', { class: 'mono', text: (d.mission.from || '—') + ' → ' + d.mission.to })]));
    }
    if (launch.length || game.length) {
      body.push(h('h4', { class: 'sub-title', i18n: 'server.launch.title' }), h('div', { class: 'cfgp-diff' }, [...launch.map(launchChangeRow), ...game.map(gameChangeRow)]));
    }
    if (files.length) {
      body.push(h('h4', { class: 'sub-title', i18n: 'files.title' }), h('div', { class: 'cfgp-diff' }, files.map(f => h('div', { class: 'cfgp-diff-row' }, [
        h('span', { class: 'cfgp-diff-path', text: f.path.replace(/^mission\//, '') }),
        f.status === 'new' ? h('span', { class: 'badge', i18n: 'cfgProfiles.diff.new' })
          : f.status === 'gone' ? h('span', { class: 'badge mute', i18n: 'cfgProfiles.diff.gone' })
            : h('span', { class: 'cfgp-diff-val' }, [h('span', { class: 'diff-plus', text: '+' + (f.added || 0) }), h('span', { class: 'diff-minus', text: '−' + (f.removed || 0) })]),
      ]))));
    }
    if (d.same) body.push(h('p', { class: 'hint', text: tn('cfgProfiles.diff.same', { n: d.same }) }));
    // The edits made since: they belong to the profile that is active now.
    let keep = null;
    if (!d.active && d.edits) {
      keep = h('input', { type: 'checkbox', class: 'switch' });
      keep.checked = !list || list.keepEdits !== false;
      body.push(h('label', { class: 'inline-switch cfgp-keep' }, [keep, h('span', { text: tn('cfgProfiles.keepN', { n: d.edits, name: d.activeName }) })]));
    }
    let when = '';
    if (running) {
      when = 'restart';
      body.push(h('h4', { class: 'sub-title', i18n: 'cfgProfiles.when' }), whenOptions('cfgp-when', when, (v) => { when = v; }));
    }
    const go = h('button', { type: 'button', class: 'primary', i18n: d.active ? 'cfgProfiles.putBack' : 'cfgProfiles.apply', onclick: () => withBusy(go, async () => {
      try {
        const r = await api.post('/api/config-profiles/apply', { slug: p.slug, when, keepEdits: keep ? keep.checked : undefined });
        done = true;
        toast(r.status === 'staged' ? tn('cfgProfiles.stagedToast', { name: p.name }) : tn('cfgProfiles.applied', { n: r.count || 0 }), 'ok');
        m.close();
        await profileChanged();
      } catch (e) { handleErr(e); }
    }) });
    body.push(h('div', { class: 'actions' }, [go, h('button', { type: 'button', i18n: 'action.cancel', onclick: () => m.close() })]));
    m.body.append(...body);
    applyI18n();
    setTimeout(() => go.focus(), 0);
  });
}

// ------------------------------------------------------------------ the page

Views.cfgprofiles = async (root) => {
  const myNav = _navSeq;
  root.append(pageHeader('nav.cfgProfiles', 'cfgProfiles.subtitle'));

  const nowCard = h('div', { class: 'card cfgp-now' });
  const nameIn = h('input', { type: 'text', placeholder: t('cfgProfiles.namePh'), 'aria-label': t('cfgProfiles.namePh') });
  const noteIn = h('input', { type: 'text', placeholder: t('cfgProfiles.notePh'), 'aria-label': t('cfgProfiles.notePh') });
  const saveBtn = h('button', { class: 'primary', i18n: 'cfgProfiles.save', onclick: () => save(saveBtn) });
  nameIn.addEventListener('keydown', (e) => { if (e.key === 'Enter') save(saveBtn); });
  const listCard = h('div', { class: 'card' }, [cardTitle('i-cfgprofiles', 'cfgProfiles.list')]);
  const schedCard = h('div', { class: 'card' });
  root.append(nowCard, listCard,
    h('div', { class: 'card' }, [
      cardTitle('i-plus', 'cfgProfiles.saveTitle'),
      h('p', { class: 'hint', i18n: 'cfgProfiles.saveHint' }),
      h('div', { class: 'toolbar cfgp-save' }, [nameIn, noteIn, saveBtn]),
    ]), schedCard);
  let d = { profiles: [] };

  async function save(btn) {
    const name = nameIn.value.trim();
    if (!name) { toast(t('cfgProfiles.needName'), 'warn'); nameIn.focus(); return; }
    // The same name (any case) replaces that profile — say so first.
    const same = d.profiles.find(p => String(p.name || '').trim().toLowerCase() === name.toLowerCase());
    if (same && !(await confirmModal(tn('cfgProfiles.overwriteConfirm', { name: same.name }), { okText: t('cfgProfiles.overwrite') }))) return;
    await withBusy(btn, async () => {
      try {
        await api.post('/api/config-profiles/save', { name, note: noteIn.value.trim() });
        toast(t('cfgProfiles.saved'), 'ok');
        nameIn.value = ''; noteIn.value = '';
        await profileChanged();
      } catch (e) { handleErr(e); }
    });
  }
  // Take the live configuration into a profile without retyping its name.
  async function update(p, btn, ask) {
    if (ask && !(await confirmModal(tn('cfgProfiles.updateConfirm', { name: p.name }), { okText: t('cfgProfiles.update') }))) return;
    await withBusy(btn, async () => {
      try {
        await api.post('/api/config-profiles/save', { name: p.name, note: p.note || '', slug: p.slug });
        toast(t('cfgProfiles.saved'), 'ok');
        await profileChanged();
      } catch (e) { handleErr(e); }
    });
  }
  async function revert(p, btn) {
    if (!(await confirmModal(tn('cfgProfiles.revertConfirm', { name: p.name }), { okText: t('cfgProfiles.revert') }))) return;
    await withBusy(btn, async () => {
      try { await api.post('/api/config-profiles/revert', { slug: p.slug }); toast(t('cfgProfiles.reverted'), 'ok'); await load(); } catch (e) { handleErr(e); }
    });
  }
  async function del(p, btn) {
    if (!(await confirmModal(tn('cfgProfiles.deleteConfirm', { name: p.name }), { danger: true, okText: t('action.delete') }))) return;
    await withBusy(btn, async () => {
      try { await api.post('/api/config-profiles/delete', { slug: p.slug }); await profileChanged(); } catch (e) { handleErr(e); }
    });
  }

  function renderNow() {
    const a = d.active, p = a && d.profiles.find(x => x.slug === a.slug);
    nowCard.replaceChildren(cardTitle('i-sliders', 'cfgProfiles.now', 'cfgprofiles.now'));
    if (!p) {
      nowCard.append(h('p', { class: 'hint', i18n: 'cfgProfiles.now.none' }));
    } else {
      nowCard.append(h('div', { class: 'cfgp-now-row' }, [
        h('div', { class: 'profile-main' }, [
          h('div', { class: 'profile-name' }, [h('span', { text: p.name }), p.world ? h('span', { class: 'badge mute', text: p.world }) : null]),
          h('div', { class: 'hint', text: a.changed ? tn('cfgProfiles.changedN', { n: a.changed }) : t('cfgProfiles.unchanged') }),
        ]),
        a.changed ? h('div', { class: 'profile-actions' }, [
          h('button', { class: 'primary', i18n: 'cfgProfiles.saveChanges', onclick: (e) => update(p, e.currentTarget, false) }),
          h('button', { class: 'secondary', i18n: 'cfgProfiles.putBack', onclick: (e) => withBusy(e.currentTarget, () => switchProfileFlow(p, d)) }),
        ]) : null,
      ]));
    }
    const st = d.staged && d.staged.profile;
    if (st) {
      nowCard.append(h('div', { class: 'info-bar bar-action' }, [h('span', { class: 'bar-text', text: tn('cfgProfiles.stagedLine', { name: st.name || st.slug }) }),
        h('button', { class: 'secondary small', i18n: 'pending.show', onclick: () => openPendingDialog() })]));
    }
    const keep = h('input', { type: 'checkbox', class: 'switch' });
    keep.checked = d.keepEdits !== false;
    keep.onchange = async () => {
      try { State.config = await api.post('/api/config', { profileDropEdits: !keep.checked }); toast(t('msg.saved'), 'ok'); } catch (e) { keep.checked = !keep.checked; handleErr(e); }
    };
    nowCard.append(h('label', { class: 'inline-switch cfgp-keep' }, [keep, h('span', {}, [h('span', { i18n: 'cfgProfiles.keepEdits' }), h('small', { class: 'hint', i18n: 'cfgProfiles.keepEdits.hint' })])]));
  }

  function renderList() {
    listCard.replaceChildren(cardTitle('i-cfgprofiles', 'cfgProfiles.list'));
    if (!d.profiles.length) listCard.append(h('div', { class: 'empty-state' }, h('div', { class: 'es-hint', i18n: 'cfgProfiles.none' })));
    for (const p of d.profiles) {
      const cur = !!(d.active && d.active.slug === p.slug);
      const next = !!(d.staged && d.staged.profile && d.staged.profile.slug === p.slug);
      listCard.append(h('div', { class: 'profile-row' + (cur ? ' current' : '') }, [
        h('div', { class: 'profile-main' }, [
          h('div', { class: 'profile-name' }, [h('span', { text: p.name }),
            cur ? h('span', { class: 'badge ok', i18n: 'cfgProfiles.active' }) : null,
            next ? h('span', { class: 'badge warn', i18n: 'cfgProfiles.staged' }) : null,
            p.world ? h('span', { class: 'badge mute', text: p.world }) : null]),
          p.note ? h('div', { class: 'hint', text: p.note }) : null,
          h('div', { class: 'hint', text: fmtWhen(p.created) + ' · ' + tn('cfgProfiles.files', { n: p.files }) + ' · ' + bytes(p.size) }),
          p.missing ? h('div', { class: 'warn-text cfgp-missing', text: tn('cfgset.err.noMission', { mission: p.mission }) }) : null,
        ]),
        h('div', { class: 'profile-actions' }, [
          cur ? null : h('button', { class: 'primary', i18n: 'cfgProfiles.apply', disabled: !!p.missing, onclick: (e) => withBusy(e.currentTarget, () => switchProfileFlow(p, d)) }),
          h('button', { class: 'secondary', i18n: 'cfgProfiles.update', title: t('cfgProfiles.update.hint'), onclick: (e) => update(p, e.currentTarget, true) }),
          p.previous ? h('button', { class: 'secondary', i18n: 'cfgProfiles.revert', title: t('cfgProfiles.revert.hint'), onclick: (e) => revert(p, e.currentTarget) }) : null,
          h('button', { class: 'danger', i18n: 'action.delete', onclick: (e) => del(p, e.currentTarget) }),
        ]),
      ]));
    }
  }

  // Swaps on a timer are set up in Settings → Restarts & schedule.
  function renderSchedule() {
    const names = Object.fromEntries(d.profiles.map(p => [p.slug, p.name]));
    const sched = ((State.config && State.config.scheduledProfiles) || []).filter(s => s.enabled && s.profile);
    schedCard.replaceChildren(cardTitle('i-clock', 'cfgProfiles.schedule.title'));
    if (!sched.length) schedCard.append(h('p', { class: 'hint', i18n: 'cfgProfiles.schedule.none' }));
    for (const s of sched) {
      schedCard.append(h('div', { class: 'cfgp-sched-row' }, [
        h('span', { class: 'mono', text: s.time || '—' }),
        h('span', { text: '→ ' + (names[s.profile] || s.profile) }),
        h('span', { class: 'hint', text: weekdayList(s.days) }),
      ]));
    }
    schedCard.append(h('div', { class: 'actions' }, [h('button', { class: 'secondary', i18n: 'cfgProfiles.schedule.open', onclick: async () => {
      await navigate('settings/restarts');
      const card = document.getElementById('sched-profiles');
      if (card) card.scrollIntoView({ behavior: 'smooth', block: 'start' });
    } })]));
  }

  async function load() {
    let r;
    try { r = await api.get('/api/config-profiles'); } catch (e) { handleErr(e); return; }
    if (myNav !== _navSeq) return;
    d = r;
    d.profiles = d.profiles || [];
    renderNow();
    renderList();
    renderSchedule();
    applyI18n();
  }
  root._reloadProfiles = load;
  await load();
};
