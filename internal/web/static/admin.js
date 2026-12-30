// Copyright (c) 2026 Aristarh Ucolov.
//
// The Admin panel: the running game on one page — every player and vehicle on
// the map, their state, and what an admin does to them; time and weather; the
// commands typed in the game chat. The panel's server-side mod does the work
// in the game (internal/app/admin.go), players download nothing.
// "?solo=1" shows this page alone: a second monitor, a phone, or the Steam
// overlay's browser inside the game.

const ADM_WEATHER = [['clear', 'i-sun'], ['cloudy', 'i-cloud'], ['fog', 'i-fog'], ['rain', 'i-drop'], ['storm', 'i-bolt'], ['snow', 'i-snow'], ['auto', 'i-refresh']];
const ADM_CHAT = [
  ['/players', 'players'], ['/heal [@]', 'heal'], ['/god [@]', 'god'], ['/repair [@]', 'repair'], ['/back [@]', 'back'], ['/free [@]', 'free'],
  ['/tp @', 'tp'], ['/tp x z', 'tpxz'], ['/bring @', 'bring'], ['/freeze @', 'freeze'], ['/strip @', 'strip'], ['/kill @', 'kill'],
  ['/give class [n] [@]', 'give'], ['/kit #', 'kit'], ['/car class', 'car'], ['/fix', 'fix'], ['/fuel', 'fuel'], ['/flip', 'flip'],
  ['/time 14:30', 'time'], ['/weather clear', 'weather'], ['/say …', 'say'],
];

const admSolo = () => new URLSearchParams(location.search).get('solo') === '1';
if (admSolo()) document.documentElement.classList.add('ap-solo');

