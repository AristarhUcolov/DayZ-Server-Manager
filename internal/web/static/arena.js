// Copyright (c) 2026 Aristarh Ucolov.
//
// The Arena — rounds of deathmatch on a circle of the map — and the Safe
// zones — no player-versus-player damage inside, a fresh character protected
// for a few seconds. Both run in the panel's server-side mod (players
// download nothing; internal/app/arena.go): their settings are written for it
// at once; the arena's are read at every round, the zones' every minute;
// switching either on or off takes a server restart.

const ARENA_MODES = [['ffa', 'i-skull'], ['tdm', 'i-players'], ['lms', 'i-shield'], ['gungame', 'i-c-mag'], ['koth', 'i-flag']];

// arenaMapTools: a circle on the map with a draggable centre and an edge
// handle that keeps clear of the centre on a small circle (the zones' way).
function arenaCircle(gm, layer, c, opts) {
  const toS = (m) => m / gm.size * gm.S;
  const dot = gm.ptR(4), hr = gm.ptR(6);
  const [cx, cy] = gm.w2s(c.x(), c.z());
  const g = svgEl('g', { class: opts.cls }, layer);
  const disc = svgEl('circle', { cx, cy, r: Math.max(toS(c.r()), dot), class: opts.cls + '-c' }, g);
  let label = null;
  if (opts.label) {
    label = svgEl('text', { x: cx, y: cy - Math.max(toS(c.r()), dot) - gm.px(4), class: 'zone-label', 'text-anchor': 'middle', 'font-size': gm.px(11) }, g);
    label.textContent = opts.label;
  }
  const centre = svgEl('circle', { cx, cy, r: hr, class: opts.cls + '-centre' }, g);
  const place = () => {
    const [nx, ny] = gm.w2s(c.x(), c.z());
    const rr = Math.max(toS(c.r()), dot);
    disc.setAttribute('cx', nx); disc.setAttribute('cy', ny); disc.setAttribute('r', rr);
    centre.setAttribute('cx', nx); centre.setAttribute('cy', ny);
    if (label) { label.setAttribute('x', nx); label.setAttribute('y', ny - rr - gm.px(4)); }
    if (handle) { const [hx, hy] = handleAt(); handle.setAttribute('cx', hx); handle.setAttribute('cy', hy); }
  };
  const clear = hr * 2.6;
  const handleAt = () => { const [hx, hy] = gm.w2s(c.x(), c.z()); return [hx + Math.max(toS(c.r()), clear), hy]; };
  let handle = null;
  mapPointDrag(gm, centre, {
    locked: opts.locked,
    onMove: (wx, wz) => { c.move(Math.round(wx), Math.round(wz)); place(); if (opts.readout) opts.readout.textContent = 'X ' + Math.round(wx) + ' · Z ' + Math.round(wz); },
    onEnd: (moved) => { if (opts.onPick) opts.onPick(); if (moved) opts.changed(); },
    onDelete: opts.onDelete,
  });
  // A click on the circle picks it too (the centre's press is the drag's).
  if (opts.onPick) disc.addEventListener('click', () => opts.onPick());
  if (opts.resize && !(opts.locked && opts.locked())) {
    const [ex, ey] = handleAt();
    handle = svgEl('circle', { cx: ex, cy: ey, r: hr, class: 'zone-handle' }, g);
    let from = null;
    handle.addEventListener('pointerdown', (e) => {
      const [wx, wz] = clientToWorld(gm, e);
      from = { d: Math.hypot(wx - c.x(), wz - c.z()), r: c.r() };
    });
    mapPointDrag(gm, handle, {
      onMove: (wx, wz) => {
        const d = Math.hypot(wx - c.x(), wz - c.z());
        c.resize(Math.max(opts.min || 5, Math.round(from ? from.r + (d - from.d) : d)));
        place();
        if (opts.readout) opts.readout.textContent = t('arena.radius') + ': ' + Math.round(c.r()) + ' ' + t('unit.m');
      },
      onEnd: (moved) => { from = null; if (moved) opts.changed(); },
    });
  }
  return g;
}

// The map's visible middle in metres (where a button adds a new thing).
function mapViewCentre(gm) {
  const vb = gm.svg.viewBox && gm.svg.viewBox.baseVal;
  if (!vb || !vb.width) return gm.s2w(gm.S / 2, gm.S / 2);
  return gm.s2w(vb.x + vb.width / 2, vb.y + vb.height / 2);
}

