// Copyright (c) 2026 Aristarh Ucolov.
//
// Queue priority: the tab of the Players page for DayZ's priority.txt, and the
// dialog that puts a player on the list — also from the player's own page.
// The backend is internal/web/priority.go.
'use strict';

const isoDay = (d) => d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');

// prioDay is "2027-01-05" as the language writes a date.
function prioDay(iso) {
  const [y, m, d] = String(iso || '').split('-').map(Number);
  if (!y || !m || !d) return '';
  try { return new Date(y, m - 1, d).toLocaleDateString(uiLocale(), { day: 'numeric', month: 'short', year: 'numeric' }); } catch { return iso; }
}

// openPriorityDialog puts somebody on the list, or changes the note and the
// end of one who is on it (opts.entry). opts.key and opts.name: a player of
// the database, whose Steam ID the panel does not know but can check.
// Resolves to true when it was saved.
function openPriorityDialog(opts = {}) {
  const e = opts.entry || {};
  return new Promise((resolve) => {
    let done = false;
    const m = openModal({ title: (e.id ? t('prio.edit') : t('prio.add')) + (opts.name ? ' — ' + opts.name : ''), cls: 'prio-dialog', onClose: () => resolve(done) });
    const id = h('input', { type: 'text', spellcheck: 'false', autocomplete: 'off', placeholder: '76561198…', value: e.id || '', disabled: !!e.id });
    const note = h('input', { type: 'text', maxlength: '100', value: e.note || '', placeholder: t('prio.note.ph') });
    const until = h('input', { type: 'date', value: e.until || '', min: isoDay(serverNow()) });
    // A renewal goes on from the last paid day, not from today.
    const plus = (days) => {
      const today = serverNow();
      const [y, mo, d] = (until.value || '').split('-').map(Number);
      const from = y && new Date(y, mo - 1, d) > today ? new Date(y, mo - 1, d) : today;
      until.value = isoDay(new Date(from.getFullYear(), from.getMonth(), from.getDate() + days));
      paint();
    };
    const good = h('button', { type: 'button', class: 'pill', i18n: 'prio.good', onclick: () => { until.value = ''; paint(); } });
    const paint = () => { good.classList.toggle('active', !until.value); good.setAttribute('aria-pressed', String(!until.value)); };
    until.oninput = paint;
    const save = h('button', { type: 'button', class: 'primary', i18n: 'action.save' });
    const go = () => withBusy(save, async () => {
      if (!id.value.trim()) { id.focus(); return; }
      try {
        const r = await api.post('/api/priority/add', { key: opts.key || '', target: id.value.trim(), note: note.value.trim(), until: until.value });
        done = true;
        toast(r.added ? tn('prio.added', { name: r.name || note.value.trim() || r.id }) : t('msg.saved'), 'ok');
        m.close();
        refreshStatus();
      } catch (err) { handleErr(err); }
    });
    save.onclick = go;
    for (const el of [id, note]) el.addEventListener('keydown', (ev) => { if (ev.key === 'Enter') go(); });
    const row = (key, el, hint) => h('div', { class: 'field' }, [h('label', { i18n: key, for: assocId(el) }), el, hint ? h('small', { class: 'hint', text: hint }) : null]);
    m.body.append(
      row('prio.id', id, e.id ? '' : opts.name ? tn('prio.id.check', { name: opts.name }) + ' ' + t('prio.id.hint') : t('prio.id.hint')),
      row('prio.note', note),
      h('div', { class: 'field' }, [h('label', { i18n: 'prio.until', for: assocId(until) }),
        h('div', { class: 'prio-until' }, [until, good, ...[30, 90].map(n => h('button', { type: 'button', class: 'pill', text: tn('prio.plus', { n }), onclick: () => plus(n) }))]),
        h('small', { class: 'hint', i18n: 'prio.until.hint' })]),
      h('div', { class: 'actions' }, [save, h('button', { type: 'button', i18n: 'action.cancel', onclick: () => m.close() })]));
    paint();
    applyI18n();
    setTimeout(() => (e.id ? note : id).focus(), 0);
  });
}

