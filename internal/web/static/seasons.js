// Copyright (c) 2026 Aristarh Ucolov.
//
// Holidays: what DayZ has for New Year, Halloween and the like, switched on
// with one press or on the same days every year. The backend is
// internal/web/seasons.go; internal/season knows what every holiday changes.
'use strict';

const SEASON_PART_ICON = {
  trees: 'i-tree', sleighs: 'i-sleigh', gifts: 'i-gift', boxes: 'i-gift', clothes: 'i-s-head', deer: 'i-paw', goats: 'i-paw', fireworks: 'i-firework',
  love: 'i-sponsors', eggs: 'i-egg', bonfires: 'i-flame', witches: 'i-s-head', spooky: 'i-skull', party: 'i-party',
};

// "12-15" as "15 December" in the panel's language.
function seasonDay(md, opts) {
  const [m, d] = String(md || '').split('-').map(Number);
  if (!m || !d) return '';
  try { return new Date(2024, m - 1, d).toLocaleDateString(uiLocale(), opts || { day: 'numeric', month: 'long' }); } catch { return d + '.' + m; }
}
const seasonDate = (iso) => seasonDay(String(iso || '').slice(5));

// monthDayPicker: a day of the year without a year. The months read as they do
// after a number ("15 декабря").
function monthDayPicker(value, label, onchange) {
  let [m, d] = String(value || '').split('-').map(Number);
  m = m || 1; d = d || 1;
  const monthName = (i) => {
    try {
      const p = new Intl.DateTimeFormat(uiLocale(), { day: 'numeric', month: 'long' }).formatToParts(new Date(2024, i, 1)).find(x => x.type === 'month');
      return p ? p.value : String(i + 1);
    } catch { return String(i + 1); }
  };
  const day = h('select', { class: 'sn-day', 'aria-label': label + ' — ' + t('seasons.day') });
  const month = h('select', { class: 'sn-month', 'aria-label': label + ' — ' + t('seasons.month') }, Array.from({ length: 12 }, (_, i) => h('option', { value: String(i + 1), text: monthName(i) })));
  const days = () => {
    const n = new Date(2024, m, 0).getDate();
    d = Math.min(d, n);
    day.replaceChildren(...Array.from({ length: n }, (_, i) => h('option', { value: String(i + 1), text: String(i + 1) })));
    day.value = String(d);
  };
  days();
  month.value = String(m);
  const tell = () => onchange(String(m).padStart(2, '0') + '-' + String(d).padStart(2, '0'));
  day.onchange = () => { d = +day.value; tell(); };
  month.onchange = () => { m = +month.value; days(); tell(); };
  return h('span', { class: 'sn-pick' }, [day, month]);
}

// ---- the hint on the Dashboard, once a year for every holiday ----

const seasonHintKey = (id, until) => 'seasonHint:' + id + ':' + String(until || '').slice(0, 4);
function seasonHintSeen(id, until) { try { localStorage.setItem(seasonHintKey(id, until), '1'); } catch {} }

// seasonNotice is empty unless a holiday's usual days are running and the
// admin has not looked at it yet.
function seasonNotice() {
  const host = h('div');
  (async () => {
    let d;
    try { d = await api.get('/api/seasons/now'); } catch { return; }
    if (!d.id || !SEASON_ART[d.id]) return;
    try { if (localStorage.getItem(seasonHintKey(d.id, d.until))) return; } catch {}
    host.append(h('div', { class: 'card sn-hint', 'data-season': d.id }, [
      h('span', { class: 'sn-art', html: seasonArt(d.id, 48) }),
      h('div', { class: 'sn-hint-text' }, [h('b', { i18n: 'seasons.' + d.id }), h('span', { class: 'hint', i18n: 'seasons.' + d.id + '.sub' })]),
      h('button', { type: 'button', class: 'secondary', i18n: 'seasons.hint.open', onclick: () => navigate('seasons') }),
      h('button', { type: 'button', class: 'icon-btn', 'data-i18n-title': 'action.close', text: '×', onclick: () => { seasonHintSeen(d.id, d.until); host.remove(); } }),
    ]));
    applyI18n();
  })();
  return host;
}

