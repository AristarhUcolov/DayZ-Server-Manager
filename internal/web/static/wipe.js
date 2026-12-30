/*
  DayZ Server Manager — the Wipe page: wipe now or at a restart, wipes on a
  schedule, and the worlds that were wiped.
  Copyright (c) 2026 Aristarh Ucolov.

  The backend is internal/web/wipe.go; internal/server/wipe.go knows when a
  scheduled one is due.
*/

const WIPE_MODES = ['all', 'world'];
const WIPE_REPEATS = ['month', 'week', '2weeks', 'monthday', 'once'];

// wipeDate says when, by the clock of the server's computer: at is a moment as
// the backend gives them ({at, local}) or a Date.
function wipeDate(at, short) {
  const d = at instanceof Date ? at : new Date(at.local || at.at);
  try {
    return d.toLocaleString(uiLocale(), short ? { day: 'numeric', month: 'short' }
      : { weekday: 'short', day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' });
  } catch { return d.toLocaleString(); }
}

// wipeIn says how long until then ({at, local}): in hours, and from two days on
// in days of the calendar, so from Wednesday to Friday it is two.
function wipeIn(next) {
  const min = Math.max(0, Math.round((next.at - Date.now() - (State.clockSkew || 0)) / 60000));
  if (min < 60) return tn('wipe.in.minutes', { n: min });
  if (min < 48 * 60) return tn('wipe.in.hours', { n: Math.round(min / 60) });
  const day = (d) => Date.UTC(d.getFullYear(), d.getMonth(), d.getDate()) / 86400000;
  return tn('wipe.in.days', { n: day(new Date(next.local)) - day(serverNow()) });
}

// Every entry of the schedule has every field, whatever its repetition uses.
function wipeEntry(w = {}) {
  const today = serverNow();
  const iso = (d) => d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
  const soon = new Date(today.getFullYear(), today.getMonth(), today.getDate() + 7);
  return {
    enabled: w.enabled !== false, mode: WIPE_MODES.includes(w.mode) ? w.mode : 'all', repeat: WIPE_REPEATS.includes(w.repeat) ? w.repeat : 'month',
    time: hhmm(w.time) || '18:00', weekday: w.weekday ?? 4, week: w.week || 1, day: w.day || 1, date: w.date || iso(soon),
  };
}

// wipeCalendar draws six weeks from the current one with the wipe days marked.
function wipeCalendar(times) {
  const box = h('div', { class: 'wipe-cal', 'aria-hidden': 'true' });
  const now = serverNow();
  const key = (d) => d.getFullYear() + '-' + d.getMonth() + '-' + d.getDate();
  const marks = new Map();
  for (const { local, mode } of times) {
    const k = key(new Date(local));
    if (marks.get(k) !== 'all') marks.set(k, mode);
  }
  for (const d of WEEK) box.append(h('span', { class: 'wipe-cal-head', text: weekdayName(d, 'narrow') }));
  const start = new Date(now.getFullYear(), now.getMonth(), now.getDate() - (now.getDay() + 6) % 7);
  for (let i = 0; i < 42; i++) {
    const d = new Date(start.getFullYear(), start.getMonth(), start.getDate() + i);
    const mark = marks.get(key(d));
    const past = d < now && key(d) !== key(now);
    const named = d.getDate() === 1 || i === 0; // the month above the day
    box.append(h('span', { class: 'wipe-cal-day' + (named ? ' named' : '') + (past ? ' past' : '') + (key(d) === key(now) ? ' today' : '') + (mark ? ' on ' + mark : ''),
      title: mark ? wipeDate(d, true) + ' — ' + t('wipe.mode.' + mark) : null }, [
      named ? h('small', { text: d.toLocaleDateString(uiLocale(), { month: 'short' }) }) : null,
      h('span', { text: String(d.getDate()) }),
    ].filter(Boolean)));
  }
  return box;
}

Views.wipe = async (root) => {
  const myNav = _navSeq;
  let d = await api.get('/api/wipe/preview');
  if (myNav !== _navSeq) return;
  root.append(pageHeader('nav.wipe', 'wipe.subtitle', [revealBtn({ kind: 'mission' }, { label: 'folders.mission' })]));

  const nowCard = h('div', { class: 'card wipe-now' });
  const schedCard = h('div', { class: 'card', id: 'wipe-schedule' });
  const oldCard = h('div', { class: 'card' });
  root.append(nowCard, schedCard, oldCard);

  // ---- a wipe now, or at a restart ----------------------------------------
  let mode = 'all', when = 'restart';

  function renderNow() {
    const running = !!d.serverRunning;
    const folders = d.folders || [];
    const sizeAll = folders.reduce((s, f) => s + (f.sizeBytes || 0), 0);
    const sizeWorld = folders.reduce((s, f) => s + (f.worldBytes || 0), 0);
    if (mode === 'world' && !sizeWorld && !running) mode = 'all';
    nowCard.replaceChildren(cardTitle('i-wipe', 'wipe.now.title', 'wipe'), h('p', { class: 'hint', i18n: 'wipe.whatItDoes' }));

    if (d.staged) {
      nowCard.append(h('div', { class: 'warning-bar bar-action' }, [
        h('span', { class: 'bar-text', text: tn('wipe.waiting', { what: t('wipe.mode.' + d.staged) }) }),
        h('button', { type: 'button', class: 'secondary small', i18n: 'pending.cancel', onclick: (e) => withBusy(e.currentTarget, async () => {
          try { await api.post('/api/staged/cancel', { what: 'wipe' }); toast(t('pending.cancelled'), 'ok'); await refreshStatus(); await reload(); } catch (err) { handleErr(err); }
        }) }),
      ]));
    }
    if (!folders.length && !running) {
      nowCard.append(h('p', { class: 'hint', i18n: 'wipe.nothing' }));
      return;
    }

    const btn = h('button', { type: 'button', class: 'danger' });
    const paint = () => {
      btn.textContent = t(!running ? (mode === 'world' ? 'wipe.world.button' : 'wipe.button') : 'wipe.go.' + when);
      btn.disabled = !running && (mode === 'world' ? !sizeWorld : !sizeAll);
    };
    const modeCard = (id, icon, size) => {
      const radio = h('input', { type: 'radio', name: 'wipe-mode', value: id });
      radio.checked = mode === id;
      radio.onchange = () => { mode = id; paint(); };
      return h('label', { class: 'wipe-mode' }, [
        radio,
        h('span', { class: 'wipe-mode-ico', html: svgIcon(icon, 22) }),
        h('span', { class: 'wipe-mode-main' }, [h('b', { i18n: 'wipe.mode.' + id }), h('span', { class: 'hint', i18n: 'wipe.mode.' + id + '.sub' })]),
        h('span', { class: 'wipe-mode-size mono', text: size ? bytes(size) : '' }),
      ]);
    };
    nowCard.append(h('div', { class: 'wipe-modes', role: 'radiogroup', 'aria-label': t('wipe.now.title') }, [
      modeCard('all', 'i-wipe', sizeAll), modeCard('world', 'i-globals', sizeWorld)]));
    if (running) {
      nowCard.append(h('h4', { class: 'sub-title', i18n: 'wipe.when' }), whenOptions('wipe-when', when, (v) => { when = v; paint(); }));
      if (d.otherMap) nowCard.append(h('p', { class: 'hint', i18n: 'wipe.otherMap' }));
    }
    btn.onclick = async () => {
      const text = h('div', {}, [
        h('p', { text: t(mode === 'world' ? 'wipe.world.warning' : 'wipe.warning') }),
        running ? h('p', { text: t('wipe.confirm.' + when) }) : null,
      ]);
      if (!(await confirmModal(text, { danger: true, okText: btn.textContent }))) return;
      await withBusy(btn, async () => {
        try {
          const r = await api.post('/api/wipe', { mode, when: running ? when : '' });
          toast(r.status === 'staged' ? t('wipe.staged.' + when) : r.wiped ? t(mode === 'world' ? 'wipe.world.done' : 'wipe.done') : t('wipe.nothing'), 'ok');
          await refreshStatus();
          await reload();
        } catch (err) { handleErr(err); }
      });
    };
    paint();
    nowCard.append(
      h('p', { class: 'hint wipe-kept', text: t('wipe.kept') + (folders.length ? ' ' + tn('wipe.folders', { list: folders.map(f => f.name).join(', '), map: d.mission }) : '') }),
      h('div', { class: 'actions' }, [btn]));
  }

  // ---- the schedule ---------------------------------------------------------
  // Saved with a button of its own: a time that is half typed must not wipe.
  const seed = () => {
    const c = State.config || {};
    return { list: (c.scheduledWipes || []).map(wipeEntry), message: c.wipeWarnMessage || '', keep: c.wipeKeep || 0 };
  };
  let sched = seed();
  let saved = JSON.stringify(sched);
  const isDirty = () => JSON.stringify(sched) !== saved;
  root._isDirty = isDirty;
  let times = [];     // for each entry, the next moments it comes at
  let timesSeq = 0;

  const nextLine = h('div', { class: 'wipe-next' });
  const rows = h('div', { class: 'wipe-rows' });
  const calHost = h('div', { class: 'wipe-cal-host' });
  const saveBtn = h('button', { type: 'button', class: 'primary', i18n: 'action.save', onclick: () => save() });
  const dropBtn = h('button', { type: 'button', class: 'secondary', i18n: 'action.discard', onclick: () => { sched = seed(); renderSched(); loadTimes(); } });

  function touched() {
    const dirty = isDirty();
    saveBtn.disabled = !dirty;
    dropBtn.hidden = !dirty;
  }

  async function loadTimes() {
    const seq = ++timesSeq;
    let r = { times: [] };
    if (sched.list.length) {
      try { r = await api.post('/api/wipe/times', { wipes: sched.list }); } catch { return; }
    }
    if (seq !== timesSeq || myNav !== _navSeq) return;
    times = r.times || [];
    paintTimes();
  }

  function paintTimes() {
    [...rows.querySelectorAll('.wipe-row-next')].forEach((el, i) => {
      const list = times[i] || [], off = sched.list[i] && !sched.list[i].enabled;
      el.replaceChildren(...(off ? [h('span', { i18n: 'wipe.next.off' })]
        : !list.length ? [h('span', { class: 'warn-text', i18n: 'wipe.next.never' })]
          : [h('b', { text: wipeDate(list[0]) }), h('span', { text: ' · ' + wipeIn(list[0]) + (list.length > 1 ? ' · ' + tn('wipe.next.then', { list: list.slice(1).map(x => wipeDate(x, true)).join(', ') }) : '') })]));
    });
    const all = [];
    sched.list.forEach((e, i) => { if (e.enabled) for (const x of times[i] || []) all.push({ local: x.local, mode: e.mode }); });
    calHost.replaceChildren(...(all.length ? [wipeCalendar(all)] : []));
    // What is saved counts: an edit is not a plan yet.
    const next = d.next;
    nextLine.replaceChildren();
    nextLine.hidden = !next;
    if (next) {
      nextLine.append(h('span', { class: 'wipe-next-icon', html: svgIcon('i-clock', 18) }),
        h('span', {}, [h('b', { text: wipeDate(next) }), ' ', h('span', { class: 'hint', text: wipeIn(next) })]),
        h('span', { class: 'badge ' + (next.mode === 'world' ? 'info' : 'err'), i18n: 'wipe.mode.' + next.mode }));
    }
    applyI18n();
  }

  function renderRows() {
    rows.replaceChildren();
    if (!sched.list.length) rows.append(h('p', { class: 'hint', i18n: 'wipe.sched.none' }));
    sched.list.forEach((e, i) => {
      const change = (again) => { touched(); loadTimes(); if (again) renderRows(), paintTimes(); };
      const pick = (key, list, label, name) => {
        const sel = h('select', { 'aria-label': t(name) }, list.map(v => h('option', { value: String(v), text: label(v) })));
        sel.value = String(e[key]);
        sel.onchange = () => { e[key] = typeof e[key] === 'number' ? Number(sel.value) : sel.value; change(key === 'repeat' || key === 'weekday'); };
        return sel;
      };
      const on = h('input', { type: 'checkbox', class: 'switch', 'aria-label': t('sched.on') });
      on.checked = e.enabled;
      on.onchange = () => { e.enabled = on.checked; change(); };
      const time = h('input', { type: 'time', value: e.time, 'aria-label': t('wipe.sched.time') });
      time.onchange = () => { if (time.value) { e.time = time.value; change(); } else time.value = e.time; };
      const parts = [pick('mode', WIPE_MODES, v => t('wipe.mode.' + v), 'wipe.sched.what'), pick('repeat', WIPE_REPEATS, v => t('wipe.repeat.' + v), 'wipe.sched.how')];
      if (e.repeat === 'month') parts.push(pick('week', [1, 2, 3, 4, 5], v => tn('wipe.week.' + v, { d: e.weekday }), 'wipe.sched.week'));
      if (e.repeat === 'month' || e.repeat === 'week') parts.push(pick('weekday', WEEK, v => weekdayName(v, 'long'), 'days.label'));
      if (e.repeat === 'monthday') {
        const day = h('input', { type: 'number', min: '1', max: '31', value: String(e.day), class: 'wipe-day', 'aria-label': t('wipe.sched.day') });
        day.onchange = () => { e.day = Math.min(31, Math.max(1, Math.round(Number(day.value)) || 1)); day.value = String(e.day); change(); };
        parts.push(h('span', { class: 'wipe-day-wrap' }, [h('span', { class: 'hint', i18n: 'wipe.sched.day' }), day]));
      }
      if (e.repeat === 'once' || e.repeat === '2weeks') {
        const date = h('input', { type: 'date', value: e.date, 'aria-label': t(e.repeat === 'once' ? 'wipe.sched.date' : 'wipe.sched.from'), title: t(e.repeat === 'once' ? 'wipe.sched.date' : 'wipe.sched.from') });
        date.onchange = () => { if (date.value) { e.date = date.value; change(); } else date.value = e.date; };
        parts.push(date);
      }
      parts.push(time);
      const drop = h('button', { type: 'button', class: 'danger', text: '×', title: t('action.delete'), 'aria-label': t('action.delete'),
        onclick: () => { sched.list.splice(i, 1); times.splice(i, 1); renderRows(); paintTimes(); touched(); } });
      rows.append(h('div', { class: 'wipe-row' + (e.enabled ? '' : ' off') }, [on, h('div', { class: 'wipe-row-fields' }, parts), drop, h('div', { class: 'wipe-row-next' })]));
    });
    applyI18n();
  }

  function renderSched() {
    const msg = h('input', { type: 'text', value: sched.message, placeholder: 'Server restart and WIPE in {m} min' });
    msg.oninput = () => { sched.message = msg.value.trim(); touched(); };
    const keep = h('input', { type: 'number', min: '0', max: '1000', value: String(sched.keep) });
    keep.onchange = () => { sched.keep = Math.min(1000, Math.max(0, Math.round(Number(keep.value)) || 0)); keep.value = String(sched.keep); touched(); };
    schedCard.replaceChildren(
      cardTitle('i-clock', 'wipe.sched.title', 'wipe.sched'),
      h('p', { class: 'hint', i18n: 'wipe.sched.hint' }),
      ...[serverClockNote()].filter(Boolean),
      nextLine,
      h('div', { class: 'wipe-sched' }, [
        h('div', { class: 'wipe-sched-main' }, [
          rows,
          h('div', { class: 'actions' }, [h('button', { type: 'button', class: 'secondary', onclick: () => {
            sched.list.push(wipeEntry());
            renderRows(); touched(); loadTimes();
          } }, [h('span', { html: svgIcon('i-plus', 14) }), h('span', { i18n: 'wipe.sched.add' })])]),
        ]),
        calHost,
      ]),
      h('div', { class: 'grid-2 wipe-sched-opts' }, [
        h('div', { class: 'field' }, [
          h('label', { i18n: 'wipe.sched.message', for: assocId(msg) }),
          h('div', { class: 'row path-row' }, [msg, h('button', { type: 'button', class: 'pill', i18n: 'settings.restarts.message.fill', onclick: () => { msg.value = t('wipe.msg.template'); msg.oninput(); } })]),
          h('small', { class: 'hint', i18n: 'wipe.sched.message.hint' }),
        ]),
        field('wipe.keep', keep, 'wipe.keep.hint'),
      ]),
      h('div', { class: 'actions' }, [saveBtn, dropBtn]));
    renderRows();
    paintTimes();
    touched();
  }

  const save = () => withBusy(saveBtn, async () => {
    try {
      State.config = await api.post('/api/config', { scheduledWipes: sched.list, wipeWarnMessage: sched.message, wipeKeep: sched.keep });
      sched = seed();
      saved = JSON.stringify(sched);
      toast(t('msg.saved'), 'ok');
      await refreshStatus();
      await reload();
    } catch (e) { handleErr(e); }
  });
  root._save = () => { if (isDirty()) save(); };

  // ---- the worlds that were wiped ------------------------------------------
  async function loadOld() {
    let w;
    try { w = await api.get('/api/wipe/list'); } catch (e) { handleErr(e); return; }
    if (myNav !== _navSeq) return;
    const sets = w.wipes || [];
    oldCard.replaceChildren(cardTitle('i-history', 'wipe.undo.title', 'wipe.undo'), h('p', { class: 'hint', i18n: 'wipe.undo.hint' }));
    if (!sets.length) oldCard.append(h('p', { class: 'hint', i18n: 'wipe.undo.none' }));
    for (const set of sets) {
      const at = set.when ? wipeDate({ local: set.when.slice(0, 16) }) : set.id;
      const replaces = (set.replaces || []).length > 0;
      const act = (path, done, btn) => withBusy(btn, async () => {
        try { await api.post(path, { id: set.id }); toast(done, 'ok'); await reload(); } catch (err) { handleErr(err); }
      });
      oldCard.append(h('div', { class: 'wipe-set' }, [
        h('div', { class: 'grow' }, [
          h('div', { class: 'wipe-set-head' }, [h('strong', { text: at }),
            set.map ? h('span', { class: 'badge mute', text: set.map, title: set.mission }) : null,
            set.aside ? h('span', { class: 'badge', i18n: 'wipe.undo.aside' }) : h('span', { class: 'badge ' + (set.world ? 'info' : 'mute'), i18n: 'wipe.mode.' + (set.world ? 'world' : 'all') })]),
          h('div', { class: 'hint', text: (set.folders || []).join(', ') + ' · ' + bytes(set.size || 0) }),
          set.gone ? h('div', { class: 'wipe-blocked', text: tn('wipe.undo.noMission', { mission: set.mission }) }) : null,
        ]),
        h('button', { type: 'button', class: 'secondary', i18n: 'wipe.undo.button', disabled: !!(set.gone || d.serverRunning),
          title: d.serverRunning ? t('wipe.undo.running') : '',
          onclick: async (e) => {
            const btn = e.currentTarget; // before the await — null afterwards
            const text = h('div', {}, [h('p', { text: tn('wipe.undo.confirm', { when: at }) }), replaces ? h('p', { i18n: 'wipe.undo.replaces' }) : null]);
            if (await confirmModal(text, { okText: t('wipe.undo.button') })) act('/api/wipe/restore', t('wipe.undo.done'), btn);
          } }),
        h('button', { type: 'button', class: 'danger', text: '×', title: t('action.delete'), 'aria-label': t('action.delete'),
          onclick: async (e) => {
            const btn = e.currentTarget;
            if (await confirmModal(tn('wipe.undo.deleteConfirm', { when: at, size: bytes(set.size || 0) }), { danger: true, okText: t('action.delete') })) act('/api/wipe/delete', t('msg.deleted'), btn);
          } }),
      ]));
    }
    if (d.serverRunning && sets.length) oldCard.append(h('p', { class: 'hint', i18n: 'wipe.undo.running' }));
    applyI18n();
  }

  async function reload() {
    try { d = await api.get('/api/wipe/preview'); } catch (e) { handleErr(e); return; }
    if (myNav !== _navSeq) return;
    renderNow();
    paintTimes();
    applyI18n();
    await loadOld();
  }

  renderNow();
  renderSched();
  applyI18n();
  await Promise.all([loadTimes(), loadOld()]);
};
