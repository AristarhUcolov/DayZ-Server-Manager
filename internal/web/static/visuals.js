// Copyright (c) 2026 Aristarh Ucolov.
//
// Pictures for settings that are easier seen than read: the Gameplay page's
// interface options (the hit indicator, the 2D or 3D map, the glow around a
// player at night) picked from drawings, and the Server page's gameplay
// settings. The Globals page's guided cards are in globalsviz.js, the
// drawings themselves in art.js.

// gpPicker shows a setting's values as pictures to pick from (the night
// lighting picker's look): options [{ v, art() → svg, title, sub }].
function gpPicker(label, options, cur, onPick, disabled) {
  const wrap = h('div', { class: 'gp-night', role: 'radiogroup', 'aria-label': label });
  const draw = () => wrap.replaceChildren(...options.map(o => h('button', {
    type: 'button', role: 'radio', 'aria-checked': String(o.v === cur), class: 'gp-night-opt' + (o.v === cur ? ' on' : ''), disabled,
    onclick: () => { cur = o.v; onPick(o.v); draw(); },
  }, [
    h('span', { class: 'gp-night-art', html: o.art() }),
    h('b', { text: o.title }),
    h('small', { text: o.sub }),
  ])));
  draw();
  wrap._redraw = draw;
  wrap._set = (v) => { cur = v; draw(); };
  return wrap;
}

// gpArgb reads cfggameplay's 0xAARRGGBB colour as a CSS colour.
function gpArgb(s) {
  const m = /^0x([0-9a-f]{2})([0-9a-f]{6})$/i.exec(String(s || '').trim());
  if (!m) return 'rgba(187, 10, 30, .9)';
  const a = Math.max(0.25, parseInt(m[1], 16) / 255);
  const n = parseInt(m[2], 16);
  return `rgba(${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}, ${a.toFixed(2)})`;
}

// The hit indicator styles, drawn on the left of the screen in colour c.
const GP_HIT = {
  splash: (c, id) => `<defs><radialGradient id="gph${id}"><stop offset="0" stop-color="${c}"/><stop offset="1" stop-color="${c}" stop-opacity="0"/></radialGradient></defs>
    <ellipse cx="14" cy="45" rx="26" ry="30" fill="url(#gph${id})"/>`,
  spike: (c) => `<path d="M6 32 L58 45 L6 58 Z" fill="${c}"/>`,
  arrow: (c) => `<path d="M52 33 L38 45 L52 57 M64 33 L50 45 L64 57" stroke="${c}" stroke-width="5" fill="none" stroke-linecap="round" stroke-linejoin="round"/>`,
};

// gpHitStylePicker: hitDirectionStyle (0 splash, 1 spike, 2 arrow) in the
// colour hitDirectionIndicatorColorStr sets — colour() reads it at draw time.
function gpHitStylePicker(cur, onPick, disabled, colour) {
  const kinds = ['splash', 'spike', 'arrow'];
  return gpPicker(t('gp.hit.style'), kinds.map((k, i) => ({
    v: i, art: () => gpScene(GP_HIT[k](gpArgb(colour()), 's' + i)),
    title: t('gp.hit.style.' + i), sub: t('gp.hit.style.' + i + '.sub'),
  })), cur, onPick, disabled);
}

// gpHitBehaviourPicker: hitDirectionBehaviour (0 none, 1 static, 2 follows
// the attacker) — the third picture shows the indicator sliding round.
function gpHitBehaviourPicker(cur, onPick, disabled, colour) {
  const arts = [
    () => gpScene('<path d="M20 30 l16 16 M36 30 l-16 16" stroke="#fff" stroke-width="2.5" opacity=".7" stroke-linecap="round"/>'),
    () => gpScene(GP_HIT.spike(gpArgb(colour()))),
    () => gpScene(`<path d="M6 40 L50 32 L10 54 Z" fill="${gpArgb(colour())}" opacity=".45"/>${GP_HIT.spike(gpArgb(colour()))}
      <path d="M40 22 Q60 14 74 26" stroke="#fff" stroke-width="2" fill="none" stroke-dasharray="3 3"/><path d="M70 21 l5 5 -7 1" fill="#fff"/>`),
  ];
  return gpPicker(t('gp.hit.beh'), arts.map((art, i) => ({ v: i, art, title: t('gp.hit.beh.' + i), sub: t('gp.hit.beh.' + i + '.sub') })), cur, onPick, disabled);
}

// ------------------------------------------------------------- Server page

// The Server page's gameplay settings as pictures (the camera, the
// crosshair, the night, voice chat) and the login queue as a drawing. The
// fields stay the source of truth: a picture sets its field as if typed and
// follows it when it changes.

