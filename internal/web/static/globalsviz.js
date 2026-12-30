// Copyright (c) 2026 Aristarh Ucolov.
//
// The Globals page's visual view, over its rows ({name, read(), set(),
// paint()}): a feel to start from, the infected and animals, the condition
// loot spawns in, how long bodies and items stay, the timers of joining and
// leaving, and the territory flag. The rows stay the source of truth: every
// control here sets its row as if typed, and paint() follows the rows (after
// typing in the list, a reset, a discard).

// Feels: the variables each one sets; the rest stay as they are. Vanilla puts
// these back to the game's defaults.
const GL_FEEL_VARS = ['ZombieMaxCount', 'AnimalMaxCount', 'LootDamageMin', 'LootDamageMax', 'CleanupLifetimeDeadPlayer',
  'CleanupLifetimeDeadAnimal', 'CleanupLifetimeDeadInfected', 'TimeLogout', 'TimePenalty', 'TimeHopping'];
const GL_FEELS = [
  { id: 'vanilla', icon: 'i-globals', vals: null },
  { id: 'chill', icon: 'i-shield', vals: { ZombieMaxCount: '600', AnimalMaxCount: '250', LootDamageMin: '0.0', LootDamageMax: '0.5',
    CleanupLifetimeDeadPlayer: '7200', CleanupLifetimeDeadAnimal: '2400', CleanupLifetimeDeadInfected: '600', TimeLogout: '15', TimePenalty: '20', TimeHopping: '60' } },
  { id: 'pvp', icon: 'i-flame', vals: { ZombieMaxCount: '800', AnimalMaxCount: '200', LootDamageMin: '0.0', LootDamageMax: '0.82',
    CleanupLifetimeDeadPlayer: '1200', CleanupLifetimeDeadAnimal: '900', CleanupLifetimeDeadInfected: '180', TimeLogout: '30', TimePenalty: '60', TimeHopping: '120' } },
  { id: 'hard', icon: 'i-skull', vals: { ZombieMaxCount: '2000', AnimalMaxCount: '300', LootDamageMin: '0.3', LootDamageMax: '0.9',
    CleanupLifetimeDeadPlayer: '3600', CleanupLifetimeDeadAnimal: '1200', CleanupLifetimeDeadInfected: '330', TimeLogout: '30', TimePenalty: '60', TimeHopping: '120' } },
];

// The DayZ condition a damage value (0 pristine … 1 ruined) spawns in.
const GL_COND = [[0.3, 'loadout.cond.pristine', '#3ecf8e'], [0.5, 'loadout.cond.worn', '#a3d65c'], [0.7, 'loadout.cond.damaged', '#f5b740'],
  [0.9999, 'loadout.cond.badly', '#f08a3c'], [Infinity, 'gl.vis.ruined', '#e5484d']];
const glCond = (d) => GL_COND.find(c => d < c[0]) || GL_COND[GL_COND.length - 1];