Views.arena = async (root) => {
  const myNav = _navSeq;
  root.append(pageHeader('nav.arena', 'arena.subtitle'));
  let d;
  try { d = await api.get('/api/arena'); }
  catch (e) { handleErr(e); return; }
  if (myNav !== _navSeq) return;
  const newPlace = () => ({ name: '', centerX: 0, centerZ: 0, radius: 150, spawns: [], hillRadius: 25 });
  // Places are the arenas of the rotation; a new arena page starts with one.
  const fresh = (a) => {
    const o = JSON.parse(JSON.stringify(a));
    o.gunGame = o.gunGame || [];
    o.places = (o.places || []).map(p => Object.assign(p, { spawns: p.spawns || [] }));
    if (!o.places.length) o.places.push(newPlace());
    o.rotate = o.rotate || '';
    o.perPlace = o.perPlace || 1;
    return o;
  };
  let ar = fresh(d.arena);
  let saved = JSON.stringify(ar);
  const isDirty = () => JSON.stringify(ar) !== saved;
  root._isDirty = isDirty;
  let sel = 0; // the arena edited on the map
  const P = () => ar.places[Math.min(sel, ar.places.length - 1)];
  const placed = (p) => !!(p && (p.centerX || p.centerZ));
  const placeName = (p, i) => (p.name || '').trim() || t('arena.place.n').replace('{n}', i + 1);

  // ---- on / off
  const onSw = h('input', { type: 'checkbox', class: 'switch', 'aria-label': t('arena.enabled') });
  onSw.checked = !!ar.enabled;
  onSw.onchange = () => { ar.enabled = onSw.checked; changed(); };
  const live = h('div', { class: 'arena-live' });
  root.append(h('section', { class: 'card arena-status' }, [
    cardTitle('i-arena', 'arena.title'),
    h('label', { class: 'msg-switch-card' }, [onSw, h('span', { class: 'msg-switch-txt' }, [h('b', { i18n: 'arena.enabled' }), h('small', { class: 'hint', i18n: 'arena.enabled.hint' })])]),
    h('div', { class: 'warning-bar arena-warn' }, [
      h('span', { class: 'grow', i18n: 'arena.warn' }),
      h('button', { type: 'button', class: 'secondary small', i18n: 'arena.backups', onclick: () => navigate('settings/backups') }),
    ]),
    live,
  ]));

  // ---- the mode
  const modes = h('div', { class: 'arena-modes', role: 'radiogroup', 'aria-label': t('arena.mode.title') });
  function drawModes() {
    modes.replaceChildren(...ARENA_MODES.map(([m, ic]) => h('button', {
      type: 'button', class: 'arena-mode' + (ar.mode === m ? ' on' : ''), role: 'radio', 'aria-checked': String(ar.mode === m),
      onclick: () => { ar.mode = m; changed(); },
    }, [
      h('span', { class: 'arena-mode-ico', 'aria-hidden': 'true', html: svgIcon(ic, 18) }),
      h('span', { class: 'arena-mode-txt' }, [h('b', { i18n: 'arena.mode.' + m }), h('small', { i18n: 'arena.mode.' + m + '.desc' })]),
    ])));
  }
  root.append(h('section', { class: 'card' }, [cardTitle('i-sliders', 'arena.mode.title'), modes]));

  // ---- the arenas of the rotation: their order, which one is on the map
  const placeList = h('div', { class: 'arena-places', role: 'list' });
  const rotSel = h('select', { 'aria-label': t('arena.rotate.title') }, [
    h('option', { value: '', text: t('arena.rotate.order') }),
    h('option', { value: 'random', text: t('arena.rotate.random') }),
  ]);
  rotSel.onchange = () => { ar.rotate = rotSel.value; changedSoft(); };
  const perIn = h('input', { type: 'number', min: '1', max: '50', step: '1', class: 'arena-num', 'aria-label': t('arena.rotate.per') });
  perIn.addEventListener('input', () => { const v = Number(perIn.value); if (v >= 1 && v <= 50) { ar.perPlace = Math.round(v); changedSoft(); } });
  const rotRow = h('div', { class: 'arena-rot' });
  let dragFrom = -1;
  const selectPlace = (i, focus) => {
    sel = i;
    changed();
    const p = P();
    if (focus && placed(p)) gm.focus(p.centerX, p.centerZ, Math.max(gm.S / 40, p.radius / gm.size * gm.S * 3));
  };
  // Moves an arena in the order; the one on the map stays selected.
  const movePlace = (from, to) => {
    if (from === to || from < 0) return;
    const cur = P();
    const [it] = ar.places.splice(from, 1);
    ar.places.splice(to > from ? to - 1 : to, 0, it);
    sel = Math.max(0, ar.places.indexOf(cur));
    changed();
  };
  function drawPlaces() {
    const n = ar.places.length;
    placeList.replaceChildren(...ar.places.map((p, i) => {
      const name = h('input', { type: 'text', value: p.name || '', maxlength: '40', placeholder: placeName({}, i), 'aria-label': t('arena.place.name') });
      name.addEventListener('input', () => { p.name = name.value; changedSoft(); });
      name.addEventListener('focus', () => { if (sel !== i) { sel = i; render(); markSel(); drawTools(); } });
      const on = h('input', { type: 'checkbox', class: 'switch', 'aria-label': t('arena.place.inRotation') });
      on.checked = !p.off;
      on.onchange = () => { p.off = !on.checked; if (!p.off) delete p.off; changedSoft(); drawPlaces(); };
      const grip = h('span', { class: 'arena-place-grip', draggable: 'true', title: t('arena.place.drag'), 'aria-hidden': 'true', text: '⋮⋮' });
      const row = h('div', { class: 'arena-place' + (i === sel ? ' sel' : '') + (p.off ? ' off' : ''), role: 'listitem' }, [
        grip,
        h('button', { type: 'button', class: 'arena-place-n', title: t('arena.place.show'), 'aria-label': t('arena.place.show') + ': ' + placeName(p, i),
          text: String(i + 1), onclick: () => selectPlace(i, true) }),
        name,
        h('span', { class: 'hint arena-place-info', text: placed(p) ? tn('arena.spawns.n', { n: p.spawns.length }) : t('arena.place.unplaced') }),
        h('label', { class: 'inline-switch', title: t('arena.place.inRotation') }, [on, h('span', { class: 'arena-place-on', i18n: 'arena.place.inRotation' })]),
        h('button', { type: 'button', class: 'icon-btn', title: t('msgs.up'), 'aria-label': t('msgs.up'), disabled: i === 0, html: svgIcon('i-arrow-up', 14),
          onclick: () => movePlace(i, i - 1) }),
        h('button', { type: 'button', class: 'icon-btn', title: t('msgs.down'), 'aria-label': t('msgs.down'), disabled: i === n - 1, html: svgIcon('i-arrow-down', 14),
          onclick: () => movePlace(i, i + 2) }),
        h('button', { type: 'button', class: 'icon-btn', title: t('action.delete'), 'aria-label': t('action.delete') + ': ' + placeName(p, i), disabled: n === 1, html: svgIcon('i-trash', 14),
          onclick: async () => {
            if (p.spawns.length && !(await confirmModal(t('arena.place.deleteConfirm').replace('{name}', placeName(p, i)), { danger: true, okText: t('action.delete') }))) return;
            ar.places.splice(i, 1);
            sel = Math.min(sel > i ? sel - 1 : sel, ar.places.length - 1);
            changed();
          } }),
      ]);
      // Rows are reordered by dragging their grip (the name stays typeable).
      grip.addEventListener('dragstart', (e) => {
        dragFrom = i;
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData('text/plain', String(i));
        try { e.dataTransfer.setDragImage(row, 16, 16); } catch { /* old browsers */ }
        row.classList.add('dragging');
      });
      grip.addEventListener('dragend', () => {
        dragFrom = -1;
        for (const r of placeList.children) r.classList.remove('dragging', 'drop-above', 'drop-below');
      });
      const below = (e) => { const r = row.getBoundingClientRect(); return e.clientY > r.top + r.height / 2; };
      row.addEventListener('dragover', (e) => {
        if (dragFrom < 0) return;
        e.preventDefault();
        e.dataTransfer.dropEffect = 'move';
        const b = below(e);
        row.classList.toggle('drop-above', !b);
        row.classList.toggle('drop-below', b);
      });
      row.addEventListener('dragleave', () => row.classList.remove('drop-above', 'drop-below'));
      row.addEventListener('drop', (e) => {
        if (dragFrom < 0) return;
        e.preventDefault();
        movePlace(dragFrom, i + (below(e) ? 1 : 0));
      });
      row.addEventListener('click', (e) => {
        if (e.target.closest('input, button, label, .arena-place-grip')) return;
        selectPlace(i, true);
      });
      return row;
    }));
    rotSel.value = ar.rotate || '';
    perIn.value = String(ar.perPlace || 1);
    const many = ar.places.filter(p => !p.off).length > 1;
    rotRow.replaceChildren(...(many ? [
      h('label', { class: 'arena-rot-f' }, [h('span', { i18n: 'arena.rotate.title' }), rotSel]),
      h('label', { class: 'arena-rot-f' }, [h('span', { i18n: 'arena.rotate.per' }), perIn]),
    ] : [h('p', { class: 'hint', i18n: 'arena.rotate.single' })]));
    applyI18n();
  }
  const markSel = () => { [...placeList.children].forEach((r, i) => r.classList.toggle('sel', i === sel)); };
  const addPlace = h('button', { type: 'button', class: 'secondary small', disabled: ar.places.length >= 20, onclick: () => {
    if (ar.places.length >= 20) return;
    ar.places.push(newPlace());
    sel = ar.places.length - 1;
    tool = 'spawn';
    changed();
    toast(t('arena.place.addHint'), 'ok');
  } }, [h('span', { html: svgIcon('i-plus', 14) }), h('span', { i18n: 'arena.place.add' })]);
  root.append(h('section', { class: 'card arena-places-card' }, [
    cardTitle('i-repeat', 'arena.places.title'),
    h('p', { class: 'hint', i18n: 'arena.places.hint' }),
    placeList,
    h('div', { class: 'row arena-places-foot' }, [addPlace, h('span', { class: 'grow' }), rotRow]),
  ]));

  // ---- the map: every arena, the selected one editable
  const gm = buildGameMap(d.map, { onImageChange: () => navigate('arena') });
  gm.svg.classList.add('gm-edit', 'arena-map');
  const readout = h('div', { class: 'map-readout' });
  // A click on the map adds a spawn point; the other tools place one thing
  // and hand back to it.
  let tool = 'spawn';
  let spawnTeam = 1;
  const tools = h('div', { class: 'seg arena-tools', role: 'group', 'aria-label': t('arena.tools') });
  const teamSel = h('select', { class: 'arena-team', 'aria-label': t('arena.team') }, [1, 2, 0].map(n => h('option', { value: String(n), text: t('arena.team.' + n) })));
  teamSel.value = '1';
  teamSel.onchange = () => { spawnTeam = Number(teamSel.value); };
  const radiusIn = h('input', { type: 'number', min: '20', max: '3000', step: '5', class: 'arena-num', 'aria-label': t('arena.radius') });
  radiusIn.addEventListener('input', () => { const v = Number(radiusIn.value); if (v >= 20 && v <= 3000) { P().radius = v; changedSoft(); } });
  const hillIn = h('input', { type: 'number', min: '5', max: '500', step: '1', class: 'arena-num', 'aria-label': t('arena.f.hillRadius') });
  hillIn.addEventListener('input', () => { const v = Number(hillIn.value); if (v >= 5 && v <= 500) { P().hillRadius = v; changedSoft(); } });
  const hillLabel = h('label', { class: 'arena-radius' }, [h('span', { i18n: 'arena.f.hillRadius' }), hillIn]);
  const editing = h('b', { class: 'arena-editing' });
  const counts = h('span', { class: 'hint' });
  function drawTools() {
    const ids = [['spawn', 'arena.tool.spawn', 'i-plus'], ['center', 'arena.tool.center', 'i-pin']];
    if (ar.mode === 'lms') ids.push(['lobby', 'arena.tool.lobby', 'i-clock']);
    if (ar.mode === 'koth') ids.push(['hill', 'arena.tool.hill', 'i-flag']);
    if (!ids.some(x => x[0] === tool)) tool = 'spawn';
    tools.replaceChildren(...ids.map(([id, key, ic]) => h('button', {
      type: 'button', class: 'seg-btn' + (tool === id ? ' active' : ''), 'aria-pressed': String(tool === id),
      onclick: () => { tool = tool === id ? 'spawn' : id; drawTools(); },
    }, [h('span', { html: svgIcon(ic, 14) }), h('span', { i18n: key })])));
    teamSel.hidden = !(ar.mode === 'tdm' && tool === 'spawn');
    hillLabel.hidden = ar.mode !== 'koth';
    gm.svg.dataset.tool = placed(P()) ? tool : 'center';
    radiusIn.value = String(P().radius);
    hillIn.value = String(P().hillRadius || 25);
    editing.textContent = placeName(P(), sel);
    counts.textContent = placed(P()) ? tn('arena.spawns.n', { n: P().spawns.length }) : t('arena.place.unplaced');
    applyI18n();
  }
  gm.svg.addEventListener('click', (e) => {
    // Another arena's circle (or its centre): edit that one.
    const other = e.target.closest('.arena-g.other');
    if (other) { selectPlace(Number(other.dataset.i), false); return; }
    if (e.target.closest('.arena-pt, .zone-handle, .arena-g-centre, .arena-hill-centre, .arena-lobby')) return;
    const [wx, wz] = clientToWorld(gm, e);
    if (wx < 0 || wz < 0 || wx > gm.size || wz > gm.size) return;
    const x = Math.round(wx), z = Math.round(wz);
    const p = P();
    if (!placed(p) || tool === 'center') {
      // A new arena: the map closes in on it, so its points are easy to put.
      if (!placed(p)) setTimeout(() => gm.focus(x, z, Math.max(gm.S / 40, p.radius / gm.size * gm.S * 4)), 0);
      p.centerX = x; p.centerZ = z;
    } else if (tool === 'spawn') {
      p.spawns.push(ar.mode === 'tdm' && spawnTeam ? { x, z, team: spawnTeam } : { x, z });
    } else if (tool === 'lobby') {
      p.lobby = { x, z };
    } else if (tool === 'hill') {
      p.hillX = x; p.hillZ = z;
    }
    tool = 'spawn';
    changed();
  });
  function render() {
    gm.layer.innerHTML = '';
    const dot = gm.ptR(4.5);
    // The other arenas first, dimmed: a click on one edits it.
    ar.places.forEach((p, i) => {
      if (i === sel || !placed(p)) return;
      const g = arenaCircle(gm, gm.layer, { x: () => p.centerX, z: () => p.centerZ, r: () => p.radius, move: () => {}, resize: () => {} },
        { cls: 'arena-g', locked: () => true, label: (i + 1) + '. ' + placeName(p, i), changed });
      g.classList.add('other');
      if (p.off) g.classList.add('off');
      g.dataset.i = String(i);
    });
    const ap = P();
    if (placed(ap)) {
      arenaCircle(gm, gm.layer, {
        x: () => ap.centerX, z: () => ap.centerZ, r: () => ap.radius,
        move: (x, z) => { ap.centerX = x; ap.centerZ = z; },
        resize: (r) => { ap.radius = Math.min(3000, r); radiusIn.value = String(ap.radius); },
      }, { cls: 'arena-g', resize: true, min: 20, changed, readout, label: ar.places.length > 1 ? (sel + 1) + '. ' + placeName(ap, sel) : '' });
    }
    if (ar.mode === 'koth' && (ap.hillX || ap.hillZ)) {
      arenaCircle(gm, gm.layer, {
        x: () => ap.hillX, z: () => ap.hillZ, r: () => ap.hillRadius || 25,
        move: (x, z) => { ap.hillX = x; ap.hillZ = z; },
        resize: (r) => { ap.hillRadius = Math.min(500, r); hillIn.value = String(ap.hillRadius); },
      }, { cls: 'arena-hill', resize: true, min: 5, changed, readout, label: t('arena.hill') });
    }
    if (ar.mode === 'lms' && ap.lobby) {
      const [lx, ly] = gm.w2s(ap.lobby.x, ap.lobby.z);
      const s = gm.ptR(5.5);
      const m = svgEl('rect', { x: lx - s, y: ly - s, width: s * 2, height: s * 2, rx: s * 0.35, class: 'arena-lobby' }, gm.layer);
      mapPointDrag(gm, m, {
        onMove: (wx, wz) => { ap.lobby.x = Math.round(wx); ap.lobby.z = Math.round(wz); const [nx, ny] = gm.w2s(ap.lobby.x, ap.lobby.z); m.setAttribute('x', nx - s); m.setAttribute('y', ny - s); },
        onEnd: (moved) => { if (moved) changed(); },
        onDelete: () => { ap.lobby = null; changed(); },
      });
    }
    ap.spawns.forEach((pt, i) => {
      const [sx, sy] = gm.w2s(pt.x, pt.z);
      const c = svgEl('circle', { cx: sx, cy: sy, r: dot, class: 'arena-pt team' + (ar.mode === 'tdm' ? (pt.team || 0) : 0) }, gm.layer);
      mapPointDrag(gm, c, {
        onMove: (wx, wz) => { pt.x = Math.round(wx); pt.z = Math.round(wz); const [nx, ny] = gm.w2s(pt.x, pt.z); c.setAttribute('cx', nx); c.setAttribute('cy', ny); readout.textContent = 'X ' + pt.x + ' · Z ' + pt.z; },
        onEnd: (moved) => { if (moved) changed(); },
        onDelete: () => { ap.spawns.splice(i, 1); changed(); },
      });
    });
    mapLabels(gm, gm.layer.querySelector('.arena-g:not(.other)'));
  }
  gm.onView = () => render();
  root.append(h('section', { class: 'card arena-mapcard' }, [
    cardTitle('i-eventmap', 'arena.map.title'),
    h('p', { class: 'hint', i18n: 'arena.map.hint2' }),
    h('div', { class: 'map-toolbar' }, [editing, tools, teamSel, h('label', { class: 'arena-radius' }, [h('span', { i18n: 'arena.radius' }), radiusIn]), hillLabel,
      h('div', { class: 'grow' }), counts, readout]),
    h('div', { class: 'map-wrap' }, [gm.svg, gm.controls]),
  ]));
  mapCoordReadout(gm, readout);

  // ---- the rules
  const rules = h('div', { class: 'arena-rules' });
  const num = (key, min, max, step) => {
    const inp = h('input', { type: 'number', min: String(min), max: String(max), step: String(step || 1), class: 'arena-num' });
    inp.value = String(ar[key] ?? 0);
    inp.addEventListener('input', () => { const v = Number(inp.value); if (inp.value.trim() !== '' && Number.isFinite(v)) { ar[key] = v; changedSoft(); } });
    return inp;
  };
  const sw = (key, labelKey, hintKey) => {
    const cb = h('input', { type: 'checkbox', class: 'switch' });
    cb.checked = !!ar[key];
    cb.onchange = () => { ar[key] = cb.checked; changedSoft(); };
    return h('label', { class: 'cfg-bool' }, [cb, h('span', { class: 'cfg-bool-text' }, [h('span', { class: 'cfg-bool-label', i18n: labelKey }), hintKey ? h('small', { class: 'hint', i18n: hintKey }) : null].filter(Boolean))]);
  };
  function drawRules() {
    const m = ar.mode;
    const grid = h('div', { class: 'cfg-grid' }, [
      field('arena.f.roundMinutes', num('roundMinutes', 0, 240), 'arena.f.roundMinutes.hint'),
      field('arena.f.waitSeconds', num('waitSeconds', 5, 600), 'arena.f.waitSeconds.hint'),
      m === 'ffa' || m === 'tdm' ? field('arena.f.fragLimit', num('fragLimit', 0, 10000), m === 'tdm' ? 'arena.f.fragLimit.tdm' : 'arena.f.fragLimit.hint') : null,
      m === 'koth' ? field('arena.f.hillPoints', num('hillPoints', 10, 36000), 'arena.f.hillPoints.hint') : null,
      field('arena.f.protect', num('protect', 0, 60), 'arena.f.protect.hint'),
    ].filter(Boolean));
    const bools = h('div', { class: 'cfg-bools' }, [
      sw('instant', 'arena.f.instant', 'arena.f.instant.hint'),
      sw('boundary', 'arena.f.boundary', 'arena.f.boundary.hint'),
      m === 'tdm' ? sw('friendlyFire', 'arena.f.friendlyFire', 'arena.f.friendlyFire.hint') : null,
    ].filter(Boolean));
    rules.replaceChildren(grid, bools);
    applyI18n();
  }
  root.append(h('section', { class: 'card' }, [cardTitle('i-settings', 'arena.rules.title'), rules]));

  // ---- the kits
  const kitsInfo = h('p', { class: 'arena-kits-info' });
  api.get('/api/spawngear').then((g) => {
    if (myNav !== _navSeq) return;
    const n = (g.presets || []).filter(p => !p.missing && !p.invalid).length;
    kitsInfo.textContent = n ? tn('arena.kits.n', { n }) : t('arena.kits.none');
    kitsInfo.classList.toggle('warning-bar', !n || !g.active);
  }).catch(() => {});
  const ladder = h('div', { class: 'arena-ladder' });
  const ladderCard = h('div', { class: 'arena-ladder-box' });
  function drawLadder() {
    ladderCard.hidden = ar.mode !== 'gungame';
    if (ladderCard.hidden) return;
    ladder.replaceChildren(...ar.gunGame.map((cls, i) => h('div', { class: 'arena-step' }, [
      h('span', { class: 'arena-step-n', text: String(i + 1) }),
      h('code', { class: 'grow', text: cls }),
      h('button', { type: 'button', class: 'icon-btn', title: t('msgs.up'), 'aria-label': t('msgs.up'), disabled: i === 0, html: svgIcon('i-arrow-up', 14),
        onclick: () => { [ar.gunGame[i - 1], ar.gunGame[i]] = [ar.gunGame[i], ar.gunGame[i - 1]]; changed(); } }),
      h('button', { type: 'button', class: 'icon-btn', title: t('msgs.down'), 'aria-label': t('msgs.down'), disabled: i === ar.gunGame.length - 1, html: svgIcon('i-arrow-down', 14),
        onclick: () => { [ar.gunGame[i + 1], ar.gunGame[i]] = [ar.gunGame[i], ar.gunGame[i + 1]]; changed(); } }),
      h('button', { type: 'button', class: 'icon-btn', title: t('action.delete'), 'aria-label': t('action.delete') + ': ' + cls, html: svgIcon('i-trash', 14),
        onclick: () => { ar.gunGame.splice(i, 1); changed(); } }),
    ])));
    if (!ar.gunGame.length) ladder.append(h('p', { class: 'hint', i18n: 'arena.ladder.empty' }));
    applyI18n();
  }
  const addGun = async () => {
    const cat = await loCatalog();
    loPick({ title: t('arena.ladder.add'), only: cat.items.filter(it => it.k === 'weapons'), onAdd: (it) => { ar.gunGame.push(it.c); changed(); } });
  };
  ladderCard.append(h('h4', { class: 'sub-title', i18n: 'arena.ladder.title' }), h('p', { class: 'hint', i18n: 'arena.ladder.hint' }), ladder,
    h('button', { type: 'button', class: 'secondary small', onclick: () => addGun() }, [h('span', { html: svgIcon('i-plus', 14) }), h('span', { i18n: 'arena.ladder.add' })]));
  root.append(h('section', { class: 'card' }, [
    cardTitle('i-loadout', 'arena.kits.title'),
    h('p', { class: 'hint', i18n: 'arena.kits.hint' }),
    h('div', { class: 'row arena-kits' }, [kitsInfo, h('button', { type: 'button', class: 'secondary small', i18n: 'arena.kits.open', onclick: () => navigate('loadout') })]),
    ladderCard,
  ]));

  // ---- the server's settings for an arena
  const prepBody = h('div', { class: 'arena-prep' });
  async function loadPrep() {
    let p;
    try { p = await api.get('/api/arena/prep'); } catch (e) { prepBody.replaceChildren(h('p', { class: 'hint', text: e.message })); return; }
    if (myNav !== _navSeq) return;
    const boxes = [];
    const rows = (p.items || []).map((it) => {
      const cb = h('input', { type: 'checkbox', disabled: it.done || it.missing || editLocked(), 'aria-label': it.key });
      cb.checked = !it.done && !it.missing;
      if (!cb.disabled) boxes.push([cb, it.id]);
      return h('tr', { class: it.done ? 'done' : '' }, [
        h('td', {}, cb),
        h('td', {}, [h('b', { i18n: 'arena.prep.' + it.id }), h('br'), h('code', { class: 'hint', text: it.file + ' · ' + it.key })]),
        h('td', { class: 'mono', text: it.missing ? t('arena.prep.missing') : (it.current === '' ? '—' : it.current) }),
        h('td', { class: 'mono', text: it.done ? '✓ ' + it.want : it.want }),
      ]);
    });
    const apply = h('button', { type: 'button', class: 'primary small', i18n: 'arena.prep.apply', disabled: editLocked() || !boxes.length,
      onclick: (e) => withBusy(e.currentTarget, async () => {
        const ids = boxes.filter(([cb]) => cb.checked).map(([, id]) => id);
        if (!ids.length) return;
        try { const r = await api.post('/api/arena/prep/apply', { ids }); toast(tn('arena.prep.done', { n: r.applied || 0 }), 'ok'); loadPrep(); }
        catch (err) { handleErr(err); }
      }) });
    prepBody.replaceChildren(
      h('div', { class: 'table-scroll table-scroll-narrow' }, h('table', { class: 'arena-prep-t' }, [
        h('thead', {}, h('tr', {}, [h('th'), h('th', { i18n: 'arena.prep.setting' }), h('th', { i18n: 'arena.prep.now' }), h('th', { i18n: 'arena.prep.want' })])),
        h('tbody', {}, rows),
      ])),
      h('div', { class: 'actions' }, [apply, p.running ? h('small', { class: 'hint', i18n: editLocked() ? 'guard.serverRunning' : 'pending.note' }) : null].filter(Boolean)),
    );
    applyI18n();
  }
  root.append(h('section', { class: 'card' }, [cardTitle('i-files', 'arena.prep.title'), h('p', { class: 'hint', i18n: 'arena.prep.hint' }), prepBody]));
  loadPrep();

  // ---- the score
  const score = h('div', { class: 'arena-score' });
  const fmtLeft = (s) => { s = Math.max(0, Math.round(s || 0)); return Math.floor(s / 60) + ':' + String(s % 60).padStart(2, '0'); };
  async function loadScore() {
    let s;
    try { s = await api.get('/api/arena/score'); } catch { return; }
    if (myNav !== _navSeq) return;
    const st = s.state;
    const kids = [];
    if (st && s.live) {
      const phase = st.phase === 'round' ? tn('arena.live.round', { n: st.round }) : t('arena.live.wait');
      const bits = [h('b', { text: phase }), h('span', { text: t('arena.mode.' + st.mode) })];
      if (st.place && ar.places.length > 1) bits.push(h('span', { class: 'arena-live-place', text: st.place }));
      if (st.timeLeft) bits.push(h('span', { class: 'mono', text: fmtLeft(st.timeLeft) }));
      if (st.mode === 'tdm') bits.push(h('span', { class: 'arena-teams' }, [h('span', { class: 'team1', text: t('arena.team.1') + ' ' + (st.team1 || 0) }), ' : ', h('span', { class: 'team2', text: (st.team2 || 0) + ' ' + t('arena.team.2') })]));
      live.replaceChildren(h('span', { class: 'badge ok', i18n: 'arena.live.on' }), ...bits);
    } else {
      live.replaceChildren(h('span', { class: 'hint', i18n: d.running && ar.enabled ? 'arena.live.restart' : 'arena.live.off' }));
    }
    const players = ((st && st.players) || []).filter(p => p.online || p.kills || p.deaths);
    const key = (p) => st.mode === 'koth' ? p.points : st.mode === 'gungame' ? p.level : p.kills;
    players.sort((a, b) => key(b) - key(a) || a.deaths - b.deaths);
    if (players.length) {
      const third = st.mode === 'koth' ? 'arena.col.points' : st.mode === 'gungame' ? 'arena.col.level' : null;
      kids.push(h('div', { class: 'table-scroll table-scroll-narrow' }, h('table', { class: 'arena-table' }, [
        h('thead', {}, h('tr', {}, [h('th', { text: '#' }), h('th', { i18n: 'arena.col.player' }), st.mode === 'tdm' ? h('th', { i18n: 'arena.team' }) : null,
          h('th', { class: 'num', i18n: 'arena.col.kills' }), h('th', { class: 'num', i18n: 'arena.col.deaths' }), third ? h('th', { class: 'num', i18n: third }) : null].filter(Boolean))),
        h('tbody', {}, players.map((p, i) => h('tr', { class: (p.online ? '' : 'off') + (p.eliminated ? ' out' : '') }, [
          h('td', { class: 'num', text: String(i + 1) }),
          h('td', {}, [h('b', { text: p.name || '—' }), p.eliminated ? h('small', { class: 'hint', i18n: 'arena.col.out' }) : null].filter(Boolean)),
          st.mode === 'tdm' ? h('td', {}, h('span', { class: 'arena-teamtag team' + (p.team || 0), text: t('arena.team.' + (p.team || 0)) })) : null,
          h('td', { class: 'num', text: String(p.kills || 0) }), h('td', { class: 'num', text: String(p.deaths || 0) }),
          third ? h('td', { class: 'num', text: String(st.mode === 'koth' ? p.points || 0 : (p.level || 0) + 1) }) : null,
        ].filter(Boolean)))),
      ])));
    }
    const rounds = s.rounds || [];
    if (rounds.length) {
      kids.push(h('h4', { class: 'sub-title', i18n: 'arena.rounds' }), h('div', { class: 'arena-rounds' }, rounds.slice(0, 10).map(r => h('div', { class: 'arena-round' }, [
        h('span', { class: 'mono hint', text: (r.at || '').slice(5, 16) }),
        h('b', { text: tn('arena.live.round', { n: r.round }) }),
        h('span', { class: 'hint', text: t('arena.mode.' + r.mode) + (r.place ? ' · ' + r.place : '') }),
        h('span', { class: 'grow', text: r.team ? t('arena.team.' + r.team) + ' ' + r.team1 + ':' + r.team2 : (r.winner ? r.winner + ' — ' + r.score : t('arena.noWinner')) }),
        h('span', { class: 'hint', text: tn('arena.kills.n', { n: r.kills }) }),
      ]))));
    }
    const recent = s.recent || [];
    if (recent.length) {
      kids.push(h('h4', { class: 'sub-title', i18n: 'arena.recent' }), h('div', { class: 'arena-feed' }, recent.slice(0, 15).map(k => h('div', { class: 'arena-kill' }, [
        h('span', { class: 'mono hint', text: (k.at || '').slice(11, 19) }),
        k.killer ? h('b', { text: k.killer }) : null,
        k.killer ? h('span', { class: 'hint', text: '→' }) : h('span', { class: 'hint ico-in', 'aria-hidden': 'true', html: svgIcon('i-skull', 14) }),
        h('span', { text: k.victim }),
        k.weapon ? h('code', { class: 'hint', text: k.weapon }) : null,
        k.dist ? h('span', { class: 'hint', text: k.dist + ' ' + t('unit.m') }) : null,
        k.head ? h('span', { class: 'badge warn', i18n: 'arena.head' }) : null,
      ].filter(Boolean)))));
    }
    if (!kids.length) kids.push(h('p', { class: 'hint', i18n: 'arena.score.empty' }));
    score.replaceChildren(...kids);
    applyI18n();
  }
  root.append(h('section', { class: 'card' }, [cardTitle('i-leaderboard', 'arena.score.title'), score]));
  loadScore();
  const timer = pollEvery(5000, () => { if (myNav === _navSeq) return loadScore(); clearInterval(timer); });
  root._teardown = () => clearInterval(timer);

  // ---- saving
  const barText = h('span', { i18n: 'arena.unsaved' });
  const bar = h('div', { class: 'sticky-save', hidden: true }, [
    barText, h('span', { class: 'grow' }),
    h('button', { type: 'button', class: 'secondary small', i18n: 'action.discard', onclick: () => { ar = fresh(JSON.parse(saved)); sel = Math.min(sel, ar.places.length - 1); onSw.checked = !!ar.enabled; changed(); } }),
    h('button', { type: 'button', class: 'primary small', i18n: 'action.save', title: 'Ctrl+S', onclick: (e) => withBusy(e.currentTarget, save) }),
  ]);
  root.append(bar);
  async function save() {
    // What the server would refuse, said in the panel's language first.
    if (ar.enabled) {
      const idle = ar.places.findIndex(p => !p.off && !placed(p));
      if (idle >= 0) { selectPlace(idle, false); toast(t('arena.err.unplaced').replace('{name}', placeName(ar.places[idle], idle)), 'error'); return; }
      const problem = !ar.places.some(p => !p.off && placed(p)) ? 'arena.err.place'
        : ar.mode === 'gungame' && ar.gunGame.length < 2 ? 'arena.err.gungame' : '';
      if (problem) { toast(t(problem), 'error'); return; }
    }
    try {
      const r = await api.post('/api/arena/save', ar);
      ar = fresh(r.arena);
      sel = Math.min(sel, ar.places.length - 1);
      saved = JSON.stringify(ar);
      changed();
      toast(t('msg.saved'), 'ok');
      if (r.restart) toast(t('arena.restart'), 'warn');
    } catch (err) { handleErr(err); }
  }
  root._save = () => (isDirty() ? save() : undefined);
  function changedSoft() { render(); drawTools(); bar.hidden = !isDirty(); }
  function changed() {
    addPlace.disabled = ar.places.length >= 20;
    drawModes(); drawPlaces(); drawTools(); drawRules(); drawLadder(); render(); bar.hidden = !isDirty();
  }
  changed();
};

