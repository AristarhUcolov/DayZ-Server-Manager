// Copyright (c) 2026 Aristarh Ucolov.
//
// Server messages: the mission's db/messages.xml — what DayZ itself tells
// players. Three plain cards (the welcome after joining, reminders on a
// timer, the restart countdown) and an advanced part: the schedule of one
// restart cycle, every message with all its settings, and the file itself.
// Backend: internal/web/messages.go. The countdown runs from the server's
// start; when it shuts the server down, the panel starts it again and counts
// that as a restart, not a crash (internal/app/messages.go).

// The kind of a message: what the page groups it by.
function msgKind(m) {
  if (m.deadline > 0) return 'countdown';
  if (m.onconnect) return 'join';
  if (m.repeat > 0) return 'repeat';
  return 'once';
}
const MSG_KINDS = ['join', 'repeat', 'countdown', 'once'];
const MSG_KIND_ICON = { join: 'i-login', repeat: 'i-repeat', countdown: 'i-power', once: 'i-clock' };

// msgDur shows minutes as "45 min", "4 h", "1 h 30 min".
function msgDur(min) {
  min = Math.max(0, Math.round(min));
  if (min < 60) return tn('msgs.min', { n: min });
  const hh = Math.floor(min / 60), mm = min % 60;
  return mm ? t('msgs.hmin').replace('{h}', hh).replace('{m}', mm) : tn('msgs.h', { n: hh });
}
// msgClock: minutes from the start as h:mm.
const msgClock = (min) => Math.floor(min / 60) + ':' + String(Math.round(min % 60)).padStart(2, '0');
const msgFirstLine = (s) => String(s || '').split('\n')[0].trim().slice(0, 70);

// The XML the server writes (types.MessagesDoc.Marshal), for the XML tab.
function msgToXML(list) {
  const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  // A comment as the file has it ("    <!-- … -->"), or one without its marks.
  // (No "--" inside and no "-" before the "-->", or XML cannot read it.)
  const com = (c, ind) => (String(c).includes('<!--') ? String(c).replace(/\r/g, '') : ind + '<!--' + String(c).replace(/-(?=-)/g, '- ').replace(/-$/, '- ') + '-->');
  const out = ['<?xml version="1.0" encoding="UTF-8" standalone="yes"?>', '<messages>'];
  for (const m of list) {
    for (const c of m.lead || []) out.push(com(c, '    '));
    out.push('    <message>');
    for (const c of m.inner || []) out.push(com(c, '        '));
    if (m.delay > 0) out.push('        <delay>' + m.delay + '</delay>');
    if (m.repeat > 0) out.push('        <repeat>' + m.repeat + '</repeat>');
    if (m.deadline > 0) out.push('        <deadline>' + m.deadline + '</deadline>');
    if (m.onconnect) out.push('        <onconnect>1</onconnect>');
    if (m.shutdown) out.push('        <shutdown>1</shutdown>');
    out.push('        <text>' + esc(String(m.text || '').trim()) + '</text>');
    out.push('    </message>');
  }
  out.push('</messages>');
  return out.join('\n');
}

// msgFromXML reads the XML tab back into messages — with the comments
// before each one (lead) and inside it (inner), so applying keeps them.
function msgFromXML(text) {
  const doc = new DOMParser().parseFromString(text, 'application/xml');
  const bad = doc.querySelector('parsererror');
  if (bad) throw new Error((bad.textContent || 'XML').trim().split('\n')[0]);
  const root = doc.documentElement;
  if (!root || root.nodeName.toLowerCase() !== 'messages') throw new Error('<messages>?');
  const out = [];
  let pending = [];
  for (const el of root.childNodes) {
    if (el.nodeType === 8) { pending.push('    <!--' + el.data + '-->'); continue; }
    if (el.nodeType !== 1 || el.nodeName.toLowerCase() !== 'message') continue;
    const m = { delay: 0, repeat: 0, deadline: 0, onconnect: false, shutdown: false, text: '' };
    if (pending.length) { m.lead = pending; pending = []; }
    const inner = [...el.childNodes].filter(n => n.nodeType === 8).map(n => '        <!--' + n.data + '-->');
    if (inner.length) m.inner = inner;
    for (const f of el.children) {
      const k = f.nodeName.toLowerCase(), v = (f.textContent || '').trim();
      if (k === 'text') m.text = v;
      else if (k === 'onconnect' || k === 'shutdown') m[k] = /^(1|true|yes)$/i.test(v);
      else if (k === 'delay' || k === 'repeat' || k === 'deadline') {
        const n = Number(v);
        if (v !== '' && (!Number.isFinite(n) || n < 0)) throw new Error('<' + f.nodeName + '>' + v + '</' + f.nodeName + '>');
        m[k] = Math.round(n || 0);
      }
    }
    out.push(m);
  }
  return out;
}

// The countdown that ends the server's run (the shortest that shuts it down).
function msgCycle(list) {
  const sd = list.filter(m => m.deadline > 0 && m.shutdown).map(m => m.deadline);
  return sd.length ? Math.min(...sd) : 0;
}
const msgPanelRestarts = (p) => !!p && ((p.every || 0) > 0 || (p.times || []).length > 0);
function msgPanelWhen(p) {
  const parts = [];
  if ((p.every || 0) > 0) parts.push(t('msgs.when.every').replace('{t}', msgDur(p.every / 60)));
  if ((p.times || []).length) parts.push(t('msgs.when.at').replace('{times}', p.times.join(', ')));
  return parts.join(' · ');
}

