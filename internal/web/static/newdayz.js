// Copyright (c) 2026 Aristarh Ucolov.
//
// New in DayZ: what the game has gained since the mission's files were made —
// a types.xml its admin has edited never gets it — and the items other maps
// have and this one does not, added to the server in one dialog. A notice on
// the main page and the Types page, a card on Server updates and a button on
// the Types page lead there. The backend is internal/web/newdayz.go.

// ndSaid is what is missing, in one sentence.
function ndSaid(d) {
  return tn(!d.events ? 'newdz.said.items' : !d.types ? 'newdz.said.events' : 'newdz.said', { n: d.types, e: d.events, from: d.from });
}

const ndSeenKey = (d) => 'newdayz:' + Srv.id + ':' + d.from + '-' + d.to;

// newDayzNotice says it once per version, until it is put away.
function newDayzNotice(onAdded) {
  const host = h('div', { class: 'nd-notice' });
  (async () => {
    let d;
    try { d = await api.get('/api/newdayz'); } catch { return; }
    if (d.state !== 'new' || !(d.types + d.events)) return;
    try { if (localStorage.getItem(ndSeenKey(d))) return; } catch {}
    host.append(h('div', { class: 'card sn-hint nd-hint' }, [
      h('span', { class: 'sn-art', html: newThingsArt(48) }),
      h('div', { class: 'sn-hint-text' }, [h('b', { text: ndSaid(d) }), h('span', { class: 'hint', i18n: 'newdz.why' })]),
      h('button', { type: 'button', class: 'secondary', i18n: 'newdz.open', onclick: () => openNewDayz({ done: (r) => { host.remove(); if (onAdded) onAdded(r); } }) }),
      h('button', { type: 'button', class: 'icon-btn', 'data-i18n-title': 'action.close', text: '×', onclick: () => {
        try { localStorage.setItem(ndSeenKey(d), '1'); } catch {}
        host.remove();
      } }),
    ]));
    applyI18n();
  })();
  return host;
}

// newDayzCard is the same on the Server updates page, always there.
function newDayzCard() {
  const card = h('div', { class: 'card nd-card', hidden: true });
  const draw = async () => {
    let d;
    try { d = await api.get('/api/newdayz'); } catch { return; }
    if (d.state === 'none') return;
    card.hidden = false;
    const news = d.state === 'new' && d.types + d.events > 0;
    card.replaceChildren(
      cardTitle('i-gift', 'newdz.title'),
      h('div', { class: 'nd-card-row' }, [
        h('span', { class: 'sn-art', html: newThingsArt(64) }),
        h('div', { class: 'nd-card-text' }, [
          h('p', { text: news ? ndSaid(d) + '.' : t(d.state === 'own' ? 'newdz.own' : 'newdz.current').replace('{to}', d.to) }),
          news ? h('p', { class: 'hint', i18n: 'newdz.why' }) : null,
          h('p', { class: 'hint', i18n: 'newdz.mapsToo' }),
        ]),
        h('button', { type: 'button', class: news ? 'primary' : 'secondary', text: d.state === 'current' ? t('newdz.tab.maps') + '…' : t('newdz.open'),
          onclick: () => openNewDayz({ tab: d.state === 'current' ? 'maps' : 'new', done: draw }) }),
      ]),
    );
    applyI18n();
  };
  draw();
  return card;
}