Views.admin = async (root) => {
  const myNav = _navSeq;
  const soloBtn = h('button', { type: 'button', class: 'secondary small', title: t('adm.solo.hint'), onclick: () =>
    window.open('/?solo=1#admin', 'dzm-admin', 'width=1320,height=880') }, [h('span', { html: svgIcon('i-external', 14) }), h('span', { i18n: 'adm.solo' })]);
  root.append(pageHeader('nav.admin', 'adm.subtitle', admSolo() ? [] : [soloBtn]));
  let d;
  try { d = await api.get('/api/admin'); }
  catch (e) { handleErr(e); return; }
  if (myNav !== _navSeq) return;

  let live = null, linked = d.linked, running = d.running;
  let tab = 'players', focus = '', picked = new Set(), carKey = '', q = '';
  try { tab = sessionStorage.getItem('adm-tab') || tab; } catch {}
  const players = () => (live && live.players) || [];
  const cars = () => (live && live.cars) || [];
  const byId = (id) => players().find(p => p.id === id);
  const carId = (c) => c.lo + ':' + c.hi;
  // The names of things come when the catalogue has been read (seconds, the
  // first time); until then the class names do.
  let cat = _loCatalog || { items: [], vehicles: [], byClass: new Map() };
  loCatalog().then(c => { cat = c; if (myNav === _navSeq) refresh(); });
  const nameOf = (cls) => loItemInfo(cat, cls).n;

  // ---- commands
  const code = (r) => {
    const k = 'adm.code.' + (r.code || 'failed');
    const s = t(k);
    return s === k ? t('adm.code.failed') : s;
  };
  // send gives a command and says what came of it. uids: the players it is for.
  async function send(op, args = {}, uids = [], okText) {
    const names = {};
    for (const id of uids) { const p = byId(id); if (p) names[id] = p.name; }
    let r;
    try { r = await api.post('/api/admin/cmd', { op, uids, names, ...args }); }
    catch (e) { handleErr(e); return false; }
    const bad = r.replies.filter(x => !x.ok);
    if (bad.length) {
      const who = bad.map(x => names[x.uid]).filter(Boolean).slice(0, 4).join(', ');
      toast((who ? who + ': ' : '') + code(bad[0]) + (bad[0].detail && bad[0].code !== 'dead' ? ' (' + bad[0].detail + ')' : ''), 'error');
    }
    const good = r.replies.filter(x => x.ok);
    if (good.length) {
      let text = okText || t('adm.op.' + op) + ' — ' + t('adm.done');
      const fell = op === 'give' && good.reduce((n, x) => n + Number((x.detail || '').split('/')[1] || 0), 0);
      if (fell) text = t('adm.give.fell');
      if (op === 'clear') text = tn('adm.cleared', { n: Number(good[0].detail || 0) });
      toast(text, 'ok');
    }
    setTimeout(refresh, 600);
    return good.length > 0;
  }
  const act = (op, args, uids, okText) => (e) => withBusy(e.currentTarget, () => send(op, args, uids(), okText));
  const btn = (icon, key, onclick, cls = 'secondary') => h('button', { type: 'button', class: cls + ' small ap-btn', onclick },
    [h('span', { html: svgIcon(icon, 14) }), h('span', { i18n: key })]);

  // ---- the state of the link
  const stateHost = h('div');
  function renderState() {
    const on = d.admin.enabled;
    let key = '';
    if (!on) key = 'off'; else if (!running) key = 'stopped'; else if (!linked) key = 'restart';
    if (stateHost.dataset.k === key) return;
    stateHost.dataset.k = key;
    stateHost.replaceChildren();
    main.hidden = !on;
    if (key === 'off') {
      stateHost.append(h('section', { class: 'card ap-intro' }, [
        h('div', { class: 'ap-intro-art', 'aria-hidden': 'true', html: typeof artScene === 'function' ? artScene('radio') : '' }),
        h('div', {}, [
          h('h2', { i18n: 'adm.intro.title' }), h('p', { i18n: 'adm.intro.text' }),
          h('ul', { class: 'ap-intro-list' }, ['players', 'world', 'chat', 'nodl'].map(k => h('li', {}, [h('span', { html: svgIcon('i-validator', 15) }), h('span', { i18n: 'adm.intro.' + k })]))),
          h('div', { class: 'actions' }, [h('button', { type: 'button', class: 'primary', i18n: 'adm.enable', onclick: (e) => withBusy(e.currentTarget, async () => {
            if (await save({ ...d.admin, enabled: true })) { renderState(); renderTab(); }
          }) })]),
        ]),
      ]));
    } else if (key === 'stopped') {
      stateHost.append(h('section', { class: 'card' }, emptyBox('i-server', 'adm.stopped.title', 'adm.stopped.hint', [startServerBtn(refresh)])));
    } else if (key === 'restart') {
      const c = restartChoices(refresh);
      stateHost.append(h('section', { class: 'card ap-need' }, [cardTitle('i-refresh', 'adm.restart.title'), h('p', { i18n: 'adm.restart.hint' }), c.note, h('div', { class: 'actions' }, c.buttons)]));
    }
    applyI18n();
  }
  async function save(ad) {
    try {
      const r = await api.post('/api/admin/save', ad);
      d.admin = r.admin;
      toast(t(r.restart ? 'adm.saved.restart' : 'msg.saved'), r.restart ? 'warn' : 'ok');
      return true;
    } catch (e) { handleErr(e); return false; }
  }

  // ---- the strip
  const strip = h('div', { class: 'ap-strip', role: 'status' });
  const stat = (icon, val, key) => h('div', { class: 'ap-stat' }, [h('span', { class: 'ap-stat-ico', html: svgIcon(icon, 16) }), h('b', { text: val }), h('span', { i18n: key })]);
  function renderStrip() {
    strip.hidden = !live;
    if (!live) return;
    const sky = skyOf(live);
    const two = (n) => String(n).padStart(2, '0');
    strip.replaceChildren(
      h('div', { class: 'ap-stat ap-linked' }, [h('span', { class: 'ap-pulse' }), h('b', { i18n: 'adm.linked' })]),
      stat('i-players', String(players().length), 'adm.strip.players'), stat('i-vehicles', String(cars().length), 'adm.strip.cars'),
      stat('i-clock', two(live.hour) + ':' + two(live.minute), 'adm.strip.time'), stat(sky[0], t('adm.weather.' + sky[1]), 'adm.strip.weather'),
      stat('i-health', live.fps ? String(live.fps) : '—', 'adm.strip.fps'));
    applyI18n();
  }

  // ---- the map
  const readout = h('div', { class: 'map-readout' });
  const mapWrap = h('div', { class: 'map-wrap' });
  let gm = null, aim = null; // aim: {text, go(x, z)} — the next click on the map
  const aimBar = h('div', { class: 'ap-aim', hidden: true });
  function setAim(a) {
    aim = a;
    aimBar.hidden = !a;
    mapWrap.classList.toggle('aiming', !!a);
    if (!a) return;
    aimBar.replaceChildren(h('span', { html: svgIcon('i-pin', 15) }), h('span', { text: a.text }), h('button', { type: 'button', class: 'secondary small', i18n: 'action.cancel', onclick: () => setAim(null) }));
    applyI18n();
    mapWrap.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
  }
  function buildMap() {
    gm = buildGameMap(d.map, { panLeft: true, onImageChange: () => navigate('admin') });
    gm.onView = plot;
    mapCoordReadout(gm, readout);
    gm.svg.addEventListener('click', (e) => {
      if (e.target.closest('.ap-g')) return;
      const [x, z] = clientToWorld(gm, e);
      if (x < 0 || z < 0 || x > gm.size || z > gm.size || !linked) return;
      if (aim) { const a = aim; setAim(null); a.go(Math.round(x), Math.round(z)); return; }
      openPlace(Math.round(x), Math.round(z));
    });
    mapWrap.replaceChildren(gm.svg, gm.controls);
  }
  function plot() {
    if (!gm) return;
    gm.layer.replaceChildren();
    const s = gm.px(1);
    const put = (o, cls) => { const [x, y] = gm.w2s(o.x, o.z); return svgEl('g', { class: 'ap-g ' + cls, transform: `translate(${x} ${y}) scale(${s})` }, gm.layer); };
    for (const c of cars()) {
      const g = put(c, 'car' + (carId(c) === carKey ? ' sel' : '') + (c.crew ? ' used' : ''));
      svgEl('rect', { x: -4, y: -6.5, width: 8, height: 13, rx: 2.5, transform: `rotate(${c.dir})` }, g);
      svgEl('title', {}, g).textContent = nameOf(c.type);
      g.addEventListener('click', () => { carKey = carId(c); setTab('cars'); });
    }
    // Of names that would lie over one another the first stays, the chosen
    // player's before the rest.
    const names = [];
    for (const p of players().slice().sort((a, b) => (b.id === focus) - (a.id === focus))) {
      const g = put(p, 'pl' + (p.id === focus ? ' sel' : '') + (!p.alive ? ' dead' : p.unc ? ' unc' : '') + (p.admin ? ' adm' : ''));
      svgEl('path', { d: 'M0 -11 L4.5 -4 L-4.5 -4 Z', transform: `rotate(${p.dir})` }, g);
      svgEl('circle', { r: 5.5 }, g);
      const [nx, ny] = gm.w2s(p.x, p.z), w = (p.name.length * 6.8 + 10) * s;
      if (!names.some(o => nx < o[0] + o[2] && o[0] < nx + w && Math.abs(ny - o[1]) < 13 * s)) {
        names.push([nx, ny, w]);
        svgEl('text', { x: 9, y: 4 }, g).textContent = p.name;
      }
      svgEl('title', {}, g).textContent = p.name;
      g.addEventListener('click', () => {
        if (aim && aim.player) { const a = aim; setAim(null); a.player(p); return; }
        focus = p.id; setTab('players');
      });
    }
  }

  // openPlace: what can be done at a point of the map.
  function openPlace(x, z) {
    const m = openModal({ title: fmtXZ(x, z), cls: 'ap-place' });
    const go = (fn) => () => { m.close(); fn(); };
    const who = picked.size ? [...picked].filter(byId) : focus && byId(focus) ? [focus] : [];
    const at = { x, z };
    m.body.append(h('div', { class: 'ap-place-grid' }, [
      who.length ? btn('i-pin', 'adm.place.tp', go(() => send('tp', at, who))) : null,
      btn('i-c-box', 'adm.place.item', go(() => pickItem((it, n) => send('spawn', { ...at, s: it, n, a: n > 1 ? 1.5 : 0 }), true))),
      btn('i-vehicles', 'adm.place.car', go(() => pickCar((c) => send('vehicle', { ...at, s: c })))),
      btn('i-skull', 'adm.place.infected', go(() => spawnInfected(at))),
      btn('i-trash', 'adm.place.clearInf', go(() => clearAt('infected', at))),
      btn('i-trash', 'adm.place.clearAni', go(() => clearAt('animals', at))),
      btn('i-trash', 'adm.place.clearBod', go(() => clearAt('bodies', at))),
    ].filter(Boolean)));
    if (who.length) m.body.append(h('p', { class: 'hint', text: t('adm.place.who').replace('{names}', who.map(id => byId(id).name).slice(0, 6).join(', ')) }));
    applyI18n();
  }
  const numRow = (key, val, min, max) => { const i = h('input', { type: 'number', min: String(min), max: String(max), value: String(val), class: 'arena-num' }); return [field(key, i), () => Math.min(max, Math.max(min, Number(i.value) || min))]; };
  function clearAt(kind, at) {
    const m = openModal({ title: t('adm.clear.' + kind) });
    const [row, val] = numRow('adm.radius', 100, 1, 500);
    m.body.append(row, h('div', { class: 'actions' }, [h('button', { type: 'button', class: 'danger', i18n: 'adm.clear.go', onclick: (e) => withBusy(e.currentTarget, async () => { await send('clear', { ...at, s: kind, a: val() }); m.close(); }) })]));
    applyI18n();
  }
  function spawnInfected(at) {
    const m = openModal({ title: t('adm.place.infected') });
    const kinds = [['ZmbM_CitizenASkinny_Blue', 'civil'], ['ZmbM_PatrolNormal_Autumn', 'army'], ['ZmbM_PolicemanFat', 'police'], ['ZmbM_NBC_Yellow', 'nbc'], ['Animal_CanisLupus_Grey', 'wolf'], ['Animal_UrsusArctos', 'bear']];
    let cls = kinds[0][0];
    const seg = h('div', { class: 'ap-kinds', role: 'radiogroup' }, kinds.map(([c, k]) => {
      const r = h('input', { type: 'radio', name: 'ap-kind', value: c }); r.checked = c === cls; r.onchange = () => { cls = c; };
      return h('label', { class: 'ap-kind' }, [r, h('span', { i18n: 'adm.kind.' + k })]);
    }));
    const [nRow, n] = numRow('adm.count', 5, 1, 50), [rRow, rad] = numRow('adm.radius', 15, 1, 200);
    m.body.append(seg, h('div', { class: 'cfg-grid' }, [nRow, rRow]), h('div', { class: 'actions' }, [h('button', { type: 'button', class: 'primary', i18n: 'adm.create', onclick: (e) => withBusy(e.currentTarget, async () => { await send('spawn', { ...at, s: cls, n: n(), a: rad() }); m.close(); }) })]));
    applyI18n();
  }

  // ---- pickers
  // pickItem: the catalogue, then how many and in what condition.
  function pickItem(done, ground) {
    loPick({ title: t(ground ? 'adm.place.item' : 'adm.op.give'), single: true, onAdd: (it) => {
      const m = openModal({ title: it.n });
      const [nRow, n] = numRow('adm.count', 1, 1, 100);
      const cond = h('select', {}, [['1', 'pristine'], ['0.6', 'worn'], ['0.4', 'damaged'], ['0.15', 'badly']].map(([v, k]) => h('option', { value: v, text: t('adm.cond.' + k) })));
      const full = h('input', { type: 'checkbox', class: 'switch' }); full.checked = true;
      const into = h('select', {}, [['', 'inv'], ['hands', 'hands'], ['ground', 'ground']].map(([v, k]) => h('option', { value: v, text: t('adm.into.' + k) })));
      const rows = [nRow];
      if (!ground) rows.push(field('adm.into', into), field('adm.cond', cond));
      m.body.append(h('code', { class: 'hint', text: it.c }), h('div', { class: 'cfg-grid' }, rows));
      if (!ground && it.q) m.body.append(h('label', { class: 'switch-row' }, [full, h('span', { i18n: 'adm.full' })]));
      m.body.append(h('div', { class: 'actions' }, [h('button', { type: 'button', class: 'primary', i18n: ground ? 'adm.create' : 'adm.op.give', onclick: (e) => withBusy(e.currentTarget, async () => {
        if (await done(it.c, n(), { s2: into.value, a: Number(cond.value), b: it.q && full.checked ? 1 : -1 })) m.close();
      }) })]));
      applyI18n();
    } });
  }
  const pickCar = async (done) => { cat = await loCatalog(); loPick({ title: t('adm.place.car'), single: true, onAdd: (it) => done(it.c),
    only: cat.vehicles.map(v => ({ c: v.c, n: v.n, k: v.k, m: v.m })) }); };
  function pickPlayer(title, not, done) {
    const m = openModal({ title });
    m.body.append(h('div', { class: 'ap-pick' }, players().filter(p => !not.includes(p.id)).map(p => h('button', { type: 'button', class: 'ap-pick-row', onclick: () => { m.close(); done(p); } }, [h('b', { text: p.name }), h('span', { class: 'hint', text: fmtXZ(p.x, p.z) })]))));
    if (!m.body.querySelector('button')) m.body.append(h('p', { class: 'hint', i18n: 'adm.nobody' }));
    applyI18n();
  }
  function pickKit(uids) {
    const m = openModal({ title: t('adm.op.kit') });
    const strip2 = h('input', { type: 'checkbox', class: 'switch' }); strip2.checked = true;
    m.body.append(h('label', { class: 'switch-row' }, [strip2, h('span', { i18n: 'adm.kit.strip' })]));
    if (!d.kits.length) m.body.append(h('p', { class: 'hint', i18n: 'adm.kit.none' }), h('div', { class: 'actions' }, [h('button', { type: 'button', class: 'secondary', i18n: 'nav.loadout', onclick: () => { m.close(); navigate('loadout'); } })]));
    m.body.append(h('div', { class: 'ap-pick' }, d.kits.map(k => h('button', { type: 'button', class: 'ap-pick-row', onclick: (e) => withBusy(e.currentTarget, async () => { if (await send('kit', { s: k.file, n: strip2.checked ? 1 : 0 }, uids)) m.close(); }) }, [h('b', { text: k.name }), h('span', { class: 'hint', text: k.file })]))));
    applyI18n();
  }
  function writeTo(uids) {
    const m = openModal({ title: t(uids.length ? 'adm.op.msg' : 'adm.msg.all') });
    const text = h('textarea', { rows: '3', maxlength: '300', 'aria-label': t('adm.msg.text'), placeholder: t('adm.msg.text') });
    const [sRow, secs] = numRow('adm.msg.secs', 10, 3, 60);
    m.body.append(text, sRow, h('div', { class: 'actions' }, [h('button', { type: 'button', class: 'primary', i18n: 'adm.msg.send', onclick: (e) => withBusy(e.currentTarget, async () => {
      if (text.value.trim() && await send('msg', { s: text.value.trim().replace(/\s+/g, ' '), n: secs() }, uids)) m.close();
    }) })]));
    applyI18n(); setTimeout(() => text.focus(), 0);
  }
  const sure = async (key, uids, fn) => { if (await confirmModal(t(key).replace('{names}', uids.map(id => (byId(id) || {}).name || '').slice(0, 5).join(', ')), { danger: true })) return fn(); };

  // ---- the tabs
  const side = h('section', { class: 'card ap-side' });
  const tabs = h('div', { class: 'seg ap-tabs', role: 'tablist' });
  const pane = h('div', { class: 'ap-pane' });
  const TABS = [['players', 'i-players'], ['cars', 'i-vehicles'], ['world', 'i-weather'], ['chat', 'i-chat'], ['log', 'i-history']];
  function setTab(k) { tab = k; try { sessionStorage.setItem('adm-tab', k); } catch {} renderTab(); plot(); }
  function renderTabs() {
    tabs.replaceChildren(...TABS.map(([k, ic]) => h('button', { type: 'button', class: 'seg-btn' + (k === tab ? ' active' : ''), role: 'tab', 'aria-selected': String(k === tab), onclick: () => setTab(k) }, [h('span', { html: svgIcon(ic, 14) }), h('span', { i18n: 'adm.tab.' + k })])));
  }
  function renderTab() {
    renderTabs();
    ({ players: tabPlayers, cars: tabCars, world: tabWorld, chat: tabChat, log: tabLog })[tab]();
    applyI18n();
  }
  const bar = (icon, val, key, cls) => h('div', { class: 'ap-bar ' + cls, title: t(key) + ': ' + Math.round(val * 100) + '%' }, [h('span', { html: svgIcon(icon, 13) }), h('span', { class: 'ap-bar-t' }, h('i', { style: { width: Math.round(Math.max(0, Math.min(1, val)) * 100) + '%' } })), h('small', { text: Math.round(val * 100) })]);
  const flags = (p) => [!p.alive && 'dead', p.alive && p.unc && 'unc', p.bleed > 0 && 'bleed', p.legs && 'legs', p.tied && 'tied', p.god && 'god', p.frozen && 'frozen', p.admin && 'admin'].filter(Boolean).map(f => h('span', { class: 'ap-flag f-' + f, i18n: 'adm.flag.' + f }));

  function tabPlayers() {
    if (focus && byId(focus)) return playerCard(byId(focus));
    focus = '';
    for (const id of picked) if (!byId(id)) picked.delete(id);
    const search = h('input', { type: 'search', value: q, placeholder: t('adm.search'), 'aria-label': t('adm.search') });
    const list = h('div', { class: 'ap-list' });
    const mass = h('div', { class: 'ap-mass' });
    const draw = () => {
      const rows = players().filter(p => p.name.toLowerCase().includes(q.toLowerCase())).sort((a, b) => a.name.localeCompare(b.name));
      list.replaceChildren(...rows.map(p => {
        const cb = h('input', { type: 'checkbox', 'aria-label': p.name }); cb.checked = picked.has(p.id);
        cb.onchange = () => { if (cb.checked) picked.add(p.id); else picked.delete(p.id); drawMass(); applyI18n(); };
        return h('div', { class: 'ap-row' }, [cb, h('button', { type: 'button', class: 'ap-row-main', 'data-id': p.id, onclick: () => { focus = p.id; if (gm) gm.focus(p.x, p.z, gm.S / 6); renderTab(); plot(); } }, [
          h('span', { class: 'ap-row-name' }, [h('b', { text: p.name }), ...flags(p)]),
          h('span', { class: 'ap-row-bars' }, [bar('i-health', p.hp, 'adm.stat.health', 'hp'), bar('i-drop', p.blood, 'adm.stat.blood', 'blood')]),
        ])]);
      }));
      if (!rows.length) list.append(h('p', { class: 'hint', i18n: 'adm.nobody' }));
    };
    const drawMass = () => {
      const ids = () => [...picked];
      const all = players().length && players().every(p => picked.has(p.id));
      mass.replaceChildren(h('button', { type: 'button', class: 'link-btn', text: t(all ? 'adm.pick.none' : 'adm.pick.all'), onclick: () => { picked = new Set(all ? [] : players().map(p => p.id)); renderTab(); } }));
      if (!picked.size) { mass.append(h('span', { class: 'grow' }), btn('i-chat', 'adm.msg.all', () => writeTo([]))); return; }
      mass.append(h('span', { class: 'hint', text: tn('adm.pickedN', { n: picked.size }) }), h('span', { class: 'grow' }),
        btn('i-c-med', 'adm.op.heal', act('heal', {}, ids)), btn('i-c-box', 'adm.op.give', () => pickItem((s, n, o) => send('give', { s, n, ...o }, ids()))),
        btn('i-loadout', 'adm.op.kit', () => pickKit(ids())), btn('i-pin', 'adm.op.tp', () => setAim({ text: t('adm.aim.tp'), go: (x, z) => send('tp', { x, z }, ids()), player: (p) => send('tpto', { uid2: p.id }, ids().filter(i => i !== p.id)) })),
        btn('i-chat', 'adm.op.msg', () => writeTo(ids())));
    };
    search.oninput = () => { q = search.value; draw(); applyI18n(); };
    pane.replaceChildren(search, mass, list);
    drawMass(); draw();
  }

  function playerCard(p) {
    const id = [p.id], ids = () => id;
    const me = players().filter(x => x.admin && x.id !== p.id);
    const set = (what, val) => {
      const r = h('input', { type: 'range', min: '0', max: '100', value: String(Math.round(val * 100)), 'aria-label': t('adm.stat.' + what) });
      r.onchange = () => send('stat', { s: what, a: Number(r.value) / 100 }, id);
      return h('label', { class: 'ap-set' }, [h('span', { i18n: 'adm.stat.' + what }), r, h('output', { text: Math.round(val * 100) + '%' })]);
    };
    const isAdm = d.admin.admins.some(a => a.id === p.sid);
    const group = (key, list) => h('div', { class: 'ap-group' }, [h('h4', { class: 'sub-title', i18n: key }), h('div', { class: 'ap-actions' }, list.filter(Boolean))]);
    pane.replaceChildren(
      h('div', { class: 'ap-card-head' }, [
        h('button', { type: 'button', class: 'icon-btn', title: t('adm.backList'), 'aria-label': t('adm.backList'), html: svgIcon('i-back', 16), onclick: () => { focus = ''; renderTab(); plot(); } }),
        h('div', { class: 'grow' }, [h('h3', { text: p.name }), h('div', { class: 'ap-flags' }, flags(p))]),
        btn('i-players', 'adm.profile', () => openPlayerProfile(p.id)),
      ]),
      h('div', { class: 'ap-facts' }, [
        h('span', { text: fmtXZ(p.x, p.z) }), h('span', { text: p.ping + ' ms' }),
        p.hands ? h('span', { text: t('adm.hands') + ': ' + nameOf(p.hands) }) : null,
        p.car ? h('span', { text: (p.driver ? t('adm.drives') : t('adm.rides')) + ': ' + nameOf(p.car) }) : null,
        h('span', { class: 'mono', text: p.sid }),
      ].filter(Boolean)),
      h('div', { class: 'ap-sets' }, [set('health', p.hp), set('blood', p.blood), set('shock', p.shock), set('water', p.water), set('food', p.food)]),
      group('adm.group.help', [
        btn('i-c-med', 'adm.op.heal', act('heal', {}, ids), 'primary'), btn('i-c-tool', 'adm.op.repair', act('repair', {}, ids)),
        p.tied ? btn('i-unlock', 'adm.op.free', act('free', {}, ids)) : null,
        btn('i-shield', p.god ? 'adm.op.godOff' : 'adm.op.god', act('god', { n: p.god ? 0 : 1 }, ids)),
      ]),
      group('adm.group.items', [
        btn('i-c-box', 'adm.op.give', () => pickItem((s, n, o) => send('give', { s, n, ...o }, id))), btn('i-loadout', 'adm.op.kit', () => pickKit(id)),
        btn('i-attach', 'adm.op.inv', () => openInv(p)),
      ]),
      group('adm.group.move', [
        btn('i-pin', 'adm.op.tp', () => setAim({ text: t('adm.aim.tp'), go: (x, z) => send('tp', { x, z }, id), player: (o) => o.id !== p.id && send('tpto', { uid2: o.id }, id) })),
        btn('i-players', 'adm.op.tpto', () => pickPlayer(t('adm.op.tpto'), id, (o) => send('tpto', { uid2: o.id }, id))),
        ...me.slice(0, 2).map(a => h('button', { type: 'button', class: 'secondary small ap-btn', onclick: act('tpto', { uid2: a.id }, ids) }, [h('span', { html: svgIcon('i-players', 14) }), h('span', { text: t('adm.toAdmin').replace('{name}', a.name) })])),
        btn('i-history', 'adm.op.back', act('back', {}, ids)),
        btn('i-snow', p.frozen ? 'adm.op.unfreeze' : 'adm.op.freeze', act('freeze', { n: p.frozen ? 0 : 1 }, ids)),
      ]),
      group('adm.group.strict', [
        btn('i-chat', 'adm.op.msg', () => writeTo(id)),
        btn('i-trash', 'adm.op.strip', () => sure('adm.sure.strip', id, () => send('strip', {}, id)), 'danger'),
        btn('i-skull', 'adm.op.kill', () => sure('adm.sure.kill', id, () => send('kill', {}, id)), 'danger'),
      ]),
      h('label', { class: 'switch-row ap-isadm' }, [(() => {
        const c = h('input', { type: 'checkbox', class: 'switch' }); c.checked = isAdm;
        c.onchange = async () => { const list = d.admin.admins.filter(a => a.id !== p.sid); if (c.checked) list.push({ id: p.sid, name: p.name }); if (!await save({ ...d.admin, admins: list })) c.checked = isAdm; };
        return c;
      })(), h('span', { i18n: 'adm.isAdmin' })]));
  }

  async function openInv(p) {
    const m = openModal({ title: t('adm.op.inv') + ' — ' + p.name, wide: true });
    const load = async () => {
      m.body.replaceChildren(h('p', { class: 'hint', text: t('adm.loading') }));
      let r;
      try { r = await api.post('/api/admin/inventory', { uid: p.id }); } catch (e) { m.body.replaceChildren(h('p', { class: 'error-box', text: e.message })); return; }
      if (!r.ok) { m.body.replaceChildren(h('p', { class: 'hint', text: code(r) })); return; }
      const items = r.items || [];
      m.body.replaceChildren(items.length ? h('div', { class: 'ap-inv' }, items.map(it => {
        const info = loItemInfo(cat, it.type);
        return h('div', { class: 'ap-inv-row', style: { paddingInlineStart: 10 + Math.min(it.depth, 6) * 20 + 'px' } }, [
          loIcon(loIconFor(info), 16), h('span', { class: 'ap-inv-name' }, [h('b', { text: info.n }), h('small', { class: 'hint', text: it.place === 'hands' ? t('adm.into.hands') : it.type })]),
          it.top > 0 ? h('small', { text: Math.round(it.amount) + ' / ' + Math.round(it.top) }) : null,
          h('small', { class: 'ap-cond' + (it.hp < 0.3 ? ' bad' : ''), text: Math.round(it.hp * 100) + '%' }),
          h('button', { type: 'button', class: 'icon-btn', title: t('action.delete'), 'aria-label': t('action.delete') + ' ' + info.n, html: svgIcon('i-trash', 14), onclick: (e) => withBusy(e.currentTarget, async () => { if (await send('delitem', { lo: it.lo, hi: it.hi }, [p.id])) setTimeout(load, 500); }) }),
        ].filter(Boolean));
      })) : h('p', { class: 'hint', i18n: 'adm.inv.empty' }));
      applyI18n();
    };
    await load();
  }

  function tabCars() {
    const list = cars().slice().sort((a, b) => nameOf(a.type).localeCompare(nameOf(b.type)));
    pane.replaceChildren(
      h('div', { class: 'ap-mass' }, [h('span', { class: 'hint', i18n: 'adm.cars.hint' }), h('span', { class: 'grow' }), btn('i-plus', 'adm.place.car', () => pickCar((s) => setAim({ text: t('adm.aim.car'), go: (x, z) => send('vehicle', { s, x, z }) })))]),
      h('div', { class: 'ap-list' }, list.map(c => {
        const open = carId(c) === carKey, id = { lo: c.lo, hi: c.hi };
        const one = (op, icon, args = {}) => btn(icon, 'adm.op.' + op, (e) => withBusy(e.currentTarget, () => send(op, { ...id, ...args })));
        return h('div', { class: 'ap-row ap-car' + (open ? ' open' : '') }, [
          h('button', { type: 'button', class: 'ap-row-main', 'data-id': carId(c), 'aria-expanded': String(open), onclick: () => { carKey = open ? '' : carId(c); if (!open && gm) gm.focus(c.x, c.z, gm.S / 6); renderTab(); plot(); } }, [
            h('span', { class: 'ap-row-name' }, [h('b', { text: nameOf(c.type) }), c.crew ? h('span', { class: 'ap-flag f-admin', i18n: 'adm.car.used' }) : null, c.flipped ? h('span', { class: 'ap-flag f-bleed', i18n: 'adm.car.flipped' }) : null].filter(Boolean)),
            h('span', { class: 'ap-row-bars' }, [bar('i-health', c.hp, 'adm.car.state', 'hp'), bar('i-fuel', c.fuel, 'adm.car.fuel', 'food')]),
          ]),
          open ? h('div', { class: 'ap-actions' }, [one('carfix', 'i-c-tool'), one('carfuel', 'i-fuel'), one('carflip', 'i-refresh'),
            btn('i-pin', 'adm.op.cartp', () => setAim({ text: t('adm.aim.car'), go: (x, z) => send('cartp', { ...id, x, z }), player: (p) => send('cartp', { ...id, uid2: p.id }) })),
            btn('i-trash', 'adm.op.cardel', async () => { if (await confirmModal(t('adm.sure.car').replace('{name}', nameOf(c.type)), { danger: true })) send('cardel', id); }, 'danger')]) : null,
        ].filter(Boolean));
      })));
    if (!list.length) pane.append(h('p', { class: 'hint', i18n: 'adm.cars.none' }));
  }

  function tabWorld() {
    const time = h('input', { type: 'time', value: live ? String(live.hour).padStart(2, '0') + ':' + String(live.minute).padStart(2, '0') : '12:00', 'aria-label': t('adm.op.time') });
    const setTime = (v) => { const [n, lo] = v.split(':').map(Number); return send('time', { n, lo }); };
    const hold = h('input', { type: 'checkbox', class: 'switch' }); hold.checked = live ? !!live.held : true;
    const vals = {};
    const slide = (k, max, cur) => {
      vals[k] = cur;
      const out = h('output', { text: k === 'wind' ? Math.round(cur) + ' ' + t('adm.ms') : Math.round(cur * 100) + '%' });
      const r = h('input', { type: 'range', min: '0', max: String(max), step: k === 'wind' ? '1' : '0.05', value: String(cur), 'aria-label': t('adm.sky.' + k) });
      r.oninput = () => { vals[k] = Number(r.value); out.textContent = k === 'wind' ? r.value + ' ' + t('adm.ms') : Math.round(vals[k] * 100) + '%'; };
      return h('label', { class: 'ap-set' }, [h('span', { i18n: 'adm.sky.' + k }), r, out]);
    };
    const L = live || {};
    pane.replaceChildren(
      h('h4', { class: 'sub-title', i18n: 'adm.op.time' }),
      h('div', { class: 'ap-actions' }, [time, btn('i-clock', 'adm.time.set', (e) => withBusy(e.currentTarget, () => setTime(time.value))),
        ...[['06:30', 'dawn'], ['12:00', 'noon'], ['19:30', 'dusk'], ['00:00', 'night']].map(([v, k]) => btn(k === 'night' ? 'i-moon' : 'i-sun', 'adm.time.' + k, (e) => withBusy(e.currentTarget, () => setTime(v))))]),
      h('h4', { class: 'sub-title', i18n: 'adm.op.weather' }),
      h('div', { class: 'ap-sky' }, ADM_WEATHER.map(([k, ic]) => h('button', { type: 'button', class: 'ap-sky-btn', onclick: (e) => withBusy(e.currentTarget, () => send('weather', { s: k, a: 20, n: hold.checked ? 1 : 0 })) }, [h('span', { html: svgIcon(ic, 22) }), h('span', { i18n: 'adm.weather.' + k })]))),
      h('label', { class: 'switch-row' }, [hold, h('span', { i18n: 'adm.weather.hold' })]),
      h('details', { class: 'ap-exact' }, [h('summary', { i18n: 'adm.weather.exact' }), h('div', { class: 'ap-sets' }, [slide('overcast', 1, L.overcast || 0), slide('fog', 1, L.fog || 0), slide('rain', 1, L.rain || 0), slide('snow', 1, L.snow || 0), slide('wind', 20, Math.min(20, Math.round(L.wind || 0)))]),
        h('div', { class: 'actions' }, [btn('i-weather', 'adm.weather.set', (e) => withBusy(e.currentTarget, () => send('weather', { s: '', a: 20, n: hold.checked ? 1 : 0, list: Object.entries(vals).map(([k, v]) => k + '=' + v) })), 'primary')])]),
      h('p', { class: 'hint', i18n: 'adm.world.map' }));
  }

  function tabChat() {
    const ad = d.admin;
    const sw = (k, val) => { const c = h('input', { type: 'checkbox', class: 'switch' }); c.checked = val; c.onchange = async () => { const next = { ...d.admin }; next[k] = k === 'quiet' ? !c.checked : c.checked; if (await save(next)) { renderState(); renderTab(); } else c.checked = !c.checked; }; return c; };
    const idIn = h('input', { type: 'text', placeholder: t('adm.admins.ph'), 'aria-label': t('adm.admins.ph') }), nmIn = h('input', { type: 'text', maxlength: '64', placeholder: t('adm.admins.name'), 'aria-label': t('adm.admins.name') });
    const add = h('button', { type: 'button', class: 'primary small', i18n: 'pick.add', onclick: () => withBusy(add, async () => {
      if (idIn.value.trim() && await save({ ...ad, admins: [...ad.admins, { id: idIn.value.trim(), name: nmIn.value.trim() }] })) renderTab();
    }) });
    onEnter(add, idIn, nmIn);
    const sub = (s) => s.replace('@', '<' + t('adm.msg.wName') + '>').replace('#', '<' + t('adm.msg.wKit') + '>');
    pane.replaceChildren(
      h('label', { class: 'switch-row' }, [sw('chat', ad.chat), h('span', { i18n: 'adm.chat.on' })]),
      h('label', { class: 'switch-row' }, [sw('quiet', !ad.quiet), h('span', { i18n: 'adm.chat.tell' })]),
      h('h4', { class: 'sub-title', i18n: 'adm.admins' }), h('p', { class: 'hint', i18n: 'adm.admins.hint' }),
      h('div', { class: 'ap-admins' }, ad.admins.map(a => h('div', { class: 'ap-admin' }, [h('b', { text: a.name || a.id }), h('span', { class: 'mono hint', text: a.id }), h('button', { type: 'button', class: 'icon-btn', title: t('action.delete'), 'aria-label': t('action.delete') + ' ' + (a.name || a.id), html: svgIcon('i-trash', 14), onclick: async () => { if (await save({ ...ad, admins: ad.admins.filter(x => x.id !== a.id) })) renderTab(); } })]))),
      h('div', { class: 'ap-add' }, [idIn, nmIn, add]),
      h('h4', { class: 'sub-title', i18n: 'adm.chat.list' }), h('p', { class: 'hint', i18n: 'adm.chat.hint' }),
      h('div', { class: 'ap-cmds' }, ADM_CHAT.flatMap(([c, k]) => [h('code', { text: sub(c) }), h('span', { i18n: 'adm.cmd.' + k })])),
      h('div', { class: 'actions' }, [h('button', { type: 'button', class: 'secondary small', i18n: 'adm.disable', onclick: async () => { if (await confirmModal(t('adm.disable.sure'))) { if (await save({ ...ad, enabled: false })) renderState(); } } })]));
  }

  async function tabLog() {
    pane.replaceChildren(h('p', { class: 'hint', text: t('adm.loading') }));
    let r;
    try { r = await api.get('/api/admin/log'); } catch (e) { handleErr(e); return; }
    if (tab !== 'log' || myNav !== _navSeq) return;
    const when = (s) => new Date(s * 1000).toLocaleString(uiLocale(), { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
    pane.replaceChildren(r.entries.length ? h('div', { class: 'ap-log' }, r.entries.map(e => h('div', { class: 'ap-log-row' + (e.ok ? '' : ' bad') }, [
      h('time', { text: when(e.at) }),
      h('span', {}, [h('b', { text: e.chat ? e.by : e.by || t('adm.log.panel') }), ' ', h('span', { class: 'hint', i18n: e.chat ? 'adm.log.chat' : 'adm.log.page' }), h('span', { class: 'ap-log-what' }, [
        e.chat ? h('code', { text: '/' + e.what }) : h('span', { text: [t('adm.op.' + e.op), e.name, e.what].filter(Boolean).join(' · ') }),
        e.ok ? null : h('span', { class: 'ap-log-err', text: ' — ' + code(e) })].filter(Boolean))]),
    ]))) : h('p', { class: 'hint', i18n: 'adm.log.none' }));
    applyI18n();
  }

  // ---- put together, and kept up to date
  side.append(tabs, pane);
  const main = h('div', {}, [strip, h('div', { class: 'ap-layout' }, [
    h('section', { class: 'card ap-mapcard' }, [h('div', { class: 'map-toolbar' }, [h('span', { class: 'hint', i18n: 'adm.map.hint' }), h('div', { class: 'grow' }), readout]), aimBar, mapWrap]), side])]);
  root.append(stateHost, main);
  buildMap();
  renderState(); renderTab();

  // Whoever is using a control of the pane keeps it: the list is drawn again
  // only when nothing in it is being worked with.
  const busy = () => pane.contains(document.activeElement) && document.activeElement.matches('input:not([type=checkbox]), select, textarea') || pane.querySelector('.is-busy, [aria-busy="true"]') || pane.matches(':active') || pane.querySelector(':active');
  async function refresh() {
    let r;
    try { r = await api.get('/api/admin/live'); } catch { return; }
    if (myNav !== _navSeq) return;
    running = r.running; linked = r.linked; live = r.live || null;
    renderState(); renderStrip(); plot();
    if ((tab === 'players' || tab === 'cars') && !busy()) {
      const at = pane.scrollTop, el = document.activeElement, keep = pane.contains(el) ? el.dataset.id : '';
      const lst = pane.querySelector('.ap-list'), lt = lst ? lst.scrollTop : 0;
      renderTab();
      pane.scrollTop = at;
      const l2 = pane.querySelector('.ap-list'); if (l2) l2.scrollTop = lt;
      if (keep) { const b = [...pane.querySelectorAll('[data-id]')].find(x => x.dataset.id === keep); if (b) b.focus({ preventScroll: true }); }
    }
  }
  const timer = pollEvery(2000, refresh);
  root._teardown = () => clearInterval(timer);
  await refresh();
};
