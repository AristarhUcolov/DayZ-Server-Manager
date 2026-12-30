// Copyright (c) 2026 Aristarh Ucolov.
//
// The panel's own messages to the players, sent over RCon: to a player who has
// joined, at set times, every few minutes — the first tab of Server messages.
// What a message can say about the server (the next restart, who is online)
// comes from variables; varButton offers them with their values of now.
// Backend: internal/web/announce.go, internal/server/announce.go.
'use strict';

// ------------------------------------------------------------- the variables

const msgVars = { list: [], at: 0 };
async function loadMsgVars(force) {
  if (!force && Date.now() - msgVars.at < 15000) return msgVars.list;
  try {
    const d = await api.get('/api/messages/vars');
    msgVars.list = d.vars || [];
    msgVars.at = Date.now();
  } catch { /* the menu shows them without values */ }
  return msgVars.list;
}

const MSG_VAR = /\{(player|server|map|online|max|restart|restartIn|wipe|wipeIn|time)\}/g;
// The name DayZ gives a player who has not chosen one.
const SAMPLE_PLAYER = 'Survivor';
const playerSample = (player) => (typeof player === 'string' ? player : SAMPLE_PLAYER);

// fillMsgVars: the text as players would read it now, and the variables that
// have no value. player: who it goes to — a name, or true for "any one player";
// a message to everyone has no player's name to put in.
function fillMsgVars(text, player) {
  const now = Object.fromEntries(msgVars.list.map(v => [v.name, v.value]));
  const missing = [];
  const out = String(text || '').replace(MSG_VAR, (m, k) => {
    const v = k === 'player' ? player && playerSample(player) : now[k];
    if (!v && !missing.includes(m)) missing.push(m);
    return v || m;
  });
  return { text: out, missing };
}

// msgVarPreview fills a line under a message: what players will read, or why
// the message is not sent now. The values are fetched when they are old, and
// the line is drawn again with them.
function msgVarPreview(box, text, player) {
  box._msg = String(text || '');
  const draw = () => {
    box.hidden = !box._msg.match(MSG_VAR);
    if (box.hidden) return;
    const r = msgVars.at ? fillMsgVars(box._msg, player) : { text: box._msg, missing: [] };
    if (r.missing.length) {
      box.replaceChildren(h('span', { class: 'warn-text', text: t('msgs.vars.skip').replace('{var}', r.missing.join(', ')) }));
      return;
    }
    box.replaceChildren(h('span', { class: 'msg-preview-lbl', text: t('msgs.preview') }), h('span', { text: ' ' + r.text }));
  };
  draw();
  if (!box.hidden && Date.now() - msgVars.at >= 15000) loadMsgVars().then(draw);
}

let _varMenu = null;
function closeVarMenu() {
  if (!_varMenu) return;
  const { menu, btn } = _varMenu;
  _varMenu = null;
  menu.remove();
  btn.setAttribute('aria-expanded', 'false');
}
document.addEventListener('click', (e) => { if (_varMenu && !_varMenu.menu.contains(e.target)) closeVarMenu(); });
// Before anyone else: Esc closes the menu, not the dialog under it.
document.addEventListener('keydown', (e) => {
  if (e.key !== 'Escape' || !_varMenu) return;
  e.stopPropagation();
  const { btn } = _varMenu;
  closeVarMenu();
  btn.focus();
}, true);
window.addEventListener('resize', closeVarMenu);