// openNewDayz is the dialog: "New" and "From other maps", what is ticked on
// either is added together. done(report) follows an addition.
function openNewDayz({ tab = 'new', done } = {}) {
  const picked = { types: new Set(), events: new Set(), abroad: new Set() };
  const count = () => picked.types.size + picked.events.size + picked.abroad.size;
  let touched = false;
  const m = openModal({ title: t('newdz.title'), wide: true, cls: 'nd-dialog', isDirty: () => touched && count() > 0 });
  const tabs = h('div', { class: 'seg nd-tabs', role: 'tablist' });
  const page = h('div', { class: 'nd-page' });
  const amount = h('select', { class: 'nd-amount' });
  const amountBox = h('label', { class: 'nd-amount-l', hidden: true }, [h('span', { i18n: 'newdz.amount' }), amount]);
  const sum = h('span', { class: 'hint nd-sum' });
  const addBtn = h('button', { type: 'button', class: 'primary' });
  const lockedNow = editLocked();
  m.body.append(tabs, page, h('div', { class: 'actions nd-foot' }, [
    amountBox, sum, h('span', { class: 'grow' }),
    h('button', { type: 'button', i18n: 'action.cancel', onclick: () => m.close() }), addBtn,
  ]));
  let cat = null;
  const names = loCatalog().then((c) => { cat = c; });

  // The amounts: Bohemia's, or as many times that as the rest of the loot is.
  let scale = 0;
  function fillAmounts(own) {
    if (scale || !own) return;
    scale = own;
    const list = [0.5, 1, 1.5, 2, 3, 5];
    if (!list.includes(own)) list.push(own);
    amount.replaceChildren(...list.sort((a, b) => a - b).map(v => h('option', { value: String(v),
      text: '×' + v.toLocaleString(uiLocale()) + (v === 1 ? ' — ' + t('newdz.x1') : v === own ? ' — ' + t('newdz.xmine') : '') })));
    amount.value = String(own);
    amountBox.hidden = false;
  }

  function paintFoot() {
    const n = count(), fresh = picked.types.size + picked.events.size;
    sum.textContent = [fresh ? t('newdz.tab.new') + ': ' + fmtCount(fresh) : '', picked.abroad.size ? t('newdz.tab.maps') + ': ' + fmtCount(picked.abroad.size) : ''].filter(Boolean).join(' · ');
    addBtn.textContent = t('pick.add') + (n ? ' (' + fmtCount(n) + ')' : '');
    addBtn.disabled = !n || lockedNow;
    addBtn.title = lockedNow ? t('guard.serverRunning') : '';
  }
  addBtn.onclick = () => withBusy(addBtn, async () => {
    const n = count();
    try {
      const r = await api.post('/api/newdayz/add', { types: [...picked.types], events: [...picked.events], abroad: [...picked.abroad], scale: Number(amount.value) || 1 });
      m.close();
      toast(tn('newdz.done', { n }), 'ok');
      if (done) done(r);
    } catch (e) { handleErr(e); }
  });

  // ---- a list of rows in groups, each with a box for all of it.
  // rows: {key, set, kind, name, code, sub, right, long, group, rest};
  // long: on a phone what stands right goes under the name.
  function listView(rows, groups, { filterEl, emptyKey }) {
    const search = h('input', { type: 'search', class: 'nd-search', placeholder: t('pick.search'), 'aria-label': t('pick.search') });
    const chips = h('div', { class: 'kind-chips' });
    const list = h('div', { class: 'nd-list' });
    let kind = 'all';
    const opened = {}, rest = {};
    const boxes = [];
    const syncBoxes = () => boxes.forEach(fn => fn());
    const matches = () => {
      const q = search.value.trim().toLowerCase();
      return rows.filter(r => (!q || r.name.toLowerCase().includes(q) || r.code.toLowerCase().includes(q)) && (!filterEl || !filterEl.value || r.on(filterEl.value)));
    };
    const rowEl = (r) => {
      const cb = h('input', { type: 'checkbox', 'aria-label': r.name });
      cb.checked = r.set.has(r.key);
      cb.onchange = () => { touched = true; if (cb.checked) r.set.add(r.key); else r.set.delete(r.key); syncBoxes(); paintFoot(); };
      return h('label', { class: 'nd-row' }, [cb,
        r.kind === 'events' ? h('span', { class: 'tk-ico tk-lootdispatch', 'aria-hidden': 'true', html: svgIcon('i-events', 15) }) : typeKindIcon(r.kind),
        h('span', { class: 'nd-name' }, [h('b', { text: r.name, dir: 'auto' }), r.name === r.code ? null : h('code', { text: r.code }), r.sub ? h('small', { text: r.sub }) : null]),
        h('span', { class: 'nd-right' + (r.long ? ' long' : '') }, r.right)]);
    };
    function draw() {
      const all = matches();
      const by = {};
      for (const r of all) by[r.kind] = (by[r.kind] || 0) + 1;
      if (kind !== 'all' && !by[kind]) kind = 'all';
      chips.replaceChildren(...['all', 'events', ...TYPE_KIND_ORDER].filter(k => k === 'all' || by[k]).map(k => h('button', {
        type: 'button', class: 'kind-chip' + (k === kind ? ' active' : ''), onclick: () => { kind = k; draw(); } }, [
        h('span', { text: t(k === 'events' ? 'nav.events' : 'types.kind.' + k) }),
        h('span', { class: 'kind-count', text: ' ' + fmtCount(k === 'all' ? all.length : by[k]) })])));
      const shown = kind === 'all' ? all : all.filter(r => r.kind === kind);
      const narrow = !!search.value.trim() || kind !== 'all' || !!(filterEl && filterEl.value);
      const open = narrow || shown.length < 150;
      boxes.length = 0;
      list.replaceChildren();
      for (const g of groups) {
        const mine = shown.filter(r => r.group === g.id);
        if (!mine.length) continue;
        const box = h('input', { type: 'checkbox', 'aria-label': g.title });
        const sync = () => {
          const on = mine.filter(r => r.set.has(r.key)).length;
          box.checked = on === mine.length;
          box.indeterminate = on > 0 && on < mine.length;
        };
        box.onchange = () => {
          touched = true;
          for (const r of mine) if (box.checked) r.set.add(r.key); else r.set.delete(r.key);
          rowsHost.querySelectorAll('input').forEach(i => { i.checked = box.checked; });
          sync(); paintFoot();
        };
        // The box is not a click on the heading.
        box.addEventListener('click', (e) => e.stopPropagation());
        boxes.push(sync);
        const rowsHost = h('div', { class: 'nd-rows' });
        // What appears by itself, plus what is there for completeness.
        const spare = mine.filter(r => r.rest).length, extra = narrow || spare === mine.length ? 0 : spare;
        const d = h('details', { class: 'nd-group' }, [
          h('summary', {}, [box, h('b', { text: g.title }), h('span', { class: 'nd-count', text: fmtCount(mine.length - extra) + (extra ? ' + ' + fmtCount(extra) : '') }), h('span', { class: 'nd-chev', 'aria-hidden': 'true', html: svgIcon('i-chevron', 15) })]),
          g.hint ? h('p', { class: 'hint nd-group-hint', text: g.hint }) : null, rowsHost]);
        const fill = () => {
          const front = narrow || !extra || rest[g.id] ? mine : mine.filter(r => !r.rest);
          const more = mine.length - front.length;
          rowsHost.replaceChildren(...front.map(rowEl));
          if (more) rowsHost.append(h('button', { type: 'button', class: 'linkish nd-rest', text: tn('newdz.rest', { n: more }), onclick: () => { rest[g.id] = true; fill(); } }));
        };
        d.addEventListener('toggle', () => { opened[g.id] = d.open; if (d.open && !rowsHost.childNodes.length) fill(); });
        const isOpen = opened[g.id] !== undefined && !narrow ? opened[g.id] : g.closed ? narrow : open || g === groups[0];
        if (isOpen) { fill(); d.open = true; }
        sync();
        list.append(d);
      }
      if (!list.childNodes.length) list.append(h('p', { class: 'hint nd-none', i18n: rows.length ? 'filter.none' : emptyKey }));
      applyI18n();
    }
    search.addEventListener('input', () => { clearTimeout(search._t); search._t = setTimeout(draw, 150); });
    if (filterEl) filterEl.onchange = draw;
    draw();
    return [h('div', { class: 'nd-tools' }, [search, filterEl || null]), chips, list];
  }
  const byName = (a, b) => (a.rest ? 1 : 0) - (b.rest ? 1 : 0) || a.name.localeCompare(b.name);
  const itemName = (cls) => loItemInfo(cat, cls).n || cls;
  const amountEl = (n) => h('b', { class: 'nd-num', title: t('types.field.nominal'), text: '×' + fmtCount(n) });
  const waiting = () => h('p', { class: 'hint nd-wait', i18n: 'newdz.loading' });
  const failed = (e, again) => h('div', { class: 'warning-bar err-bar nd-err' }, [h('span', { text: e.message }), h('button', { type: 'button', class: 'secondary small', i18n: 'servers.retry', onclick: again })]);

  // ---- New: what Bohemia's files have and the mission does not.
  async function readNew() {
    const [d] = await Promise.all([api.post('/api/newdayz/list', {}), names]);
    fillAmounts(d.scale);
    const own = !d.from; // a list of somebody's own: nothing is chosen for them
    const rows = d.things.map(x => {
      const event = x.kind === 'events';
      const group = x.unknown ? 'unknown' : !x.new ? 'dropped' : x.since || 'later';
      const set = event ? picked.events : picked.types;
      if (!own && group !== 'unknown' && group !== 'dropped') set.add(x.name);
      const holds = event ? [...new Set((x.holds || []).map(itemName))] : [];
      return { key: x.name, set, group, code: x.name, rest: !x.nominal,
        kind: event ? 'events' : typeKindOf(x.name, x.category), name: event ? loHumanize(x.name) : itemName(x.name),
        sub: event ? holds.slice(0, 4).join(', ') + (holds.length > 4 ? '…' : '') : [...(x.usage || []), ...(x.value || [])].join(', '),
        long: event, right: [event && x.places ? h('span', { class: 'hint', text: tn('newdz.places', { n: x.places }) }) : null, x.nominal ? amountEl(x.nominal) : null] };
    }).sort(byName);
    const versions = [...new Set(d.things.filter(x => x.new && !x.unknown && x.since).map(x => x.since))].sort((a, b) => b.localeCompare(a, 'en', { numeric: true }));
    const groups = [
      { id: 'later', title: t('newdz.later').replace('{v}', d.to) },
      ...versions.map(v => ({ id: v, title: v === d.first ? t('newdz.first').replace('{v}', v) : 'DayZ ' + v })),
      { id: 'dropped', title: t('newdz.dropped'), hint: t('newdz.dropped.hint'), closed: true },
      { id: 'unknown', title: t('newdz.unknown'), hint: t('newdz.unknown.hint'), closed: true },
    ];
    views.new = [
      h('p', { class: 'hint nd-lead', text: t('newdz.from.' + d.source).replace('{when}', d.at ? fmtDateTime(d.at) : '') }),
      d.own ? null : h('div', { class: 'info-bar', text: t('newdz.otherMap').replace('{map}', d.map) }),
      own ? h('div', { class: 'info-bar', i18n: 'newdz.own' }) : null,
      ...(rows.length ? listView(rows, groups.filter(g => rows.some(r => r.group === g.id)), { emptyKey: 'newdz.nothing' })
        : [emptyBox('i-gift', 'newdz.nothing')]),
    ];
    counts.new = d.things.length;
  }

  // ---- From other maps: in the game, with the amount 0 on this one.
  async function readMaps() {
    const [d] = await Promise.all([api.post('/api/newdayz/abroad', {}), names]);
    fillAmounts(d.scale);
    const rows = d.items.filter(x => !x.unknown).map(x => ({ key: x.name, set: picked.abroad, group: 'all', code: x.name, name: itemName(x.name),
      kind: typeKindOf(x.name, x.category), on: (w) => x.maps.some(y => y.world === w),
      sub: [...(x.usage || []), ...(x.value || [])].join(', '),
      long: true, right: x.maps.map((y, i) => h('span', { class: 'nd-there' + (i ? '' : ' first') }, [h('span', { text: d.maps[y.world] || y.world }), amountEl(y.nominal)])) })).sort(byName);
    const where = h('select', { 'aria-label': t('newdz.maps.any') }, [h('option', { value: '', text: t('newdz.maps.any') }),
      ...Object.entries(d.maps).map(([w, name]) => h('option', { value: w, text: name + ' (' + fmtCount(d.items.filter(x => !x.unknown && x.maps.some(y => y.world === w)).length) + ')' }))]);
    views.maps = [
      h('p', { class: 'hint nd-lead', text: t('newdz.maps.hint').replace('{map}', d.map) }),
      ...(rows.length ? listView(rows, [{ id: 'all', title: t('newdz.tab.maps') }], { filterEl: where, emptyKey: 'newdz.maps.none' })
        : [emptyBox('i-gift', 'newdz.maps.none')]),
    ];
    counts.maps = rows.length;
  }

  // Each list is read when its tab is first opened.
  const views = {}, counts = {}, reading = {};
  let cur = tab;
  function read(id) {
    if (reading[id]) return;
    reading[id] = true;
    (id === 'new' ? readNew : readMaps)().catch((e) => {
      views[id] = [failed(e, () => { delete views[id]; show(); })];
    }).then(() => { reading[id] = false; show(); });
  }
  function show() {
    tabs.replaceChildren(...[['new', 'newdz.tab.new'], ['maps', 'newdz.tab.maps']].map(([id, key]) => h('button', {
      type: 'button', role: 'tab', class: 'seg-btn' + (cur === id ? ' active' : ''), 'aria-selected': String(cur === id),
      onclick: () => { if (cur !== id) { cur = id; show(); } } }, [
      h('span', { i18n: key }), counts[id] !== undefined ? h('span', { class: 'kind-count', text: fmtCount(counts[id]) }) : null])));
    if (!views[cur]) read(cur);
    page.replaceChildren(...(views[cur] || [waiting()]).filter(Boolean));
    paintFoot();
    applyI18n();
  }
  show();
}
