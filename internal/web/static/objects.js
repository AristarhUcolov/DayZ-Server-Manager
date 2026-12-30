// Copyright (c) 2026 Aristarh Ucolov.
//
// Custom objects: houses, walls and whole places the map does not have. The
// page lists the files the game places them from (cfggameplay.json,
// WorldsData.objectSpawnersArr), shows the objects on the map, says which of
// them the game cannot place, and takes in builds in the forms people share
// them. Backend: internal/web/objects.go.
'use strict';

// A file's colour on the map and in the list; what is wrong is red everywhere.
const OBJ_COLORS = ['#3d9bff', '#f0a400', '#2fbf7f', '#b07cff', '#ff8a4c', '#22bcc4', '#f564a9', '#a3bd1f'];
// What can be wrong with an object (internal/objects/check.go), worst first.
const OBJ_PROBLEMS = ['unknown', 'model', 'name', 'offmap', 'twice'];
// What a build may hold that the game's own list has no place for.
const OBJ_LEFT_OUT = ['removed', 'attached', 'editorOnly', 'traders', 'broken'];
const OBJ_ROWS = 200; // table rows drawn at a time

const objFileName = (path) => String(path).split(/[\\/]/).pop();

async function objUpload(fd) {
  Progress.start();
  try {
    const r = await fetch('/api/objects/upload', { method: 'POST', credentials: 'same-origin', headers: srvHeaders(), body: fd });
    if (!r.ok) throw await apiError(r);
    return await r.json();
  } finally { Progress.end(); }
}

// openObjectsDialog takes in builds: files dropped or chosen, or pasted lines.
// added(path) runs after something was added, with the last file's path.
function openObjectsDialog(added) {
  const m = openModal({ title: t('objects.add'), wide: true, cls: 'obj-dialog' });
  const results = h('div', { class: 'obj-results', role: 'status' });
  const pick = h('input', { type: 'file', multiple: true, accept: '.dze,.json,.map,.c,.txt', hidden: true, 'aria-label': t('objects.choose') });
  const choose = h('button', { type: 'button', class: 'primary', i18n: 'objects.choose', onclick: () => pick.click() });
  const drop = h('div', { class: 'obj-drop' }, [
    h('span', { class: 'obj-drop-ico', html: svgIcon('i-objects', 34) }),
    h('b', { i18n: 'objects.drop' }), choose,
    h('small', { class: 'hint', i18n: 'objects.formats' }),
  ]);
  const text = h('textarea', { rows: '6', class: 'mono', spellcheck: 'false', placeholder: 'SpawnObject("Land_House_1W01", "5000 200 6000", "90 0 0");' });
  const name = h('input', { type: 'text', maxlength: '60', placeholder: t('objects.name.ph') });
  const addText = h('button', { type: 'button', class: 'primary', i18n: 'objects.paste.add' });

  // files, or the pasted text; same: the answer about a file of that name.
  // False when nothing came of it.
  async function send(btn, files, pasted, same) {
    let ok = false;
    const fd = new FormData();
    for (const f of files) fd.append('files', f, f.name);
    if (pasted) { fd.append('text', pasted.text); fd.append('name', pasted.name); }
    if (same) fd.append('same', same);
    await withBusy(btn, async () => {
      let r;
      try { r = await objUpload(fd); } catch (e) { handleErr(e); return; }
      ok = true;
      const list = r.results || [];
      if (r.flagSet) toast(t('objects.flagSet'), 'ok');
      const good = list.filter(x => x.path);
      if (good.length) { refreshStatus(); added(good[good.length - 1].path); }
      // Nothing to read about it: the page shows the new build.
      const plain = (x) => x.path && !x.problems && !OBJ_LEFT_OUT.some(k => x[k]);
      if (!results.childElementCount && list.length && list.every(plain)) {
        toast(list.length === 1 ? tn('objects.added', { file: objFileName(list[0].path), n: list[0].count })
          : tn('objects.addedFiles', { n: list.length }), 'ok');
        m.close();
        return;
      }
      list.forEach((x, i) => {
        const row = objResultRow(x, (answer, ev) => {
          const b = ev.currentTarget;
          send(b, files[i] ? [files[i]] : [], files[i] ? null : pasted, answer).then((done) => { if (done) row.remove(); });
        });
        results.append(row);
      });
      applyI18n();
      if (results.lastElementChild) results.lastElementChild.scrollIntoView({ block: 'center' });
    });
    return ok;
  }
  const take = (list) => { if (list && list.length) send(choose, [...list]); };
  pick.onchange = () => { const list = [...pick.files]; pick.value = ''; take(list); };
  addText.onclick = () => { if (text.value.trim()) send(addText, [], { text: text.value, name: name.value.trim() }); else text.focus(); };
  // A file dropped anywhere on the dialog is meant for it.
  const box = m.body.closest('.modal-overlay') || m.body;
  let depth = 0;
  const over = (on) => drop.classList.toggle('over', on);
  box.addEventListener('dragenter', (e) => { e.preventDefault(); depth++; over(true); });
  box.addEventListener('dragover', (e) => e.preventDefault());
  box.addEventListener('dragleave', () => { if (--depth <= 0) { depth = 0; over(false); } });
  box.addEventListener('drop', (e) => { e.preventDefault(); depth = 0; over(false); take(e.dataTransfer && e.dataTransfer.files); });

  m.body.append(drop, pick,
    h('details', { class: 'obj-paste' }, [
      h('summary', { i18n: 'objects.paste' }),
      h('div', { class: 'field' }, [h('label', { i18n: 'objects.name', for: assocId(name) }), name]),
      h('div', { class: 'field' }, [h('label', { i18n: 'objects.lines', for: assocId(text) }), text]),
      h('div', { class: 'actions' }, addText),
    ]),
    results,
    h('div', { class: 'actions' }, h('button', { type: 'button', i18n: 'action.close', onclick: () => m.close() })));
  applyI18n();
  setTimeout(() => choose.focus(), 0);
}