function srvField(card, k) { return card.querySelector('[data-key="' + k + '"]'); }

// srvSet changes a field as if the admin had: the unsaved bar follows.
function srvSet(input, v) {
  if (input.type === 'checkbox') input.checked = !!v; else input.value = String(v);
  input.dispatchEvent(new Event('change', { bubbles: true }));
}

// srvVisuals adds the pictures to a group of the Server page's serverDZ.cfg
// card (section: the group's element). The switches they replace are hidden.
function srvVisuals(card, groupId, section, gameplayOn) {
  const box = h('div', { class: 'srv-vis' });
  const hideCell = (input) => {
    const cell = input.closest('.cfg-bool') || input.closest('.cfg-field');
    if (cell) cell.classList.add('cfg-hidden');
  };
  const item = (cls, labelKey, key, control) => h('div', { class: 'srv-vis-item ' + cls }, [
    h('div', { class: 'srv-vis-label' }, [h('span', { text: t(labelKey) }), key ? h('code', { class: 'cfg-key', text: key }) : null].filter(Boolean)),
    control,
  ]);
  // A yes/no field as two pictures.
  const pick = (key, labelKey, opts) => {
    const input = srvField(card, key);
    if (!input) return;
    const cur = () => (input.checked ? 1 : 0);
    const p = gpPicker(t(labelKey), opts, cur(), (v) => srvSet(input, v));
    input.addEventListener('change', () => p._set(cur()));
    hideCell(input);
    box.append(item('', labelKey, key, p));
  };
  if (groupId === 'gameplay') {
    const tpv = srvField(card, 'thirdPersonView');
    if (tpv) {
      // DayZ 1.30+: on (1), off (0), or in vehicles only (2).
      const cur = () => { const n = parseInt(tpv.value, 10); return [0, 1, 2].includes(n) ? n : 1; };
      const p = gpPicker(t('srv.vis.view'), [
        { v: 1, art: () => srvViewSVG(false), title: t('srv.vis.view.3rd'), sub: t('srv.vis.view.3rd.sub') },
        { v: 0, art: () => srvViewSVG(true), title: t('srv.vis.view.1st'), sub: t('srv.vis.view.1st.sub') },
        { v: 2, art: () => srvViewSVG('car'), title: t('srv.vis.view.car'), sub: t('srv.vis.view.car.sub') },
      ], cur(), (v) => srvSet(tpv, v));
      tpv.addEventListener('change', () => p._set(cur()));
      hideCell(tpv);
      box.append(item('srv-vis-wide', 'srv.vis.view', 'thirdPersonView', p));
    } else {
      pick('disable3rdPerson', 'srv.vis.view', [
        { v: 0, art: () => srvViewSVG(false), title: t('srv.vis.view.3rd'), sub: t('srv.vis.view.3rd.sub') },
        { v: 1, art: () => srvViewSVG(true), title: t('srv.vis.view.1st'), sub: t('srv.vis.view.1st.sub') },
      ]);
    }
    pick('disableCrosshair', 'srv.vis.cross', [
      { v: 0, art: () => srvCrossSVG(true), title: t('srv.vis.cross.on'), sub: t('srv.vis.cross.on.sub') },
      { v: 1, art: () => srvCrossSVG(false), title: t('srv.vis.cross.off'), sub: t('srv.vis.cross.off.sub') },
    ]);
    // cfggameplay.json's own lighting wins when it is on: the Gameplay page
    // has the picture then, and this field keeps its "set there" note.
    const light = srvField(card, 'lightingConfig');
    if (light && !gameplayOn) {
      const cur = () => Math.max(0, Math.min(3, parseInt(light.value, 10) || 0));
      const wrap = h('div');
      const draw = () => wrap.replaceChildren(gpNightPicker(cur(), (n) => srvSet(light, n)));
      draw();
      light.addEventListener('change', draw);
      hideCell(light);
      box.append(item('srv-vis-night', 'gp.light.title', 'lightingConfig', wrap));
    }
    const von = srvField(card, 'disableVoN');
    const q = srvField(card, 'vonCodecQuality');
    if (von && q) {
      const art = h('div', { class: 'gl-vis-art' });
      const say = h('p', { class: 'gl-vis-say' });
      const on = h('input', { type: 'checkbox', class: 'switch', 'aria-label': t('srv.vis.von') });
      const sl = h('input', { type: 'range', class: 'wslider', min: '0', max: '30', step: '1', 'aria-label': t('cfg.vonCodecQuality') });
      // DayZ uses 20 when the file leaves it out.
      const qv = () => { const n = parseInt(q.value, 10); return Number.isFinite(n) ? Math.max(0, Math.min(30, n)) : 20; };
      const paint = () => {
        const off = von.checked;
        art.innerHTML = srvVoiceSVG(off, qv());
        say.textContent = off ? t('srv.vis.von.off') : t('srv.vis.von.on').replace('{q}', qv());
        on.checked = !off;
        sl.value = String(qv());
        sl.disabled = off;
        sl.style.setProperty('--val', (qv() / 30 * 100) + '%');
      };
      on.onchange = () => srvSet(von, !on.checked);
      sl.oninput = () => { q.value = sl.value; q.dispatchEvent(new Event('input', { bubbles: true })); paint(); };
      von.addEventListener('change', paint);
      q.addEventListener('input', paint);
      paint();
      hideCell(von);
      hideCell(q);
      box.append(item('srv-vis-tile', 'srv.vis.von', 'disableVoN · vonCodecQuality', h('div', { class: 'gl-vis-tile' }, [
        art, say,
        h('label', { class: 'inline-switch' }, [on, h('span', { text: t('srv.vis.von.switch') })]),
        h('label', { class: 'gl-vis-sl' }, [h('span', { text: t('cfg.vonCodecQuality') }), sl]),
      ])));
    }
  } else if (groupId === 'storage') {
    const conc = srvField(card, 'loginQueueConcurrentPlayers');
    const wait = srvField(card, 'loginQueueMaxPlayers');
    if (conc && wait) {
      const art = h('div', { class: 'gl-vis-art' });
      const say = h('p', { class: 'gl-vis-say' });
      // DayZ's own values when the file leaves them out: 5 at once, 500 waiting.
      const num = (el, d) => { const n = parseInt(el.value, 10); return Number.isFinite(n) && n > 0 ? n : d; };
      const paint = () => {
        art.innerHTML = srvQueueSVG(num(conc, 5), num(wait, 500));
        say.textContent = t('srv.vis.queue').replace('{at}', num(conc, 5)).replace('{wait}', num(wait, 500));
      };
      conc.addEventListener('input', paint);
      wait.addEventListener('input', paint);
      paint();
      box.append(item('srv-vis-tile', 'srv.vis.queue.title', '', h('div', { class: 'gl-vis-tile' }, [art, say])));
    }
  }
  if (!box.childElementCount) return;
  const title = section.querySelector('.cfg-group-title');
  // The group's cfggameplay.json note stays on top, full width.
  const note = section.querySelector(':scope > .cfg-override-note');
  const anchor = note || title;
  if (anchor) anchor.after(box); else section.prepend(box);
  // A picture tile (voice, login queue) stands beside the group's own
  // fields, not alone on a row of its own with the fields below it.
  const tile = box.querySelector(':scope > .srv-vis-tile');
  const rest = [...section.children].filter(el => el !== box && el !== title && el !== note);
  if (tile && rest.some(el => !el.classList.contains('cfg-hidden'))) {
    const fields = h('div', { class: 'srv-vis-fields' });
    const side = h('div', { class: 'srv-vis-side' }, [tile, fields]);
    box.after(side);
    fields.append(...rest);
    if (!box.childElementCount) box.remove();
  }
}