// ---- New Year lights under the panel's top bar, a choice of this browser ----

const FESTIVE = `<svg width="100%" height="17" focusable="false"><defs>
  <pattern id="fl-w" width="120" height="17" patternUnits="userSpaceOnUse"><path d="M0 0q15 9 30 0 15 9 30 0 15 9 30 0 15 9 30 0" fill="none" stroke="#3c7a52" stroke-width="1.4"/><path d="M13.6 4h2.8v3h-2.8zM43.6 4h2.8v3h-2.8zM73.6 4h2.8v3h-2.8zM103.6 4h2.8v3h-2.8z" fill="#3c7a52"/></pattern>
  <pattern id="fl-1" width="120" height="17" patternUnits="userSpaceOnUse"><ellipse cx="15" cy="10.5" rx="3" ry="4.4" fill="#ff5b57"/><ellipse cx="75" cy="10.5" rx="3" ry="4.4" fill="#4fa8ff"/></pattern>
  <pattern id="fl-2" width="120" height="17" patternUnits="userSpaceOnUse"><ellipse cx="45" cy="10.5" rx="3" ry="4.4" fill="#ffc93c"/><ellipse cx="105" cy="10.5" rx="3" ry="4.4" fill="#43c97b"/></pattern></defs>
  <rect class="fl-1" width="100%" height="17" fill="url(#fl-1)"/><rect class="fl-2" width="100%" height="17" fill="url(#fl-2)"/><rect width="100%" height="17" fill="url(#fl-w)"/></svg>`;

function festiveOn() { try { return localStorage.getItem('festive') !== '0'; } catch { return true; } }
function paintFestive() {
  const d = new Date(), md = (d.getMonth() + 1) * 100 + d.getDate();
  const old = document.getElementById('festive'), bar = document.querySelector('.topbar');
  const on = !!bar && festiveOn() && (md >= 1215 || md <= 110);
  document.body.classList.toggle('festive-on', on);
  if (!on) { if (old) old.remove(); return; }
  if (!old) bar.append(h('div', { id: 'festive', class: 'festive', 'aria-hidden': 'true', html: FESTIVE }));
}
function festiveRow() {
  const el = h('input', { type: 'checkbox', class: 'switch' });
  el.checked = festiveOn();
  // This browser's own, like the theme: kept out of the settings' auto-save.
  el.addEventListener('change', (e) => {
    e.stopPropagation();
    try { localStorage.setItem('festive', el.checked ? '1' : '0'); } catch {}
    paintFestive();
  });
  return h('div', { class: 'festive-row' }, [switchRow(el, 'settings.festive'), h('small', { class: 'hint', text: tn('settings.festive.hint', { from: seasonDay('12-15'), to: seasonDay('01-10') }) })]);
}
paintFestive();
setInterval(paintFestive, 3600e3);

// seasonPlan is what the backend saves of a holiday.
const seasonPlan = (s, over = {}) => ({ id: s.id, mode: s.mode, from: s.from, to: s.to, amount: s.amount || 0, off: s.off || [], ...over });

