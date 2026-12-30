// Copyright (c) 2026 Aristarh Ucolov.
//
// The head of the main page: the land the server runs on, at the hour and in
// the weather of the game itself, with the server's name and state, its
// buttons and the few figures an admin looks for first. It is fed by the
// page's own poll (Views.dashboard, app.js); the picture (landSVG, art.js) is
// drawn again only when it would look different.

// skyOf names a weather: its icon and its word (adm.weather.*).
function skyOf(w) {
  if (w.snow > 0.15) return ['i-snow', 'snow'];
  if (w.rain > 0.8 && w.overcast > 0.9) return ['i-bolt', 'storm'];
  if (w.rain > 0.15) return ['i-drop', 'rain'];
  if (w.fog > 0.4) return ['i-fog', 'fog'];
  return w.overcast > 0.45 ? ['i-cloud', 'cloudy'] : ['i-sun', 'clear'];
}

// sceneMinute is the game's clock as minutes, and its day's sunrise and
// sunset (WORLD_LAT and daylightHours, features.js).
function sceneDay(sc) {
  const at = /^(\d\d):(\d\d)$/.exec(sc.clock || ''), d = /^(\d+)-(\d+)-(\d+)$/.exec(sc.date || '');
  const hours = daylightHours(WORLD_LAT[sc.map] ?? 45, d ? new Date(+d[1], +d[2] - 1, +d[3]) : serverNow());
  return { m: at ? +at[1] * 60 + +at[2] : null, rise: (12 - hours / 2) * 60, set: (12 + hours / 2) * 60 };
}

function heroCard() {
  const pic = h('div', { class: 'hero-art' });
  const top = h('div', { class: 'hero-top' });
  const name = h('h1', { class: 'hero-name', text: (State.info && State.info.serverName) || 'DayZ' });
  const line = h('div', { class: 'hero-line' });
  const stats = h('div', { class: 'hero-stats' });
  const el = h('section', { class: 'card hero' }, [h('div', { class: 'hero-pic' }, [pic, top, h('div', {}, [name, line])]), stats]);
  let drawn = '';

  function draw(sc, running) {
    const day = sceneDay(sc), w = sc.sky || {}, k = (v) => Math.round((v || 0) * 10) / 10;
    // Down: its nights are quiet. Up with no clock yet: by day.
    const o = { map: sc.map, rise: Math.round(day.rise), set: Math.round(day.set), off: !running,
      m: !running ? 1410 : day.m === null ? 660 : Math.floor(day.m / 10) * 10,
      cloud: running ? (sc.sky ? k(w.overcast) : 0.3) : 0.3, rain: k(w.rain), snow: k(w.snow), fog: k(w.fog) };
    const key = JSON.stringify(o);
    if (key === drawn) return;
    drawn = key;
    pic.innerHTML = landSVG(o);
  }

  const fact = (icon, text) => h('span', { class: 'hero-fact' }, [h('span', { html: svgIcon(icon, 16) }), h('span', { text })]);
  // A figure of the strip; to: the page that has more of it.
  const stat = (key, val, to) => h(to ? 'a' : 'div', Object.assign({ class: 'hero-stat' }, to ? { href: '#' + to } : {}), [h('span', { class: 'hero-k', i18n: key }), h('div', { class: 'hero-v' }, val)]);

  // update shows what the poll brought. o: badge, actions, players, fps,
  // restart (nodes made by the page).
  function update(m, o) {
    const sc = m.scene || {}, running = !!m.running;
    draw(sc, running);
    name.textContent = sc.host || (State.info && State.info.serverName) || 'DayZ';
    name.title = name.textContent;
    top.replaceChildren(o.badge, o.actions);
    const w = sc.sky ? skyOf(sc.sky) : null;
    line.replaceChildren(...[
      sc.name ? fact('i-pin', sc.name) : null,
      running && sc.clock ? fact('i-clock', sc.clock) : null,
      running && w ? fact(w[0], t('adm.weather.' + w[1])) : null,
      running && m.loading && !m.stopping ? h('span', { class: 'hero-fact' }, [h('span', { class: 'dot-wait' }), h('span', { i18n: 'dashboard.browser.loading' })]) : null,
    ].filter(Boolean));
    stats.hidden = !running && !m.nextWipe;
    stats.replaceChildren(...[
      running ? stat('status.players', [o.players, sc.queue ? h('span', { class: 'badge info', text: tn('hero.queue', { n: sc.queue }) }) : null].filter(Boolean), 'players') : null,
      running ? stat('status.serverFps', [o.fps]) : null,
      running ? stat('status.uptime', [h('span', { text: fmtAge(m.uptimeSec) })]) : null,
      running && o.restart ? stat('status.nextRestart', [o.restart]) : null,
      m.nextWipe ? stat('status.nextWipe', [h('span', { text: wipeIn(m.nextWipe), title: t('wipe.mode.' + m.nextWipe.mode) }), h('small', { text: wipeDate(m.nextWipe) })], 'wipe') : null,
    ].filter(Boolean));
  }
  return { el, update };
}