// varButton: "{ }" beside a text field; a value picked goes in at the caret.
// opts.player: the message goes to one player (their name, or true), whose
// name can be in it.
function varButton(input, opts = {}) {
  const btn = h('button', { type: 'button', class: 'var-btn', disabled: !!opts.disabled, title: t('msgs.vars.insert'), 'aria-label': t('msgs.vars.insert'),
    'aria-haspopup': 'menu', 'aria-expanded': 'false', text: '{ }' });
  const insert = (name) => {
    const v = '{' + name + '}';
    const s = input.selectionStart ?? input.value.length, e = input.selectionEnd ?? s;
    input.value = input.value.slice(0, s) + v + input.value.slice(e);
    closeVarMenu();
    input.focus();
    input.selectionStart = input.selectionEnd = s + v.length;
    input.dispatchEvent(new Event('input', { bubbles: true }));
  };
  btn.onclick = async (ev) => {
    ev.stopPropagation();
    if (_varMenu) { const same = _varMenu.btn === btn; closeVarMenu(); if (same) return; }
    const menu = h('div', { class: 'srv-menu var-menu', role: 'menu' });
    _varMenu = { menu, btn };
    btn.setAttribute('aria-expanded', 'true');
    const draw = () => {
      const now = Object.fromEntries(msgVars.list.map(v => [v.name, v.value]));
      const names = msgVars.list.length ? msgVars.list.map(v => v.name) : ['player', 'server', 'online'];
      menu.replaceChildren(
        h('div', { class: 'srv-menu-head', text: t('msgs.vars.insert') }),
        ...names.filter(n => n !== 'player' || opts.player).map(n => h('button', { type: 'button', class: 'srv-menu-item var-item', role: 'menuitem', onclick: () => insert(n) }, [
          h('code', { text: '{' + n + '}' }),
          h('span', { class: 'var-what', text: t('msgs.v.' + n) }),
          h('span', { class: 'var-now' + (n === 'player' || now[n] ? '' : ' none'), text: n === 'player' ? playerSample(opts.player) : now[n] || t('msgs.vars.noneShort') }),
        ])),
        h('p', { class: 'hint', text: t('msgs.vars.hint') }));
    };
    const place = () => {
      const r = btn.getBoundingClientRect();
      const below = window.innerHeight - r.bottom - 12, above = r.top - 12;
      const up = menu.offsetHeight > below && above > below;
      menu.style.maxHeight = Math.max(160, up ? above : below) + 'px';
      menu.style.top = (up ? Math.max(8, r.top - 6 - menu.offsetHeight) : r.bottom + 6) + 'px';
      menu.style.left = Math.max(10, Math.min(r.right - menu.offsetWidth, window.innerWidth - menu.offsetWidth - 10)) + 'px';
    };
    draw();
    document.body.append(menu);
    place();
    const first = menu.querySelector('.var-item');
    if (first) first.focus();
    await loadMsgVars(true);
    if (_varMenu && _varMenu.menu === menu) { draw(); place(); const f = menu.querySelector('.var-item'); if (f) f.focus(); }
  };
  return btn;
}

// ------------------------------------------------------------------- the tab

const ANN_KINDS = [
  { key: 'joinAnnouncements', icon: 'i-login', id: 'join', player: true, make: () => ({ enabled: true, delayMinutes: 1, message: t('msgs.ann.join.default') }) },
  { key: 'scheduledAnnouncements', icon: 'i-clock', id: 'times', make: () => ({ enabled: true, time: '20:00', message: '', days: [] }) },
  { key: 'intervalAnnouncements', icon: 'i-repeat', id: 'every', make: () => ({ enabled: true, intervalMinutes: 60, message: '' }) },
];

// panelAnnouncements builds the three cards. Every change is saved to the
// panel's config a moment later; the server's loops read it at once.
async function panelAnnouncements(myNav) {
  let c;
  try { [c] = await Promise.all([api.get('/api/config'), loadMsgVars(true)]); } catch { c = State.config || {}; }
  const lists = {};
  for (const k of ANN_KINDS) lists[k.key] = (c[k.key] || []).map(a => ({ ...a, message: a.message || '', enabled: !!a.enabled }));
  const total = () => ANN_KINDS.reduce((n, k) => n + lists[k.key].length, 0);

  let timer = 0;
  const dirty = new Set();
  const notes = {};
  const send = async () => {
    timer = 0;
    const keys = [...dirty];
    dirty.clear();
    const body = Object.fromEntries(keys.map(k => [k, lists[k]]));
    try {
      await api.post('/api/config', body);
      if (State.config) Object.assign(State.config, JSON.parse(JSON.stringify(body)));
      for (const k of keys) {
        notes[k].classList.add('show');
        clearTimeout(notes[k]._t);
        notes[k]._t = setTimeout(() => notes[k].classList.remove('show'), 1800);
      }
    } catch (e) { keys.forEach(k => dirty.add(k)); handleErr(e); }
  };
  const later = (key) => {
    dirty.add(key);
    clearTimeout(timer);
    timer = setTimeout(send, 700);
  };

  const noRCon = !(c.rconPassword || '').trim();
  const el = h('section', { class: 'msgs-ann msgs-page' }, [
    h('p', { class: 'hint msgs-ann-hint', i18n: 'msgs.ann.hint' }),
    noRCon ? h('div', { class: 'warning-bar bar-action' }, [h('span', { class: 'bar-text', i18n: 'settings.rconNeeded' }),
      h('button', { type: 'button', class: 'small', i18n: 'nav.rcon', onclick: () => navigate('rcon') })]) : null,
  ].filter(Boolean));

  for (const kind of ANN_KINDS) {
    const list = lists[kind.key];
    const rows = h('div', { class: 'ann-rows' });
    notes[kind.key] = h('span', { class: 'saved-note', role: 'status', i18n: 'msgs.ann.saved' });
    const draw = (focusLast) => {
      rows.replaceChildren(...list.map((a, i) => annRow(kind, a, () => later(kind.key), () => { list.splice(i, 1); draw(); later(kind.key); }, noRCon)));
      applyI18n();
      if (focusLast) { const inp = rows.lastElementChild && rows.lastElementChild.querySelector('.ann-text input'); if (inp) { inp.focus(); inp.select(); } }
    };
    el.append(h('div', { class: 'card ann-card kind-' + kind.id }, [
      h('div', { class: 'card-head' }, [cardTitle(kind.icon, 'msgs.ann.' + kind.id), notes[kind.key]]),
      h('p', { class: 'hint msg-card-hint', i18n: 'msgs.ann.' + kind.id + '.hint' }),
      kind.id === 'times' ? serverClockNote() : null,
      rows,
      h('button', { type: 'button', class: 'secondary small msg-add', onclick: () => { list.push(kind.make()); draw(true); later(kind.key); } },
        [h('span', { html: svgIcon('i-plus', 14) }), h('span', { i18n: kind.player ? 'msgs.join.add' : 'msgs.ann.add' })]),
    ]));
    draw();
  }

  // The previews follow the server (a restart that comes closer).
  const tick = setInterval(async () => {
    if (myNav !== _navSeq) { clearInterval(tick); return; }
    if (document.hidden || !el.isConnected || el.hidden) return;
    await loadMsgVars(true);
    el.querySelectorAll('.ann-row').forEach(r => r._preview && r._preview());
  }, 30000);

  return { el, total, flush: () => { clearInterval(tick); clearTimeout(timer); if (dirty.size) send(); } };
}