// How long things stay: the cleanup timers, on a log scale of 10 s … 1 day.
const GL_STAY = [
  ['CleanupLifetimeDeadPlayer', 'player', 'i-players'],
  ['CleanupLifetimeDeadAnimal', 'animal', 'i-paw'],
  ['CleanupLifetimeDeadInfected', 'infected', 'i-skull'],
  ['CleanupLifetimeRuined', 'ruined', 'i-trash'],
  ['CleanupLifetimeDefault', 'default', 'i-c-box'],
];
const GL_STAY_LO = Math.log10(10), GL_STAY_HI = Math.log10(86400);
const glStayPos = (s) => Math.max(0, Math.min(1, (Math.log10(Math.max(10, s)) - GL_STAY_LO) / (GL_STAY_HI - GL_STAY_LO)));
function glStaySnap(s) {
  const step = s < 60 ? 5 : s < 600 ? 15 : s < 3600 ? 60 : s < 21600 ? 300 : 1800;
  return Math.max(5, Math.round(s / step) * step);
}
// glDur: seconds as "45 s", "5 min 30 s", "1 h 30 min", "2 d".
function glDur(sec) {
  sec = Math.round(Number(sec) || 0);
  if (sec <= 0) return '0';
  const S = t('unit.seconds'), M = t('unit.minutes'), H = t('unit.hours'), D = t('unit.days');
  if (sec < 60) return sec + ' ' + S;
  if (sec < 3600) { const m = Math.floor(sec / 60), s = sec % 60; return m + ' ' + M + (s ? ' ' + s + ' ' + S : ''); }
  if (sec < 86400) { const hh = Math.floor(sec / 3600), m = Math.round((sec % 3600) / 60); return hh + ' ' + H + (m ? ' ' + m + ' ' + M : ''); }
  return (Math.round(sec / 8640) / 10) + ' ' + D;
}
const glNum = (r) => parseFloat(String(r.read()).replace(',', '.')) || 0;
const glTrim = (x) => String(+Number(x).toFixed(2));
const glSame = (a, b) => Math.abs(parseFloat(String(a).replace(',', '.')) - parseFloat(String(b).replace(',', '.'))) < 1e-6;