// msgChecks: what is wrong (err: cannot be saved) or worth a look (warn).
function msgChecks(list, panel) {
  const out = [];
  const add = (level, text) => out.push({ level, text });
  if (list.some(m => !String(m.text || '').trim())) add('err', t('msgs.check.empty'));
  if (list.some(m => m.deadline > 0 && !/#tmin/i.test(m.text || ''))) add('warn', t('msgs.check.tmin'));
  const sd = list.filter(m => m.deadline > 0 && m.shutdown);
  const cyc = msgCycle(list);
  if (sd.length > 1) add('warn', t('msgs.check.many').replace('{n}', sd.length).replace('{t}', msgDur(cyc)));
  if (cyc && cyc < 30) add('warn', t('msgs.check.short').replace('{t}', msgDur(cyc)));
  const spam = list.filter(m => m.repeat > 0 && m.repeat < 5);
  if (spam.length) add('warn', t('msgs.check.spam').replace('{n}', Math.min(...spam.map(m => m.repeat))));
  if (list.some(m => m.onconnect && !m.deadline && !(m.delay > 0))) add('warn', t('msgs.check.join0'));
  if (cyc && msgPanelRestarts(panel)) add('warn', t('msgs.check.panel'));
  return out;
}

// msgDurSel: usual durations in minutes and "Custom…" (a number field); fmt
// names an option, unitKey follows the number field. show() takes a value that
// was changed elsewhere, but not under the caret.
function msgDurSel({ get, options, set, label, fmt = msgDur, unitKey = 'msgs.minShort', disabled = false }) {
  const sel = h('select', { class: 'msg-sel', disabled, 'aria-label': label });
  for (const v of options) sel.append(h('option', { value: String(v), text: fmt(v) }));
  sel.append(h('option', { value: 'custom', text: t('msgs.custom') }));
  const num = h('input', { type: 'number', min: '0', step: '1', class: 'msg-num', disabled, 'aria-label': label });
  const unit = h('span', { class: 'msg-unit', text: t(unitKey) });
  const show = () => {
    const cur = get();
    if (document.activeElement === num) return;
    const std = options.includes(cur);
    if (!(sel.value === 'custom' && !num.hidden && std && String(cur) === num.value)) {
      sel.value = std ? String(cur) : 'custom';
      num.hidden = unit.hidden = std;
    }
    num.value = String(cur);
  };
  show();
  sel.onchange = () => {
    const custom = sel.value === 'custom';
    num.hidden = unit.hidden = !custom;
    if (custom) { num.focus(); return; }
    num.value = sel.value;
    set(Number(sel.value));
  };
  num.addEventListener('input', () => { if (num.value.trim() !== '') set(Math.max(0, Math.round(Number(num.value) || 0))); });
  return { el: h('span', { class: 'msg-dur' }, [sel, num, unit]), show };
}

Views.messages = async (root) => {
  const myNav = _navSeq;
  root.append(pageHeader('nav.messages', 'msgs.subtitle', [revealBtn({ kind: 'missionfile', path: 'db/messages.xml' })]));
  let d;
  try { d = await api.get('/api/messages'); }
  catch (e) { handleErr(e); return; }
  if (myNav !== _navSeq) return;
  const locked = editLocked();
  const panel = d.panel || {};
  const serverName = d.serverName || 'DayZ';
  let msgs = (d.messages || []).map(m => ({ ...m }));
  let saved = JSON.stringify(msgs);
  // The XML tab: text typed there and not applied (kept when the page
  // redraws; Save saves it), with the cards as they were when typing began;
  // and the text last applied, saved as typed while the cards still match it.
  let xmlDraft = null, draftFrom = '', xmlApplied = null, appliedAt = '';
  const isDirty = () => JSON.stringify(msgs) !== saved || xmlDraft != null;
  root._isDirty = isDirty;
  // A file that cannot be read opens in the XML tab, as it is.
  let advOpen = !!d.invalid, advTab = d.invalid ? 'xml' : 'list';
  const rawOrig = d.invalid ? (d.raw || '') : null;
  let rawFirst = rawOrig;

  // Two tabs: the panel's own messages (announce.js) — saved as they are
  // typed, in its config — and the mission's messages.xml.
  const ann = await panelAnnouncements(myNav);
  if (myNav !== _navSeq) return;
  root._teardown = () => { closeVarMenu(); ann.flush(); };

  const tabBar = h('div', { class: 'section-tabs btn-tabs msgs-tabs', role: 'tablist' });
  const fileTab = h('div', { class: 'msgs-file' });
  const host = h('div', { class: 'msgs-page' });
  const MSG_TABS = { panel: ['i-rcon', 'msgs.tabs.panel', ann.el], file: ['i-messages', 'msgs.tabs.file', fileTab] };
  let tab = State.msgsTab || localStorage.getItem('dzm-msgs-tab');
  State.msgsTab = '';
  // Where the messages are, when it was never chosen.
  if (!MSG_TABS[tab]) tab = msgs.length && !ann.total() ? 'file' : 'panel';
  if (d.invalid) tab = 'file';
  function showTab(id) {
    tab = id;
    tabBar.replaceChildren(...Object.entries(MSG_TABS).map(([k, [icon, key]]) => h('button', { type: 'button', role: 'tab', class: 'section-tab' + (k === id ? ' active' : ''),
      'aria-selected': String(k === id), onclick: () => { try { localStorage.setItem('dzm-msgs-tab', k); } catch { /* private window */ } showTab(k); } },
      [h('span', { class: 'section-tab-icon', html: svgIcon(icon, 15) }), h('span', { i18n: key })])));
    for (const [k, [, , el]] of Object.entries(MSG_TABS)) el.hidden = k !== id;
    applyI18n();
  }
  root.append(tabBar, ann.el, fileTab);
  fileTab.append(deliveryCard());
  if (State.serverStatus.running && !d.byPanel) fileTab.append(runningBanner());
  if (d.invalid) fileTab.append(h('div', { class: 'warning-bar err-bar', text: t('msgs.invalid').replace('{error}', d.invalid) }));
  else if (!d.exists) fileTab.append(h('p', { class: 'info-bar', i18n: 'msgs.noFile' }));
  showTab(tab);

  // Who shows messages.xml: DayZ, or the panel where the game stays silent.
  function deliveryCard() {
    const opt = (v, text) => h('option', { value: v, text });
    const sel = h('select', { class: 'msgs-by-sel', 'aria-label': t('msgs.by.title') }, [
      opt('', t('msgs.by.auto') + ' — ' + t(d.linux ? 'msgs.by.panelShort' : 'msgs.by.game')), opt('game', t('msgs.by.game')), opt('panel', t('msgs.by.panel'))]);
    sel.value = d.by || '';
    sel.onchange = async () => {
      try {
        const cfg = await api.post('/api/config', { messagesBy: sel.value });
        State.config = cfg;
        toast(t('msg.saved'), 'ok');
        refreshStatus();
      } catch (e) { handleErr(e); sel.value = d.by || ''; return; }
      if (isDirty()) { d.by = sel.value; return; } // the cards are being edited: they stay
      State.msgsTab = 'file';
      navigate('messages');
    };
    const link = h('a', { href: 'https://report.bistudio.com/issues/DZG-1382', target: '_blank', rel: 'noopener', text: 'DZG-1382' });
    const say = (key, cls) => {
      const [before, after] = t(key).split('{link}');
      return h('p', { class: cls || 'hint' }, after == null ? before : [before, link, after]);
    };
    const notes = [];
    if (d.byPanel) {
      notes.push(say(d.linux ? 'msgs.by.linux.hint' : 'msgs.by.panel.hint'));
      if (!d.linux) notes.push(say('msgs.by.twice', 'warning-bar'));
      if (!d.rcon) notes.push(say('settings.rconNeeded', 'warning-bar'));
    } else {
      notes.push(say('msgs.by.game.hint'));
      if (d.linux) notes.push(say('msgs.by.linuxGame', 'warning-bar'));
    }
    return h('div', { class: 'card msgs-by' }, [
      h('div', { class: 'msgs-by-row' }, [h('div', { class: 'msgs-by-text' }, [h('b', { i18n: 'msgs.by.title' }), notes[0]]), sel]),
      ...notes.slice(1),
    ]);
  }

  const saveBtn = h('button', { type: 'button', class: 'primary small', i18n: 'action.save', disabled: locked, onclick: (e) => withBusy(e.currentTarget, save) });
  const bar = h('div', { class: 'sticky-save', hidden: true }, [
    h('span', { i18n: 'msgs.unsaved' }), h('span', { class: 'grow' }),
    h('button', { type: 'button', class: 'secondary small', i18n: 'action.discard', onclick: () => {
      msgs = JSON.parse(saved); xmlDraft = xmlApplied = null; rawFirst = rawOrig; render();
    } }),
    saveBtn,
  ]);
  fileTab.append(host, bar);

  async function save() {
    // Typed in the XML tab and not applied: that text is saved — unless the
    // cards were changed too since; then the admin picks which.
    if (xmlDraft != null && JSON.stringify(msgs) !== draftFrom) {
      const pick = await choiceModal(t('msgs.xml.conflict'), [
        { value: 'xml', text: t('msgs.xml.saveXml'), cls: 'primary' },
        { value: 'cards', text: t('msgs.xml.saveCards') },
      ]);
      if (!pick) return;
      if (pick === 'cards') xmlDraft = null;
    }
    let body;
    if (xmlDraft != null) {
      let parsed;
      try { parsed = msgFromXML(xmlDraft); }
      catch (e) {
        toast(t('msgs.xml.bad').replace('{error}', e.message), 'error');
        advOpen = true; advTab = 'xml'; render();
        return;
      }
      const errs = msgChecks(parsed, panel).filter(c => c.level === 'err');
      if (errs.length) { toast(errs[0].text, 'error'); return; }
      body = { xml: xmlDraft };
    } else {
      const errs = msgChecks(msgs, panel).filter(c => c.level === 'err');
      if (errs.length) { toast(errs[0].text, 'error'); return; }
      // Applied from the XML tab and not changed since: saved as typed there,
      // every comment where it was put.
      body = xmlApplied != null && JSON.stringify(msgs) === appliedAt ? { xml: xmlApplied } : { messages: msgs };
    }
    try {
      const r = await api.post('/api/messages/save', body);
      msgs = (r.messages || msgs).map(m => ({ ...m }));
      saved = JSON.stringify(msgs);
      rawFirst = null; xmlDraft = xmlApplied = null;
      render();
      toast(t('msg.saved'), 'ok');
    } catch (err) { handleErr(err); }
  }
  root._save = () => (isDirty() ? save() : undefined);

  // Everything that follows the text and the numbers without rebuilding the
  // cards (a textarea keeps its caret).
  const liveHooks = [];
  function live() {
    for (const f of liveHooks) f();
    bar.hidden = !isDirty();
  }
  function render() {
    liveHooks.length = 0;
    host.replaceChildren(joinCard(), remindersCard(), countdownCard(), advancedCard());
    live();
    applyI18n();
  }

  // ---- shared pieces

  // msgText: the message's text with its length, the variables to insert and
  // what players will read.
  function msgText(m, opts = {}) {
    const ta = h('textarea', { class: 'msg-text', rows: String(opts.rows || 2), disabled: locked, 'aria-label': t('msgs.text') });
    ta.value = m.text || '';
    ta._msg = m;
    const count = h('span', { class: 'msg-count mono' });
    const prev = h('div', { class: 'msg-preview' });
    const upd = () => {
      count.textContent = tn('msgs.chars', { n: (m.text || '').length });
      // #name and #tmin are the game's; the panel puts its own values in too.
      const text = String(m.text || '').replace(/#name/gi, serverName).replace(/#tmin/gi, '5');
      if (d.byPanel && text.match(MSG_VAR)) { msgVarPreview(prev, text, msgKind(m) === 'join'); return; }
      prev.hidden = !/#(name|tmin)/i.test(m.text || '');
      prev.replaceChildren(h('span', { class: 'msg-preview-lbl', text: t('msgs.preview') }), h('span', { text: ' ' + text }));
    };
    ta.addEventListener('input', () => {
      m.text = ta.value;
      // The same message in the other part of the page follows.
      for (const o of host.querySelectorAll('textarea.msg-text')) if (o !== ta && o._msg === m) o.value = m.text;
      upd();
      if (opts.onText) opts.onText();
      live();
    });
    const vars = (opts.vars || ['name']).map(v => h('button', { type: 'button', class: 'msg-var', disabled: locked, title: t('msgs.var.' + v),
      onclick: () => {
        const s = ta.selectionStart ?? ta.value.length, e2 = ta.selectionEnd ?? s;
        ta.value = ta.value.slice(0, s) + '#' + v + ta.value.slice(e2);
        ta.focus();
        ta.selectionStart = ta.selectionEnd = s + v.length + 1;
        ta.dispatchEvent(new Event('input'));
      } }, [h('code', { text: '#' + v }), h('span', { class: 'msg-var-t', text: t('msgs.var.' + v) })]));
    if (d.byPanel) vars.push(varButton(ta, { player: msgKind(m) === 'join', disabled: locked }));
    upd();
    return { ta, count, prev, vars };
  }

  // durSel is msgDurSel following the cards.
  function durSel(get, options, set, label, fmt, unitKey) {
    const d = msgDurSel({ get, options, set, label, fmt, unitKey, disabled: locked });
    liveHooks.push(d.show);
    return d.el;
  }

  function stepCard(icon, titleKey, hintKey, kind, children) {
    return h('section', { class: 'card msg-card msg-' + kind }, [
      cardTitle(icon, titleKey),
      h('p', { class: 'hint msg-card-hint', i18n: hintKey }),
      ...children,
    ]);
  }
  const addBtn = (key, make) => h('button', { type: 'button', class: 'secondary small msg-add', disabled: locked,
    onclick: () => {
      msgs.push(make());
      render();
      const all = host.querySelectorAll('.msg-card textarea.msg-text');
      const last = [...all].find(x => x._msg === msgs[msgs.length - 1]);
      if (last) { last.focus(); last.select(); }
    } }, [h('span', { html: svgIcon('i-plus', 14) }), h('span', { i18n: key })]);
  const delBtn = (m) => h('button', { type: 'button', class: 'icon-btn msg-del', disabled: locked, title: t('action.delete'), 'aria-label': t('action.delete'),
    html: svgIcon('i-trash', 15), onclick: () => { msgs.splice(msgs.indexOf(m), 1); render(); } });

  function newOf(kind) {
    const base = { delay: 0, repeat: 0, deadline: 0, onconnect: false, shutdown: false, text: '' };
    if (kind === 'join') return { ...base, delay: 1, onconnect: true, text: t('msgs.join.default') };
    if (kind === 'repeat') return { ...base, repeat: 60, text: t('msgs.rem.default') };
    if (kind === 'countdown') return { ...base, deadline: 240, shutdown: true, text: t('msgs.cd.default') };
    return { ...base, delay: 5, text: t('msgs.once.default') };
  }
  // setKind turns a message into another kind; its text stays.
  function setKind(m, kind) {
    const n = newOf(kind);
    m.onconnect = n.onconnect;
    m.shutdown = n.shutdown;
    m.deadline = kind === 'countdown' ? (m.deadline || n.deadline) : 0;
    m.repeat = kind === 'repeat' ? (m.repeat || n.repeat) : 0;
    if (kind === 'join' && !m.delay) m.delay = 1;
  }

  // ---- 1. when players join
  function joinCard() {
    const items = msgs.filter(m => msgKind(m) === 'join').map(m => {
      const tx = msgText(m, { vars: ['name'] });
      return h('div', { class: 'msg-item kind-join' }, [
        tx.ta,
        h('div', { class: 'msg-item-foot' }, [
          h('span', { class: 'msg-lbl', i18n: 'msgs.shows' }),
          durSel(() => m.delay || 0, [0, 1, 2, 3, 5, 10], (v) => { m.delay = v; live(); }, t('msgs.f.delayJoin'),
            (v) => (v === 0 ? t('msgs.now') : t('msgs.afterJoinT').replace('{t}', msgDur(v))), 'msgs.minAfterJoin'),
          h('span', { class: 'grow' }), ...tx.vars, tx.count, delBtn(m),
        ]),
        tx.prev,
      ]);
    });
    return stepCard('i-login', 'msgs.join.title', 'msgs.join.hint', 'join', [...items, addBtn('msgs.join.add', () => newOf('join'))]);
  }

  // ---- 2. reminders
  function remindersCard() {
    const items = msgs.filter(m => msgKind(m) === 'repeat').map(m => {
      const tx = msgText(m, { vars: ['name'] });
      return h('div', { class: 'msg-item kind-repeat' }, [
        tx.ta,
        h('div', { class: 'msg-item-foot' }, [
          h('span', { class: 'msg-lbl', i18n: 'msgs.every' }),
          durSel(() => m.repeat || 60, [15, 30, 45, 60, 90, 120, 180, 240], (v) => { m.repeat = Math.max(1, v); live(); }, t('msgs.f.repeat')),
          h('span', { class: 'grow' }), ...tx.vars, tx.count, delBtn(m),
        ]),
        tx.prev,
      ]);
    });
    // serverDZ.cfg's motd[] is a second kind of repeating message: say where.
    const motd = h('p', { class: 'hint msg-motd' }, [
      h('span', { i18n: 'msgs.motd.note' }), ' ',
      h('button', { type: 'button', class: 'linkish', i18n: 'msgs.motd.open', onclick: async () => {
        await navigate('server');
        const el = document.querySelector('#srv-cfg [data-key="motd"]');
        if (el) { el.scrollIntoView({ block: 'center' }); el.focus({ preventScroll: true }); }
      } }),
    ]);
    return stepCard('i-repeat', 'msgs.rem.title', 'msgs.rem.hint', 'repeat', [...items, addBtn('msgs.rem.add', () => newOf('repeat')), motd]);
  }

  // ---- 3. the restart countdown
  function countdownCard() {
    const cd = msgs.find(m => m.deadline > 0 && m.shutdown);
    const sw = h('input', { type: 'checkbox', class: 'switch', disabled: locked });
    sw.checked = !!cd;
    sw.onchange = () => {
      if (sw.checked) msgs.push(newOf('countdown'));
      else msgs = msgs.filter(m => !(m.deadline > 0 && m.shutdown));
      render();
    };
    const body = [];
    if (cd) {
      const opts = [120, 180, 240, 360, 480, 720];
      const custom = h('input', { type: 'number', min: '0.5', step: '0.5', class: 'msg-num', disabled: locked, 'aria-label': t('msgs.cd.every') });
      custom.value = String(+(cd.deadline / 60).toFixed(2));
      const btns = opts.map(v => h('button', { type: 'button', class: 'msg-chip', disabled: locked, text: tn('msgs.h', { n: v / 60 }),
        onclick: () => { cd.deadline = v; custom.value = String(v / 60); mark(); live(); } }));
      const customChip = h('label', { class: 'msg-chip msg-chip-custom' }, [h('span', { i18n: 'msgs.customH' }), custom]);
      const mark = () => {
        btns.forEach((b, i) => { b.classList.toggle('on', cd.deadline === opts[i]); b.setAttribute('aria-pressed', String(cd.deadline === opts[i])); });
        customChip.classList.toggle('on', !opts.includes(cd.deadline));
      };
      custom.addEventListener('input', () => {
        const v = Math.round((Number(custom.value) || 0) * 60);
        if (v > 0) { cd.deadline = v; mark(); live(); }
      });
      mark();
      // Changed in the advanced list: the chips and the hours follow.
      liveHooks.push(() => { mark(); if (document.activeElement !== custom) custom.value = String(+(cd.deadline / 60).toFixed(2)); });
      const tx = msgText(cd, { vars: ['tmin', 'name'] });
      body.push(h('div', { class: 'msg-cd-box' }, [
        h('div', { class: 'msg-lbl-up', i18n: 'msgs.cd.every' }),
        h('div', { class: 'msg-chips', role: 'group', 'aria-label': t('msgs.cd.every') }, [...btns, customChip]),
        h('div', { class: 'msg-lbl-up', i18n: 'msgs.cd.text' }),
        tx.ta,
        h('div', { class: 'msg-item-foot' }, [...tx.vars, h('span', { class: 'grow' }), tx.count]),
        tx.prev,
        h('p', { class: 'hint', i18n: d.byPanel ? 'msgs.cd.byPanel' : 'msgs.cd.how' }),
      ]));
    }
    // The panel's own restarts: a countdown next to them starts over at
    // each of them.
    if (msgPanelRestarts(panel)) {
      if (cd) {
        body.push(h('div', { class: 'warning-bar msg-clash' }, [
          h('span', { class: 'grow', text: t(d.byPanel ? 'msgs.cd.panelSkips' : 'msgs.cd.panel').replace('{when}', msgPanelWhen(panel)) }),
          h('button', { type: 'button', class: 'secondary small', i18n: 'msgs.cd.panelOff', disabled: locked, onclick: () => { sw.checked = false; sw.onchange(); } }),
          h('button', { type: 'button', class: 'secondary small', i18n: 'msgs.cd.openPanel', onclick: () => navigate('settings/restarts') }),
        ]));
      } else {
        body.push(h('div', { class: 'info-bar msg-panel-note' }, [
          h('span', { class: 'grow', text: t('msgs.cd.panelOnly').replace('{when}', msgPanelWhen(panel)) }),
          h('button', { type: 'button', class: 'secondary small', i18n: 'msgs.cd.openPanel', onclick: () => navigate('settings/restarts') }),
        ]));
      }
    }
    return stepCard('i-power', 'msgs.cd.title', 'msgs.cd.hint', 'countdown', [
      h('label', { class: 'msg-switch-card' }, [sw, h('span', { class: 'msg-switch-txt' }, [h('b', { i18n: 'msgs.cd.enable' }), h('small', { class: 'hint', i18n: 'msgs.cd.enable.sub' })])]),
      ...body,
    ]);
  }

  // ---- 4. advanced: the numbers, the schedule, every message, the XML
  function advancedCard() {
    const det = h('details', { class: 'card msg-adv' });
    det.open = advOpen;
    det.addEventListener('toggle', () => { advOpen = det.open; });
    const sum = h('summary', { class: 'msg-adv-sum' }, [
      h('div', { class: 'msg-card-titles' }, [cardTitle('i-sliders', 'msgs.adv.title'), h('p', { class: 'hint', i18n: 'msgs.adv.hint' })]),
      h('span', { class: 'msg-adv-chev', 'aria-hidden': 'true', html: svgIcon('i-chevron', 16) }),
    ]);
    const tile = (key, val, tone) => h('div', { class: 'msg-tile' + (tone ? ' ' + tone : '') }, [h('div', { class: 'msg-tile-k', text: t(key) }), h('div', { class: 'msg-tile-v', text: val })]);
    const tiles = h('div', { class: 'msg-tiles' });
    const checksBox = h('div', { class: 'msg-checks' });
    const sched = h('div', { class: 'msg-sched' });
    liveHooks.push(() => {
      const checks = msgChecks(msgs, panel);
      const cyc = msgCycle(msgs);
      tiles.replaceChildren(
        tile('msgs.stat.total', String(msgs.length)),
        tile('msgs.stat.join', String(msgs.filter(m => msgKind(m) === 'join').length)),
        tile('msgs.stat.repeat', String(msgs.filter(m => msgKind(m) === 'repeat').length)),
        tile('msgs.stat.cycle', cyc ? msgDur(cyc) : '—', cyc ? 'accent' : ''),
        tile('msgs.stat.checks', checks.length ? tn('msgs.stat.issues', { n: checks.length }) : t('msgs.stat.ok'),
          checks.some(c => c.level === 'err') ? 'err' : checks.length ? 'warn' : 'ok'),
      );
      checksBox.replaceChildren(...checks.map(c => h('div', { class: 'msg-check ' + c.level, text: c.text })));
      checksBox.hidden = !checks.length;
      drawSchedule(sched);
    });
    const tabBar = h('div', { class: 'seg msg-tabs', role: 'tablist' });
    const tabHint = h('span', { class: 'hint msg-tab-hint' });
    const tabBody = h('div', { class: 'msg-tab-body' });
    const drawTabs = () => {
      tabBar.replaceChildren(...[['list', 'i-chat', 'msgs.tab.list'], ['xml', 'i-code', 'msgs.tab.xml']].map(([id, ic, key]) =>
        h('button', { type: 'button', class: 'seg-btn' + (advTab === id ? ' active' : ''), role: 'tab', 'aria-selected': String(advTab === id),
          onclick: () => { advTab = id; drawTabs(); } }, [h('span', { html: svgIcon(ic, 14) }), h('span', { text: t(key) })])));
      tabHint.textContent = t(advTab === 'xml' ? 'msgs.xml.hint' : 'msgs.list.hint');
      tabBody.replaceChildren(advTab === 'xml' ? xmlTab() : listTab());
    };
    drawTabs();
    det.append(sum, h('div', { class: 'msg-adv-body' }, [tiles, sched, checksBox, h('div', { class: 'msg-tabs-row' }, [tabBar, tabHint]), tabBody]));
    return det;
  }

  function drawSchedule(box) {
    const cyc = msgCycle(msgs);
    const span = cyc || ((panel.every || 0) > 0 ? Math.round(panel.every / 60) : 240);
    const head = h('div', { class: 'msg-sched-head' }, [
      h('div', {}, [h('b', { text: t('msgs.sched.title') }),
        h('p', { class: 'hint', text: cyc ? t('msgs.sched.cycle').replace('{t}', msgClock(cyc)) : t('msgs.sched.noCycle').replace('{t}', msgDur(span)) })]),
      cyc ? h('span', { class: 'badge err msg-cycle-badge' }, [h('span', { html: svgIcon('i-power', 12) }), h('span', { text: msgClock(cyc) })]) : null,
    ]);
    const joins = msgs.filter(m => msgKind(m) === 'join');
    const joinRow = joins.length ? h('div', { class: 'msg-sched-join' }, [
      h('span', { class: 'msg-sched-lbl' }, [h('span', { html: svgIcon('i-login', 14) }), h('span', { text: t('msgs.sched.onJoin') })]),
      ...joins.map(m => h('span', { class: 'msg-join-chip', title: m.text }, [h('b', { text: '+' + (m.delay > 0 ? msgDur(m.delay) : '0') }), h('span', { text: msgFirstLine(m.text) || '—' })])),
    ]) : null;
    const step = span <= 120 ? 30 : span <= 360 ? 60 : span <= 720 ? 120 : 240;
    const ticks = [];
    for (let x = 0; x <= span + 0.01; x += step) ticks.push(x);
    if (ticks[ticks.length - 1] < span) ticks.push(span);
    const pct = (x) => (Math.min(x, span) / span * 100) + '%';
    const track = (children) => h('div', { class: 'msg-track' }, [
      ...ticks.slice(1, -1).map(x => h('span', { class: 'msg-grid', style: { left: pct(x) } })), ...children]);
    const rows = [];
    for (const m of msgs) {
      const k = msgKind(m);
      if (k === 'join') continue;
      const dots = [];
      let right = '';
      if (k === 'repeat') {
        for (let x = m.delay || 0; x <= span && dots.length < 300; x += m.repeat) dots.push(x);
        right = dots.length + '×';
      } else if (k === 'once') {
        if ((m.delay || 0) <= span) dots.push(m.delay || 0);
        right = dots.length + '×';
      }
      const kids = dots.map(x => h('span', { class: 'msg-dot', style: { left: pct(x) }, title: msgClock(x) }));
      if (k === 'countdown') {
        const lead = Math.min(60, m.deadline);
        if (m.deadline <= span) {
          kids.push(h('span', { class: 'msg-cd-ramp', style: { left: pct(m.deadline - lead), width: (lead / span * 100) + '%' } }));
          kids.push(h('span', { class: 'msg-end' + (m.shutdown ? ' restart' : ''), style: { left: pct(m.deadline) }, title: msgClock(m.deadline) }));
        }
        right = t(m.shutdown ? 'msgs.sched.restart' : 'msgs.sched.end') + (m.deadline > span ? ' ' + msgClock(m.deadline) : '');
      }
      rows.push(h('div', { class: 'msg-row kind-' + k }, [h('span', { class: 'msg-row-lbl', text: msgFirstLine(m.text) || '—', title: m.text }), track(kids), h('span', { class: 'msg-row-n', text: right })]));
    }
    if ((panel.every || 0) > 0) {
      const ev = Math.max(1, Math.round(panel.every / 60));
      const marks = [];
      for (let x = ev; x <= span && marks.length < 50; x += ev) marks.push(h('span', { class: 'msg-end panel', style: { left: pct(x) }, title: msgClock(x) }));
      rows.push(h('div', { class: 'msg-row panel' }, [h('span', { class: 'msg-row-lbl', text: t('msgs.sched.panel') }), track(marks), h('span', { class: 'msg-row-n', text: marks.length + '×' })]));
    }
    const axis = h('div', { class: 'msg-axis' }, ticks.map(x => h('span', { class: 'msg-tick', style: { left: pct(x) }, text: msgClock(x) })));
    box.replaceChildren(head, ...(joinRow ? [joinRow] : []),
      rows.length ? h('div', { class: 'msg-timeline' }, [h('div', { class: 'msg-row axis' }, [h('span'), axis, h('span')]), ...rows])
        : h('p', { class: 'hint msg-sched-empty', text: t('msgs.sched.empty') }));
  }

  function listTab() {
    const wrap = h('div', { class: 'msg-groups' });
    for (const kind of MSG_KINDS) {
      const list = msgs.filter(m => msgKind(m) === kind);
      wrap.append(h('div', { class: 'msg-group kind-' + kind }, [
        h('div', { class: 'msg-group-head' }, [
          h('div', {}, [
            h('div', { class: 'msg-group-title' }, [h('b', { text: t('msgs.group.' + kind) }), h('span', { class: 'badge mute', text: String(list.length) })]),
            h('p', { class: 'hint', text: t('msgs.group.' + kind + '.hint') }),
          ]),
          h('button', { type: 'button', class: 'secondary small', disabled: locked, onclick: () => { msgs.push(newOf(kind)); render(); } },
            [h('span', { html: svgIcon('i-plus', 14) }), h('span', { text: t('msgs.add.' + kind) })]),
        ]),
        ...list.map(m => fullItem(m, list)),
      ]));
    }
    return wrap;
  }

  function fullItem(m, sameKind) {
    const kind = msgKind(m);
    const gi = sameKind.indexOf(m);
    const title = h('b', { class: 'msg-full-title', text: msgFirstLine(m.text) || t('msgs.untitled') });
    const tx = msgText(m, { vars: kind === 'countdown' ? ['tmin', 'name'] : ['name'], rows: 3,
      onText: () => { title.textContent = msgFirstLine(m.text) || t('msgs.untitled'); } });
    const kinds = h('div', { class: 'seg msg-kinds', role: 'group', 'aria-label': t('msgs.kindLbl') }, MSG_KINDS.map(k =>
      h('button', { type: 'button', class: 'seg-btn' + (k === kind ? ' active' : ''), disabled: locked, 'aria-pressed': String(k === kind),
        onclick: () => { if (k !== kind) { setKind(m, k); render(); } } }, [h('span', { html: svgIcon(MSG_KIND_ICON[k], 13) }), h('span', { text: t('msgs.kind.' + k) })])));
    const num = (key, f, min = 0) => {
      const inp = h('input', { type: 'number', min: String(min), step: '1', class: 'msg-num', disabled: locked, 'aria-label': t(key) });
      inp.value = String(m[f] || 0);
      inp.addEventListener('input', () => { m[f] = Math.max(min, Math.round(Number(inp.value) || 0)); live(); });
      // A number that makes it another kind (a reminder's repeat to 0) moves
      // it to that group once typed.
      inp.addEventListener('change', () => { if (msgKind(m) !== kind) render(); });
      liveHooks.push(() => { if (document.activeElement !== inp) inp.value = String(m[f] || 0); });
      return h('label', { class: 'msg-f' }, [h('span', { text: t(key) }), inp]);
    };
    const fields = [];
    if (kind === 'join') fields.push(num('msgs.f.delayJoin', 'delay'), num('msgs.f.repeatJoin', 'repeat'));
    if (kind === 'repeat') fields.push(num('msgs.f.delay', 'delay'), num('msgs.f.repeat', 'repeat', 1));
    if (kind === 'countdown') {
      const sd = h('input', { type: 'checkbox', class: 'switch', disabled: locked });
      sd.checked = !!m.shutdown;
      sd.onchange = () => { m.shutdown = sd.checked; render(); };
      fields.push(num('msgs.f.deadline', 'deadline', 1), h('label', { class: 'msg-f switch-row' }, [sd, h('span', { text: t('msgs.f.shutdown') })]));
    }
    if (kind === 'once') fields.push(num('msgs.f.delayOnce', 'delay'));
    const swap = (other) => { const a = msgs.indexOf(m), b = msgs.indexOf(other); msgs[a] = other; msgs[b] = m; render(); };
    const act = (icon, key, fn, off) => h('button', { type: 'button', class: 'icon-btn', disabled: locked || off, title: t(key), 'aria-label': t(key), html: svgIcon(icon, 15), onclick: fn });
    return h('div', { class: 'msg-full kind-' + kind }, [
      h('div', { class: 'msg-full-head' }, [
        h('span', { class: 'msg-kind-ico', 'aria-hidden': 'true', html: svgIcon(MSG_KIND_ICON[kind], 16) }),
        title, h('span', { class: 'grow' }),
        act('i-arrow-up', 'msgs.up', () => swap(sameKind[gi - 1]), gi <= 0),
        act('i-arrow-down', 'msgs.down', () => swap(sameKind[gi + 1]), gi >= sameKind.length - 1),
        act('i-copy', 'msgs.dup', () => { msgs.splice(msgs.indexOf(m) + 1, 0, { ...m }); render(); }),
        act('i-trash', 'action.delete', () => { msgs.splice(msgs.indexOf(m), 1); render(); }),
      ]),
      h('div', { class: 'msg-full-row' }, [h('span', { class: 'msg-lbl-up', text: t('msgs.kindLbl') }), kinds, h('span', { class: 'grow' }), ...fields]),
      tx.ta,
      h('div', { class: 'msg-item-foot' }, [h('small', { class: 'hint', text: t('msgs.group.' + kind + '.hint') }), h('span', { class: 'grow' }), ...tx.vars, tx.count]),
      tx.prev,
    ]);
  }

  function xmlTab() {
    const ta = h('textarea', { class: 'mono msg-xml', rows: '16', spellcheck: 'false', disabled: locked, 'aria-label': 'messages.xml' });
    const base = () => (rawFirst != null ? rawFirst : msgToXML(msgs));
    let shown = base();
    ta.value = xmlDraft != null ? xmlDraft : shown;
    const err = h('div', { class: 'warning-bar err-bar', hidden: true });
    const note = h('p', { class: 'info-bar msg-xml-pending', i18n: 'msgs.xml.pending', hidden: xmlDraft == null });
    ta.addEventListener('input', () => {
      if (xmlDraft == null) draftFrom = JSON.stringify(msgs);
      xmlDraft = ta.value === shown ? null : ta.value;
      note.hidden = xmlDraft == null;
      bar.hidden = !isDirty();
    });
    // Nothing typed here: the text follows the cards.
    liveHooks.push(() => {
      if (xmlDraft != null || document.activeElement === ta) return;
      shown = base();
      if (ta.value !== shown) ta.value = shown;
    });
    return h('div', { class: 'msg-xml-wrap' }, [note, ta, err,
      h('div', { class: 'row msg-xml-actions' }, [
        h('button', { type: 'button', class: 'secondary small', disabled: locked, onclick: () => {
          try {
            const text = ta.value;
            msgs = msgFromXML(text);
            xmlApplied = text;
            appliedAt = JSON.stringify(msgs);
            xmlDraft = null;
            rawFirst = null;
            advTab = 'list';
            render();
            toast(t('msgs.xml.applied'), 'ok');
          } catch (e) {
            err.hidden = false;
            err.textContent = t('msgs.xml.bad').replace('{error}', e.message);
          }
        } }, [h('span', { text: t('msgs.xml.apply') })]),
        h('button', { type: 'button', class: 'linkish', text: t('msgs.xml.reset'), onclick: () => {
          rawFirst = null; xmlDraft = null; shown = base(); ta.value = shown; err.hidden = true; note.hidden = true; bar.hidden = !isDirty();
        } }),
      ]),
    ]);
  }

  render();
};