// ----------------------------------------------------------- Gameplay page

// gpTempChart draws the year's lowest and highest temperatures (WorldsData)
// as a band over the months; read() returns [min[12], max[12]] at draw time.
function gpTempChart(read, months) {
  const el = h('div', { class: 'gp-temps', 'data-gpvis': '1' });
  // Drawn at the width it has, so the labels keep their size on a phone.
  let drawnW = 0;
  if (typeof ResizeObserver === 'function') {
    let tmr = 0;
    new ResizeObserver(() => {
      clearTimeout(tmr);
      tmr = setTimeout(() => { if (el.isConnected && Math.abs(el.clientWidth - drawnW) > 24) el._redraw(); }, 80);
    }).observe(el);
  }
  el._redraw = () => {
    const [lo, hi] = read();
    if (!Array.isArray(lo) || !Array.isArray(hi) || lo.length < 12 || hi.length < 12) { el.replaceChildren(); return; }
    const all = [...lo, ...hi].map(Number).filter(Number.isFinite);
    if (!all.length) { el.replaceChildren(); return; }
    const top = Math.ceil((Math.max(...all) + 3) / 5) * 5, bot = Math.floor((Math.min(...all) - 3) / 5) * 5;
    drawnW = el.clientWidth;
    const W = drawnW > 100 ? Math.max(300, drawnW - 26) : 900, H = W < 560 ? 190 : 200, L = 38, R = 10, T = 12, B = 28;
    const every = W < 420 ? 3 : W < 640 ? 2 : 1; // month names that fit
    const X = (i) => L + (W - L - R) * (i + 0.5) / 12;
    const Y = (v) => T + (H - T - B) * (top - v) / Math.max(1, top - bot);
    let grid = '';
    for (let v = bot; v <= top; v += 5) {
      grid += `<line x1="${L}" x2="${W - R}" y1="${Y(v).toFixed(1)}" y2="${Y(v).toFixed(1)}" class="gpt-grid${v === 0 ? ' zero' : ''}"/>` +
        `<text x="${L - 6}" y="${(Y(v) + 3.5).toFixed(1)}" text-anchor="end" class="gpt-ax">${v}°</text>`;
    }
    const line = (arr) => arr.map((v, i) => `${i ? 'L' : 'M'}${X(i).toFixed(1)} ${Y(Number(v)).toFixed(1)}`).join(' ');
    const band = line(hi) + ' ' + lo.map((v, i) => `L${X(11 - i).toFixed(1)} ${Y(Number(lo[11 - i])).toFixed(1)}`).join(' ') + ' Z';
    const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
    const dots = (arr, cls) => arr.map((v, i) => `<circle cx="${X(i).toFixed(1)}" cy="${Y(Number(v)).toFixed(1)}" r="3" class="${cls}"><title>${esc(months[i])}: ${esc(v)}°C</title></circle>`).join('');
    const labels = months.map((m, i) => i % every ? '' : `<text x="${X(i).toFixed(1)}" y="${H - 8}" text-anchor="middle" class="gpt-ax">${esc(m)}</text>`).join('');
    el.innerHTML = `<div class="gp-temps-head"><b>${esc(t('gp.vis.temps'))}</b>
      <span class="gp-temps-leg"><i class="hi"></i>${esc(t('gp.environmentMaxTemps'))}</span>
      <span class="gp-temps-leg"><i class="lo"></i>${esc(t('gp.environmentMinTemps'))}</span></div>
      <svg viewBox="0 0 ${W} ${H}" class="gp-temps-svg" role="img" aria-label="${esc(t('gp.vis.temps'))}">
      ${grid}<path d="${band}" class="gpt-band"/><path d="${line(hi)}" class="gpt-hi"/><path d="${line(lo)}" class="gpt-lo"/>
      ${dots(hi, 'gpt-dot-hi')}${dots(lo, 'gpt-dot-lo')}${labels}</svg>`;
  };
  el._redraw();
  return el;
}