// glSections builds the visual view's cards; label(name) is a variable's name
// in the panel's language. Returns { cards: [elements], paint }.
function glSections(rows, changed, disabled, label) {
  const byName = new Map(rows.map(r => [r.name, r]));
  const R = (n) => byName.get(n);
  const paints = [];
  const setRow = (r, v) => { r.set(String(v)); r.paint(); changed(); };
  // Typing in a field of a card: the card's paint leaves that field alone.
  const typing = (el) => document.activeElement === el;
  // A card heading as on every other page, with its line of explanation.
  const head = (icon, titleKey, hintKey, hintFill, extra) => {
    const hint = h('p', { class: 'hint glx-hint' });
    const paintHint = () => { hint.textContent = hintFill ? hintFill(t(hintKey)) : t(hintKey); };
    paintHint();
    if (hintFill) paints.push(paintHint);
    const title = cardTitle(icon, titleKey);
    return [extra ? h('div', { class: 'glx-titlerow' }, [title, extra]) : title, hint];
  };
  const card = (cls, kids) => h('section', { class: 'card glx-card ' + cls }, kids);
  // An ⓘ inside a label must not toggle the label's switch.
  const helpOf = (name) => {
    if (!(State.help && State.help['gl.' + name])) return null;
    const m = help('gl.' + name);
    m.addEventListener('click', (e) => e.preventDefault());
    return m;
  };
  const cards = [];

  // ---- 1. a feel to start from
  if (GL_FEEL_VARS.every(n => R(n))) {
    const grid = h('div', { class: 'glx-feels' });
    const own = h('span', { class: 'badge mute glx-own', text: t('gl.feel.custom') });
    const target = (f, n) => (f.vals ? f.vals[n] : (GLOBALS_META[n] || {}).d);
    // Picking a feel says first what it changes.
    const pick = async (f) => {
      const diff = GL_FEEL_VARS.filter(n => target(f, n) != null && !glSame(R(n).read(), target(f, n)));
      if (!diff.length) { toast(t('gl.feel.same'), 'ok'); return; }
      const m = openModal({ title: t('gl.feel.confirm').replace('{name}', t('gl.feel.' + f.id)) });
      const fmt = (n, v) => (/^(Cleanup|Time)/.test(n) ? glDur(v) : glTrim(v));
      m.body.append(
        h('ul', { class: 'glx-diff' }, diff.map(n => h('li', {}, [
          h('span', { class: 'glx-diff-n', text: label(n) }),
          h('span', { class: 'glx-diff-v mono', text: fmt(n, glNum(R(n))) + ' → ' + fmt(n, target(f, n)) }),
        ]))),
        h('p', { class: 'hint', text: t('gl.feel.note') }),
        h('div', { class: 'actions' }, [
          h('button', { type: 'button', class: 'primary', text: t('gl.feel.apply'), onclick: () => {
            for (const n of diff) { R(n).set(String(target(f, n))); R(n).paint(); }
            changed();
            m.close();
          } }),
          h('button', { type: 'button', text: t('action.cancel'), onclick: () => m.close() }),
        ]),
      );
    };
    const btns = GL_FEELS.map(f => {
      const b = h('button', { type: 'button', class: 'glx-feel', disabled, 'aria-pressed': 'false', onclick: () => pick(f) }, [
        h('span', { class: 'glx-feel-ico', 'aria-hidden': 'true', html: svgIcon(f.icon, 17) }),
        h('b', { text: t('gl.feel.' + f.id) }),
        h('span', { class: 'glx-feel-sub', text: t('gl.feel.' + f.id + '.sub') }),
      ]);
      b._feel = f;
      return b;
    });
    grid.append(...btns);
    paints.push(() => {
      let any = false;
      for (const b of btns) {
        const on = GL_FEEL_VARS.every(n => glSame(R(n).read(), target(b._feel, n)));
        any = any || on;
        b.classList.toggle('on', on);
        b.setAttribute('aria-pressed', String(on));
      }
      own.hidden = any;
    });
    cards.push(card('glx-feel-card', [...head('i-sliders', 'gl.feel.title', 'gl.feel.hint', null, own), grid]));
  }

  // ---- 2. infected and animals
  const lifePanel = (name, icon, max, step, levels) => {
    const r = R(name);
    if (!r) return null;
    const icons = h('div', { class: 'glx-crowd', 'aria-hidden': 'true' });
    const N = 10;
    const cells = [];
    for (let i = 0; i < N; i++) { const c = h('span', { class: 'glx-crowd-i', html: svgIcon(icon, 17) }); cells.push(c); icons.append(c); }
    const badge = h('span', { class: 'glx-level' });
    const slider = h('input', { type: 'range', class: 'wslider', min: '0', max: String(max), step: String(step), disabled, 'aria-label': label(name) });
    const num = h('input', { type: 'number', min: '0', step: String(step), class: 'glx-num', disabled, 'aria-label': label(name) });
    slider.addEventListener('input', () => setRow(r, slider.value));
    num.addEventListener('input', () => { if (num.value !== '') setRow(r, Math.max(0, Math.round(Number(num.value) || 0))); });
    paints.push(() => {
      const v = glNum(r);
      const fill = Math.round(Math.min(1, v / max) * N);
      cells.forEach((c, i) => c.classList.toggle('on', i < fill));
      slider.value = String(Math.min(max, v));
      slider.style.setProperty('--val', (Math.min(1, v / max) * 100) + '%');
      if (!typing(num)) num.value = String(v);
      const lv = levels.find(l => v < l[0]) || levels[levels.length - 1];
      badge.textContent = t('gl.lvl.' + lv[1]);
      badge.className = 'glx-level lv-' + lv[1];
    });
    return h('div', { class: 'glx-life' }, [
      h('div', { class: 'glx-life-head' }, [h('b', { text: t(name === 'ZombieMaxCount' ? 'gl.life.zed' : 'gl.life.animals') }), helpOf(name), h('span', { class: 'grow' }), badge].filter(Boolean)),
      icons,
      h('div', { class: 'glx-life-ctl' }, [slider, num, h('span', { class: 'glx-unit', text: t('gl.life.atOnce') })]),
    ]);
  };
  const zed = lifePanel('ZombieMaxCount', 'i-skull', 3000, 50, [[500, 'few'], [1500, 'normal'], [2500, 'many'], [Infinity, 'horde']]);
  const ani = lifePanel('AnimalMaxCount', 'i-paw', 800, 10, [[100, 'few'], [300, 'normal'], [500, 'many'], [Infinity, 'lots']]);
  if (zed || ani) cards.push(card('glx-life-card', [...head('i-players', 'gl.life.title', 'gl.life.hint'), h('div', { class: 'glx-life-grid' }, [zed, ani].filter(Boolean))]));

  // ---- 3. loot: the condition it spawns in, and its switches
  const lootKids = [];
  const rMin = R('LootDamageMin'), rMax = R('LootDamageMax');
  if (rMin && rMax) {
    const scale = h('div', { class: 'glx-cond-scale', 'aria-hidden': 'true' });
    const track = h('div', { class: 'glx-cond' });
    // The coloured levels clip to the bar's rounded ends; the handles ride on top.
    const zones = h('div', { class: 'glx-cond-zones' });
    let prev = 0;
    for (const [to, key, col] of GL_COND) {
      const end = Math.min(1, to);
      if (end <= prev) break;
      zones.append(h('div', { class: 'glx-cond-z', style: { left: (prev * 100) + '%', width: ((end - prev) * 100) + '%', background: col } }));
      // The last level is one hundredth wide: its name has no room.
      if (end - prev > 0.05) scale.append(h('span', { style: { left: (prev * 100) + '%', width: ((end - prev) * 100) + '%' }, title: t(key), text: t(key) }));
      prev = end;
      if (end >= 1) break;
    }
    const veilL = h('div', { class: 'glx-cond-veil' }), veilR = h('div', { class: 'glx-cond-veil' });
    const put = (which, v) => {
      v = Math.round(Math.max(0, Math.min(1, v)) * 100) / 100;
      // The two never cross: the least damage stays ≤ the most.
      if (which === 'min') setRow(rMin, Math.min(v, glNum(rMax)).toFixed(2));
      else setRow(rMax, Math.max(v, glNum(rMin)).toFixed(2));
    };
    const handle = (r, which) => {
      const el = h('div', { class: 'glx-handle', role: 'slider', tabindex: disabled ? '-1' : '0', 'aria-label': label(r.name), 'aria-valuemin': '0', 'aria-valuemax': '1' });
      el.addEventListener('pointerdown', (e) => {
        if (disabled) return;
        e.preventDefault();
        el.setPointerCapture(e.pointerId);
        // Both handles on one spot (both 1, say): the one on top could not
        // move at all. The first move picks the one that can go that way —
        // left the least damage, right the most.
        const x0 = e.clientX;
        let moving = glNum(rMin) === glNum(rMax) ? '' : which;
        const move = (ev) => {
          if (!moving) {
            if (Math.abs(ev.clientX - x0) < 2) return;
            moving = ev.clientX < x0 ? 'min' : 'max';
          }
          const b = track.getBoundingClientRect();
          put(moving, (ev.clientX - b.left) / b.width);
        };
        const up = () => { el.removeEventListener('pointermove', move); el.removeEventListener('pointerup', up); };
        el.addEventListener('pointermove', move);
        el.addEventListener('pointerup', up);
      });
      el.addEventListener('keydown', (e) => {
        if (disabled) return;
        const d = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1 }[e.key];
        if (!d) return;
        e.preventDefault();
        put(which, glNum(r) + d * (e.shiftKey ? 0.1 : 0.01));
      });
      return el;
    };
    const hMin = handle(rMin, 'min'), hMax = handle(rMax, 'max');
    zones.append(veilL, veilR);
    track.append(zones, hMin, hMax);
    const say = h('p', { class: 'glx-say' });
    const minNum = h('span', { class: 'glx-cond-v mono' }), maxNum = h('span', { class: 'glx-cond-v mono' });
    paints.push(() => {
      const a = Math.min(glNum(rMin), glNum(rMax)), b = Math.max(glNum(rMin), glNum(rMax));
      hMin.style.left = (a * 100) + '%';
      hMax.style.left = (b * 100) + '%';
      hMin.setAttribute('aria-valuenow', String(a));
      hMax.setAttribute('aria-valuenow', String(b));
      veilL.style.cssText = 'left:0;width:' + (a * 100) + '%';
      veilR.style.cssText = 'left:' + (b * 100) + '%;right:0';
      say.textContent = t('gl.vis.loot').replace('{from}', t(glCond(a)[1])).replace('{to}', t(glCond(b)[1]));
      minNum.textContent = label('LootDamageMin') + ': ' + a.toFixed(2);
      maxNum.textContent = label('LootDamageMax') + ': ' + b.toFixed(2);
    });
    lootKids.push(scale, track, say,
      h('div', { class: 'glx-cond-nums' }, [minNum, helpOf('LootDamageMin'), h('span', { class: 'grow' }), maxNum, helpOf('LootDamageMax')].filter(Boolean)));
  }
  const switchRowOf = (name, icon) => {
    const r = R(name);
    if (!r) return null;
    const cb = h('input', { type: 'checkbox', class: 'switch', disabled, 'aria-label': label(name) });
    cb.addEventListener('change', () => setRow(r, cb.checked ? '1' : '0'));
    paints.push(() => { cb.checked = String(r.read()).trim() === '1'; });
    return h('label', { class: 'glx-switch' }, [
      h('span', { class: 'glx-switch-ico', 'aria-hidden': 'true', html: svgIcon(icon, 16) }),
      h('span', { class: 'glx-switch-name' }, [h('span', { text: label(name) }), helpOf(name)].filter(Boolean)),
      cb,
    ]);
  };
  const sws = [switchRowOf('FoodDecay', 'i-c-food'), switchRowOf('LootProxyPlacement', 'i-c-box'), switchRowOf('RestartSpawn', 'i-refresh')].filter(Boolean);
  if (sws.length) lootKids.push(h('div', { class: 'glx-switches' }, sws));
  if (lootKids.length) cards.push(card('glx-loot-card', [...head('i-economy', 'gl.loot.title', 'gl.loot.hint'), ...lootKids]));

  // ---- 4. how long things stay
  const stayRows = [];
  for (const [name, key, icon] of GL_STAY) {
    const r = R(name);
    if (!r) continue;
    const fill = h('div', { class: 'glx-stay-fill' }, h('span', { class: 'glx-stay-v' }));
    // Thin lines at 1 min, 10 min, 1 h, 6 h under the fill.
    const lines = [60, 600, 3600, 21600].map(sec => h('span', { class: 'glx-stay-tick', style: { left: (glStayPos(sec) * 100) + '%' } }));
    const track = h('div', { class: 'glx-stay-track', role: 'slider', tabindex: disabled ? '-1' : '0', 'aria-label': t('gl.stay.' + key) }, [...lines, fill]);
    const num = h('input', { type: 'number', min: '0', step: '1', class: 'glx-num', disabled, 'aria-label': t('gl.stay.' + key) });
    const setSec = (s) => setRow(r, String(Math.max(0, Math.round(s))));
    track.addEventListener('pointerdown', (e) => {
      if (disabled) return;
      e.preventDefault();
      track.setPointerCapture(e.pointerId);
      const at = (ev) => {
        const b = track.getBoundingClientRect();
        const f = Math.max(0, Math.min(1, (ev.clientX - b.left) / b.width));
        setSec(glStaySnap(Math.pow(10, GL_STAY_LO + f * (GL_STAY_HI - GL_STAY_LO))));
      };
      at(e);
      const up = () => { track.removeEventListener('pointermove', at); track.removeEventListener('pointerup', up); };
      track.addEventListener('pointermove', at);
      track.addEventListener('pointerup', up);
    });
    track.addEventListener('keydown', (e) => {
      if (disabled) return;
      const d = { ArrowLeft: -1, ArrowDown: -1, ArrowRight: 1, ArrowUp: 1 }[e.key];
      if (!d) return;
      e.preventDefault();
      const s = glNum(r);
      setSec(Math.max(5, glStaySnap(s * (d > 0 ? 1.15 : 1 / 1.15)) + (s < 60 ? d * 5 : 0)));
    });
    // Seconds, as in the file; the bar says it in words.
    num.addEventListener('input', () => { if (num.value !== '') setSec(Number(num.value) || 0); });
    paints.push(() => {
      const s = glNum(r);
      fill.style.width = Math.max(3, glStayPos(s) * 100) + '%';
      fill.querySelector('.glx-stay-v').textContent = glDur(s);
      track.setAttribute('aria-valuenow', String(s));
      track.setAttribute('aria-valuetext', glDur(s));
      if (!typing(num)) num.value = String(Math.round(s));
    });
    stayRows.push(h('div', { class: 'glx-stay-row' }, [
      h('span', { class: 'glx-stay-lbl' }, [h('span', { class: 'glx-stay-ico', 'aria-hidden': 'true', html: svgIcon(icon, 15) }), h('span', { text: t('gl.stay.' + key) }), helpOf(name)].filter(Boolean)),
      track,
      h('span', { class: 'glx-stay-num' }, [num, h('span', { class: 'glx-unit', text: t('unit.seconds') })]),
    ]));
  }
  if (stayRows.length) {
    const ticks = [[60, '1 ' + t('unit.minutes')], [600, '10 ' + t('unit.minutes')], [3600, '1 ' + t('unit.hours')], [21600, '6 ' + t('unit.hours')], [86400, '1 ' + t('unit.days')]];
    const axis = h('div', { class: 'glx-stay-row glx-stay-axis', 'aria-hidden': 'true' }, [h('span'),
      h('div', { class: 'glx-axis' }, ticks.map(([s, txt]) => h('span', { style: { left: (glStayPos(s) * 100) + '%' }, text: txt }))), h('span')]);
    const avoid = R('CleanupAvoidance');
    cards.push(card('glx-stay-card', [...head('i-clock', 'gl.stay.title', avoid ? 'gl.stay.hint' : 'gl.stay.hint0',
      avoid ? (s) => s.replace('{m}', glNum(avoid)) : null), h('div', { class: 'glx-stay-rows' }, stayRows), axis]));
  }

  // ---- 5. joining and leaving: four numbers in a row
  const hop = R('TimeHopping');
  const timer = (name, icon, titleKey, subKey, subFill) => {
    const r = R(name);
    if (!r) return null;
    const num = h('input', { type: 'number', min: '0', step: '1', class: 'glx-num', disabled, 'aria-label': titleKey ? t(titleKey) : label(name) });
    const words = h('span', { class: 'glx-unit' });
    const sub = h('small', { class: 'hint glx-timer-sub' });
    num.addEventListener('input', () => { if (num.value !== '') setRow(r, Math.max(0, Math.round(Number(num.value) || 0))); });
    paints.push(() => {
      const v = glNum(r);
      if (!typing(num)) num.value = String(Math.round(v));
      words.textContent = t('unit.seconds') + (v >= 60 ? ' · ' + glDur(v) : '');
      sub.textContent = subFill ? subFill(t(subKey)) : t(subKey);
    });
    return h('div', { class: 'glx-timer' }, [
      h('div', { class: 'glx-timer-name' }, [h('span', { class: 'glx-timer-ico', 'aria-hidden': 'true', html: svgIcon(icon, 15) }), h('b', { text: titleKey ? t(titleKey) : label(name) }), helpOf(name)].filter(Boolean)),
      h('div', { class: 'glx-timer-val' }, [num, words]),
      sub,
    ]);
  };
  const timers = [
    timer('TimeLogout', 'i-logout', 'gl.join.logout', 'gl.join.logout.sub'),
    timer('TimeLogin', 'i-login', 'gl.join.login', 'gl.join.login.sub'),
    timer('TimePenalty', 'i-repeat', 'gl.join.penalty', hop ? 'gl.join.penalty.sub' : 'gl.join.penalty.sub0', hop ? (s) => s.replace('{t}', glDur(glNum(hop))) : null),
    hop ? timer('TimeHopping', 'i-clock', null, 'gl.join.window.sub') : null,
  ].filter(Boolean);
  if (timers.length) cards.push(card('glx-join-card', [...head('i-login', 'gl.join.title', 'gl.join.hint'), h('div', { class: 'glx-timers' }, timers)]));

  // ---- 6. territory flags: a timeline of one raised flag
  const rEvery = R('FlagRefreshFrequency'), rLast = R('FlagRefreshMaxDuration');
  if (rEvery && rLast) {
    const line = h('div', { class: 'glx-flagline', 'aria-hidden': 'true' });
    const say = h('p', { class: 'hint glx-flag-say' });
    const days = (r) => glNum(r) / 86400;
    const inp = (r) => {
      const el = h('input', { type: 'number', min: '1', step: '1', class: 'glx-num', disabled, 'aria-label': label(r.name) });
      el.addEventListener('input', () => { const d = Number(el.value); if (d > 0) setRow(r, String(Math.round(d * 86400))); });
      paints.push(() => { if (!typing(el)) el.value = glTrim(days(r)); });
      return el;
    };
    const everyIn = inp(rEvery), lastIn = inp(rLast);
    paints.push(() => {
      const every = Math.max(0.5, days(rEvery)), last = Math.max(1, days(rLast));
      const span = last * 1.15;
      const pct = (d) => (Math.min(d, span) / span * 100) + '%';
      const kids = [
        h('div', { class: 'glx-fl-safe', style: { width: pct(last) } }),
        h('div', { class: 'glx-fl-decay', style: { left: pct(last), right: '0' } }),
      ];
      const n = Math.floor(last / every);
      // Every refresh as a tick; a label on few enough of them to read.
      const labelEvery = Math.max(1, Math.ceil(n / 10));
      for (let i = 1; i <= n && i <= 200; i++) {
        const d = i * every;
        kids.push(h('span', { class: 'glx-fl-tick', style: { left: pct(d) } }));
        if (i % labelEvery === 0 && last - d > every * 0.6) kids.push(h('span', { class: 'glx-fl-lbl', style: { left: pct(d) }, text: glTrim(d) }));
      }
      kids.push(h('span', { class: 'glx-fl-lbl first', style: { left: '0%' }, text: '0' }));
      kids.push(h('span', { class: 'glx-fl-end', style: { left: pct(last) } }));
      kids.push(h('span', { class: 'glx-fl-lbl end', style: { left: pct(last) }, text: glTrim(last) + ' ' + t('unit.days') }));
      line.replaceChildren(...kids);
      say.replaceChildren(...glBold(t('gl.flags.say').replace('{n}', glTrim(every)).replace('{max}', glTrim(last))));
    });
    cards.push(card('glx-flag-card', [...head('i-shield', 'gl.flags.title', 'gl.flags.hint'),
      h('div', { class: 'glx-flag-ctl' }, [
        h('label', { class: 'glx-flag-f' }, [h('span', { text: t('gl.flags.every') }), helpOf('FlagRefreshFrequency'), everyIn, h('span', { class: 'glx-unit', text: t('unit.days') })].filter(Boolean)),
        h('label', { class: 'glx-flag-f' }, [h('span', { text: t('gl.flags.last') }), helpOf('FlagRefreshMaxDuration'), lastIn, h('span', { class: 'glx-unit', text: t('unit.days') })].filter(Boolean)),
      ]),
      line,
      h('div', { class: 'glx-flag-legend', 'aria-hidden': 'true' }, [
        h('span', { class: 'glx-lg tick' }), h('span', { text: t('gl.flags.lg.flag') }),
        h('span', { class: 'glx-lg safe' }), h('span', { text: t('gl.flags.lg.safe') }),
        h('span', { class: 'glx-lg decay' }), h('span', { text: t('gl.flags.lg.decay') }),
      ]),
      say,
    ]));
  }

  const paint = () => { for (const p of paints) p(); };
  paint();
  return { cards, paint };
}

// glBold turns "**x**" in a translated sentence into bold text nodes.
function glBold(s) {
  return String(s).split('**').map((part, i) => (i % 2 ? h('b', { text: part }) : document.createTextNode(part)));
}