// renderPriorityTab draws the list. ctx.shown(): the tab is still open;
// ctx.changed(): a player's page changed something.
async function renderPriorityTab(host, ctx) {
  host.replaceChildren();
  const card = h('div', { class: 'card' });
  host.append(card);
  let r;
  try { r = await api.get('/api/priority'); } catch (e) { card.textContent = e.message; return; }
  if (!card.isConnected) return;
  const again = () => { if (ctx.shown()) renderPriorityTab(host, ctx); };
  const sw = h('input', { type: 'checkbox', class: 'switch' });
  sw.checked = !!r.enabled;
  sw.onchange = async () => {
    try {
      const res = await api.post('/api/priority/enable', { on: sw.checked });
      toast(t(res.restartNeeded ? 'prio.enable.restart' : 'msg.saved'), 'ok');
      refreshStatus();
    } catch (e) { sw.checked = !sw.checked; handleErr(e); }
  };
  card.append(
    h('div', { class: 'card-head' }, [cardTitle('i-login', 'prio.tab'),
      h('button', { type: 'button', class: 'small primary', i18n: 'prio.add', onclick: async () => { if (await openPriorityDialog()) again(); } })]),
    h('p', { class: 'hint', i18n: 'prio.hint' }),
    switchRow(sw, 'prio.enable'),
    r.later ? h('div', { class: 'live-note' }, [h('span', { class: 'live-note-icon', html: svgIcon('i-clock', 15) }), h('span', { i18n: 'prio.later' })]) : '');
  const entries = r.entries || [];
  if (!entries.length) {
    card.append(h('div', {}, h('p', { class: 'hint', i18n: 'prio.empty' })));
    applyI18n();
    return;
  }
  const untilText = (e) => (!e.until ? t('prio.good') : prioDay(e.until) + (e.left != null && e.left <= 14 ? ' · ' + tn('prio.left', { n: e.left }) : ''));
  const remove = (e, btn) => withBusy(btn, async () => {
    try { await api.post('/api/priority/remove', { id: e.id }); } catch (err) { handleErr(err); return; }
    again();
    refreshStatus();
    if (e.bad) return;
    toastAction(t('prio.removed'), 'ok', t('wl.undo'), async () => {
      try { await api.post('/api/priority/add', { target: e.id, note: e.note || '', until: e.until || '' }); again(); refreshStatus(); } catch (err) { handleErr(err); }
    });
  });
  const tb = h('tbody');
  for (const e of entries) {
    const who = e.key ? nameLink({ text: e.name, onclick: () => openPlayerProfile(e.key, () => { ctx.changed(); again(); }) })
      : h('span', { class: e.note ? '' : 'hint', text: e.note || (e.bad ? e.id : '—') });
    tb.append(h('tr', {}, [
      h('td', { class: 'pl-name' }, [
        h('div', { class: 'player-cell' }, [who, e.banned ? h('span', { class: 'badge err', i18n: 'profile.banned' }) : null]),
        e.bad ? h('div', { class: 'warn-text', i18n: 'prio.bad' }) : e.key && e.note ? h('div', { class: 'hint', text: e.note }) : null,
        h('div', { class: 'pl-sub hint', text: e.bad ? '' : untilText(e) }),
      ]),
      h('td', { class: 'mono id-cell pl-hide-sm' }, e.bad ? '—' : [
        h('a', { href: 'https://steamcommunity.com/profiles/' + e.id, target: '_blank', rel: 'noopener', text: e.id }),
        h('button', { type: 'button', class: 'icon-btn small-icon', title: t('action.copy'), 'aria-label': t('action.copy'), text: '⧉', onclick: () => copyText(e.id) }),
      ]),
      h('td', { class: 'pl-hide-sm' + (e.left != null && e.left <= 3 ? ' warn-text' : ''), text: e.bad ? '—' : untilText(e) }),
      h('td', { class: 'row-actions' }, [
        e.bad ? null : h('button', { type: 'button', class: 'small secondary', i18n: 'action.edit', onclick: async () => { if (await openPriorityDialog({ entry: e, name: e.name })) again(); } }),
        h('button', { type: 'button', class: 'small secondary', i18n: 'wl.remove', onclick: (ev) => remove(e, ev.currentTarget) }),
      ].filter(Boolean)),
    ]));
  }
  card.append(h('div', { class: 'table-scroll' }, h('table', { class: 'prio-table' }, [
    h('thead', {}, h('tr', {}, [h('th', { i18n: 'bans.col.player' }), h('th', { class: 'pl-hide-sm', text: 'Steam ID' }), h('th', { class: 'pl-hide-sm', i18n: 'prio.until' }), h('th', { text: '' })])), tb])));
  applyI18n();
}