Views.safezones = async (root) => {
  const myNav = _navSeq;
  root.append(pageHeader('nav.safezones', 'safe.subtitle'));
  let d;
  try { d = await api.get('/api/safezones'); }
  catch (e) { handleErr(e); return; }
  if (myNav !== _navSeq) return;
  let sz = JSON.parse(JSON.stringify(d.safe));
  sz.zones = sz.zones || [];
  let saved = JSON.stringify(sz);
  const isDirty = () => JSON.stringify(sz) !== saved;
  root._isDirty = isDirty;
  let sel = -1;

  // ---- protection of a fresh character, and the notices
  const prot = h('input', { type: 'number', min: '0', max: '120', step: '1', class: 'arena-num' });
  prot.value = String(sz.spawnProtect || 0);
  prot.addEventListener('input', () => { const v = Number(prot.value); if (prot.value.trim() !== '' && Number.isFinite(v)) { sz.spawnProtect = v; changedSoft(); } });
  const notify = h('input', { type: 'checkbox', class: 'switch' });
  notify.checked = !!sz.notify;
  notify.onchange = () => { sz.notify = notify.checked; changedSoft(); };
  root.append(h('section', { class: 'card' }, [
    cardTitle('i-shield', 'safe.protect.title'),
    h('div', { class: 'cfg-grid' }, [field('safe.protect.seconds', prot, 'safe.protect.hint')]),
    h('div', { class: 'cfg-bools' }, [h('label', { class: 'cfg-bool' }, [notify, h('span', { class: 'cfg-bool-text' }, [h('span', { class: 'cfg-bool-label', i18n: 'safe.notify' }), h('small', { class: 'hint', i18n: 'safe.notify.hint' })])])]),
    h('p', { class: 'info-bar', i18n: 'safe.mod' }),
  ]));

  // ---- the zones on the map
  const gm = buildGameMap(d.map, { onImageChange: () => navigate('safezones') });
  gm.svg.classList.add('gm-edit', 'safe-map');
  const readout = h('div', { class: 'map-readout' });
  const addZone = (wx, wz) => {
    if (sz.zones.length >= 100) { toast(t('safe.tooMany'), 'error'); return; }
    sz.zones.push({ name: t('safe.newName').replace('{n}', sz.zones.length + 1), x: Math.round(wx), z: Math.round(wz), radius: 100 });
    sel = sz.zones.length - 1;
    changed();
  };
  const addBtn = h('button', { type: 'button', class: 'secondary small', onclick: () => { const [x, z] = mapViewCentre(gm); addZone(x, z); } },
    [h('span', { html: svgIcon('i-plus', 14) }), h('span', { i18n: 'safe.add' })]);
  const drawAdd = () => { gm.svg.dataset.mode = 'zone'; };
  // A click on empty map adds a zone there; a click on a zone selects it.
  gm.svg.addEventListener('click', (e) => {
    if (e.target.closest('.safe-g-centre, .zone-handle')) return;
    const zone = e.target.closest('.safe-g');
    if (zone) return; // its own click picks it (arenaCircle onPick)
    const [wx, wz] = clientToWorld(gm, e);
    if (wx < 0 || wz < 0 || wx > gm.size || wz > gm.size) return;
    addZone(wx, wz);
  });
  function render() {
    gm.layer.innerHTML = '';
    sz.zones.forEach((z, i) => {
      const g = arenaCircle(gm, gm.layer, {
        x: () => z.x, z: () => z.z, r: () => z.radius,
        move: (x, zz) => { z.x = x; z.z = zz; },
        resize: (r) => { z.radius = Math.min(5000, r); },
      }, { cls: 'safe-g', resize: i === sel, min: 5, changed, readout, label: z.name,
        onPick: () => { if (sel !== i) { sel = i; setTimeout(changed, 0); } },
        onDelete: () => { sz.zones.splice(i, 1); sel = -1; changed(); } });
      g.classList.toggle('sel', i === sel);
      g.classList.toggle('nodmg', !!z.noDamage);
    });
    mapLabels(gm, gm.layer.querySelector('.safe-g.sel'));
  }
  gm.onView = () => render();
  const side = h('aside', { class: 'card zones-side' });
  function renderSide() {
    side.replaceChildren(h('h3', { i18n: 'safe.list' }));
    if (!sz.zones.length) side.append(h('p', { class: 'hint', i18n: 'safe.none' }));
    sz.zones.forEach((z, i) => {
      const name = h('input', { type: 'text', value: z.name || '', maxlength: '40', 'aria-label': t('safe.name') });
      name.addEventListener('input', () => { z.name = name.value; changedSoft(); });
      const rad = h('input', { type: 'number', min: '5', max: '5000', step: '5', class: 'arena-num', 'aria-label': t('arena.radius') });
      rad.value = String(z.radius);
      rad.addEventListener('input', () => { const v = Number(rad.value); if (v >= 5) { z.radius = v; changedSoft(); } });
      const nd = h('input', { type: 'checkbox', class: 'switch', 'aria-label': t('safe.noDamage') });
      nd.checked = !!z.noDamage;
      nd.onchange = () => { z.noDamage = nd.checked; changedSoft(); };
      side.append(h('div', { class: 'safe-item' + (i === sel ? ' sel' : '') }, [
        h('div', { class: 'safe-item-head' }, [
          h('button', { type: 'button', class: 'linkish', title: t('safe.show'), onclick: () => { sel = i; changed(); gm.focus(z.x, z.z, gm.S / 8); } }, [h('span', { class: 'zones-dot safe-dot' + (z.noDamage ? ' nodmg' : '') })]),
          name,
          h('button', { type: 'button', class: 'icon-btn', title: t('action.delete'), 'aria-label': t('action.delete') + ': ' + (z.name || ''), html: svgIcon('i-trash', 14),
            onclick: () => { sz.zones.splice(i, 1); sel = -1; changed(); } }),
        ]),
        h('div', { class: 'safe-item-row' }, [h('label', { class: 'arena-radius' }, [h('span', { i18n: 'arena.radius' }), rad]),
          h('label', { class: 'inline-switch' }, [nd, h('span', { i18n: 'safe.noDamage' })])]),
      ]));
    });
    applyI18n();
  }
  root.append(h('div', { class: 'zones-layout' }, [
    h('div', { class: 'card zones-mapcard' }, [
      h('div', { class: 'map-toolbar' }, [addBtn, h('div', { class: 'grow' }), readout]),
      h('p', { class: 'hint', i18n: 'safe.map.hint2' }),
      h('div', { class: 'map-wrap' }, [gm.svg, gm.controls]),
    ]),
    side,
  ]));
  mapCoordReadout(gm, readout);

  const bar = h('div', { class: 'sticky-save', hidden: true }, [
    h('span', { i18n: 'arena.unsaved' }), h('span', { class: 'grow' }),
    h('button', { type: 'button', class: 'secondary small', i18n: 'action.discard', onclick: () => {
      sz = JSON.parse(saved); sz.zones = sz.zones || []; sel = -1;
      prot.value = String(sz.spawnProtect || 0); notify.checked = !!sz.notify; changed();
    } }),
    h('button', { type: 'button', class: 'primary small', i18n: 'action.save', title: 'Ctrl+S', onclick: (e) => withBusy(e.currentTarget, save) }),
  ]);
  root.append(bar);
  async function save() {
    try {
      const r = await api.post('/api/safezones/save', sz);
      sz = r.safe; sz.zones = sz.zones || [];
      saved = JSON.stringify(sz);
      changed();
      toast(t('msg.saved'), 'ok');
      if (r.restart) toast(t('safe.restart'), 'warn');
    } catch (err) { handleErr(err); }
  }
  root._save = () => (isDirty() ? save() : undefined);
  function changedSoft() { render(); bar.hidden = !isDirty(); }
  function changed() { render(); renderSide(); bar.hidden = !isDirty(); }
  drawAdd();
  changed();
};