Views.seasons = async (root) => {
  const myNav = _navSeq;
  root.append(pageHeader('nav.seasons', 'seasons.subtitle', [revealBtn({ kind: 'mission' }, { label: 'folders.mission' })]));
  let d;
  try { d = await api.get('/api/seasons'); } catch (e) {
    if (myNav !== _navSeq) return;
    root.append(h('div', { class: 'card' }, [h('p', { i18n: 'seasons.noMission' }), h('p', { class: 'hint', text: e.message })]));
    return;
  }
  if (myNav !== _navSeq) return;
  const note = h('p', { class: 'hint sn-how', i18n: 'seasons.how' });
  const host = h('div', { class: 'sn-list' });
  root.append(note, host);

  // The one that is on (or comes next) stands first and open.
  const order = (s) => (s.on || s.wanted ? 0 : s.ends ? 1 : s.begins ? 2 : 3);
  const list = d.seasons.slice().sort((a, b) => order(a) - order(b) || String(a.begins || '').localeCompare(String(b.begins || '')));
  const open = new Set(list.slice(0, 1).map(s => s.id));
  for (const s of list) if (s.mode) open.add(s.id);

  const cards = new Map();
  for (const s of list) {
    const el = h('section', { class: 'card sn-card', 'data-season': s.id });
    cards.set(s.id, el);
    host.append(el);
    draw(s);
  }

  async function save(s, over, quiet) {
    try {
      const was = s.on;
      if (s.ends) seasonHintSeen(s.id, s.ends);
      d = await api.post('/api/seasons', seasonPlan(s, over));
      for (const n of d.seasons) draw(n);
      await refreshStatus();
      const now = d.seasons.find(x => x.id === s.id);
      draw(now);
      if (quiet && was === now.on) { toast(t('msg.saved'), 'ok'); return; }
      const name = t('seasons.' + s.id);
      if (now.wanted && !now.live) toast(tn(d.running ? 'seasons.done.onLater' : 'seasons.done.on', { name }), 'ok');
      else if (was && !now.on) toast(tn(now.live ? 'seasons.done.offLater' : 'seasons.done.off', { name }), 'ok');
      else toast(t('msg.saved'), 'ok');
    } catch (e) { handleErr(e); draw(s); }
  }

  function state(s) {
    let cls = '', text = '';
    if (s.wanted && (s.live || (s.on && !d.running))) { cls = 'ok'; text = t('seasons.state.on'); }
    else if (s.wanted) { cls = 'info'; text = t('seasons.state.wait'); }
    else if (s.live) { cls = 'info'; text = t('seasons.state.leave'); }
    else if (s.mode === 'days' && s.begins) { cls = 'mute'; text = tn('seasons.state.begins', { date: seasonDate(s.begins) }); }
    if (s.wanted && s.mode === 'days' && s.ends) text += ' · ' + tn('seasons.state.until', { date: seasonDate(s.ends) });
    return text ? h('span', { class: 'badge ' + cls, text }) : null;
  }

  function count(p) {
    if (p.id === 'deer' || p.id === 'goats') return tn('seasons.n.herds', { n: p.count });
    if (p.id === 'spooky') return tn('seasons.n.zones', { n: p.count });
    if (p.event) return tn(p.once ? 'seasons.n.once' : 'seasons.n.places', { n: p.count, m: p.once });
    return tn('seasons.n.things', { n: p.count, k: p.kinds });
  }

  function partRow(s, p) {
    const off = (s.off || []).includes(p.id);
    const none = !!p.reason;
    const sw = h('input', { type: 'checkbox', class: 'switch', disabled: none, 'aria-label': t('seasons.p.' + p.id) });
    sw.checked = !off && !none;
    sw.onchange = () => save(s, { off: sw.checked ? (s.off || []).filter(x => x !== p.id) : [...(s.off || []), p.id] }, true);
    const extra = none ? t('seasons.why.' + p.reason) : p.instead ? t('seasons.instead') : p.picked ? t('seasons.picked') : '';
    // Places the panel picked are in the files only while the holiday is on.
    const canSee = p.event && p.id !== 'spooky' && !none && !off && (s.on || !(p.picked || p.instead));
    return h('div', { class: 'sn-part' + (none ? ' none' : off ? ' off' : '') }, [
      h('span', { class: 'sn-part-ico', html: svgIcon(SEASON_PART_ICON[p.id] || 'i-gift', 19) }),
      h('div', { class: 'sn-part-main' }, [
        h('b', { text: t('seasons.p.' + p.id) }),
        none ? null : h('span', { class: 'sn-part-n', text: count(p) }),
        extra ? h('span', { class: 'hint', text: extra }) : null,
        canSee ? h('button', { type: 'button', class: 'link-btn sn-see', onclick: () => { window._eventmapTarget = p.event; navigate('eventmap'); } },
          [h('span', { html: svgIcon('i-eventmap', 13) }), h('span', { i18n: 'seasons.seeMap' })]) : null,
      ]),
      sw,
    ]);
  }

  function draw(s) {
    const el = cards.get(s.id);
    const isOpen = open.has(s.id);
    el.classList.toggle('sn-on', !!s.on);
    el.classList.toggle('sn-open', isOpen);
    const modes = h('div', { class: 'seg sn-modes', role: 'group', 'aria-label': t('seasons.' + s.id) }, ['', 'on', 'days'].map(m =>
      h('button', { type: 'button', class: 'seg-btn' + ((s.mode || '') === m ? ' active' : ''), 'aria-pressed': String((s.mode || '') === m), i18n: 'seasons.mode.' + (m || 'off'),
        onclick: (e) => {
          if ((s.mode || '') === m) return;
          if (m) open.add(s.id);
          // Days the panel does not know: the admin names them first.
          if (m === 'days' && !(s.from && s.to)) { const t0 = d.today.slice(5); s = { ...s, mode: 'days', from: t0, to: t0, draft: true }; draw(s); return; }
          withBusy(e.currentTarget, () => save(s, { mode: m }));
        } })));
    const things = s.parts.some(p => p.kinds && !p.reason);
    const body = h('div', { class: 'sn-body' });
    if (isOpen) {
      if (s.mode === 'days') {
        let from = s.from, to = s.to;
        const saveBtn = s.draft ? h('button', { type: 'button', class: 'primary small', i18n: 'action.save', onclick: (e) => withBusy(e.currentTarget, () => save(s, { from, to })) }) : null;
        const set = () => { if (!s.draft) save(s, { from, to }, true); };
        const pick = (key, day, on) => h('span', { class: 'sn-range' }, [h('span', { i18n: key }), monthDayPicker(day, t(key), on)]);
        body.append(h('div', { class: 'sn-days' }, [
          pick('seasons.days.from', from, (v) => { from = v; set(); }), pick('seasons.days.to', to, (v) => { to = v; set(); }),
          saveBtn, h('span', { class: 'hint', i18n: 'seasons.days.hint' })]));
      }
      body.append(h('div', { class: 'sn-parts' }, s.parts.map(p => partRow(s, p))));
      if (things) {
        const pct = s.amount || 100;
        body.append(h('div', { class: 'sn-amount' }, [h('span', { i18n: 'seasons.amount' }),
          h('div', { class: 'seg', role: 'group', 'aria-label': t('seasons.amount') }, [[50, 'few'], [100, 'normal'], [200, 'many']].map(([v, k]) =>
            h('button', { type: 'button', class: 'seg-btn' + (pct === v ? ' active' : ''), 'aria-pressed': String(pct === v), i18n: 'seasons.amount.' + k,
              onclick: (e) => { if (pct !== v) withBusy(e.currentTarget, () => save(s, { amount: v }, true)); } })))]));
      }
    }
    const toggle = h('button', { type: 'button', class: 'icon-btn sn-toggle', 'aria-expanded': String(isOpen), title: t(isOpen ? 'seasons.less' : 'seasons.more'), 'aria-label': t(isOpen ? 'seasons.less' : 'seasons.more') + ': ' + t('seasons.' + s.id),
      html: svgIcon('i-chevron', 16), onclick: () => { if (open.has(s.id)) open.delete(s.id); else open.add(s.id); draw(s); el.querySelector('.sn-toggle').focus({ preventScroll: true }); } });
    el.replaceChildren(
      h('div', { class: 'sn-head' }, [
        h('span', { class: 'sn-art', html: seasonArt(s.id) }),
        h('div', { class: 'sn-title' }, [
          h('div', { class: 'sn-name' }, [h('h3', { text: t('seasons.' + s.id) }), state(s)]),
          h('p', { class: 'hint', text: t('seasons.' + s.id + '.sub') }),
          s.mode !== 'days' && s.from ? h('span', { class: 'sn-usual', text: seasonDay(s.from) + ' – ' + seasonDay(s.to) }) : null,
        ]),
        modes, toggle,
      ]),
      ...(isOpen ? [body] : []));
    applyI18n();
  }
  applyI18n();
};