// objResultRow says what became of one file: added and what was left out of
// it, not understood, or a question about the file of the same name.
function objResultRow(x, answer) {
  const lines = [];
  let title, cls = 'ok', icon = 'i-validator';
  if (x.error) {
    [title, cls, icon] = [x.name, 'bad', 'i-info'];
    lines.push(h('div', { text: fillError(t(x.error), x) }));
  } else if (x.exists) {
    [title, cls, icon] = [objFileName(x.exists), 'ask', 'i-info'];
    lines.push(h('div', { i18n: 'objects.same' }), h('div', { class: 'obj-result-btns' }, [
      h('button', { type: 'button', class: 'small primary', i18n: 'objects.same.replace', onclick: (e) => answer('replace', e) }),
      h('button', { type: 'button', class: 'small', i18n: 'objects.same.keep', onclick: (e) => answer('keep', e) }),
    ]));
  } else {
    title = tn('objects.added', { file: objFileName(x.path), n: x.count });
    for (const k of OBJ_LEFT_OUT) if (x[k]) lines.push(h('div', { text: tn('objects.left.' + k, { n: x[k] }) }));
    for (const k of OBJ_PROBLEMS) if (x.problems && x.problems[k]) lines.push(h('div', { class: 'warn-text', text: tn('objects.p.' + k, { n: x.problems[k] }) }));
  }
  return h('div', { class: 'obj-result ' + cls }, [
    h('span', { class: 'obj-result-ico', html: svgIcon(icon, 17) }),
    h('div', { class: 'grow' }, [h('b', { text: title }), ...lines]),
  ]);
}

