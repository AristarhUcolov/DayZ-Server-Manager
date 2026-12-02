// Copyright (c) 2026 Aristarh Ucolov.
//
// Chat history: everything players wrote, searched across every day of the
// chat archive at once — by words, player, channel and dates — with the
// players who wrote most of it and a CSV export. Lines servers write into
// the admin log are brought in by the backend (internal/web/chathistory.go).

Views.chathistory = async (root) => {
  const myNav = _navSeq;
  root.append(pageHeader('nav.chathistory', 'chathistory.subtitle', [
    h('button', { type: 'button', class: 'secondary', i18n: 'chathistory.openLive', onclick: () => navigate('chat') }),
  ]));
  const isoDay = (d) => d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
  const daysAgo = (n) => { const d = new Date(); d.setDate(d.getDate() - n); return isoDay(d); };

  const words = h('input', { type: 'search', placeholder: t('chathistory.words'), 'aria-label': t('chathistory.words') });
  const player = h('input', { type: 'search', placeholder: t('chathistory.player'), 'aria-label': t('chathistory.player'), list: 'chh-players' });
  const players = h('datalist', { id: 'chh-players' });
  const channel = h('select', { 'aria-label': t('chathistory.channel.all') }, [h('option', { value: '', i18n: 'chathistory.channel.all' })]);
  const from = h('input', { type: 'date', 'aria-label': t('chathistory.from'), value: daysAgo(6) });
  const to = h('input', { type: 'date', 'aria-label': t('chathistory.to') });
  const exportBtn = h('a', { class: 'btn-link', download: '', i18n: 'chathistory.export' });
  const ranges = h('div', { class: 'chh-ranges', role: 'group' });
  const stats = h('div', { class: 'chh-stats' });
  const note = h('p', { class: 'hint chh-note', hidden: true });
  const list = h('div', { class: 'chh-list' });
  const more = h('button', { type: 'button', class: 'secondary', i18n: 'chathistory.more', hidden: true });

  const RANGES = [['today', 0], ['week', 6], ['month', 29], ['all', -1]];
  const paintRanges = () => {
    ranges.querySelectorAll('button').forEach(b => {
      const n = Number(b.dataset.n);
      const on = !to.value && (n < 0 ? !from.value : from.value === daysAgo(n));
      b.classList.toggle('active', on);
      b.setAttribute('aria-pressed', String(on));
    });
  };
  for (const [id, n] of RANGES) {
    ranges.append(h('button', { type: 'button', class: 'chh-chip', 'data-n': String(n), i18n: 'chathistory.range.' + id,
      onclick: () => { from.value = n < 0 ? '' : daysAgo(n); to.value = ''; limit = 300; load(); } }));
  }

  root.append(players, h('div', { class: 'card chh-card' }, [
    h('div', { class: 'toolbar chh-toolbar' }, [words, player, channel,
      h('label', { class: 'chh-date' }, [h('span', { i18n: 'chathistory.from' }), from]),
      h('label', { class: 'chh-date' }, [h('span', { i18n: 'chathistory.to' }), to]),
      h('span', { class: 'grow' }), exportBtn]),
    ranges, stats, note, list, h('div', { class: 'actions' }, [more]),
  ]));

  // Names open the player's profile.
  let keyOf = () => '';
  api.get('/api/players').then(pl => {
    if (!pl || myNav !== _navSeq) return;
    keyOf = playerKeyLookup(pl.players);
    const names = [...new Set((pl.players || []).map(p => p.name).filter(Boolean))].sort((a, b) => a.localeCompare(b));
    players.replaceChildren(...names.slice(0, 500).map(n => h('option', { value: n })));
  }).catch(() => {});

  const line = (m) => {
    const mine = m.source === 'manager', admin = m.source === 'admin';
    const who = mine ? t('chat.fromManager') + (m.to ? ' → ' + m.to : '') : (m.name || '');
    const key = !mine && !admin && m.name ? keyOf(m.name) : '';
    return h('div', { class: 'chat-line' + (mine ? ' mine' : '') + (admin ? ' admin' : '') }, [
      h('span', { class: 'chat-time', text: fmtTime(m.at) }),
      m.channel ? h('span', { class: 'chat-ch', text: m.channel }) : null,
      key ? h('span', { class: 'chat-player player-link', text: who, title: t('chat.openProfile'), onclick: () => openPlayerProfile(key) })
        : h('span', { class: 'chat-player', text: who }),
      h('span', { class: 'chat-text', text: m.text || '' }),
    ]);
  };
  const dayTitle = (ms) => {
    try { return new Date(ms).toLocaleDateString(State.lang || undefined, { weekday: 'short', day: 'numeric', month: 'long', year: 'numeric' }); }
    catch { return isoDay(new Date(ms)); }
  };

  let limit = 300;
  let seq = 0;
  let again = 0;
  const query = () => {
    const q = new URLSearchParams();
    if (words.value.trim()) q.set('q', words.value.trim());
    if (player.value.trim()) q.set('player', player.value.trim());
    if (channel.value) q.set('channel', channel.value);
    if (from.value) q.set('from', from.value);
    if (to.value) q.set('to', to.value);
    return q;
  };
  async function load() {
    const my = ++seq;
    const q = query();
    exportBtn.href = srvUrl('/api/chat/search/export?' + q.toString());
    q.set('limit', String(limit));
    paintRanges();
    let r;
    try { r = await api.get('/api/chat/search?' + q.toString()); }
    catch (e) { if (my === seq) handleErr(e); return; }
    if (my !== seq || myNav !== _navSeq) return;
    // Channels seen in the range, the chosen one kept.
    const keep = channel.value;
    channel.replaceChildren(h('option', { value: '', text: t('chathistory.channel.all') }),
      ...[...new Set([...(r.channels || []), keep].filter(Boolean))].map(c => h('option', { value: c, text: c })));
    channel.value = keep;

    const msgs = r.messages || [];
    const top = r.top || [];
    stats.replaceChildren(...[
      h('span', { class: 'chh-count', text: t('chathistory.stats').replace('{n}', fmtCount(r.total || 0)).replace('{p}', fmtCount(r.players || 0)) }),
      top.length ? h('span', { class: 'chh-top-label', i18n: 'chathistory.top' }) : null,
      ...top.map(p => h('button', { type: 'button', class: 'chh-chip chh-top', title: t('chathistory.player') + ': ' + p.name,
        onclick: () => { player.value = p.name; limit = 300; load(); } }, [h('span', { text: p.name }), h('b', { text: String(p.count) })])),
    ].filter(Boolean));
    note.hidden = !r.importing;
    note.textContent = r.importing ? t('chathistory.importing') : '';
    clearTimeout(again);
    if (r.importing) again = setTimeout(() => { if (myNav === _navSeq) load(); }, 4000);

    list.replaceChildren();
    if (!msgs.length) {
      if (!r.days && !r.importing) {
        list.append(h('div', { class: 'empty-state' }, [
          h('div', { class: 'es-icon', html: svgIcon('i-chat', 34) }),
          h('div', { class: 'es-title', i18n: 'chathistory.empty.title' }),
          h('div', { class: 'es-hint', i18n: 'chathistory.empty' }),
          h('div', { class: 'actions' }, [h('button', { type: 'button', class: 'secondary', i18n: 'chathistory.openLive', onclick: () => navigate('chat') })]),
        ]));
      } else {
        list.append(h('p', { class: 'hint', i18n: 'chathistory.none' }));
      }
    }
    let cur = '';
    for (const m of msgs) {
      const d = isoDay(new Date(m.at));
      if (d !== cur) { cur = d; list.append(h('div', { class: 'chh-day', text: dayTitle(m.at) })); }
      list.append(line(m));
    }
    more.hidden = !r.truncated;
    applyI18n();
  }
  more.onclick = () => { limit += 700; load(); };
  let tmr = 0;
  const soon = () => { clearTimeout(tmr); tmr = setTimeout(() => { limit = 300; load(); }, 300); };
  words.addEventListener('input', soon);
  player.addEventListener('input', soon);
  channel.addEventListener('change', () => { limit = 300; load(); });
  from.addEventListener('change', () => { limit = 300; load(); });
  to.addEventListener('change', () => { limit = 300; load(); });
  root._teardown = () => { clearTimeout(again); clearTimeout(tmr); };
  await load();
};
