// Copyright (c) 2026 Aristarh Ucolov.
//
// Pieces of the Gameplay form (Views.gameplay) that are easier seen than
// read: what a map switch means for players (a line under it), the map as
// players get it (the mission's own map, beside the map switches), and the
// temperatures through the year as one range per month with its two numbers
// under it. Every setting stays in one place: the form.

// The monthly temperatures vanilla DayZ 1.29 ships per map
// (WorldsData.environmentMinTemps / environmentMaxTemps).
const GP_VANILLA_TEMPS = {
  chernarus: [[-3, -2, 0, 4, 9, 14, 18, 17, 13, 11, 9, 0], [3, 5, 7, 14, 19, 24, 26, 25, 18, 14, 10, 5]],
  livonia: [[-7, -7.4, -4.1, 1.5, 7, 11.3, 20.4, 19.1, 18, 5.3, 0.8, -3.6], [-2.5, -2.1, 2.3, 9, 15.5, 19.4, 25, 22, 21, 10.5, 4.2, 0.1]],
  sakhal: [[-6.5, -9.5, -6.5, -9.5, 2, 6, 9, 10, 6, 1, -5, -10], [-3, -5, -3, -5, 9, 14, 16, 17, 14, 8, 1, -3]],
};

// What a switch means for players, on and off: a line under the switch.
// The respawn ones are "disable…" switches, so their on is the dialog off.
const GP_SUBS = {
  displayPlayerPosition: ['gpc.map.pos.on', 'gpc.map.pos.off'],
  ignoreMapOwnership: ['gpc.map.own.on', 'gpc.map.own.off'],
  ignoreNavItemsOwnership: ['gpc.map.navItems.on', 'gpc.map.navItems.off'],
  displayNavInfo: ['gpc.map.navInfo.on', 'gpc.map.navInfo.off'],
  hitDirectionOverrideEnabled: ['gpc.hit.own.on', 'gpc.hit.own.off'],
  hitIndicationPostProcessEnabled: ['gpc.hit.flash.on', 'gpc.hit.flash.off'],
  disableRespawnDialog: ['gpc.night.dialog.off', 'gpc.night.dialog.on'],
  disableRespawnInUnconsciousness: ['gpc.night.uncon.off', 'gpc.night.uncon.on'],
};

// gpMapPreview: the mission's map as a player gets it — "needs a map in your
// hands" or not, their own position, the navigation readout. read(key) gives
// a MapData value (and use3DMap). Redrawn by the form after every edit
// (data-gpvis / _redraw).
function gpMapPreview(map, read) {
  const m = map || {};
  const pic = h('div', { class: 'gpc-map-pic' });
  if (m.hasImage && m.key) {
    pic.append(h('img', { src: srvUrl('/api/map/image?map=' + encodeURIComponent(m.key) + (m.imageVer ? '&v=' + m.imageVer : '')), alt: '', loading: 'lazy' }));
  } else if (typeof mapThumb === 'function') {
    pic.append(mapThumb(m.key, 280, m.name || '', 0));
  }
  const badge = h('span', { class: 'gpc-map-badge' });
  const me = h('span', { class: 'gpc-map-me', 'aria-hidden': 'true' });
  const readout = h('span', { class: 'gpc-map-nav mono' });
  const box = h('div', { class: 'gpc-map', 'data-gpvis': '1', 'aria-hidden': 'true' }, [h('div', { class: 'gpc-map-stage' }, [pic, me]), badge, readout]);
  box._redraw = () => {
    const free = !!read('ignoreMapOwnership');
    box.classList.toggle('held', !!read('use3DMap'));
    me.hidden = !read('displayPlayerPosition');
    badge.replaceChildren(h('span', { html: svgIcon(free ? 'i-livemap' : 'i-pin', 12) }), h('span', { text: t(free ? 'gpc.map.badge.free' : 'gpc.map.badge.item') }));
    readout.hidden = !read('displayNavInfo');
    readout.textContent = '045° · 7214 / 3568' + (read('ignoreNavItemsOwnership') ? '' : ' · ' + t('gpc.map.withItems'));
  };
  box._redraw();
  return box;
}