function annRow(kind, a, changed, remove, noRCon) {
  const on = h('input', { type: 'checkbox', class: 'switch', 'aria-label': t('sched.on') });
  on.checked = a.enabled;

  const when = h('div', { class: 'ann-when' });
  if (kind.id === 'join') {
    when.append(msgDurSel({ get: () => a.delayMinutes || 0, options: [0, 1, 2, 3, 5, 10, 15, 30], label: t('msgs.f.delayJoin'),
      set: (v) => { a.delayMinutes = Math.min(1440, v); changed(); },
      fmt: (v) => (v === 0 ? t('msgs.now') : t('msgs.afterJoinT').replace('{t}', msgDur(v))), unitKey: 'msgs.minAfterJoin' }).el);
  } else if (kind.id === 'every') {
    when.append(h('span', { class: 'msg-lbl', i18n: 'msgs.every' }),
      msgDurSel({ get: () => a.intervalMinutes || 60, options: [10, 15, 20, 30, 45, 60, 90, 120, 180, 240], label: t('msgs.f.repeat'),
        set: (v) => { a.intervalMinutes = Math.max(1, v); changed(); } }).el);
  } else {
    a.time = hhmm(a.time) || '12:00';
    const time = h('input', { type: 'time', value: a.time, 'aria-label': t('msgs.ann.times') });
    time.onchange = () => { if (time.value) { a.time = time.value; changed(); } else time.value = a.time; };
    when.append(time, weekdayPicker(a.days, (d) => { a.days = d; changed(); }));
  }

  const input = h('input', { type: 'text', value: a.message, maxlength: '400', 'aria-label': t('msgs.text'), placeholder: t('msgs.ann.ph') });
  const preview = h('div', { class: 'msg-preview ann-preview' });
  const show = () => msgVarPreview(preview, a.message, kind.player);
  input.oninput = () => { a.message = input.value; show(); changed(); };
  show();

  const now = kind.player ? null : h('button', { type: 'button', class: 'icon-btn ann-now', title: t('msgs.ann.sendNow'), 'aria-label': t('msgs.ann.sendNow'), html: svgIcon('i-messages', 15),
    disabled: noRCon || !State.serverStatus.running,
    onclick: (e) => withBusy(e.currentTarget, async () => {
      if (!a.message.trim()) { input.focus(); return; }
      try { await api.post('/api/rcon/say', { message: a.message }); toast(t('msg.sent'), 'ok'); } catch (err) { handleErr(err); }
    }) });
  const row = h('div', { class: 'ann-row' + (a.enabled ? '' : ' off') }, [
    on,
    h('div', { class: 'ann-main' }, [
      h('div', { class: 'ann-line' }, [when, h('div', { class: 'ann-text' }, [input, varButton(input, { player: kind.player })])]),
      preview,
    ]),
    h('div', { class: 'ann-acts' }, [now,
      h('button', { type: 'button', class: 'icon-btn', title: t('action.delete'), 'aria-label': t('action.delete'), html: svgIcon('i-trash', 15), onclick: remove })].filter(Boolean)),
  ]);
  on.onchange = () => { a.enabled = on.checked; row.classList.toggle('off', !on.checked); changed(); };
  row._preview = show;
  return row;
}