// gpStaminaTile: how long a player sprints with a given load, from the
// StaminaData numbers (read(key) gives the value in force) and the game's own
// constants (4 stamina a second sprinting upright, 1 crouched; 1.75 a kg
// over the limit off the bar; 4 a second back walking, 2 jogging).
function gpStaminaTile(read) {
  const el = h('div', { class: 'gp-stam', 'data-gpvis': '1' });
  el._redraw = () => {
    const num = (k, d) => { const v = Number(read(k)); return Number.isFinite(v) ? v : d; };
    const max = Math.max(1, num('staminaMax', 100));
    const limit = num('staminaWeightLimitThreshold', 6000);
    const pen = num('staminaKgToStaminaPercentPenalty', 1.75);
    const minCap = num('staminaMinCap', 5);
    const erc = num('sprintStaminaModifierErc', 1);
    const cro = num('sprintStaminaModifierCro', 1);
    const cap = (kg) => kg * 1000 >= limit ? Math.max(max - (kg * 1000 - limit) / 1000 * pen, minCap) : max;
    const secs = (c, rate) => rate > 0 ? String(Math.round(c / rate)) : '∞';
    const rows = [0, 10, 20, 30].map(kg => {
      const c = cap(kg);
      return h('div', { class: 'gp-stam-row' }, [
        h('span', { class: 'gp-stam-kg', text: kg ? t('gp.vis.stam.kg').replace('{kg}', kg) : t('gp.vis.stam.none') }),
        h('span', { class: 'gp-stam-bar' }, h('i', { style: { width: Math.max(2, Math.min(100, c / max * 100)) + '%' } })),
        h('b', { class: 'gp-stam-s', text: t('gp.vis.stam.secs').replace('{s}', secs(c, 4 * erc)) }),
      ]);
    });
    el.replaceChildren(
      h('div', { class: 'gp-stam-head' }, [h('b', { text: t('gp.vis.stam') })]),
      ...rows,
      h('p', { class: 'hint', text: t('gp.vis.stam.note').replace('{c}', secs(max, 1 * cro)).replace('{w}', secs(max, 4)).replace('{j}', secs(max, 2)) }),
    );
  };
  el._redraw();
  return el;
}