// gpTempsEditor: the twelve months as ranges, with their highest and lowest
// temperature under each. io = { read() → [min[], max[]] | null,
// write(min, max), months, vanilla ([min, max] | null), disabled }.
function gpTempsEditor(io) {
  const body = h('div', { class: 'gpc-temps-body' });
  const write = (lo, hi) => io.write(lo.map(v => +Number(v).toFixed(1)), hi.map(v => +Number(v).toFixed(1)));
  const shift = (d) => { const cur = io.read(); if (cur) { write(cur[0].map(v => v + d), cur[1].map(v => v + d)); paint(); } };
  const btns = h('div', { class: 'gpc-temp-btns' }, [
    h('button', { type: 'button', class: 'secondary small', disabled: io.disabled, text: t('gpc.temps.colder'), onclick: () => shift(-3) }),
    h('button', { type: 'button', class: 'secondary small', disabled: io.disabled, text: t('gpc.temps.warmer'), onclick: () => shift(3) }),
    io.vanilla ? h('button', { type: 'button', class: 'secondary small', disabled: io.disabled, onclick: () => { write(io.vanilla[0], io.vanilla[1]); paint(); } },
      [h('span', { html: svgIcon('i-refresh', 13) }), h('span', { text: t('gpc.temps.vanilla') })]) : null,
  ].filter(Boolean));
  let built = null;
  const build = () => {
    const cols = h('div', { class: 'gpc-temp-cols' });
    const zero = h('div', { class: 'gpc-temp-zero' }, h('span', { text: '0°' }));
    const items = io.months.map((mName, i) => {
      const bar = h('div', { class: 'gpc-temp-bar' });
      const hiL = h('span', { class: 'gpc-temp-hi' }), loL = h('span', { class: 'gpc-temp-lo' });
      const inHi = h('input', { type: 'number', step: '0.1', class: 'gpc-temp-in', disabled: io.disabled, 'aria-label': t('gpc.temps.max') + ' — ' + mName });
      const inLo = h('input', { type: 'number', step: '0.1', class: 'gpc-temp-in', disabled: io.disabled, 'aria-label': t('gpc.temps.min') + ' — ' + mName });
      const edit = () => {
        const cur = io.read();
        if (!cur) return;
        const a = Number(inLo.value), b = Number(inHi.value);
        if (inLo.value.trim() === '' || inHi.value.trim() === '' || Number.isNaN(a) || Number.isNaN(b)) return;
        cur[0][i] = a; cur[1][i] = b;
        write(cur[0], cur[1]);
        paint();
      };
      inHi.addEventListener('input', edit);
      inLo.addEventListener('input', edit);
      cols.append(h('div', { class: 'gpc-temp-col' }, [h('div', { class: 'gpc-temp-track' }, [hiL, bar, loL])]));
      return { bar, hiL, loL, inHi, inLo };
    });
    const names = h('div', { class: 'gpc-temp-row gpc-temp-names' }, io.months.map(m => h('span', { text: m })));
    return { items, zero, el: h('div', { class: 'gpc-temps' }, [
      h('div', { class: 'gpc-temp-plot' }, [zero, cols]), names,
      h('div', { class: 'gpc-temp-inrow' }, [h('span', { class: 'gpc-temp-rl', text: t('gpc.temps.max') }), h('div', { class: 'gpc-temp-row' }, items.map(x => x.inHi))]),
      h('div', { class: 'gpc-temp-inrow' }, [h('span', { class: 'gpc-temp-rl', text: t('gpc.temps.min') }), h('div', { class: 'gpc-temp-row' }, items.map(x => x.inLo))]),
    ]) };
  };
  function paint() {
    const cur = io.read();
    if (!cur) {
      built = null;
      btns.hidden = true;
      body.replaceChildren(h('div', { class: 'info-bar gpc-temps-none' }, [
        h('span', { class: 'grow', text: t('gpc.temps.none') }),
        h('button', { type: 'button', class: 'secondary small', disabled: io.disabled, text: t('gpc.temps.own'),
          onclick: () => { const v = io.vanilla || GP_VANILLA_TEMPS.chernarus; write(v[0], v[1]); paint(); } }),
      ]));
      return;
    }
    btns.hidden = false;
    if (!built) { built = build(); body.replaceChildren(built.el); }
    const all = cur[0].concat(cur[1]);
    const top = Math.max(30, Math.ceil(Math.max(...all) / 5) * 5 + 5), bot = Math.min(-10, Math.floor(Math.min(...all) / 5) * 5 - 5);
    const y = (v) => ((top - v) / (top - bot)) * 100;
    built.zero.style.top = y(0) + '%';
    built.items.forEach((x, i) => {
      const lo = Math.min(cur[0][i], cur[1][i]), hi = Math.max(cur[0][i], cur[1][i]);
      x.bar.style.top = y(hi) + '%';
      x.bar.style.height = Math.max(1.5, y(lo) - y(hi)) + '%';
      x.bar.style.setProperty('--warm', String(Math.max(0, Math.min(1, (hi + 5) / 35))));
      x.hiL.style.top = 'calc(' + y(hi) + '% - 17px)';
      x.loL.style.top = 'calc(' + y(lo) + '% + 3px)';
      x.hiL.textContent = hi + '°';
      x.loL.textContent = lo + '°';
      if (document.activeElement !== x.inHi) x.inHi.value = String(cur[1][i]);
      if (document.activeElement !== x.inLo) x.inLo.value = String(cur[0][i]);
    });
  }
  paint();
  return h('div', { class: 'gp2-field wide gpc-temps-field', 'data-search': (t('gpc.temps.title') + ' environmentMinTemps environmentMaxTemps').toLowerCase() }, [
    h('div', { class: 'cfg-label' }, [h('label', { text: t('gpc.temps.title') }), h('span', { class: 'gp2-keyline' }, [h('code', { class: 'cfg-key', text: 'environmentMinTemps · environmentMaxTemps' })])]),
    h('p', { class: 'hint gpc-temps-hint', text: t('gpc.temps.hint') }),
    btns, body,
    h('p', { class: 'hint', text: t('gpc.temps.foot') }),
  ]);
}