Views.objects = async (root) => {
  const myNav = _navSeq;
  const locked = editLocked();
  const addBtn = () => h('button', { type: 'button', class: 'primary', i18n: 'objects.add', disabled: locked, onclick: () => openObjectsDialog((path) => reload(path, true)) });
  const notes = h('div'), body = h('div'), detail = h('div');
  root.append(pageHeader('nav.objects', 'objects.subtitle', [addBtn(), revealBtn({ kind: 'mission' })]));
  if (State.serverStatus.running) root.append(runningBanner());
  root.append(notes, body, detail);

  let d;
  try { d = await api.get('/api/objects'); } catch (e) { handleErr(e); return; }
  if (myNav !== _navSeq) return;

  let sel = '';      // the chosen file's path
  let rows = null;   // its objects, as /api/objects/file gives them
  let at = -1;       // the chosen object's number in it
  let gm = null, side = null, info = null;
  let find = '', onlyBad = false, limit = OBJ_ROWS;
  const file = () => d.files.find(f => f.path === sel);
  // A file keeps its colour while the page is open, whatever is switched.
  const colors = new Map();
  const colorOf = (f) => {
    if (!colors.has(f.path)) colors.set(f.path, OBJ_COLORS[colors.size % OBJ_COLORS.length]);
    return colors.get(f.path);
  };
  const badCount = (f) => OBJ_PROBLEMS.reduce((n, k) => n + ((f.problems || {})[k] || 0), 0);

  // reload reads the files anew; path chooses one, fitIt shows it on the map.
  async function reload(path, fitIt) {
    let next;
    try { next = await api.get('/api/objects'); } catch (e) { handleErr(e); return; }
    if (myNav !== _navSeq) return;
    d = next;
    _mapDataCache = null; // the other maps show the objects as a layer
    if (path && path !== sel) choose(path);
    // The table is read again when the file is no longer the one it shows.
    if (rows && (!file() || file().mtime !== rows.mtime)) { rows = null; at = -1; }
    draw();
    if (fitIt && file()) fit(file());
    refreshStatus();
  }
  function choose(path) {
    sel = path; rows = null; at = -1; find = ''; onlyBad = false; limit = OBJ_ROWS;
  }
  function draw() {
    if (!file()) choose((d.files.find(f => f.state || f.problems) || d.files[0] || {}).path || '');
    drawNotes();
    drawBody();
    drawDetail();
    applyI18n();
  }
  // post sends a change and reads the files anew.
  async function post(btn, url, req, then) {
    await withBusy(btn, async () => {
      let r;
      try { r = await api.post(url, req); }
      catch (e) { handleErr(e); if (e.status === 409) await reload(); return; }
      if (r.flagSet) toast(t('objects.flagSet'), 'ok');
      await then(r);
    });
  }

  // ---- what stops all of them, and the objects of init.c
  function drawNotes() {
    notes.replaceChildren();
    const bar = (cls, text, btn) => notes.append(h('div', { class: 'warning-bar bar-action' + cls }, [h('span', { class: 'bar-text', text }), btn].filter(Boolean)));
    if (d.invalid) {
      bar(' err-bar', fillError(t('objects.invalid'), { message: d.invalid }), h('button', { type: 'button', class: 'small', i18n: 'search.open',
        onclick: () => { _filesTarget = { path: d.dir + '/cfggameplay.json' }; navigate('files'); } }));
    } else if (!d.enabled && d.files.some(f => f.on)) {
      bar('', t('objects.off'), h('button', { type: 'button', class: 'small primary', i18n: 'objects.off.btn', disabled: locked,
        onclick: (e) => post(e.currentTarget, '/api/objects/enable', {}, async () => { toast(t('msg.saved'), 'ok'); await reload(); }) }));
    }
    if (d.init) {
      notes.append(h('div', { class: 'live-note obj-init' }, [
        h('span', { class: 'live-note-icon', html: svgIcon('i-info', 15) }),
        h('span', { text: tn('objects.init', { n: d.init }) }),
        h('button', { type: 'button', class: 'small', i18n: 'objects.init.btn', disabled: locked, onclick: async (e) => {
          const b = e.currentTarget;
          if (!await confirmModal(t('objects.init.confirm'), { okText: t('objects.init.btn') })) return;
          post(b, '/api/objects/frominit', {}, async (r) => {
            toast(tn('objects.added', { file: objFileName(r.path), n: r.count }), 'ok');
            await reload(r.path, true);
          });
        } }),
      ]));
    }
    if (d.unchecked && d.files.length) {
      notes.append(h('div', { class: 'live-note' }, [h('span', { class: 'live-note-icon', html: svgIcon('i-info', 15) }), h('span', { i18n: 'objects.unchecked' })]));
    }
  }

  // ---- the map and the list of files
  function drawBody() {
    if (!d.files.length) {
      gm = side = info = null;
      body.replaceChildren(h('div', { class: 'card' }, emptyBox('i-objects', 'objects.empty.title', 'objects.empty.hint', [addBtn()])));
      return;
    }
    if (!gm) {
      gm = buildGameMap(d.map, { panLeft: true, deep: 150, noCustom: true, onImageChange: () => navigate('objects') });
      gm.svg.classList.add('obj-map');
      side = h('aside', { class: 'card zones-side' });
      const readout = h('div', { class: 'map-readout obj-readout' });
      info = h('div', { class: 'gm-toolbox obj-info', hidden: true, role: 'status' });
      body.replaceChildren(h('div', { class: 'zones-layout' }, [
        h('div', { class: 'card zones-mapcard' }, [
          h('div', { class: 'map-toolbar' }, [h('p', { class: 'hint grow', i18n: 'objects.map.hint' }), readout]),
          h('div', { class: 'map-wrap' }, [gm.svg, gm.controls, info]),
        ]), side]));
      wireMap(readout);
    }
    drawSide();
    drawDots();
    drawInfo();
  }

  function drawSide() {
    side.replaceChildren(h('h3', { i18n: 'objects.files' }), h('div', { class: 'obj-files' }, d.files.map(f => {
      const bad = badCount(f);
      const sw = h('input', { type: 'checkbox', class: 'switch', disabled: locked || !!d.invalid || (f.state === 'missing' && !f.on), 'aria-label': tn('objects.use', { file: objFileName(f.path) }) });
      sw.checked = f.on;
      sw.onchange = async () => {
        sw.disabled = true;
        try {
          const r = await api.post('/api/objects/toggle', { path: f.path, on: sw.checked });
          if (r.flagSet) toast(t('objects.flagSet'), 'ok');
        } catch (e) { handleErr(e); }
        reload(f.path);
      };
      const mark = h('span', { class: 'obj-mark' });
      mark.style.background = colorOf(f);
      return h('div', { class: 'obj-file' + (f.path === sel ? ' sel' : '') + (f.on ? '' : ' off') }, [
        mark,
        h('button', { type: 'button', class: 'obj-file-pick', 'aria-pressed': String(f.path === sel), title: f.path, onclick: () => {
          if (f.path !== sel) { choose(f.path); drawBody(); drawDetail(); applyI18n(); }
          fit(f);
        } }, [
          h('b', { text: objFileName(f.path) }),
          h('span', { class: 'obj-file-sub' }, [
            f.state && f.state !== 'twice' ? h('span', { class: 'badge err', i18n: 'objects.state.' + f.state + '.short' })
              : h('span', { text: tn('objects.count', { n: f.count }) }),
            f.state === 'twice' ? h('span', { class: 'badge warn', i18n: 'objects.state.twice.short' }) : null,
            bad ? h('span', { class: 'badge warn', text: tn('objects.bad', { n: bad }) }) : null,
          ].filter(Boolean)),
        ]),
        sw,
      ]);
    })), h('p', { class: 'hint', i18n: 'objects.files.hint' }));
  }

  // The files on the map: those the game reads, and the chosen one.
  const onMap = () => d.files.filter(f => f.xz && f.xz.length && (f.on || f.path === sel)).sort((a, b) => (a.path === sel) - (b.path === sel));
  let ring = null;
  function drawDots() {
    if (!gm) return;
    gm.layer.replaceChildren();
    for (const f of onMap()) {
      const g = svgEl('g', { class: 'obj-dots' + (f.path === sel ? ' sel' : '') }, gm.layer);
      g.style.setProperty('--obj', colorOf(f));
      const bad = new Set(f.bad || []);
      // One path of dots a file: thousands of them stay quick to draw.
      let good = '', wrong = '';
      for (let i = 0; i < f.xz.length; i += 2) {
        const [x, y] = gm.w2s(f.xz[i], f.xz[i + 1]);
        const dot = 'M' + x.toFixed(3) + ' ' + y.toFixed(3) + 'h0';
        if (bad.has(i / 2)) wrong += dot; else good += dot;
      }
      svgEl('path', { d: good + wrong, class: 'obj-halo' }, g);
      if (good) svgEl('path', { d: good, class: 'obj-dot' }, g);
      if (wrong) svgEl('path', { d: wrong, class: 'obj-dot bad' }, g);
    }
    ring = svgEl('circle', { class: 'obj-ring', r: 0 }, gm.layer);
    sizeDots();
  }
  // Dots grow a little as the map comes closer: a house is more than a point.
  function sizeDots() {
    if (!gm) return;
    gm.layer.style.setProperty('--obj-w', Math.min(13, 5 + 3.4 * Math.log10(1 / gm.k)).toFixed(1) + 'px');
    const f = file();
    const on = ring && f && at >= 0 && f.xz && f.xz.length > at * 2;
    if (ring) ring.style.display = on ? '' : 'none';
    if (!on) return;
    const [x, y] = gm.w2s(f.xz[at * 2], f.xz[at * 2 + 1]);
    ring.setAttribute('cx', x); ring.setAttribute('cy', y); ring.setAttribute('r', gm.px(11));
  }
  function fit(f) {
    if (!gm || !f.xz || !f.xz.length) return;
    const away = new Set((f.problems || {}).offmap ? f.bad : []);
    let x0 = Infinity, z0 = Infinity, x1 = -Infinity, z1 = -Infinity;
    for (let i = 0; i < f.xz.length; i += 2) {
      const x = f.xz[i], z = f.xz[i + 1];
      if (away.has(i / 2) && (x < 0 || z < 0 || x > gm.size || z > gm.size)) continue;
      x0 = Math.min(x0, x); x1 = Math.max(x1, x); z0 = Math.min(z0, z); z1 = Math.max(z1, z);
    }
    if (x1 < x0) return;
    gm.resetView();
    const span = Math.max(x1 - x0, z1 - z0, 60) * 1.35; // metres across
    gm.focus((x0 + x1) / 2, (z0 + z1) / 2, Math.min(gm.S, span / gm.size * gm.S));
  }
  function wireMap(readout) {
    gm.onView = sizeDots;
    // The object nearest to the pointer, if one is near.
    const near = (e, px) => {
      const [wx, wz] = clientToWorld(gm, e);
      const r = gm.px(px) / gm.S * gm.size;
      let best = null, d2 = r * r;
      for (const f of onMap()) {
        for (let i = 0; i < f.xz.length; i += 2) {
          const dx = f.xz[i] - wx, dz = f.xz[i + 1] - wz, q = dx * dx + dz * dz;
          if (q <= d2) { d2 = q; best = { f, i: i / 2 }; }
        }
      }
      return best;
    };
    gm.svg.addEventListener('mousemove', (e) => {
      const [x, z] = clientToWorld(gm, e);
      const hit = e.buttons ? null : near(e, 9);
      gm.svg.classList.toggle('obj-over', !!hit);
      const known = hit && rows && hit.f.path === sel && rows.objects[hit.i];
      readout.textContent = known ? objShort(known.name) : hit ? objFileName(hit.f.path) : fmtXZ(x, z);
    });
    gm.svg.addEventListener('mouseleave', () => { readout.textContent = ''; });
    gm.svg.addEventListener('click', async (e) => {
      const hit = near(e, coarsePointer() ? 18 : 10);
      if (!hit) { if (at >= 0) { at = -1; sizeDots(); markRow(); drawInfo(); } return; }
      if (hit.f.path !== sel) { choose(hit.f.path); drawBody(); drawDetail(); applyI18n(); }
      await loadRows();
      pickRow(hit.i, false);
    });
  }

  // The chosen object, named on the map itself: the table lies below it.
  function drawInfo() {
    if (!info) return;
    const i = at, o = rows && rows.objects[i];
    info.hidden = !o;
    if (!o) return;
    info.replaceChildren(
      h('div', { class: 'obj-info-main' }, [
        h('b', { class: 'mono', text: objShort(o.name) || '—', title: o.name }),
        h('span', { class: 'hint mono', text: placeText(o) }),
        o.problem ? h('span', { class: 'badge err', i18n: 'objects.s.' + o.problem }) : null,
      ].filter(Boolean)),
      h('button', { type: 'button', class: 'icon-btn small-icon', disabled: locked, title: t('objects.remove'), 'aria-label': t('objects.remove'), html: svgIcon('i-trash', 14), onclick: (e) => take(e.currentTarget, [i]) }));
    applyI18n();
  }

  // ---- the chosen file
  let table = null; // { box, tb, foot, shown: [indexes] }
  async function loadRows() {
    const f = file();
    if (!f || rows || (f.state && f.state !== 'twice')) return;
    const path = f.path;
    let r;
    try { r = await api.get('/api/objects/file?path=' + encodeURIComponent(path)); } catch (e) { handleErr(e); return; }
    if (myNav !== _navSeq || path !== sel || rows) return;
    rows = r;
    drawRows();
  }
  function drawDetail() {
    detail.replaceChildren();
    table = null;
    const f = file();
    if (!f) return;
    const mark = h('span', { class: 'obj-mark' });
    mark.style.background = colorOf(f);
    const broken = f.state && f.state !== 'twice';
    const card = h('div', { class: 'card obj-detail' }, [
      h('div', { class: 'card-head' }, [
        h('h3', { class: 'card-title' }, [mark, h('span', { text: objFileName(f.path) })]),
        h('div', { class: 'obj-acts' }, [
          f.xz && f.xz.length ? h('button', { type: 'button', class: 'small', i18n: 'objects.show', onclick: () => { fit(f); scrollToCard(body); } }) : null,
          f.state === 'missing' || f.state === 'outside' ? null : h('a', { class: 'btn-link small', href: srvUrl('/api/objects/download?path=' + encodeURIComponent(f.path)), i18n: 'logs.download' }),
          f.state === 'missing' || f.state === 'outside' ? null : h('button', { type: 'button', class: 'small danger', i18n: 'action.delete', disabled: locked || !!d.invalid, onclick: async (e) => {
            const b = e.currentTarget;
            if (!await confirmModal(tn('objects.delete.confirm', { file: objFileName(f.path), n: f.count }), { danger: true, okText: t('action.delete') })) return;
            post(b, '/api/objects/delete', { path: f.path }, async () => { toast(t('msg.deleted'), 'ok'); await reload(); });
          } }),
        ].filter(Boolean)),
      ]),
      h('p', { class: 'hint mono obj-path', text: f.path }),
    ]);
    detail.append(card);

    const bar = (cls, text, ...btns) => card.append(h('div', { class: 'warning-bar bar-action' + cls }, [
      text instanceof Node ? text : h('span', { class: 'bar-text', text }), ...btns.filter(Boolean)]));
    // Which classes are unknown: their names tell the mod that is missing.
    const classes = h('span', { class: 'mono obj-classes' });
    if (f.state === 'broken') {
      bar(' err-bar', f.line ? fillError(t('objects.err.syntax'), { line: f.line, message: f.error }) : tn('objects.state.broken', { message: f.error }),
        h('button', { type: 'button', class: 'small', i18n: 'search.open', onclick: () => { _filesTarget = { path: d.dir + '/' + f.path, line: f.line }; navigate('files'); } }));
    } else if (broken) {
      bar(' err-bar', t('objects.state.' + f.state), h('button', { type: 'button', class: 'small', i18n: 'objects.unlist', disabled: locked,
        onclick: (e) => post(e.currentTarget, '/api/objects/toggle', { path: f.path, on: false }, () => reload()) }));
    }
    if (f.state === 'twice') {
      bar('', t('objects.state.twice'), h('button', { type: 'button', class: 'small', i18n: 'objects.once', disabled: locked,
        onclick: (e) => post(e.currentTarget, '/api/objects/toggle', { path: f.path, on: true }, () => reload()) }));
    }
    for (const k of OBJ_PROBLEMS) {
      const n = (f.problems || {})[k];
      if (!n) continue;
      bar('', k === 'unknown' ? h('span', { class: 'bar-text' }, [h('span', { text: tn('objects.p.' + k, { n }) }), classes]) : tn('objects.p.' + k, { n }),
        k === 'unknown' ? h('button', { type: 'button', class: 'small', i18n: 'nav.mods', onclick: () => navigate('mods') }) : null,
        h('button', { type: 'button', class: 'small', i18n: 'objects.clean', disabled: locked, onclick: async (e) => {
          const b = e.currentTarget;
          await loadRows();
          if (rows) await take(b, rows.objects.map((o, i) => (o.problem === k ? i : -1)).filter(i => i >= 0));
        } }));
    }
    if (f.persist) {
      card.append(h('div', { class: 'live-note obj-init' }, [
        h('span', { class: 'live-note-icon', html: svgIcon('i-info', 15) }),
        h('span', { text: tn('objects.persist', { n: f.persist }) }),
        h('button', { type: 'button', class: 'small', i18n: 'objects.persist.btn', disabled: locked, onclick: (e) => post(e.currentTarget, '/api/objects/edit', { path: f.path, mtime: f.mtime, noPersist: true },
          async () => { toast(t('msg.saved'), 'ok'); rows = null; await reload(); }) }),
      ]));
    }
    if (broken) return;

    const search = h('input', { type: 'search', placeholder: t('objects.search'), 'aria-label': t('objects.search'), value: find });
    search.oninput = () => { find = search.value; limit = OBJ_ROWS; drawRows(); };
    const badSw = h('input', { type: 'checkbox', class: 'switch' });
    badSw.checked = onlyBad;
    badSw.onchange = () => { onlyBad = badSw.checked; limit = OBJ_ROWS; drawRows(); };
    table = { search, badSw, classes, counter: h('span', { class: 'hint' }), tb: h('tbody'), foot: h('div', { class: 'obj-more' }), shown: [] };
    table.box = h('div', { class: 'table-scroll obj-scroll' }, [
      h('table', { class: 'obj-table' }, [
        h('thead', {}, h('tr', {}, [h('th', { i18n: 'objects.col.object' }), h('th', { class: 'pl-hide-sm', text: 'X · Z' }), h('th', { class: 'pl-hide-sm', i18n: 'objects.col.height' }), h('th', { class: 'pl-hide-sm', i18n: 'objects.col.turn' }), h('th', { text: '' })])),
        table.tb]), table.foot]);
    card.append(h('div', { class: 'obj-tools' }, [search,
      badCount(f) ? h('label', { class: 'inline-switch' }, [badSw, h('span', { i18n: 'objects.onlyBad' })]) : null, table.counter].filter(Boolean)), table.box);
    if (rows) drawRows(); else loadRows();
  }

  function drawRows() {
    if (!table) return;
    table.tb.replaceChildren();
    table.foot.replaceChildren();
    if (!rows) return;
    const unknown = new Map();
    for (const o of rows.objects) if (o.problem === 'unknown') unknown.set(o.name, (unknown.get(o.name) || 0) + 1);
    const names = [...unknown].sort((a, b) => b[1] - a[1]).map(([n, k]) => n + (k > 1 ? ' ×' + k : ''));
    table.classes.textContent = names.slice(0, 5).join(', ') + (names.length > 5 ? '…' : '');
    const q = find.trim().toLowerCase();
    table.shown = [];
    rows.objects.forEach((o, i) => {
      if ((!onlyBad || o.problem) && (!q || String(o.name).toLowerCase().includes(q))) table.shown.push(i);
    });
    const all = rows.objects.length;
    table.counter.textContent = table.shown.length === all ? tn('objects.count', { n: all }) : t('players.shown').replace('{n}', table.shown.length).replace('{total}', all);
    for (const i of table.shown.slice(0, limit)) table.tb.append(objRow(rows.objects[i], i));
    if (!table.shown.length) table.foot.append(h('p', { class: 'hint', i18n: all ? 'events.none.search' : 'objects.err.empty' }));
    else if (table.shown.length > limit) {
      table.foot.append(h('button', { type: 'button', class: 'secondary', i18n: 'chathistory.more', onclick: () => { limit += OBJ_ROWS; drawRows(); } }));
    }
    markRow();
    applyI18n();
  }
  const placeText = (o) => 'X ' + metres(o.pos[0]) + ' · Z ' + metres(o.pos[2]);
  const metres = (v) => { try { return Number(v).toLocaleString(uiLocale(), { maximumFractionDigits: 1, useGrouping: false }); } catch { return String(v); } };
  function objRow(o, i) {
    const place = placeText(o);
    const turn = (o.ypr[1] || o.ypr[2] ? o.ypr : [o.ypr[0]]).map(v => metres(v) + '°').join(' · ');
    return h('tr', { 'data-i': String(i) }, [
      h('td', { class: 'pl-name' }, [
        h('div', { class: 'player-cell' }, [
          nameLink({ class: 'mono', text: objShort(o.name) || '—', title: o.name, onclick: () => pickRow(i, true) }),
          o.problem ? h('span', { class: 'badge err', i18n: 'objects.s.' + o.problem, title: tn('objects.p.' + o.problem, { n: 1 }) }) : null,
          o.scale && o.scale !== 1 ? h('span', { class: 'badge mute', text: '×' + metres(o.scale) }) : null,
        ].filter(Boolean)),
        h('div', { class: 'pl-sub hint', text: place }),
      ]),
      h('td', { class: 'mono pl-hide-sm', text: place }),
      h('td', { class: 'mono pl-hide-sm', text: metres(o.pos[1]) + ' ' + t('unit.m') }),
      h('td', { class: 'mono pl-hide-sm', text: turn }),
      h('td', { class: 'row-actions' }, h('button', { type: 'button', class: 'icon-btn small-icon', disabled: locked, title: t('objects.remove'), 'aria-label': t('objects.remove') + ': ' + objShort(o.name),
        html: svgIcon('i-trash', 14), onclick: (e) => take(e.currentTarget, [i]) })),
    ]);
  }
  // pickRow marks an object in the table and on the map.
  function pickRow(i, move) {
    if (!rows || !rows.objects[i] || !table) return;
    at = i;
    let n = table.shown.indexOf(i);
    if (n < 0) { // hidden by the search
      find = table.search.value = ''; onlyBad = table.badSw.checked = false;
      drawRows();
      n = table.shown.indexOf(i);
    }
    if (n >= limit) { limit = n + 50; drawRows(); }
    markRow();
    const tr = table.tb.querySelector('tr.sel');
    if (tr) scrollBoxTo(table.box, tr);
    const o = rows.objects[i];
    if (move && gm) { gm.focus(o.pos[0], o.pos[2], 400 / gm.size * gm.S); scrollToCard(body); }
    sizeDots();
    drawInfo();
  }
  function markRow() {
    if (!table) return;
    for (const tr of table.tb.children) tr.classList.toggle('sel', at >= 0 && tr.dataset.i === String(at));
  }
  // take removes objects by their numbers, and can put them back.
  async function take(btn, list) {
    const path = sel, gone = list.map(i => ({ at: i, object: rows.objects[i] }));
    if (!gone.length) return;
    await post(btn, '/api/objects/edit', { path, mtime: rows.mtime, remove: list }, async (r) => {
      at = -1; rows = null;
      await reload();
      toastAction(gone.length === 1 ? tn('objects.removed.one', { name: objShort(gone[0].object.name) || '—' }) : tn('objects.removed', { n: gone.length }), 'ok', t('wl.undo'),
        () => post(null, '/api/objects/edit', { path, mtime: r.mtime, insert: gone }, async () => { rows = null; await reload(path); }));
    });
  }

  draw();
};

// A model goes by its path; the last part of it says what it is.
const objShort = (name) => (/[\\/]/.test(name) ? objFileName(name) : String(name || '').trim());
