// Copyright (c) 2026 Aristarh Ucolov.
//
// The panel's drawings, all of one hand: hills and firs that fade into the
// distance, one light, a small set of moods. Every picture is drawn here in
// SVG by code — no image files, nothing taken from the game. A function takes
// what the picture shows (a colour, a setting) and returns the SVG's text.

let _artN = 0;
const artId = (p) => p + (++_artN);
const artGrad = (id, stops, v = 1) => `<linearGradient id="${id}" x1="0" y1="0" x2="${v ? 0 : 1}" y2="${v ? 1 : 0}">${stops.map(([o, c, a]) => `<stop offset="${o}" stop-color="${c}"${a === undefined ? '' : ` stop-opacity="${a}"`}/>`).join('')}</linearGradient>`;
const artGlow = (id, c, a = 0.9) => `<radialGradient id="${id}"><stop offset="0" stop-color="${c}" stop-opacity="${a}"/><stop offset=".45" stop-color="${c}" stop-opacity="${(a * 0.32).toFixed(2)}"/><stop offset="1" stop-color="${c}" stop-opacity="0"/></radialGradient>`;

// artRand: the same picture every time.
function artRand(seed) {
  let s = (seed * 9301 + 49297) % 233280 + 1;
  return () => { s = (s * 16807) % 2147483647; return s / 2147483647; };
}

// artRidge: a line of hills across w, filled down to h.
function artRidge(w, h, y, amp, seed) {
  const r = artRand(seed), a = r() * 6, b = r() * 6, c = r() * 6, k = 6.283 / w;
  let d = `M0 ${h}`;
  for (let i = 0; i <= 40; i++) {
    const x = w * i / 40;
    const v = Math.sin(x * k * 1.1 + a) * 0.55 + Math.sin(x * k * 2.7 + b) * 0.3 + Math.sin(x * k * 6.1 + c) * 0.12 + (r() - 0.5) * 0.06;
    d += `L${x.toFixed(1)} ${(y - v * amp).toFixed(1)}`;
  }
  return d + `L${w} ${h}Z`;
}

// artFir: one conifer, its branches uneven; the foot at x, y.
function artFir(x, y, ht, seed) {
  const r = artRand(seed), n = Math.max(4, Math.min(9, Math.round(ht / 3.2)));
  const L = [], R = [];
  for (let i = 1; i <= n; i++) {
    const t = i / n, py = y - ht + ht * 0.92 * t, half = ht * 0.23 * Math.pow(t, 0.85);
    L.push([x - half * (0.82 + r() * 0.36), py + r() * ht * 0.02], [x - half * 0.42, py - ht * 0.035]);
    R.push([x + half * (0.82 + r() * 0.36), py + r() * ht * 0.02], [x + half * 0.42, py - ht * 0.035]);
  }
  const p = (q) => q[0].toFixed(1) + ' ' + q[1].toFixed(1);
  const w = Math.max(0.35, ht * 0.022).toFixed(2);
  return `M${x.toFixed(1)} ${(y - ht).toFixed(1)}L` + R.map(p).join('L') + `L${(x + +w).toFixed(1)} ${(y - ht * 0.08).toFixed(1)}v${(ht * 0.09).toFixed(1)}h-${(w * 2).toFixed(2)}v-${(ht * 0.09).toFixed(1)}L` + L.reverse().map(p).join('L') + 'Z';
}

// artForest: firs along a line y(x) from x0 to x1.
function artForest(x0, x1, y, lo, hi, gap, seed) {
  const r = artRand(seed);
  let d = '';
  for (let x = x0; x < x1; x += gap * (0.55 + r() * 0.9)) d += artFir(x, y + r() * hi * 0.12, lo + (hi - lo) * r() * (0.6 + r() * 0.4), Math.round(x * 7 + seed));
  return d;
}

// Moods: the sky from top to horizon, the light in it, the hills from the
// farthest to the nearest, the trees and the mist between them.
const ART_MOOD = {
  day: { sky: ['#3f7199', '#8fb9cc', '#e6dcc0'], light: '#fff0c4', at: [0.76, 0.3], hills: ['#8fafb4', '#64878a', '#3f5f55', '#2a4338'], tree: '#1b2f29', mist: '#dbe6e0' },
  dusk: { sky: ['#141b38', '#4c3f63', '#d5703f', '#ffbd73'], light: '#ffd08a', at: [0.72, 0.56], hills: ['#7f5560', '#523f55', '#2e2b42', '#191c2e'], tree: '#0e1220', mist: '#e59a68' },
  night: { sky: ['#050a18', '#0e1a33', '#25375a'], light: '#dfe9ff', at: [0.76, 0.22], hills: ['#24385a', '#182743', '#0f1b31', '#091221'], tree: '#050b16', mist: '#4d6a96', stars: 1 },
  storm: { sky: ['#1b232d', '#3b4753', '#75808a'], light: '#c7d3dc', at: [0.7, 0.2], hills: ['#5f6d76', '#44525a', '#2e3b41', '#1c272c'], tree: '#121b1f', mist: '#98a5ad' },
  snow: { sky: ['#5e7a98', '#a9bfd1', '#ecebe6'], light: '#ffffff', at: [0.7, 0.34], hills: ['#c3d1de', '#a4b7c9', '#dbe5ee', '#f2f6fa'], tree: '#2b3f4c', mist: '#f4f7fa', snow: 1 },
};

// artLand is a landscape in a mood, w × h, with inner drawn on the ground in
// front of it. o: seed, horizon (0–1), trees (false: none), defs, light (false).
function artLand(mood, inner = '', o = {}) {
  const M = typeof mood === 'string' ? ART_MOOD[mood] : mood, w = o.w || 160, h = o.h || 90, seed = o.seed || 3;
  const s = artId('as'), g = artId('ag'), f = artId('af'), v = artId('av');
  const y = h * (o.horizon || 0.58), r = artRand(seed + 40);
  const steps = M.hills.map((c, i) => [c, y + (h - y) * [0, 0.16, 0.42, 0.74][i], h * [0.1, 0.075, 0.06, 0.035][i]]);
  let stars = '';
  if (M.stars) for (let i = 0; i < 46; i++) stars += `<circle cx="${(r() * w).toFixed(1)}" cy="${(r() * y * 0.85).toFixed(1)}" r="${(0.25 + r() * 0.5).toFixed(2)}" opacity="${((0.3 + r() * 0.7) * M.stars).toFixed(2)}"/>`;
  const lx = w * M.at[0], ly = h * M.at[1];
  const light = o.light === false ? '' : `<circle cx="${lx}" cy="${ly}" r="${h * 0.5}" fill="url(#${g})"/><circle cx="${lx}" cy="${ly}" r="${h * (M.stars ? 0.055 : 0.05)}" fill="${M.light}" opacity="${M.dim === undefined ? 0.95 : M.dim}"/>`;
  const mix = [0.55, 0.75, 1];
  let land = '';
  steps.forEach(([c, yy, amp], i) => {
    if (o.trees !== false && i > 0) {
      const size = h * [0, 0.07, 0.13, 0.24][i];
      const d = i < 3 ? artForest(-4, w + 4, yy + amp * 0.35, size * 0.6, size * 1.25, size * 0.42, seed * 11 + i)
        : artForest(-6, w * 0.2, yy + amp, size * 0.7, size * 1.5, size * 0.42, seed * 5) + artForest(w * 0.86, w + 6, yy + amp, size * 0.7, size * 1.35, size * 0.42, seed * 9);
      land += `<path d="${d}" fill="${i === 3 ? M.tree : M.snow ? M.tree : c}" opacity="${M.snow && i < 3 ? [0, 0.35, 0.65][i] : 1}"/>`;
    }
    land += `<path d="${artRidge(w, h, yy, amp, seed * 3 + i * 7)}" fill="${c}"/>`;
    if (i < 2) land += `<rect y="${(yy - amp).toFixed(1)}" width="${w}" height="${(h * 0.26).toFixed(1)}" fill="url(#${f})" opacity="${mix[i]}"/>`;
  });
  return `<svg viewBox="0 0 ${w} ${h}" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><defs>${artGrad(s, M.sky.map((c, i, a) => [(i / (a.length - 1)).toFixed(2), c]))}${artGlow(g, M.light, M.glow === undefined ? 0.6 : M.glow)}${artGrad(f, [[0, M.mist, 0], [0.55, M.mist, 0.34], [1, M.mist, 0]])}${artGrad(v, [[0, '#000', 0], [1, '#000', 0.34]])}${o.defs || ''}</defs>
  <rect width="${w}" height="${(h * 0.75).toFixed(1)}" fill="url(#${s})"/>${stars ? `<g fill="#fff">${stars}</g>` : ''}${light}${land}${o.over || ''}<rect y="${h * 0.6}" width="${w}" height="${h * 0.4}" fill="url(#${v})"/>${inner}</svg>`;
}

// ------------------------------------------------------------------ people

// artMan: a survivor seen from behind (or from ahead: front), the feet at
// x, y, s = height. gear: pack, rifle, hat. rim: the colour of the light.
function artMan(x, y, s, o = {}) {
  const k = s / 100, c = o.c || {}, id = artId('am'), coat = c.coat || '#46523c', legs = c.legs || '#2f3440';
  const shade = `<defs>${artGrad(id, [[0, '#fff', 0.2], [0.35, '#fff', 0], [0.65, '#000', 0], [1, '#000', 0.42]], 0)}</defs>`;
  const torso = 'M-13 -80 C-17 -79 -20 -75 -20.5 -69 L-24 -46 C-25 -42 -24 -38 -21 -38 L-17.5 -39 L-15 -56 L-14 -36 Q0 -33 14 -36 L15 -56 L17.5 -39 L21 -38 C24 -38 25 -42 24 -46 L20.5 -69 C20 -75 17 -79 13 -80 L5 -83 H-5 Z';
  const leg = 'M-14 -40 Q0 -36 14 -40 L15 -22 L13.5 -4 L15 0 H5 L4.5 -5 L2 -26 L0 -31 L-2 -26 L-4.5 -5 L-5 0 H-15 L-13.5 -4 L-15 -22 Z';
  const parts = [`<path d="${leg}" fill="${legs}"/>`, `<path d="M-15 0 L-14 -5 H-4.5 L-4.5 0Z M15 0 L14 -5 H4.5 L4.5 0Z" fill="#1c1916"/>`, `<path d="${torso}" fill="${coat}"/>`];
  if (o.front) parts.push(`<path d="M0 -82 V-37 M-11 -58 h7 v8 h-7Z M4 -58 h7 v8 h-7Z" stroke="#000" stroke-opacity=".28" stroke-width="1" fill="none"/><path d="M-5 -83 L0 -76 L5 -83Z" fill="#2a2e35"/>`);
  parts.push(`<circle cx="-21.5" cy="-37" r="2.7" fill="#b98b6b"/><circle cx="21.5" cy="-37" r="2.7" fill="#b98b6b"/>`);
  if (o.rifle) parts.push(`<g transform="rotate(${o.front ? -36 : 32})"><path d="M-46 -48 h9 l3 -2 h28 v-2 h24 v2 h14 v1.6 h-14 v2.4 h-22 l-1 9 h-5 l1 -9 h-6 l-3 7 h-4 l1 -7 h-13 l-11 4Z" fill="#17181c"/></g>`);
  if (o.pack !== false && !o.front) parts.push(`<rect x="-13" y="-80" width="26" height="36" rx="6" fill="${c.pack || '#6d5a3c'}"/><path d="M-13 -68 H13 M-7 -80 V-68 M7 -80 V-68" stroke="#000" stroke-opacity=".3" stroke-width="1.3"/><rect x="-9" y="-62" width="18" height="13" rx="3" fill="#000" opacity=".16"/><rect x="-14" y="-85" width="28" height="7" rx="3.5" fill="#575240"/>`);
  parts.push(`<path d="M-3.5 -86 h7 v5 h-7Z" fill="#9b7356"/>`);
  parts.push(o.front ? `<path d="M-6 -93 Q-6 -84.5 0 -84.5 Q6 -84.5 6 -93 Q6 -100 0 -100 Q-6 -100 -6 -93Z" fill="#bd9071"/>` : `<path d="M-6 -93 Q-6 -85 0 -85 Q6 -85 6 -93 Q6 -100 0 -100 Q-6 -100 -6 -93Z" fill="#2c2520"/>`);
  if (o.hat !== false) parts.push(`<path d="M-6.8 -92.5 Q-7 -102 0 -102 Q7 -102 6.8 -92.5 Q0 -95 -6.8 -92.500Z" fill="${c.hat || '#38402f'}"/><path d="M-6.9 -92 Q0 -95 6.9 -92 V-94 Q0 -97 -6.9 -94Z" fill="#000" opacity=".22"/>`);
  const rim = o.rim ? `<path d="M5 -83 L13 -80 C17 -79 20 -75 20.500 -69 L24 -46 M4 -100 Q7 -97 6.500 -91" fill="none" stroke="${o.rim}" stroke-width="1.300" stroke-opacity=".8" stroke-linecap="round"/>` : '';
  return `<g transform="translate(${x} ${y}) scale(${k.toFixed(3)})">${shade}<ellipse cx="0" cy="0" rx="26" ry="4" fill="#000" opacity=".32"/>${parts.join('')}<path d="${torso}" fill="url(#${id})"/><path d="${leg}" fill="url(#${id})"/>${rim}</g>`;
}

// artInfected: one of the infected, bent forward, arms reaching.
function artInfected(x, y, s, o = {}) {
  const k = s / 100, skin = o.skin || '#7d8a68', coat = o.coat || '#59483f';
  return `<g transform="translate(${x} ${y}) scale(${k.toFixed(3)})${o.flip ? ' scale(-1 1)' : ''}"><ellipse cx="0" cy="0" rx="24" ry="4" fill="#000" opacity=".34"/>
  <path d="M-10 -44 L6 -43 L12 -24 L10 -4 L17 0 H4 L3 -22 L-3 -30 L-9 -16 L-15 -4 L-12 0 H-23 L-20 -8 L-14 -26Z" fill="#30313a"/>
  <path d="M-11 -42 L-9 -66 Q-7 -78 3 -80 L13 -77 Q18 -72 15 -62 L9 -42 L6 -44 L3 -39 L-2 -43 L-6 -38Z" fill="${coat}"/>
  <path d="M11 -74 L27 -66 L42 -69 L45 -73 L46 -69 L51 -70 L46 -65 L29 -60 L10 -66Z M5 -74 L20 -58 L33 -56 L38 -59 L37 -55 L42 -54 L35 -51 L17 -52 L2 -66Z" fill="${skin}"/>
  <path d="M8 -73 L22 -66 L19 -61 L6 -66Z M2 -72 L15 -58 L11 -54 L-1 -65Z" fill="${coat}"/>
  <path d="M6 -80 Q6 -93 15 -94 Q24 -94 24 -85 L23 -80 L20 -76 L15 -74 L9 -76Z" fill="${skin}"/><path d="M6 -84 Q5 -95 15 -96 Q22 -96 24 -89 L16 -90 L11 -82Z" fill="#2a2320"/>
  <path d="M19 -86 h2.6" stroke="#ffd9a0" stroke-width="1.6"/><path d="M17 -79 L22 -79.5" stroke="#3b1613" stroke-width="2"/><path d="M-2 -60 L4 -52 M5 -66 L2 -58" stroke="#4d1512" stroke-width="2.6" opacity=".7"/></g>`;
}
// ---------------------------------------------------------------- vehicles

const ART_WHEEL = (x, y, r, chunky) => {
  let nuts = '', tread = '';
  for (let i = 0; i < 5; i++) { const a = i * 1.2566; nuts += `<path d="M${(x + Math.cos(a) * r * 0.16).toFixed(1)} ${(y + Math.sin(a) * r * 0.16).toFixed(1)}L${(x + Math.cos(a) * r * 0.52).toFixed(1)} ${(y + Math.sin(a) * r * 0.52).toFixed(1)}"/>`; }
  if (chunky) tread = `<circle cx="${x}" cy="${y}" r="${r}" fill="none" stroke="#0a0b0d" stroke-width="2.4" stroke-dasharray="2.6 2"/>`;
  return `<circle cx="${x}" cy="${y}" r="${r}" fill="#17191d"/>${tread}<circle cx="${x}" cy="${y}" r="${(r * 0.8).toFixed(1)}" fill="none" stroke="#2f333a" stroke-width="1"/><circle cx="${x}" cy="${y}" r="${(r * 0.62).toFixed(1)}" fill="#8f98a3"/><circle cx="${x}" cy="${y}" r="${(r * 0.62).toFixed(1)}" fill="none" stroke="#5b636e" stroke-width="1.2"/><g stroke="#4e5661" stroke-width="${(r * 0.15).toFixed(1)}" stroke-linecap="round">${nuts}</g><circle cx="${x}" cy="${y}" r="${(r * 0.17).toFixed(1)}" fill="#c8ced6"/><path d="M${(x - r * 0.72).toFixed(1)} ${(y - r * 0.5).toFixed(1)}A${(r * 0.88).toFixed(1)} ${(r * 0.88).toFixed(1)} 0 0 1 ${(x + r * 0.2).toFixed(1)} ${(y - r * 0.86).toFixed(1)}" fill="none" stroke="#fff" stroke-opacity=".16" stroke-width="1.4"/>`;
};

// The kinds of vehicle: body (its outline), the windows, seams, lights, wheels.
const ART_VEH = {
  car: { body: 'M9 74 C8 66 10 58 15 56 C28 51 48 49 66 48 C76 39 86 31 96 29 C112 26 138 26 152 29 C164 32 174 41 184 48 C200 49 218 51 226 55 C232 59 233 67 232 74 C231 79 228 80 224 80 H204 A19 19 0 0 0 166 80 H84 A19 19 0 0 0 46 80 H16 C11 80 9 79 9 74Z',
    glass: ['M77 47 C84 40 92 34 99 33 L124 32 V47Z', 'M130 32 H148 C158 34 165 40 172 47 H130Z'], seams: 'M127 31 V78 M82 50 V74 M172 49 L166 62 M15 61 H226', handle: [[112, 55], [150, 55]], front: [12, 58], back: [227, 58], wheels: [[65, 80, 16], [185, 80, 16]], bump: [[7, 70, 12], [222, 70, 12]] },
  sarka: { body: 'M14 74 C13 66 15 59 21 57 C34 53 52 51 68 50 C78 42 86 35 95 33 C110 31 134 31 146 33 C156 36 163 43 170 50 C184 51 202 53 212 56 C220 60 223 66 222 74 C221 79 218 80 214 80 H198 A17 17 0 0 0 164 80 H82 A17 17 0 0 0 48 80 H20 C16 80 14 79 14 74Z',
    glass: ['M80 49 C86 43 92 38 98 37 L119 36 V49Z', 'M125 36 H143 C151 38 156 43 161 49 H125Z'], seams: 'M122 35 V78 M84 52 V74 M20 62 H216', handle: [[108, 56], [144, 56]], front: [17, 59], back: [217, 60], wheels: [[65, 81, 14.5], [181, 81, 14.5]], bump: [[12, 71, 11], [213, 71, 11]] },
  hatch: { body: 'M15 74 C14 65 17 59 23 57 C36 53 54 51 72 49 C84 38 92 30 102 28 C120 25 146 25 160 28 C170 32 177 44 184 54 C190 59 192 66 191 74 C190 79 188 80 184 80 H176 A19 19 0 0 0 138 80 H86 A19 19 0 0 0 48 80 H22 C17 80 15 79 15 74Z',
    glass: ['M83 48 C91 39 98 33 104 32 L130 31 V48Z', 'M136 31 H156 C164 34 169 41 173 48 H136Z'], seams: 'M133 30 V78 M88 51 V74 M21 62 H188', handle: [[118, 56]], front: [18, 59], back: [186, 60], wheels: [[67, 81, 16], [157, 81, 16]], bump: [[13, 71, 11], [183, 71, 10]] },
  suv: { body: 'M16 74 V56 C16 50 20 48 27 47 L62 45 L76 24 C78 21 80 20 84 20 H162 C168 20 171 22 172 27 L178 46 C184 47 186 50 186 55 V74 C186 79 184 80 180 80 H171 A21 21 0 0 0 129 80 H79 A21 21 0 0 0 37 80 H22 C18 80 16 79 16 74Z',
    glass: ['M72 44 L83 27 H118 V44Z', 'M124 27 H162 L168 44 H124Z'], seams: 'M121 22 V78 M71 47 V72 M22 58 H182', handle: [[108, 52]], front: [19, 55], back: [181, 54], wheels: [[58, 81, 18.5, 1], [150, 81, 18.5, 1]], bump: [[13, 69, 13], [178, 69, 11]], over: '<path d="M82 17 H158 M90 17 V20 M150 17 V20" stroke="#23262b" stroke-width="2.4"/><rect x="184" y="44" width="8" height="27" rx="4" fill="#1b1d21"/>' },
  humvee: { body: 'M8 74 V54 C8 50 11 48 16 47 L64 45 L76 26 H170 L178 45 L224 47 C230 48 232 51 232 55 V74 C232 78 230 80 226 80 H212 A24 24 0 0 0 164 80 H88 A24 24 0 0 0 40 80 H14 C10 80 8 78 8 74Z',
    glass: ['M74 44 L83 30 H117 V44Z', 'M124 30 H165 L171 44 H124Z'], seams: 'M120 28 V78 M72 46 V74 M176 46 V74 M12 58 H228 M22 47 L30 58 M44 46 L52 58', handle: [[106, 53], [162, 53]], front: [11, 55], back: [228, 54], wheels: [[64, 82, 20.5, 1], [188, 82, 20.5, 1]], bump: [[4, 68, 12], [226, 68, 12]], over: '<path d="M104 26 L98 5" stroke="#23262b" stroke-width="1.5"/><path d="M138 26 V20 H160 V26" fill="none" stroke="#23262b" stroke-width="2.2"/>' },
};

// vehicleArtSVG draws one kind of vehicle from the side, front to the left
// (viewBox 240 × 110), in its colour.
function vehicleArtSVG(kind, color) {
  const sh = artId('vs'), gl = artId('vg'), tp = artId('vt');
  const defs = `<defs>${artGrad(sh, [[0, '#fff', 0.42], [0.28, '#fff', 0.1], [0.5, '#000', 0], [0.56, '#fff', 0.1], [1, '#000', 0.5]])}${artGrad(gl, [[0, '#9fc3d6'], [0.55, '#3f5f72'], [1, '#1c2c37']])}${artGrad(tp, [[0, '#8b8a68'], [0.4, '#6d6e4f'], [1, '#414432']])}</defs>`;
  const wrap = (s) => `<svg viewBox="0 0 240 110" class="va-svg" role="img" aria-hidden="true">${defs}${s}</svg>`;
  const paint = (d) => `<path d="${d}" fill="${color}"/><path d="${d}" fill="url(#${sh})"/><path d="${d}" fill="none" stroke="#000" stroke-opacity=".4" stroke-width="1"/>`;
  const shadow = (x0, x1) => `<ellipse cx="${(x0 + x1) / 2}" cy="98" rx="${(x1 - x0) / 2}" ry="5.5" fill="#000" opacity=".34"/>`;
  if (kind === 'boat') {
    const hull = 'M22 56 C40 60 150 62 224 48 C222 66 208 82 186 85 H50 C34 84 24 72 22 56Z';
    return wrap(`<path d="M2 88 Q22 81 42 87 T84 87 T126 87 T168 87 T210 87 T240 85 V104 H2Z" fill="#2b5f86" opacity=".55"/>
      <path d="M20 40 h14 l3 16 h-3 v26 l-5 10 h-7 l1 -10 -4 -4 v-28Z" fill="#22262c"/><path d="M20 40 h14 l1 5 h-15Z" fill="#c8452f"/>
      ${paint(hull)}<path d="M22 58 C60 64 160 64 223 50" stroke="#fff" stroke-opacity=".45" stroke-width="2.4" fill="none"/><path d="M30 72 C80 76 170 76 214 68" stroke="#000" stroke-opacity=".3" stroke-width="1.5" fill="none"/>
      <path d="M96 57 V44 h20 v13 M140 56 l5 -16 h4 l-3 16" fill="none" stroke="#2a2e35" stroke-width="4"/><path d="M60 58 h22 v-7 h-22Z" fill="#3a3f47"/><path d="M196 52 q6 -8 14 -3" stroke="#d9c79a" stroke-width="1.6" fill="none"/>
      <path d="M0 92 Q20 86 40 91 T80 91 T120 91 T160 91 T200 91 T240 90 V108 H0Z" fill="#3f86b5" opacity=".6"/><path d="M8 95 q16 -5 32 0 M96 96 q18 -5 36 0 M178 95 q18 -5 36 0" stroke="#d9efff" stroke-opacity=".5" stroke-width="1.3" fill="none"/>`);
  }
  if (kind === 'moto') {
    return wrap(`${shadow(32, 208)}${ART_WHEEL(56, 76, 21)}${ART_WHEEL(184, 76, 21)}
      <path d="M56 76 L80 40 L74 28 M184 76 L142 70 L128 80" stroke="#9aa3ad" stroke-width="4" fill="none" stroke-linecap="round"/><path d="M74 28 L88 24 M74 28 l-10 5" stroke="#1d2025" stroke-width="3.6" stroke-linecap="round"/>
      <path d="M34 62 Q54 44 78 60 l-3 4 Q56 52 38 66Z M170 54 Q196 48 208 66 l-4 3 Q192 57 170 60Z" fill="${color}"/>
      <path d="M94 60 h34 l10 22 h-40Z" fill="#33383f"/><path d="M98 64 h28 M99 69 h31 M100 74 h33" stroke="#7b848f" stroke-width="2"/><path d="M124 82 H176 l24 -4 v5 l-22 5 H126Z" fill="#a9b1ba"/>
      ${paint('M82 38 C96 30 116 32 128 42 L132 56 L98 60 C88 56 82 48 82 38Z')}<path d="M126 44 C146 38 170 38 192 44 C194 50 188 53 180 53 H132Z" fill="#1b1d21"/><path d="M130 46 C150 41 170 41 186 45" stroke="#fff" stroke-opacity=".2" stroke-width="1.3" fill="none"/>
      <circle cx="69" cy="36" r="7" fill="#e9eef2"/><circle cx="69" cy="36" r="7" fill="none" stroke="#2a2e34" stroke-width="2"/><rect x="190" y="46" width="8" height="5" rx="2" fill="#d63b2c"/>`);
  }
  if (kind === 'truck') {
    let ribs = '';
    for (let x = 112; x < 230; x += 23) ribs += `M${x} 23 V73 `;
    return wrap(`${shadow(12, 232)}<rect x="14" y="72" width="218" height="9" rx="2" fill="#24272c"/>
      <path d="M97 72 V29 C98 23 102 21 108 20 C140 16 192 16 224 20 C230 21 232 24 232 29 V72Z" fill="url(#${tp})"/><path d="${ribs}" stroke="#000" stroke-opacity=".28" stroke-width="1.5"/><path d="M99 27 C140 21 190 21 230 27" stroke="#fff" stroke-opacity=".25" stroke-width="1.5" fill="none"/><rect x="96" y="64" width="137" height="9" fill="${color}"/><rect x="96" y="64" width="137" height="9" fill="#000" opacity=".25"/>
      ${paint('M12 78 V56 C12 50 16 47 24 46 L44 44 L52 21 C53 18 55 17 58 17 H86 C90 17 92 19 92 23 V78 H70 A18 18 0 0 0 34 78Z')}
      <path d="M52 43 L58 23 H84 V43Z" fill="url(#${gl})"/><path d="M58 41 L66 24 h5 l-7 17Z" fill="#fff" opacity=".28"/><path d="M50 46 V76 M90 20 V76 M16 56 H46" stroke="#000" stroke-opacity=".35" stroke-width="1.1"/><rect x="76" y="50" width="8" height="2.4" rx="1.2" fill="#1c1f24"/><rect x="9" y="68" width="13" height="9" rx="2" fill="#2c3036"/><circle cx="17" cy="59" r="4" fill="#fff2cf"/><circle cx="17" cy="59" r="4" fill="none" stroke="#2c3036" stroke-width="1.3"/><rect x="102" y="76" width="34" height="13" rx="3" fill="#33373e"/>
      ${ART_WHEEL(52, 84, 15, 1)}${ART_WHEEL(172, 84, 15, 1)}${ART_WHEEL(206, 84, 15, 1)}`);
  }
  const V = ART_VEH[kind] || ART_VEH.car, xs = V.wheels.map(q => q[0]);
  return wrap(`${shadow(xs[0] - 46, xs[1] + 40)}${V.wheels.map(([x, y, r]) => `<circle cx="${x}" cy="${y}" r="${r + 3.5}" fill="#0b0c0f"/>`).join('')}${paint(V.body)}
    ${V.glass.map(d => `<path d="${d}" fill="url(#${gl})"/><path d="${d}" fill="none" stroke="#0d1216" stroke-width="1.4"/>`).join('')}<path d="M${V.wheels[0][0] + 34} 45 l9 -11 h6 l-9 11Z M${V.wheels[1][0] - 40} 45 l8 -12 h4 l-8 12Z" fill="#fff" opacity=".22"/>
    <path d="${V.seams}" stroke="#000" stroke-opacity=".32" stroke-width="1.1" fill="none"/><path d="${V.seams.replace(/.*M(?=[^M]*H\d+)/, 'M')}" stroke="#fff" stroke-opacity=".12" transform="translate(0 1.3)" fill="none"/>
    ${V.handle.map(([x, y]) => `<rect x="${x}" y="${y}" width="9" height="2.3" rx="1.150" fill="#1b1e22"/>`).join('')}${V.over || ''}
    ${V.bump.map(([x, y, w]) => `<rect x="${x}" y="${y}" width="${w}" height="8" rx="3" fill="#2b2f35"/><rect x="${x + 1}" y="${y + 1}" width="${w - 2}" height="1.5" rx=".7" fill="#fff" opacity=".22"/>`).join('')}
    <rect x="${V.front[0]}" y="${V.front[1]}" width="8" height="6" rx="2.4" fill="#fff4d6"/><rect x="${V.back[0] - 4}" y="${V.back[1]}" width="6" height="7" rx="1.8" fill="#d8392b"/>
    ${V.wheels.map(q => ART_WHEEL(...q)).join('')}`);
}
// ------------------------------------------- pictures of the server's settings

const ART_SKIN = '#b98b6b';

// The player's own rifle and hands, bottom right of what they see.
const ART_AIM = '<path d="M160 90 V71 L118 60 L88 55.5 L87.5 58 L118 67 L128 90Z" fill="#202226"/><path d="M160 71 L118 60 L88 55.5 L88.2 57 L118 63 L160 76Z" fill="#fff" opacity=".12"/><path d="M72 53.4 L90 55.8 L89.5 58.4 L71.8 55.200Z" fill="#141518"/><path d="M76 53.5 l-.6 -4 h1.7 l.8 4.300Z M117 60.5 l1 -6.5 h7 l1.5 8.500Z" fill="#141518"/><path d="M119.5 56 h4 v3 h-4Z" fill="#6f8a94"/><path d="M92 58 C95 55 101 55.5 105 59 L117 71 C120 76 116 82 109 79 L96 68 C92 65 90 61 92 58Z" fill="#4b4a3c"/><path d="M93 59.5 l7 1 M95 63 l7 1.5 M98 66.5 l7 2" stroke="#000" stroke-opacity=".35" stroke-width="1"/><path d="M104 70 L118 76 L132 90 H98Z" fill="#46523c"/><path d="M137 80 C142 76 150 77 153 82 L156 90 H134Z" fill="#4b4a3c"/>';

// gpScene: the game as the player sees it, with a crosshair; inner over it.
function gpScene(inner) {
  return artLand('day', ART_AIM + inner + '<path d="M80 41 v-4 M80 49 v4 M76 45 h-4 M84 45 h4" stroke="#fff" stroke-width="1.2" opacity=".9"/>', { seed: 6 });
}

// The camera: over the shoulder (third person), the hands and the rifle
// (first), a car from behind (third person in vehicles only).
function srvViewSVG(first) {
  if (first === 'car') {
    const g = artId('rc');
    return artLand('day', `<path d="M66 90 L76 53 H84 L104 90Z" fill="#6d6a5e"/><path d="M79.6 56 h.8 l.6 5 h-2Z M78.9 65 h2.2 l1 9 h-4.200Z" fill="#e9e2c8" opacity=".7"/>
      <ellipse cx="80" cy="84" rx="33" ry="4.5" fill="#000" opacity=".4"/><rect x="54" y="74" width="10" height="11" rx="2.5" fill="#15171a"/><rect x="96" y="74" width="10" height="11" rx="2.5" fill="#15171a"/>
      <path d="M63 57 C65 48 67 43 70 41.5 C76 40 84 40 90 41.5 C93 43 95 48 97 57Z" fill="#7d2a22"/><path d="M66.5 55.5 C68 49 69.5 45 72 44.3 C77 43.3 83 43.3 88 44.3 C90.5 45 92 49 93.5 55.500Z" fill="#26343e"/><path d="M69 55 L74 45 h5 l-5 10Z" fill="#fff" opacity=".18"/>
      <path d="M52 79 C50 70 51 61 55 58 C62 55 98 55 105 58 C109 61 110 70 108 79 C100 81 60 81 52 79Z" fill="#a8392d"/><path d="M52 79 C50 70 51 61 55 58 C62 55 98 55 105 58 C109 61 110 70 108 79 C100 81 60 81 52 79Z" fill="url(#${g})"/>
      <path d="M54 62 h12 v6 h-13Z M106 62 h-12 v6 h13Z" fill="#ff5a3c"/><rect x="71" y="64" width="18" height="6" rx="1" fill="#e9ecee"/><rect x="50.5" y="73" width="59" height="6" rx="2.5" fill="#2a2e34"/>`,
    { seed: 4, defs: artGrad(g, [[0, '#fff', 0.35], [0.4, '#fff', 0], [1, '#000', 0.4]]) });
  }
  if (first) return artLand('day', ART_AIM, { seed: 4 });
  return artLand('day', artMan(60, 122, 82, { rifle: true, rim: '#ffe9b8' }), { seed: 4 });
}

// An infected ahead, with or without the crosshair on it.
function srvCrossSVG(on) {
  return artLand('day', artInfected(76, 78, 42) + (on ? '<g stroke-linecap="round"><path d="M80 47 v-5 M80 55 v5 M76 51 h-5 M84 51 h5" stroke="#000" stroke-opacity=".5" stroke-width="2.6"/><path d="M80 47 v-5 M80 55 v5 M76 51 h-5 M84 51 h5" stroke="#fff" stroke-width="1.3"/></g>' : ''), { seed: 8 });
}

// Two players and the voice between them, finer as the codec quality rises
// (0–30); a crossed speaker when voice chat is off.
function srvVoiceSVG(off, q) {
  let mid;
  if (off) {
    mid = `<g transform="translate(80 42)"><path d="M-15 -5 h7 l9 -8 v26 l-9 -8 h-7Z" fill="#aab4c8"/><path d="M8 -6 l12 12 M20 -6 l-12 12" stroke="#ff5a5f" stroke-width="3.2" stroke-linecap="round"/></g>`;
  } else {
    const levels = 2 + Math.round(Math.max(0, Math.min(30, q)) / 2.5), pts = [];
    for (let i = 0; i <= 72; i++) {
      const u = i / 72, env = Math.pow(Math.sin(Math.PI * u), 0.8) * (0.55 + 0.45 * Math.sin(u * 23));
      pts.push(`${(48 + u * 64).toFixed(1)} ${(42 - Math.round(Math.sin(u * 52) * env * levels / 2) / (levels / 2) * 14).toFixed(1)}`);
    }
    const d = 'M' + pts.join('L');
    mid = `<path d="${d}" fill="none" stroke="#ff8a3d" stroke-opacity=".28" stroke-width="5" stroke-linejoin="round"/><path d="${d}" fill="none" stroke="#ffb077" stroke-width="1.7" stroke-linejoin="round"/>`;
  }
  return artLand('night', artMan(28, 84, 58, { front: true, rim: '#9fc0ff', c: { coat: '#4a5668' } }) + artMan(132, 84, 58, { front: true, rim: '#9fc0ff', c: { coat: '#6a4b3a', hat: '#23252c' } }) + mid, { seed: 5, horizon: 0.66, trees: false });
}

// The players waiting to log in, and how many go in at once.
function srvQueueSVG(conc, wait) {
  const n = Math.max(1, Math.min(10, Math.round(2 + Math.log10(Math.max(1, wait)) * 3))), coats = ['#5a6a50', '#6a5140', '#4a5a70', '#6b6046', '#54485f'];
  let q = '', a = '';
  for (let i = n - 1; i >= 0; i--) q += `<g opacity="${(1 - i * 0.055).toFixed(2)}">${artMan(96 - i * 9.4, 80 - i * 0.35, 27 - i * 0.5, { front: true, hat: i % 3 !== 1, c: { coat: coats[i % 5], hat: ['#2f3528', '#3a2f2a', '#23262d'][i % 3] } })}</g>`;
  const go = Math.max(1, Math.min(6, conc));
  for (let i = 0; i < go; i++) { const y = (46 + (i - (go - 1) / 2) * 5.6).toFixed(1); a += `<path d="M105 ${y} h9 m-3 -2.2 l3 2.2 -3 2.2" stroke="#4fe3a3" stroke-width="1.5" fill="none" stroke-linecap="round"/>`; }
  const g = artId('qg');
  return artLand('dusk', `${q}<path d="M118 82 V26 L152 20 V86Z" fill="#23283a"/><path d="M118 26 L152 20 V23 L118 29Z" fill="#ff8a3d"/><path d="M125 82 V44 L145 41.5 V85Z" fill="url(#${g})"/><path d="M118 82 l-26 6 h62 l-8 -3Z" fill="#ffcf8a" opacity=".22"/><g fill="#4fe3a3"><circle cx="126" cy="35.5" r="1.5"/><circle cx="132" cy="34.5" r="1.5"/><circle cx="138" cy="33.5" r="1.5"/><circle cx="144" cy="32.5" r="1.5" opacity=".35"/></g>${a}`,
    { seed: 9, defs: artGrad(g, [[0, '#ffe2ae'], [1, '#f0914a']]) });
}

// lightingConfig: the four nights — bright, really dark, Sakhal's snow, and
// Nasdara's desert — around a small fire.
function gpNightSVG(n) {
  const P = [
    { sky: ['#0b1c3a', '#1d3b63', '#4a72a0'], hills: ['#3f648c', '#2c4a6c', '#1e3551', '#142740'], tree: '#0b1828', mist: '#7ea3cc', stars: 1, dim: 1, glow: 0.7, fire: 0.45 },
    { sky: ['#010204', '#030509', '#070a11'], hills: ['#070b12', '#060910', '#05070c', '#040609'], tree: '#010203', mist: '#0a0f18', stars: 0.3, dim: 0.25, glow: 0.08, fire: 1 },
    { sky: ['#0a2036', '#1c4766', '#5f90ac'], hills: ['#5e86a0', '#88abc1', '#b3cbdb', '#d6e4ee'], tree: '#16303f', mist: '#b9d4e4', stars: 0.8, dim: 1, glow: 0.6, fire: 0.5, snow: 1 },
    { sky: ['#150f2b', '#432d4f', '#93597a'], hills: ['#7a4f5e', '#694252', '#4d3140', '#3a2530'], tree: '#1b1220', mist: '#a96f80', stars: 0.8, dim: 1, glow: 0.55, fire: 0.55, bare: 1 },
  ][n];
  if (!P) return '';
  const g = artId('nf');
  return artLand({ ...P, light: '#eaf1ff', at: [0.78, 0.2] }, `<circle cx="78" cy="74" r="${22 + P.fire * 18}" fill="url(#${g})"/>${artMan(62, 81, 27, { hat: true, rim: '#ffb15c', c: n === 1 ? { coat: '#2a2a25', legs: '#14161b', pack: '#33291b' } : {} })}<path d="M72 80 l12 -3 M72 77 l12 3" stroke="#3b2414" stroke-width="2.2" stroke-linecap="round"/><path d="M78 64 C82 69 83.5 72 82 76 C81 79 75 79 74 76 C73 73 76 71 78 64Z" fill="#ff9a3c"/><path d="M78 70 C80 73 80.5 75 79.5 77 C78.5 78.3 77 78 76.5 76.5 C76.2 74.5 77.5 73 78 70Z" fill="#ffe28a"/>`,
    { seed: 12 + n, trees: !P.bare, defs: artGlow(g, '#ffab4d', 0.5 + P.fire * 0.4) });
}

// use3DMap: the map full screen, or a paper map in the hands.
function gpMapPicker(cur, onPick, disabled) {
  const sheet = (w, h, seed) => {
    let iso = '';
    const r = artRand(seed);
    for (let i = 0; i < 5; i++) { const cx = w * (0.12 + r() * 0.76), cy = h * (0.15 + r() * 0.7); for (let k = 1; k < 4; k++) iso += `<ellipse cx="${cx.toFixed(1)}" cy="${cy.toFixed(1)}" rx="${(k * w * 0.05 * (0.8 + r() * 0.5)).toFixed(1)}" ry="${(k * h * 0.065 * (0.8 + r() * 0.5)).toFixed(1)}" transform="rotate(${Math.round(r() * 90)} ${cx.toFixed(1)} ${cy.toFixed(1)})"/>`; }
    return `<rect width="${w}" height="${h}" fill="#e2d6b2"/><path d="M0 0 H${w * 0.3} Q${w * 0.36} ${h * 0.3} ${w * 0.16} ${h * 0.46} T0 ${h * 0.7}Z M${w * 0.55} ${h} Q${w * 0.5} ${h * 0.7} ${w * 0.72} ${h * 0.62} T${w} ${h * 0.4} V${h * 0.78} L${w * 0.86} ${h}Z" fill="#a9bd86" opacity=".75"/><path d="M${w * 0.8} ${h} Q${w * 0.88} ${h * 0.86} ${w} ${h * 0.8} V${h}Z" fill="#7fb0cf"/><g fill="none" stroke="#a87b4c" stroke-width=".5" opacity=".6">${iso}</g>
      <path d="M0 ${h * 0.8} C${w * 0.25} ${h * 0.55} ${w * 0.45} ${h * 0.75} ${w * 0.62} ${h * 0.5} S${w * 0.85} ${h * 0.25} ${w} ${h * 0.12}" fill="none" stroke="#fff" stroke-width="3.2"/><path d="M0 ${h * 0.8} C${w * 0.25} ${h * 0.55} ${w * 0.45} ${h * 0.75} ${w * 0.62} ${h * 0.5} S${w * 0.85} ${h * 0.25} ${w} ${h * 0.12}" fill="none" stroke="#d9823f" stroke-width="1.8"/><path d="M${w * 0.4} 0 C${w * 0.46} ${h * 0.3} ${w * 0.36} ${h * 0.5} ${w * 0.44} ${h}" fill="none" stroke="#5f9bc4" stroke-width="1.6"/>
      <g fill="#8d3f2e">${[[0.6, 0.47], [0.63, 0.52], [0.57, 0.53], [0.21, 0.66], [0.24, 0.7], [0.83, 0.24]].map(([a, b]) => `<rect x="${(w * a).toFixed(1)}" y="${(h * b).toFixed(1)}" width="${(w * 0.022).toFixed(1)}" height="${(w * 0.017).toFixed(1)}"/>`).join('')}</g><path d="M${w / 4} 0 V${h} M${w / 2} 0 V${h} M${w * 0.75} 0 V${h} M0 ${h / 3} H${w} M0 ${h * 2 / 3} H${w}" stroke="#6f6247" stroke-width=".4" opacity=".55"/>`;
  };
  const flat = () => `<svg viewBox="0 0 160 90" aria-hidden="true">${sheet(160, 90, 3)}<path d="M98 45 c0 -5 -7 -5 -7 0 0 3 3.5 7 3.5 7 s3.5 -4 3.5 -7Z" fill="#e5484d"/><circle cx="94.5" cy="44.5" r="1.3" fill="#fff"/><path d="M0 0 H160 V7 H0Z" fill="#141a26" opacity=".85"/><circle cx="6" cy="3.5" r="1.2" fill="#ff8a3d"/><rect x="11" y="2.5" width="26" height="2" rx="1" fill="#8d97ab"/></svg>`;
  const held = () => artLand('day', `<g transform="matrix(.7 .02 -.13 .6 30 31)"><path d="M-3 -3 H143 V93 H-3Z" fill="#000" opacity=".25" transform="translate(3 4)"/>${sheet(140, 90, 3)}<path d="M35 0 V90 M105 0 V90" stroke="#000" stroke-opacity=".14" stroke-width="3"/><path d="M36 0 h34 v90 h-34Z" fill="#fff" opacity=".1"/></g>
    <path d="M0 90 V74 L14 64 C19 60 26 61 28 65 L25 69 L33 68 C37 68 38 72 34 74 L22 80 L16 90Z M160 90 V74 L141 64 C136 60 129 61 127 65 L130 69 L122 68 C118 68 117 72 121 74 L133 80 L142 90Z" fill="${ART_SKIN}"/><path d="M0 90 V72 L10 66 L20 82 L15 90Z M160 90 V72 L146 66 L136 82 L143 90Z" fill="#46523c"/>`, { seed: 7, horizon: 0.4 });
  return gpPicker(t('gp.map'), [
    { v: false, art: flat, title: t('gp.map.2d'), sub: t('gp.map.2d.sub') },
    { v: true, art: held, title: t('gp.map.3d'), sub: t('gp.map.3d.sub') },
  ], cur, onPick, disabled);
}

// disablePersonalLight: the faint glow around a player at night, or none.
function gpLightPicker(cur, onPick, disabled) {
  const night = (glow) => {
    const g = artId('pl');
    const M = glow ? ART_MOOD.night : { ...ART_MOOD.night, sky: ['#010204', '#030509', '#080b13'], hills: ['#080c14', '#070a11', '#05080d', '#04060a'], tree: '#010203', mist: '#0c121c', stars: 0.3 };
    return artLand(M, `${glow ? `<ellipse cx="80" cy="70" rx="46" ry="24" fill="url(#${g})"/>` : ''}<g opacity="${glow ? 1 : 0.28}">${artMan(80, 82, 46, { rifle: true, rim: glow ? '#c9d9ff' : '' })}</g>`, { seed: 14, light: false, defs: artGlow(g, '#c3d4ff', 0.7) });
  };
  return gpPicker(t('gp.plight'), [
    { v: false, art: () => night(true), title: t('gp.plight.on'), sub: t('gp.plight.on.sub') },
    { v: true, art: () => night(false), title: t('gp.plight.off'), sub: t('gp.plight.off.sub') },
  ], cur, onPick, disabled);
}

// artScene: a picture for a page's empty or first state.
function artScene(name) {
  if (name === 'radio') {
    const g = artId('rd');
    return artLand('dusk', `${[16, 26, 36].map(r => `<path d="M${118 - r * 0.7} ${30 - r * 0.7} A${r} ${r} 0 0 0 ${118 - r * 0.7} ${30 + r * 0.7} M${118 + r * 0.7} ${30 - r * 0.7} A${r} ${r} 0 0 1 ${118 + r * 0.7} ${30 + r * 0.7}" fill="none" stroke="#ffcf8f" stroke-opacity="${(0.95 - r * 0.02).toFixed(2)}" stroke-width="1.3" stroke-linecap="round"/>`).join('')}
      <path d="M108 104 L117 30 h2 L128 104 M111 82 L125 82 M113 66 L123 66 M115 50 L121 50 M111 82 L123 66 M125 82 L113 66 M113 66 L121 50 M123 66 L115 50" stroke="#0d1120" stroke-width="1.7" fill="none"/><circle cx="118" cy="30" r="8" fill="url(#${g})"/><circle cx="118" cy="29" r="2" fill="#ff5a3c"/>${artMan(46, 104, 56, { rifle: true, rim: '#ffbd73' })}`, { h: 110, seed: 21, defs: artGlow(g, '#ff6a3d', 0.9) });
  }
  return artLand('dusk');
}

// ------------------------------------------------------- the sky and weather

// skySVG draws the sky at in-game minute m: the sun on its arc by day, the
// moon by night, over hills and firs.
function skySVG(m, sunrise, sunset) {
  const day = m >= sunrise && m < sunset;
  const frac = day ? (m - sunrise) / Math.max(1, sunset - sunrise)
    : (((m - sunset) % 1440) + 1440) % 1440 / Math.max(1, 1440 - (sunset - sunrise));
  const alt = Math.sin(Math.PI * frac);
  const x = (70 + 860 * frac).toFixed(1), y = (172 - 128 * alt).toFixed(1);
  // Low sun = dawn or dusk colours.
  const phase = !day ? 'night' : alt < 0.28 ? 'dusk' : 'day';
  const M = ART_MOOD[phase], s = artId('ds'), g = artId('dg'), f = artId('df'), k = artId('dm'), r = artRand(17);
  let stars = '';
  if (!day) for (let i = 0; i < 90; i++) stars += `<circle cx="${(r() * 1000).toFixed(0)}" cy="${(r() * 140).toFixed(0)}" r="${(0.5 + r() * 1.1).toFixed(1)}" opacity="${(0.25 + r() * 0.7).toFixed(2)}"/>`;
  const H = M.hills, ridge = (yy, amp, seed) => artRidge(1000, 200, yy, amp, seed);
  return `<svg class="dn-sky-svg ${phase}" viewBox="0 0 1000 200" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
    <defs>${artGrad(s, M.sky.map((c, i, a) => [(i / (a.length - 1)).toFixed(2), c]))}${artGlow(g, day ? '#ffe3a0' : '#cfe0ff', 0.85)}${artGrad(f, [[0, M.mist, 0], [1, M.mist, 0.4]])}<mask id="${k}"><rect width="1000" height="200" fill="#fff"/><circle cx="${+x + 6}" cy="${+y - 4}" r="12" fill="#000"/></mask></defs>
    <rect width="1000" height="200" fill="url(#${s})"/>${stars ? `<g fill="#fff">${stars}</g>` : ''}
    <path d="M70 172 Q500 -84 930 172" fill="none" stroke="#fff" stroke-opacity=".22" stroke-dasharray="4 7"/>
    <circle cx="${x}" cy="${y}" r="${day ? 78 : 56}" fill="url(#${g})"/>${day ? `<circle cx="${x}" cy="${y}" r="16" fill="#fff0bd"/>` : `<circle cx="${x}" cy="${y}" r="14" fill="#eaf0fb" mask="url(#${k})"/>`}
    <path d="${ridge(138, 14, 5)}" fill="${H[0]}"/><rect y="124" width="1000" height="44" fill="url(#${f})"/>
    <path d="${artForest(-5, 1005, 160, 9, 19, 9, 31)}" fill="${H[1]}"/><path d="${ridge(156, 9, 9)}" fill="${H[1]}"/><rect y="146" width="1000" height="36" fill="url(#${f})" opacity=".6"/>
    <path d="${artForest(-5, 1005, 180, 14, 32, 17, 47)}" fill="${H[2]}"/><path d="${ridge(176, 7, 13)}" fill="${H[2]}"/>
    <path d="${artForest(-10, 170, 202, 34, 68, 24, 61)}${artForest(850, 1010, 202, 34, 62, 24, 73)}" fill="${M.tree}"/><path d="${ridge(193, 5, 21)}" fill="${H[3]}"/>
  </svg>`;
}

// ------------------------------------------- the land under its own weather

const artMix = (a, b, t) => {
  const p = (s, i) => parseInt(s.slice(1 + i * 2, 3 + i * 2), 16), k = Math.max(0, Math.min(1, t));
  return '#' + [0, 1, 2].map(i => Math.round(p(a, i) + (p(b, i) - p(a, i)) * k).toString(16).padStart(2, '0')).join('');
};

// artBroad: a leafy tree, artShrub: a dry bush; the foot at x, y.
function artBroad(x, y, ht, seed) {
  const r = artRand(seed), f = (n) => n.toFixed(1), ball = (cx, cy, k) => `M${f(cx - k)} ${f(cy)}a${f(k)} ${f(k)} 0 1 0 ${f(2 * k)} 0a${f(k)} ${f(k)} 0 1 0 ${f(-2 * k)} 0Z`;
  let d = `M${f(x - ht * 0.03)} ${f(y)}L${f(x - ht * 0.018)} ${f(y - ht * 0.5)}H${f(x + ht * 0.018)}L${f(x + ht * 0.03)} ${f(y)}Z`;
  for (let i = 0; i < 7; i++) d += ball(x + (r() - 0.5) * ht * 0.44, y - ht * (0.46 + r() * 0.38), ht * (0.13 + r() * 0.08));
  return d + ball(x, y - ht * 0.66, ht * 0.22);
}
function artShrub(x, y, ht, seed) {
  const r = artRand(seed), f = (n) => n.toFixed(1);
  let d = `M${f(x - ht)} ${f(y)}`;
  for (let i = 0; i < 4; i++) d += `q${f(ht * (0.1 + r() * 0.12))} ${f(-ht * (0.5 + r() * 0.5))} ${f(ht * 0.5)} ${f(i < 2 ? -ht * 0.16 : ht * 0.16)}`;
  return d + 'Z';
}
const artRow = (one, x0, x1, y, lo, hi, gap, seed) => {
  const r = artRand(seed);
  let d = '';
  for (let x = x0; x < x1; x += gap * (0.55 + r() * 0.9)) d += one(x, y + r() * hi * 0.12, lo + (hi - lo) * r() * (0.6 + r() * 0.4), Math.round(x * 7 + seed));
  return d;
};

// The lands the maps are made of: the hills by day from the farthest to the
// nearest, what grows on them, how high they are.
const ART_LANDS = {
  wood: { hills: ['#93b1b5', '#66898a', '#3f6053', '#2b4539'], tree: '#1c3029', amp: 1 },
  plain: { hills: ['#a9bfae', '#86a37c', '#5f8152', '#3d5b3a'], tree: '#22382a', amp: 0.5 },
  snow: { hills: ['#c7d4e0', '#aebfce', '#d5e0ea', '#f0f5f9'], tree: '#2b3f4c', amp: 1.1 },
  arid: { hills: ['#d6b594', '#c0946c', '#a5764f', '#7d5638'], tree: '#5b5433', amp: 0.75 },
};
const ART_LAND_OF = { livonia: 'plain', pripyat: 'plain', sakhal: 'snow', namalsk: 'snow', siberia: 'snow', nasdara: 'arid', takistan: 'arid', iztek: 'arid' };

// landSVG: the land of a map (o.map) at minute o.m of a day with its sunrise
// and sunset (o.rise, o.set), under its weather: cloud, rain, snow and fog
// from 0 to 1. o.off: the server is down, and nobody is there.
function landSVG(o) {
  const W = 1600, L0 = -400, R = 1200, H = 260, kind = ART_LAND_OF[o.map] || 'wood', L = ART_LANDS[kind]; // from x = L0 to R
  const lim = (v) => Math.max(0, Math.min(1, v || 0)), cloud = lim(o.cloud), rain = lim(o.rain), snow = lim(o.snow), fog = lim(o.fog);
  const day = o.m >= o.rise && o.m < o.set, inside = Math.min(o.m - o.rise, o.set - o.m); // minutes since dawn or to dusk
  const lum = lim((inside + 35) / 95), red = lim(1 - Math.abs(inside - 8) / 58) * (1 - cloud * 0.75);
  const id = ['ls', 'lg', 'lf', 'lm', 'lh', 'lr', 'lc'].map(artId), four = [0, 1, 2, 3];
  const NIGHT = ['#050a18', '#0b1530', '#182a4c', '#2b3f66'], DAY = ['#356892', '#6fa0bf', '#abcad4', '#e8dfc6'], DUSK = ['#1b2146', '#5a4467', '#d8743f', '#ffc07a'];
  const GN = ['#070a10', '#0d131c', '#161e2a', '#222c3a'], GD = ['#55616c', '#7d8993', '#a3adb3', '#c2c8c9'];
  const sky = four.map(i => artMix(artMix(artMix(artMix(NIGHT[i], DAY[i], lum), DUSK[i], red * 0.9), artMix(GN[i], GD[i], lum), Math.pow(cloud, 1.5) * 0.9), '#1a2129', rain * 0.4));
  const HN = ['#24385a', '#182743', '#0f1b31', '#091221'], HD = ['#8a5c5e', '#573f52', '#302b40', '#1a1c2c'], white = ART_LANDS.snow.hills;
  const tint = (c, i) => artMix(artMix(artMix(c, HN[i], (1 - lum) * 0.88), HD[i], red * 0.62), sky[2], (cloud + rain) * 0.12 * (1 - i / 5));
  const hills = L.hills.map((c, i) => tint(kind === 'snow' ? c : artMix(c, white[i], snow * 0.75), i));
  const tree = tint(L.tree, 3), wood = [0, 1, 2].map(i => kind === 'snow' ? artMix(hills[i], tree, 0.45 + i * 0.2) : hills[i]);
  const mist = artMix(sky[3], sky[2], 0.3), r = artRand(17);

  // The light on its arc: the sun by day, the moon by night.
  const night = Math.max(1, 1440 - (o.set - o.rise)), frac = day ? (o.m - o.rise) / Math.max(1, o.set - o.rise) : ((((o.m - o.set) % 1440) + 1440) % 1440) / night;
  const x = 420 + 700 * frac, y = 150 - 116 * Math.sin(Math.PI * frac), seen = 1 - cloud * 0.92;
  const light = artMix(day ? '#ffeab0' : '#d9e6ff', '#ffb066', red * 0.8);
  let stars = '';
  if (lum < 0.45) for (let i = 0; i < 140; i++) stars += `<circle cx="${(L0 + r() * W).toFixed(0)}" cy="${(r() * 150).toFixed(0)}" r="${(0.5 + r() * 1.1).toFixed(1)}" opacity="${((0.25 + r() * 0.7) * (1 - lum * 2) * (1 - cloud)).toFixed(2)}"/>`;
  let clouds = '';
  const puff = '<ellipse cx="0" cy="18" rx="64" ry="13"/><ellipse cx="-34" cy="9" rx="28" ry="16"/><ellipse cx="-8" cy="0" rx="29" ry="21"/><ellipse cx="24" cy="3" rx="27" ry="19"/><ellipse cx="48" cy="12" rx="25" ry="13"/>';
  if (cloud > 0.12) for (let i = 0, n = Math.round(3 + cloud * 14); i < n; i++) clouds += `<g transform="translate(${((i * 353 + 610) % 1660 - 420).toFixed(0)} ${(10 + r() * 82).toFixed(0)}) scale(${(0.9 + r() * 1.3).toFixed(2)} ${(0.6 + r() * 0.5).toFixed(2)})">${puff}</g>`;
  const cloudC = artMix(artMix(artMix('#1a2334', '#f1f4f5', lum), '#8d979f', cloud * lum * 0.7), '#e29a72', red * 0.55);

  // What stands on the land, drawn on the far or the middle hills.
  const lamp = lum < 0.6, dark = tint(artMix(L.tree, '#000000', 0.1), 2);
  const mast = (mx, my, mh) => `<path d="M${mx - mh * 0.09} ${my} L${mx - 1} ${my - mh} h2 L${mx + mh * 0.09} ${my} M${mx - mh * 0.07} ${my - mh * 0.24} L${mx + mh * 0.048} ${my - mh * 0.46} M${mx + mh * 0.07} ${my - mh * 0.24} L${mx - mh * 0.048} ${my - mh * 0.46} M${mx - mh * 0.048} ${my - mh * 0.46} L${mx + mh * 0.026} ${my - mh * 0.7} M${mx + mh * 0.048} ${my - mh * 0.46} L${mx - mh * 0.026} ${my - mh * 0.7}" fill="none" stroke="${dark}" stroke-width="1.6"/>${lamp ? `<circle cx="${mx}" cy="${my - mh}" r="13" fill="url(#${id[5]})"/><circle cx="${mx}" cy="${my - mh}" r="2.2" fill="#ff6248"/>` : ''}`;
  const tower = (tx, ty) => `<path d="M${tx - 9} ${ty} L${tx - 6} ${ty - 34} M${tx + 9} ${ty} L${tx + 6} ${ty - 34} M${tx - 8} ${ty - 10} L${tx + 7} ${ty - 28} M${tx + 8} ${ty - 10} L${tx - 7} ${ty - 28}" stroke="${dark}" stroke-width="1.8" fill="none"/><path d="M${tx - 13} ${ty - 34} v-15 l13 -8 13 8 v15 q-13 6 -26 0Z" fill="${dark}"/>`;
  let far = '', mid = '';
  if (kind === 'wood') {
    far = `<path transform="translate(770 142)" d="M-8 40 V-20 h5 v5 h5 v-5 h5 v5 h5 v-5 h5 V-2 h9 l6 5 h12 l4 -7 h8 v-20 h4 v4 h4 v-4 h4 v4 h4 v-4 h4 V40Z" fill="${artMix(hills[0], hills[1], 0.75)}"/>`;
    mid = mast(1120, 186, 110);
  } else if (kind === 'plain') {
    const poles = [640, 770, 900, 1030, 1160];
    mid = `<path d="${poles.map(p => `M${p} 186 v-50 M${p - 11} 142 h22 M${p - 8} 149 h16`).join(' ')}" stroke="${dark}" stroke-width="2" fill="none"/><path d="${poles.slice(1).map(p => `M${p - 141} 142 q65 16 130 0 M${p - 119} 142 q65 16 130 0`).join(' ')}" stroke="${dark}" stroke-width=".8" fill="none" opacity=".8"/>${tower(836, 190)}`;
  } else if (kind === 'snow') {
    const side = artMix(hills[0], sky[2], 0.18), cap = tint('#f7fafc', 0);
    far = `${snow > 0.6 ? '' : `<g fill="${artMix(cloudC, sky[1], 0.35)}" opacity=".6"><ellipse cx="868" cy="38" rx="20" ry="9"/><ellipse cx="900" cy="27" rx="34" ry="11"/><ellipse cx="950" cy="18" rx="52" ry="11"/></g>`}<path d="M560 170 Q730 134 800 72 L826 50 Q836 56 846 53 Q858 48 866 52 L892 74 Q960 136 1130 170Z" fill="${side}"/><path d="M769 98 L800 72 L826 50 Q836 56 846 53 Q858 48 866 52 L892 74 L922 101 L900 94 L886 108 L866 90 L850 112 L832 92 L812 108 L796 92Z" fill="${cap}"/><path d="M846 53 Q858 48 866 52 L892 74 Q960 136 1130 170 H900 Q860 110 846 53Z" fill="#000" opacity=".1"/>`;
  } else {
    const c = artMix(hills[0], sky[2], 0.1);
    far = `<path d="M600 172 L640 118 Q644 112 652 112 H742 Q750 112 753 119 L776 172Z M850 172 L874 130 Q877 125 884 125 H926 Q932 125 935 130 L950 160 L968 104 Q970 98 978 98 H1064 Q1072 98 1075 104 L1112 172Z" fill="${c}"/><path d="M652 112 H742 Q750 112 753 119 L757 128 H634 L640 118 Q644 112 652 112Z M978 98 H1064 Q1072 98 1075 104 L1082 117 H964 L968 104 Q970 98 978 98Z" fill="#fff" opacity=".12"/>`;
    mid = tower(1134, 190);
  }

  const ridge = (yy, amp, seed, c) => `<path transform="translate(${L0})" d="${artRidge(W, H, yy, amp * L.amp, seed)}" fill="${c}"/>`;
  const grow = kind === 'arid' ? artShrub : kind === 'plain' ? artBroad : artFir, k = kind === 'arid' ? 0.42 : 1;
  const row = (x0, x1, yy, lo, hi, gap, seed) => artRow(grow, x0, x1, yy, lo * k, hi * k, gap, seed);
  // Somebody looks over it: from the hill at the right, by a fire at night.
  const fire = !o.off && lum < 0.5 && rain < 0.3, fx = 1066, fy = 243;
  const man = o.off ? '' : `${fire ? `<circle cx="${fx}" cy="${fy - 8}" r="92" fill="url(#${id[4]})"/>` : ''}${artMan(1012, 247, 92, { rifle: true, rim: fire ? '#ffb066' : artMix(light, '#ffffff', 0.2) })}${fire ? `<path d="M${fx - 13} ${fy + 3} l26 -5 M${fx - 12} ${fy - 3} l25 6" stroke="#2a1a12" stroke-width="4" stroke-linecap="round"/><path d="M${fx - 9} ${fy - 1} q-4 -10 3 -16 q1 6 4 6 q-2 -12 6 -20 q-1 11 5 15 q3 -2 2 -6 q6 9 0 21Z" fill="#ff8a34"/><path d="M${fx - 5} ${fy - 1} q-2 -7 4 -12 q5 6 6 12Z" fill="#ffe08a"/>` : ''}`;

  let falls = '';
  if (rain > 0.05) {
    let d = '';
    for (let i = 0, n = Math.round(50 + rain * 160); i < n; i++) { const a = L0 + r() * (W + 60), b = r() * H, l = 12 + r() * 12; d += `M${a.toFixed(0)} ${b.toFixed(0)}l${(-l * 0.3).toFixed(1)} ${l.toFixed(1)}`; }
    falls += `<path d="${d}" stroke="#d3e2ee" stroke-width="1.1" stroke-opacity="${(0.28 + rain * 0.3).toFixed(2)}" fill="none"/>`;
  }
  if (snow > 0.05) {
    let d = '';
    for (let i = 0, n = Math.round(70 + snow * 210); i < n; i++) { const a = L0 + r() * W, b = r() * H, q = 0.9 + r() * 1.7; d += `M${(a - q).toFixed(1)} ${b.toFixed(1)}a${q.toFixed(1)} ${q.toFixed(1)} 0 1 0 ${(2 * q).toFixed(1)} 0a${q.toFixed(1)} ${q.toFixed(1)} 0 1 0 ${(-2 * q).toFixed(1)} 0`; }
    falls += `<path d="${d}" fill="#fff" opacity="${(0.55 + lum * 0.35).toFixed(2)}"/>`;
  }
  const haze = artMix('#2b3545', '#d8dfe3', lum);
  return `<svg class="land-svg" viewBox="${L0} 0 ${W} ${H}" preserveAspectRatio="xMaxYMax slice" aria-hidden="true"><defs>${artGrad(id[0], sky.map((c, i) => [(i / 3).toFixed(2), c]))}${artGlow(id[1], light, 0.8)}${artGrad(id[2], [[0, mist, 0], [0.6, mist, 0.36], [1, mist, 0]])}${artGlow(id[4], '#ff9a45', 0.75)}${artGlow(id[5], '#ff5a3c', 0.9)}${artGrad(id[6], [[0, haze, 0], [0.55, haze, 0.75], [1, haze, 1]])}<mask id="${id[3]}"><rect x="${L0}" width="${W}" height="${H}" fill="#fff"/><circle cx="${(x + 7).toFixed(1)}" cy="${(y - 5).toFixed(1)}" r="13" fill="#000"/></mask></defs>
    <rect x="${L0}" width="${W}" height="${H}" fill="url(#${id[0]})"/>${stars ? `<g fill="#fff">${stars}</g>` : ''}
    <g opacity="${seen.toFixed(2)}"><circle cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="${day ? 120 : 70}" fill="url(#${id[1]})"/><circle cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="${day ? 17 : 15}" fill="${artMix(light, '#ffffff', 0.35)}"${day ? '' : ` mask="url(#${id[3]})"`}/></g>
    ${clouds ? `<g fill="${cloudC}" opacity="${(0.28 + cloud * 0.42).toFixed(2)}">${clouds}</g>` : ''}
    ${far}${ridge(156, 20, 5, hills[0])}<rect x="${L0}" y="136" width="${W}" height="54" fill="url(#${id[2]})"/>
    ${mid}<path d="${row(L0 - 5, R + 5, 186, 12, 25, 13, 31)}" fill="${wood[1]}"/>${ridge(180, 12, 9, hills[1])}<rect x="${L0}" y="166" width="${W}" height="46" fill="url(#${id[2]})" opacity=".6"/>
    <path d="${row(L0 - 5, R + 5, 214, 20, 44, 24, 47)}" fill="${wood[2]}"/>${ridge(208, 9, 13, hills[2])}
    <path d="${row(L0 - 10, -120, 246, 44, 92, 30, 61)}${row(1120, R + 14, 246, 44, 84, 30, 73)}" fill="${tree}"/>${ridge(238, 6, 21, hills[3])}
    ${man}${fog > 0.03 ? `<rect x="${L0}" y="20" width="${W}" height="${H - 20}" fill="url(#${id[6]})" opacity="${(fog * 0.85).toFixed(2)}"/>` : ''}${falls}</svg>`;
}

// weatherSceneSVG: the manual weather's scene. The CSS moves it: the classes
// and the variables they read are set by weatherScene (features.js).
function weatherSceneSVG() {
  const rnd = artRand(7);
  const drops = [], flakes = [], blades = [];
  for (let i = 0; i < 80; i++) {
    const x = Math.round(rnd() * 680) - 40, y = Math.round(rnd() * 260) - 260, d = (0.45 + rnd() * 0.35).toFixed(2), dl = (-rnd() * 2).toFixed(2);
    drops.push(`<line x1="${x}" y1="${y}" x2="${x}" y2="${y + 16}" style="animation-duration:${d}s;animation-delay:${dl}s" class="wx-drop${i % 3 ? '' : ' far'}"/>`);
  }
  for (let i = 0; i < 70; i++) {
    const x = Math.round(rnd() * 680) - 40, y = Math.round(rnd() * 260) - 260, r = (1 + rnd() * 1.8).toFixed(1), d = (3 + rnd() * 3).toFixed(2), dl = (-rnd() * 6).toFixed(2);
    flakes.push(`<circle cx="${x}" cy="${y}" r="${r}" style="animation-duration:${d}s;animation-delay:${dl}s" class="wx-flake"/>`);
  }
  for (let x = 2; x < 600; x += 7) {
    const hgt = 7 + Math.round(rnd() * 11), y = 244 + Math.round(rnd() * 10), dl = (-rnd() * 2).toFixed(2);
    blades.push(`<path d="M${x} ${y} q${1 + Math.round(rnd() * 3)} ${-hgt / 2} ${1 + Math.round(rnd() * 3)} ${-hgt}" style="animation-delay:${dl}s; transform-origin:${x}px ${y}px" class="wx-blade"/>`);
  }
  const puff = '<ellipse cx="0" cy="18" rx="64" ry="17"/><ellipse cx="-34" cy="9" rx="28" ry="19"/><ellipse cx="-8" cy="-3" rx="29" ry="25"/><ellipse cx="24" cy="0" rx="27" ry="23"/><ellipse cx="48" cy="12" rx="25" ry="16"/>';
  const cloud = (i, x, y, k) => `<g class="wx-cloud" data-i="${i}" style="--cx:${x}px"><g transform="translate(${x} ${y}) scale(${k})">${puff}<path d="M-64 18 a64 17 0 0 0 128 0 q-10 6 -30 4 q-20 5 -44 2 q-26 3 -54 -6Z" fill="#1c2836" opacity=".2"/></g></g>`;
  // A fir that sways: its crown leans, the trunk hardly.
  const fir = (x, y, ht, seed, cls) => `<g class="wx-tree${cls}" style="transform-origin:${x}px ${y}px"><path class="wx-trunk" d="M${x - ht * 0.025} ${y} L${x - ht * 0.012} ${y - ht * 0.4} H${x + ht * 0.012} L${x + ht * 0.025} ${y}Z"/><g class="wx-crown" style="transform-origin:${x}px ${y - ht * 0.1}px"><path d="${artFir(x, y - ht * 0.05, ht, seed)}"/><path class="wx-shine" d="M${x} ${y - ht * 1.05} L${x + ht * 0.2} ${y - ht * 0.14} L${x + ht * 0.03} ${y - ht * 0.2}Z"/></g></g>`;
  const leaves = [0, 1, 2, 3, 4, 5, 6, 7].map(i => `<path class="wx-leaf" style="animation-delay:${(-i * 0.47).toFixed(2)}s; --ly:${40 + (i * 23) % 120}px" d="M0 0 q5 -5 10 0 q-5 5 -10 0z"/>`).join('');
  return `<svg viewBox="0 0 600 260" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
    <defs>${artGrad('wxClear', [[0, '#2f6fa8'], [0.6, '#8fc0dc'], [1, '#e8e0c4']])}${artGrad('wxGrey', [[0, '#55616e'], [0.7, '#99a5af'], [1, '#c3c9cc']])}${artGrad('wxDark', [[0, '#151b24'], [0.7, '#3a4551'], [1, '#69747d']])}${artGlow('wxSunGlow', '#fff0bf', 0.95)}${artGrad('wxFogBand', [[0, '#e3e7ec', 0], [1, '#e3e7ec', 1]])}${artGrad('wxHaze', [[0, '#e8eef0', 0], [1, '#e8eef0', 0.4]])}</defs>
    <rect width="600" height="260" fill="url(#wxClear)"/>
    <rect class="wx-grey" width="600" height="260" fill="url(#wxGrey)"/>
    <rect class="wx-dark" width="600" height="260" fill="url(#wxDark)"/>
    <g class="wx-sun"><circle cx="478" cy="62" r="96" fill="url(#wxSunGlow)"/><circle cx="478" cy="62" r="20" fill="#fff3cc"/></g>
    <g class="wx-clouds">${cloud(0, 110, 50, 0.9)}${cloud(1, 330, 34, 1.1)}${cloud(2, 520, 70, 0.8)}${cloud(3, 220, 86, 1.25)}${cloud(4, 430, 98, 1.15)}${cloud(5, 40, 104, 1.3)}</g>
    <path class="wx-bolt" d="M306 62 L290 104 L302 102 L284 142 L294 140 L276 186 L316 132 L304 134 L324 96 L311 98 L322 62Z"/>
    <path class="wx-hill far" d="${artRidge(600, 260, 168, 18, 8)}"/><rect y="150" width="600" height="50" fill="url(#wxHaze)"/>
    <path class="wx-wood far" d="${artForest(-4, 604, 200, 14, 30, 12, 23)}"/><path class="wx-hill mid" d="${artRidge(600, 260, 194, 10, 15)}"/>
    <path class="wx-wood" d="${artForest(-6, 604, 226, 22, 46, 24, 37)}"/><path class="wx-hill" d="${artRidge(600, 260, 222, 8, 27)}"/>
    <path class="wx-snowcap" d="${artRidge(600, 260, 222, 8, 27)}"/>
    ${fir(86, 250, 150, 5, '')}${fir(148, 254, 104, 9, ' small')}${fir(536, 252, 128, 14, '')}${fir(30, 256, 92, 19, ' small')}
    <g class="wx-grass">${blades.join('')}</g>
    <g class="wx-leaves">${leaves}</g>
    <g class="wx-rain">${drops.join('')}</g>
    <g class="wx-snow">${flakes.join('')}</g>
    <rect class="wx-fog" width="600" height="260"/>
    <rect class="wx-fogband" y="120" width="600" height="140" fill="url(#wxFogBand)"/>
    <rect class="wx-flash" width="600" height="260"/>
  </svg>`;
}

// ---------------------------------------------------------------- the figure

// loDollSVG draws the survivor. Every slot has its own layer; a filled slot
// lights its part of the figure up (the CSS turns on .has-<slot> layers).
function loDollSVG() {
  const torso = 'M85 73 L73 78 C65 81 59 86 58 95 L64 132 L66 160 L64 197 Q100 206 136 197 L134 160 L136 132 L142 95 C141 86 135 81 127 78 L115 73 Q100 84 85 73Z';
  const armL = 'M63 82 C51 86 46 95 44 107 L38 147 L34 190 Q41 197 50 193 L57 152 L65 120 L67 94Z';
  const armR = 'M137 82 C149 86 154 95 156 107 L162 147 L166 190 Q159 197 150 193 L143 152 L135 120 L133 94Z';
  const legs = 'M65 193 Q100 204 135 193 L138 240 L132 288 L129 334 L105 334 L104 288 L101 228 H99 L96 288 L95 334 L71 334 L68 288 L62 240Z';
  const head = 'M80 41 C79 26 88 17 100 17 C112 17 121 26 120 41 C123 41 123 50 119 50 C117 60 109 67 100 67 C91 67 83 60 81 50 C77 50 77 41 80 41Z';
  const footL = 'M71 326 H95 L96 349 Q96 357 88 357 H65 Q59 356 61 350 Q64 342 70 338Z', footR = 'M129 326 H105 L104 349 Q104 357 112 357 H135 Q141 356 139 350 Q136 342 130 338Z';
  const handL = 'M34 191 Q30 202 34 211 Q38 221 45 216 Q51 208 50 194 Q42 198 34 191Z', handR = 'M166 191 Q170 202 166 211 Q162 221 155 216 Q149 208 150 194 Q158 198 166 191Z';
  return `<svg class="lo-doll-svg" viewBox="0 0 200 380" role="img" aria-hidden="true">
  <defs>${artGrad('loBody', [[0, 'var(--lo-on-1)'], [1, 'var(--lo-on-2)']])}${artGrad('loShade', [[0, '#fff', 0.2], [0.3, '#fff', 0.04], [0.55, '#000', 0], [1, '#000', 0.4]], 0)}</defs>
  <ellipse class="lo-shadow" cx="100" cy="360" rx="62" ry="8"/>
  <g class="lay lay-shoulder"><path d="M40 34 l6 -3 10 22 4 -1 26 58 -3 6 62 112 -14 8 -16 -30 -9 3 -7 -14 7 -6 -30 -58 -5 -3 -16 -38 5 -4Z" class="gun solid"/><path d="M40 34 l6 -3 5 12 -6 3Z" class="gun-tip"/></g>
  <g class="lay lay-melee"><path d="M151 50 L84 214" class="gun"/><path d="M140 42 Q152 32 172 42 Q168 58 160 66 L146 60Z" class="axe"/></g>
  <g class="lay lay-back"><path d="M58 92 Q58 72 78 72 H122 Q142 72 142 92 L150 182 Q150 194 138 194 H62 Q50 194 50 182Z" class="pack"/><rect x="62" y="60" width="76" height="17" rx="8.5" class="pack"/></g>
  <g class="part part-legs"><path d="${legs}"/></g>
  <g class="part part-feet"><path d="${footL}"/><path d="${footR}"/></g>
  <g class="part part-hands"><path d="${handL}"/><path d="${handR}"/></g>
  <rect class="part part-neck" x="91" y="60" width="18" height="20" rx="5"/>
  <g class="part part-body"><path d="${torso}"/><path d="${armL}"/><path d="${armR}"/></g>
  <path class="part part-head" d="${head}"/>
  <g class="lo-shade"><path d="${legs}"/><path d="${footL}"/><path d="${footR}"/><path d="${torso}"/><path d="${armL}"/><path d="${armR}"/><path d="${head}"/></g>
  <g class="lo-seam"><path d="M64 122 L66 160 M136 122 L134 160 M100 206 V228 M44 150 Q50 154 57 152 M156 150 Q150 154 143 152 M69 286 Q82 292 96 288 M131 286 Q118 292 104 288 M70 338 H95 M130 338 H105 M88 42 q4 -2.5 8 0 M104 42 q4 -2.5 8 0 M95 57 q5 2 10 0 M100 44 v7"/></g>
  <g class="lay lay-body-detail"><path d="M86 74 L100 92 L114 74 M100 92 V201" class="line"/><path d="M72 108 h18 v18 h-18Z M110 108 h18 v18 h-18Z M71 113 h20 M109 113 h20 M70 162 l20 4 M130 162 l-20 4" class="line"/></g>
  <g class="lay lay-vest"><path d="M75 80 L86 78 Q100 104 114 78 L125 80 L131 104 L130 178 Q100 186 70 178 L69 104Z" class="vest"/><path d="M71 122 Q100 128 129 122 M70 148 h18 v26 h-18Z M91 150 h18 v27 h-18Z M112 148 h18 v26 h-18Z M70 155 h18 M91 157 h18 M112 155 h18" class="line"/></g>
  <g class="lay lay-back-straps"><path d="M76 80 Q72 112 77 150 M124 80 Q128 112 123 150" class="strap"/></g>
  <g class="lay lay-legs-detail"><path d="M66 236 l20 3 -1 24 -18 -3Z M134 236 l-20 3 1 24 18 -3Z M73 203 l7 12 M127 203 l-7 12" class="line"/></g>
  <g class="lay lay-hips"><path d="M64 188 Q100 198 136 188 V199 Q100 209 64 199Z" class="belt"/><rect x="92" y="191" width="16" height="14" rx="2.5" class="buckle"/><rect x="117" y="190" width="15" height="19" rx="3" class="belt"/></g>
  <g class="lay lay-armband"><path d="M44 112 L64 117 L61 131 L41 127Z" class="band"/></g>
  <g class="lay lay-headgear"><path d="M77 43 Q75 11 100 11 Q125 11 123 43 Q100 34 77 43Z" class="hat"/><path d="M73 44 Q100 33 127 44" class="brim"/></g>
  <g class="lay lay-mask"><path d="M81 49 Q100 55 119 49 Q118 66 100 69 Q82 66 81 49Z" class="mask"/></g>
  <g class="lay lay-eyewear"><path d="M80 40 H120 L119 47 Q110 52 103 46 H97 Q90 52 81 47Z" class="glasses"/></g>
  <g class="lay lay-inhands"><path d="M146 196 h34 v8 h-20 l-2 5 h-4 l-3 16 h-9 l3 -20Z" class="held"/></g>
</svg>`;
}

// ------------------------------------------------------------ items in detail

// artPart: a part of an item, lit when its id is in on; artBody: the item
// itself, with the light on it.
const artPart = (on) => (id, svg) => `<g class="li-part li-${id}${on.has(id) ? ' on' : ''}">${svg}</g>`;
const artItem = (w, h, cls, inner) => {
  const id = artId('it');
  return `<svg viewBox="0 0 ${w} ${h}" class="li-svg${cls}" aria-hidden="true"><defs>${artGrad(id, [[0, '#fff', 0.3], [0.35, '#fff', 0.05], [1, '#000', 0.35]])}</defs>${inner((d) => `<path class="li-body" d="${d}"/><path d="${d}" fill="url(#${id})"/>`)}</svg>`;
};

// loItemArt draws the item; the parts named in on (a Set) are shown
// attached, the rest as faint outlines.
function loItemArt(kind, on) {
  const p = artPart(on);
  switch (kind) {
    case 'rifle': return artItem(320, 124, '', (b) => `
  ${p('stock', '<path d="M8 52 L14 46 L58 47 L74 45 L76 62 L64 66 L46 70 L30 88 L13 90 Q6 72 8 52Z"/><path d="M10 54 L16 88" class="li-stroke"/>')}
  ${b('M74 44 L92 40 H176 L190 42 V64 L176 68 H128 L122 70 L112 100 Q110 105 104 103 L97 100 Q93 98 95 93 L102 68 L78 66Z')}
  <path class="li-stroke" d="M122 70 Q124 86 140 84 Q150 82 149 69 M132 71 q2 6 -2 10 M96 47 h34 M136 46 h38 v8 h-38Z M84 50 l6 -3"/>
  ${p('hand', '<path d="M190 42 L252 44 V60 L192 65Z"/><path d="M200 49 h42 M200 55 h42" class="li-stroke"/>')}
  ${b('M252 48 H296 V55 H252Z M278 36 h5 l2 12 h-9Z')}
  ${p('muzzle', '<path d="M294 45 H314 Q318 45 318 51.5 Q318 58 314 58 H294Z"/><path d="M301 46 v11 M308 46 v11" class="li-stroke"/>')}
  ${p('bayonet', '<path d="M240 66 h20 v-3 h4 v3 L308 68 L298 74 L264 74 v3 h-4 v-3 h-20Z"/>')}
  ${p('optic', '<path d="M122 16 h14 l6 4 h28 l6 -4 h16 v20 h-16 l-6 -4 h-28 l-6 4 h-14Z"/><path d="M144 32 v8 M168 32 v8" class="li-stroke"/>')}
  ${p('light', '<path d="M212 28 h20 l6 -3 v16 l-6 -3 h-20Z"/><path d="M220 38 v5" class="li-stroke"/>')}
  ${p('mag', '<path d="M151 69 H174 Q175 92 188 110 L166 118 Q152 98 151 69Z"/><path d="M158 74 Q160 94 172 112" class="li-stroke"/>')}
  ${p('wrap', '<path d="M196 44 l10 20 M210 44 l10 18 M224 44 l10 17 M238 44 l8 16" class="li-stroke"/>')}`);
    case 'pistol': return artItem(240, 150, '', (b) => `
  ${b('M36 44 Q36 38 43 38 H176 Q180 38 180 42 V60 H36Z')}${b('M38 61 H180 V67 Q176 70 168 70 H100 L92 124 Q90 130 84 130 H56 Q49 130 50 123 L55 84 Q53 74 40 72Z')}
  <path class="li-stroke" d="M100 70 Q104 92 122 90 Q134 88 132 71 M112 72 q3 6 -2 11 M46 42 v14 M52 42 v14 M58 42 v14 M64 42 v14 M96 42 h28 v8 h-28Z M60 86 l28 4 M58 98 l28 4 M57 110 l27 4"/>
  ${p('muzzle', '<path d="M180 42 H222 Q228 42 228 51 Q228 60 222 60 H180Z"/><path d="M190 44 v14 M218 44 v14" class="li-stroke"/>')}
  ${p('optic', '<path d="M100 36 V20 Q100 16 104 16 H132 Q136 16 136 20 L144 36Z"/><path d="M108 21 h20 v10 h-20Z" class="li-stroke"/>')}
  ${p('light', '<path d="M136 72 h32 l6 -2 v18 l-6 -2 h-32Z"/>')}
  ${p('mag', '<path d="M54 132 H86 L85 142 Q84 145 80 145 H57 Q53 145 53 141Z"/>')}`);
    case 'vest': return artItem(220, 200, '', (b) => `
  ${b('M58 18 L82 12 Q88 44 110 46 Q132 44 138 12 L162 18 L166 58 L176 84 L176 178 Q110 192 44 178 L44 84 L54 58Z')}
  <path class="li-stroke" d="M52 74 Q110 84 168 74 M46 114 Q110 124 174 114 M110 47 V122 M60 24 L84 20 M160 24 L136 20"/>
  ${p('holster', '<path d="M18 114 Q34 106 46 112 L48 138 L42 172 Q34 178 26 172Z"/><path d="M20 126 h27" class="li-stroke"/>')}
  ${p('pouch', '<rect x="62" y="126" width="29" height="44" rx="5"/><rect x="96" y="128" width="29" height="44" rx="5"/><rect x="130" y="126" width="29" height="44" rx="5"/><path d="M62 138 h29 M96 140 h29 M130 138 h29" class="li-stroke"/>')}
  ${p('grenade', '<path d="M182 92 h16 q6 14 0 26 h-16 q-6 -12 0 -26Z M186 84 h10 v8 h-10Z M182 134 h16 q6 14 0 26 h-16 q-6 -12 0 -26Z M186 126 h10 v8 h-10Z"/>')}
  ${p('backpouch', '<path d="M84 2 H136 Q142 2 141 8 L138 20 H82 L79 8 Q78 2 84 2Z"/>')}
  ${p('radio', '<path d="M60 40 h4 v-14 h3 v14 h11 v30 h-18Z"/><path d="M64 47 h10 M64 52 h10" class="li-stroke"/>')}
  ${p('knife', '<path d="M146 36 h12 v20 h-12Z M147 58 h10 v26 l-5 10 -5 -10Z"/>')}`);
    case 'pack': return artItem(200, 200, '', (b) => `
  ${b('M46 56 Q46 22 78 20 H122 Q154 22 154 56 L162 174 Q162 186 150 186 H50 Q38 186 38 174Z')}${b('M50 8 H150 Q158 8 158 16 Q158 24 150 24 H50 Q42 24 42 16 Q42 8 50 8Z')}${b('M62 108 H138 Q144 108 144 114 L146 164 Q146 172 138 172 H62 Q54 172 54 164 L56 114 Q56 108 62 108Z')}
  <path class="li-stroke" d="M46 62 Q100 78 154 62 M74 24 V106 M126 24 V106 M58 124 H142 M68 78 h12 v10 h-12Z M120 78 h12 v10 h-12Z"/>
  ${p('chem', '<path d="M164 66 h8 q4 0 4 4 v34 q0 4 -4 4 h-8 q-4 0 -4 -4 v-34 q0 -4 4 -4Z"/>')}
  ${p('radio', '<path d="M22 72 h3 v-20 h3 v20 h12 v42 h-18Z"/><path d="M26 80 h10 M26 86 h10" class="li-stroke"/>')}
  ${p('knife', '<path d="M20 124 h14 v20 h-14Z M21 146 h12 v24 l-6 12 -6 -12Z"/>')}`);
    case 'helmet': return artItem(200, 160, '', (b) => `
  ${b('M28 104 C26 56 54 26 100 26 C146 26 174 56 172 104 L176 116 Q160 112 150 118 L146 102 Q100 88 54 102 L50 118 Q40 112 24 116Z')}
  <path class="li-stroke" d="M34 92 Q100 66 166 92 M100 26 V72 M62 38 Q56 56 56 78 M138 38 Q144 56 144 78 M52 118 Q60 146 100 148 Q140 146 148 118"/>
  ${p('nvg', '<path d="M92 24 h16 v12 h-16Z M76 4 h20 v20 h-20Z M104 4 h20 v20 h-20Z"/>')}
  ${p('visor', '<path d="M44 76 Q100 50 156 76 L152 104 Q100 86 48 104Z"/><path d="M62 78 l-4 14 M74 74 l-4 14" class="li-stroke"/>')}
  ${p('light', '<path d="M164 58 h18 l6 -3 v20 l-6 -3 h-18Z"/>')}
  ${p('mask', '<path d="M62 112 Q100 98 138 112 Q136 142 100 146 Q64 142 62 112Z"/><path d="M80 122 h40 M84 130 h32" class="li-stroke"/>')}`);
    case 'scope': return artItem(240, 110, '', (b) => `
  ${b('M14 36 Q14 32 18 32 H52 Q58 32 62 36 L70 42 H106 V34 H134 V42 H172 L180 34 Q184 30 190 30 H222 Q228 30 228 36 V70 Q228 76 222 76 H190 Q184 76 180 72 L172 64 H70 L62 68 Q58 72 52 72 H18 Q14 72 14 68Z')}${b('M84 64 h16 v18 h-16Z M146 64 h16 v18 h-16Z M76 82 h94 v8 h-94Z')}
  <path class="li-stroke" d="M22 38 V66 M218 36 V70 M112 38 h16 M112 43 h16 M46 34 V70 M194 32 V74"/>
  ${p('battery', '<path d="M108 14 h24 q4 0 4 4 v14 h-32 v-14 q0 -4 4 -4Z"/>')}`);
    case 'torch': return artItem(240, 110, '', (b) => `
  ${b('M22 44 Q22 40 26 40 H148 L166 30 H200 Q206 30 206 36 V74 Q206 80 200 80 H166 L148 70 H26 Q22 70 22 66Z')}
  <path class="li-stroke" d="M196 34 V76 M130 44 v22 M136 44 v22 M142 44 v22 M118 36 h14"/><path d="M206 38 L236 18 V92 L206 72Z" fill="var(--lo-line)" opacity=".18"/>
  ${p('battery', '<path d="M40 48 h62 v5 h5 v4 h-5 v5 h-62Z"/>')}`);
  }
  return artItem(200, 140, '', (b) => `${b('M42 40 L58 22 H156 L164 40 V108 Q164 116 156 116 H50 Q42 116 42 108Z')}
  <path class="li-stroke" d="M42 48 H164 M92 48 v14 h22 v-14 M54 104 h22 M54 96 h14"/>`);
}

// seVehArt draws a vehicle from above, front up: a car (two or four doors),
// a truck (three axles, a load bed), a motorbike or a boat. The parts named
// in on (a Set) are drawn fitted, the others as faint outlines.
function seVehArt(det, on) {
  const slots = (det.attach || []).map(s => s.slot);
  const has = (re) => slots.some(s => re.test(s));
  const p = artPart(on);
  // A part lit by any of several slots (a bike's wheel may be named left or right).
  const pa = (ids, svg) => `<g class="li-part li-${ids[0]}${ids.some(i => on.has(i)) ? ' on' : ''}">${svg}</g>`;
  const glass = (d) => `<path d="${d}" fill="#5d8299" fill-opacity=".75"/><path d="${d}" fill="none" stroke="#fff" stroke-opacity=".25"/>`;
  const wheel = (id, x, y, h = 58) => p(id, `<rect x="${x}" y="${y}" width="22" height="${h}" rx="7"/><path d="M${x + 5} ${y + 10} h12 M${x + 5} ${y + h * 0.36} h12 M${x + 5} ${y + h * 0.62} h12 M${x + 5} ${y + h - 10} h12" class="li-stroke"/>`);
  const V = ' se-veh-svg';
  if (/moto|bike/i.test(det.c)) {
    return artItem(160, 420, V, (b) => `
  ${pa(['wheel_l1', 'wheel_r1'], '<rect x="69" y="18" width="22" height="82" rx="11"/>')}
  ${pa(['wheel_l2', 'wheel_r2'], '<rect x="67" y="318" width="26" height="86" rx="12"/>')}
  ${b('M22 112 Q48 96 74 104 V96 H86 V104 Q112 96 138 112 L135 119 Q110 108 90 118 H70 Q50 108 25 119Z')}
  ${b('M62 126 Q80 112 98 126 Q108 160 100 208 Q80 222 60 208 Q52 160 62 126Z')}${b('M62 216 Q80 228 98 216 Q104 262 92 322 Q80 332 68 322 Q56 262 62 216Z')}
  <path class="li-stroke" d="M80 124 V200 M68 246 H92 M69 282 H91"/>
  ${pa(['light1', 'light2'], '<path d="M68 96 Q80 74 92 96 Q80 104 68 96Z"/>')}
  ${p('battery', '<rect x="106" y="170" width="18" height="24" rx="3"/>')}
  ${p('plug', '<rect x="38" y="174" width="12" height="20" rx="3"/>')}
  ${p('spare1', '<circle cx="80" cy="166" r="12"/>')}`);
  }
  if (/boat/i.test(det.c) || (!has(/wheel/i) && has(/plug/i))) {
    return artItem(220, 420, V, (b) => `
  ${b('M110 10 Q168 70 180 176 L176 362 Q174 384 154 386 H66 Q46 384 44 362 L40 176 Q52 70 110 10Z')}
  <path d="M110 48 Q150 96 156 180 L153 352 H67 L64 180 Q70 96 110 48Z" fill="#000" opacity=".28"/>
  <path class="li-stroke" d="M110 48 Q150 96 156 180 L153 352 H67 L64 180 Q70 96 110 48Z M66 152 H154 M64 250 H156 M65 268 H155"/>
  ${b('M82 178 h56 v26 h-56Z')}${glass('M78 134 Q110 118 142 134 L138 148 Q110 136 82 148Z')}
  ${p('plug', '<path d="M88 372 h44 q6 0 6 6 v24 q0 8 -8 8 h-40 q-8 0 -8 -8 v-24 q0 -6 6 -6Z"/><path d="M94 382 h32" class="li-stroke"/>')}`);
  }
  if (has(/wheel_\d_3/i) || /truck/i.test(det.c)) {
    return artItem(260, 470, V, (b) => `
  ${wheel('wheel_l1', 40, 80)}${wheel('wheel_r1', 198, 80)}${wheel('wheel_l2', 40, 298)}${wheel('wheel_r2', 198, 298)}${wheel('wheel_l3', 40, 364)}${wheel('wheel_r3', 198, 364)}
  ${b('M82 22 Q130 8 178 22 Q190 28 191 44 V146 Q191 154 183 154 H77 Q69 154 69 146 V44 Q70 28 82 22Z')}${b('M68 162 H192 Q198 162 198 168 V450 Q198 456 192 456 H68 Q62 456 62 450 V168 Q62 162 68 162Z')}
  ${glass('M78 70 Q130 56 182 70 L176 90 Q130 78 84 90Z')}
  ${p('hood', '<path d="M86 28 Q130 16 174 28 L183 62 Q130 48 77 62Z"/><path d="M130 24 V52" class="li-stroke"/>')}
  ${p('cargo', '<rect x="72" y="172" width="116" height="274" rx="6"/><path d="M72 218 H188 M72 264 H188 M72 310 H188 M72 356 H188 M72 402 H188" class="li-stroke"/>')}
  ${p('light1', '<path d="M78 24 Q92 14 104 15 L102 24 Q90 25 80 32Z"/>')}
  ${p('light2', '<path d="M182 24 Q168 14 156 15 L158 24 Q170 25 180 32Z"/>')}
  ${p('battery', '<rect x="110" y="100" width="40" height="20" rx="3"/><path d="M118 100 v-4 h6 v4 M136 100 v-4 h6 v4" class="li-stroke"/>')}
  ${p('door_l1', '<path d="M69 78 h7 v64 h-9 q-5 -30 2 -64Z"/>')}
  ${p('door_r1', '<path d="M191 78 h-7 v64 h9 q5 -30 -2 -64Z"/>')}
  ${p('spare1', '<circle cx="102" cy="200" r="18"/><circle cx="102" cy="200" r="8"/>')}
  ${p('spare2', '<circle cx="158" cy="200" r="18"/><circle cx="158" cy="200" r="8"/>')}`);
  }
  const four = has(/door_\d_2|cargo\ddoors?/i);
  const dl = (y, h) => `<path d="M66 ${y} h9 l3 ${h * 0.5} -3 ${h * 0.5} h-9 q-5 -${h / 2} 0 -${h}Z"/><path d="M73 ${y + h * 0.7} h-5" class="li-stroke"/>`, dr = (y, h) => `<path d="M194 ${y} h-9 l-3 ${h * 0.5} 3 ${h * 0.5} h9 q5 -${h / 2} 0 -${h}Z"/><path d="M187 ${y + h * 0.7} h5" class="li-stroke"/>`;
  const doors = four ? p('door_l1', dl(148, 66)) + p('door_l2', dl(220, 64)) + p('door_r1', dr(148, 66)) + p('door_r2', dr(220, 64)) : p('door_l1', dl(148, 112)) + p('door_r1', dr(148, 112));
  return artItem(260, 420, V, (b) => `
  ${wheel('wheel_l1', 46, 78)}${wheel('wheel_r1', 192, 78)}${wheel('wheel_l2', 46, 286)}${wheel('wheel_r2', 192, 286)}
  ${b('M88 30 Q130 14 172 30 Q188 38 192 72 L196 150 L196 292 L192 366 Q188 396 168 400 Q130 408 92 400 Q72 396 68 366 L64 292 L64 150 L68 72 Q72 38 88 30Z')}
  <path class="li-body" d="M64 146 l-14 4 v10 l14 2Z M196 146 l14 4 v10 l-14 2Z"/>
  ${glass('M78 134 Q130 112 182 134 L172 166 Q130 152 88 166Z')}${glass('M88 280 Q130 290 172 280 L182 308 Q130 322 78 308Z')}${glass('M80 146 L88 172 V274 L80 296Z')}${glass('M180 146 L172 172 V274 L180 296Z')}
  <path class="li-stroke" d="M90 170 Q130 157 170 170 V276 Q130 285 90 276Z"/>
  ${p('hood', '<path d="M88 42 Q130 26 172 42 Q180 78 182 122 Q130 100 78 122 Q80 78 88 42Z"/><path d="M106 42 L98 106 M154 42 L162 106" class="li-stroke"/>')}
  ${p('trunk', '<path d="M78 318 Q130 332 182 318 L180 362 Q178 388 164 391 Q130 397 96 391 Q82 388 80 362Z"/>')}
  ${p('radiator', '<rect x="104" y="17" width="52" height="8" rx="3"/>')}
  ${p('light1', '<path d="M76 44 Q82 28 102 25 L100 34 Q88 37 80 52Z"/>')}
  ${p('light2', '<path d="M184 44 Q178 28 158 25 L160 34 Q172 37 180 52Z"/>')}
  ${p('battery', '<rect x="90" y="62" width="26" height="18" rx="3"/><path d="M95 62 v-4 h5 v4 M106 62 v-4 h5 v4" class="li-stroke"/>')}
  ${p('plug', '<rect x="150" y="60" width="11" height="20" rx="3"/>')}
  ${p('belt', '<circle cx="130" cy="88" r="10"/>')}
  ${doors}
  ${p('spare1', '<circle cx="130" cy="356" r="19"/><circle cx="130" cy="356" r="8"/>')}`);
}

// ----------------------------------------------------------------- holidays

const ART_BURST = (x, y, r, c) => { let d = ''; for (let i = 0; i < 12; i++) { const a = i * 0.5236, k = i % 2 ? 0.72 : 1; d += `M${(x + Math.cos(a) * r * 0.3).toFixed(1)} ${(y + Math.sin(a) * r * 0.3).toFixed(1)}L${(x + Math.cos(a) * r * k).toFixed(1)} ${(y + Math.sin(a) * r * k).toFixed(1)}`; } return `<path d="${d}" stroke="${c}" stroke-width="1.6" stroke-linecap="round"/>`; };
const ART_FIRE = (x, y, k) => `<g transform="translate(${x} ${y}) scale(${k})"><path d="M-22 0 L22 -8 M-22 -8 L22 0" stroke="#3a2415" stroke-width="6" stroke-linecap="round"/><g class="sn-fire"><path d="M2 -58 C6 -42 20 -36 20 -18 C20 -6 11 -3 0 -3 C-11 -3 -20 -6 -20 -18 C-20 -30 -13 -34 -11 -43 C-7 -39 -5 -36 -5 -31 C1 -39 3 -46 2 -58Z" fill="#ff7a2e"/><path d="M2 -36 C4 -27 11 -23 11 -14 C11 -6 6 -4 0 -4 C-6 -4 -11 -6 -11 -14 C-11 -21 -7 -23 -6 -28 C-3 -26 -2 -24 -2 -21 C1 -25 3 -30 2 -36Z" fill="#ffd45c"/></g></g>`;

const SEASON_ART = {
  newyear: () => {
    const g = artId('ny');
    const lamps = [[52, 62, 0], [66, 58, 1], [46, 74, 2], [60, 71, 0], [73, 76, 2], [41, 87, 1], [55, 85, 2], [69, 88, 0], [81, 90, 1]].map(([x, y, c]) => `<circle cx="${x}" cy="${y}" r="2.2" fill="${['#ff6b5e', '#ffd45c', '#7cc8ff'][c]}"/>`).join('');
    return artLand({ ...ART_MOOD.night, sky: ['#07132b', '#143055', '#3f6c96'], hills: ['#4b7295', '#7fa3bf', '#b4cbdc', '#e6eff6'], tree: '#1b3a47', snow: 1, at: [0.82, 0.18] },
      `<circle cx="60" cy="74" r="42" fill="url(#${g})"/><path d="${artFir(60, 104, 80, 4)}" transform="translate(-24 0) scale(1.4 1)" fill="#1d5a41"/><path d="M60 26 L85 95 L64 90Z" fill="#fff" opacity=".1"/><path d="m60 13 3 6.5 7 .9 -5.2 4.9 1.4 7 -6.2 -3.4 -6.2 3.4 1.4 -7 -5.2 -4.9 7 -.9Z" fill="#ffd45c"/><g class="sn-lamps">${lamps}</g>
      <path d="M78 93h20v15H78z" fill="#c8413c"/><path d="M86 93h4v15h-4zM78 98.500h20v3H78z" fill="#ffe08a"/><path d="M88 93 q-8 -8 -8 -2 q1 3 8 2 q8 -8 8 -2 q-1 3 -8 2" fill="none" stroke="#ffe08a" stroke-width="1.8"/><path d="M24 97h15v11H24z" fill="#3e6fbd"/><path d="M30 97h3v11h-3z" fill="#fff"/>
      <g class="sn-snow" fill="#fff"><circle cx="22" cy="30" r="1.6"/><circle cx="34" cy="16" r="1.2"/><circle cx="84" cy="46" r="1.5"/><circle cx="104" cy="58" r="1.2"/><circle cx="16" cy="58" r="1.3"/><circle cx="92" cy="28" r="1.1"/><circle cx="30" cy="48" r="1"/></g>`,
      { w: 120, h: 120, seed: 5, defs: artGlow(g, '#ffd99a', 0.55) });
  },
  valentines: () => {
    const g = artId('va'), k = artId('vh');
    return artLand({ sky: ['#2b1436', '#7b2f55', '#e8788a', '#ffc4a8'], light: '#ffe0cc', at: [0.5, 0.62], hills: ['#a4506a', '#743552', '#4a2340', '#2c152b'], tree: '#1d0e20', mist: '#f09aa4' },
      `<circle cx="60" cy="48" r="46" fill="url(#${g})"/><path d="M60 82C38 67 30 55 30 43a15 15 0 0 1 30-4 15 15 0 0 1 30 4c0 12-8 24-30 39Z" fill="url(#${k})"/><path d="M38 40a9 9 0 0 1 8-8" fill="none" stroke="#fff" stroke-opacity=".7" stroke-width="3.2" stroke-linecap="round"/>
      <path d="M20 78 98 24" stroke="#f7e6cb" stroke-width="2.6" stroke-linecap="round"/><path d="m92 21 13-2-5 12Z" fill="#f7e6cb"/><path d="m13 83 10-2 -4-7Zm6-5 10-2-4-7Z" fill="#ffd45c"/>${artMan(50, 112, 27, { hat: false, c: { coat: '#40202e', legs: '#20121d', pack: '#542a3a' } })}${artMan(68, 112, 26, { hat: false, pack: false, c: { coat: '#4e2436', legs: '#20121d' } })}`,
      { w: 120, h: 120, seed: 7, defs: artGlow(g, '#ff9aa6', 0.6) + artGrad(k, [[0, '#ff7b8c'], [1, '#d42f55']]) });
  },
  easter: () => {
    const g = artId('ea'), id = artId('ec');
    const egg = 'M60 30 C76 30 87 56 87 74 A27 27 0 0 1 33 74 C33 56 44 30 60 30Z';
    let grass = '';
    const r = artRand(9);
    for (let x = 22; x < 100; x += 3) grass += `M${x} 108 q${(r() * 4 - 2).toFixed(1)} -8 ${(r() * 6 - 3).toFixed(1)} -${(9 + r() * 11).toFixed(1)}`;
    return artLand('day', `<ellipse cx="60" cy="102" rx="34" ry="6" fill="#000" opacity=".3"/><clipPath id="${id}"><path d="${egg}"/></clipPath><path d="${egg}" fill="#f6c84f"/><g clip-path="url(#${id})"><path d="M30 60 l6 -6 7 6 7 -6 7 6 7 -6 7 6 7 -6 7 6 7 -6 v9 l-7 6 -7 -6 -7 6 -7 -6 -7 6 -7 -6 -7 6 -7 -6 -6 6Z" fill="#d9506f"/><path d="M30 80 H90 V88 H30Z" fill="#3f83c4"/><g fill="#3f83c4"><circle cx="50" cy="45" r="3"/><circle cx="61" cy="41" r="3"/><circle cx="71" cy="47" r="3"/></g><path d="${egg}" fill="url(#${g})"/></g><path d="${grass}" stroke="#3f7d4a" stroke-width="2" stroke-linecap="round" fill="none"/><g fill="#fff"><circle cx="28" cy="96" r="2.4"/><circle cx="94" cy="98" r="2.4"/></g><g fill="#ffd45c"><circle cx="28" cy="96" r="1"/><circle cx="94" cy="98" r="1"/></g>`,
      { w: 120, h: 120, seed: 10, defs: artGrad(g, [[0, '#fff', 0.4], [0.35, '#fff', 0], [1, '#000', 0.38]], 0) });
  },
  walpurgis: () => {
    const g = artId('wa');
    return artLand({ ...ART_MOOD.night, sky: ['#0f0b1e', '#2a1b3a', '#5a3346'], hills: ['#4a2d44', '#33203a', '#21162c', '#140e1c'], tree: '#0b0812', mist: '#8a4c50', at: [0.78, 0.2], light: '#ffe9bd' },
      `<circle cx="60" cy="78" r="56" fill="url(#${g})"/>${artMan(26, 108, 32, { hat: false, pack: false, front: true, rim: '#ffb15c' })}${artMan(95, 108, 31, { pack: false, front: true, c: { coat: '#5a3a30' } })}${ART_FIRE(60, 108, 1.15)}<g class="sn-lamps" fill="#ffc07a"><circle cx="40" cy="42" r="1.5"/><circle cx="76" cy="36" r="1.3"/><circle cx="54" cy="24" r="1.2"/><circle cx="84" cy="52" r="1.2"/><circle cx="46" cy="30" r="1"/></g>`,
      { w: 120, h: 120, seed: 13, defs: artGlow(g, '#ff8a3d', 0.75) });
  },
  halloween: () => {
    const g = artId('hw'), k = artId('hp');
    return artLand({ sky: ['#120b22', '#38204f', '#8a4a5a', '#e58a4a'], light: '#ffe9b0', at: [0.7, 0.3], hills: ['#5b3454', '#3d2444', '#271832', '#170f20'], tree: '#0d0814', mist: '#c5734f', stars: 0.6, dim: 0 },
      `<circle cx="84" cy="34" r="17" fill="#ffeab4"/><g fill="#d9b878" opacity=".5"><circle cx="79" cy="30" r="3"/><circle cx="90" cy="39" r="4"/><circle cx="88" cy="26" r="2"/></g><path d="M20 34 q5 -5 10 1 q2 -4 4 0 q5 -6 10 -1 q-5 0 -6.5 5 q-3 -2 -5.5 1 q-2.5 -3 -5.5 -1 q-1.5 -5 -6.5 -5Z M48 18 q3.5 -3 7 1 q1.5 -3 3 0 q3.5 -4 7 -1 q-3.5 0 -4.5 3.5 q-2 -1.5 -4 1 q-2 -2.5 -4 -1 q-1 -3.5 -4.5 -3.500Z" fill="#0d0814"/>
      <circle cx="60" cy="88" r="42" fill="url(#${g})"/><path d="M58 64 C57 56 61 53 67 52 L69 57 C65 58 64 60 64 65Z" fill="#4a6b35"/><ellipse cx="42" cy="86" rx="14" ry="20" fill="#c65a14"/><ellipse cx="78" cy="86" rx="14" ry="20" fill="#c65a14"/><ellipse cx="50" cy="86" rx="14" ry="22" fill="#e2741d"/><ellipse cx="70" cy="86" rx="14" ry="22" fill="#e2741d"/><ellipse cx="60" cy="86" rx="13" ry="23" fill="url(#${k})"/>
      <g class="sn-fire" fill="#ffe27a"><path d="m40 83 9-9 5 9ZM66 83l5-9 9 9ZM57 90l3-6 3 6Z"/><path d="M38 92 l6 3 4 -3 5 4 5 -3 h4 l5 3 5 -4 4 3 6 -3 Q76 107 60 107 T38 92Z"/></g>`,
      { w: 120, h: 120, seed: 15, defs: artGlow(g, '#ff9a3c', 0.6) + artGrad(k, [[0, '#ffa64a'], [1, '#d9660f']]) });
  },
  birthday: () => {
    const g = artId('bd');
    return artLand('night', `<g class="sn-lamps" fill="none">${ART_BURST(30, 28, 17, '#ffd45c')}${ART_BURST(92, 34, 14, '#ff7b8a')}${ART_BURST(62, 17, 10, '#7cc8ff')}</g><circle cx="60" cy="76" r="44" fill="url(#${g})"/>
      <ellipse cx="60" cy="106" rx="38" ry="5" fill="#dfe7ee"/><path d="M30 82 Q60 90 90 82 V103 Q60 111 30 103Z" fill="#b65b3f"/><path d="M30 82 Q60 74 90 82 V88 q-5 8 -10 2 q-5 8 -10 1 q-5 8 -10 1 q-5 7 -10 -1 q-5 7 -10 -1 q-5 6 -10 -2Z" fill="#ffeef2"/><path d="M40 66 Q60 72 80 66 V82 Q60 88 40 82Z" fill="#cc7350"/><path d="M40 66 Q60 60 80 66 V71 q-5 7 -10 1 q-5 7 -10 1 q-5 6 -10 -1 q-5 6 -10 -1Z" fill="#ffeef2"/>
      <path d="M58.5 50h3v14h-3z" fill="#7cc8ff"/><path d="M48.5 52h3v13h-3z" fill="#ff9aa6"/><path d="M68.5 52h3v13h-3z" fill="#a6e3a1"/><g class="sn-fire" fill="#ffd45c"><path d="M60 39c2.5 4 3 5 3 6.500a3 3 0 0 1-6 0c0-1.5.5-2.5 3-6.500Z"/><path d="M50 41.500c2.2 3.5 2.7 4.5 2.7 6a2.7 2.7 0 0 1-5.4 0c0-1.5.5-2.5 2.7-6Z"/><path d="M70 41.500c2.2 3.5 2.7 4.5 2.7 6a2.7 2.7 0 0 1-5.4 0c0-1.5.5-2.5 2.7-6Z"/></g>`,
      { w: 120, h: 120, seed: 19, light: false, defs: artGlow(g, '#ffc97a', 0.55) });
  },
};
const seasonArt = (id, size = 92) => (SEASON_ART[id] ? SEASON_ART[id]() : '<svg viewBox="0 0 120 120" aria-hidden="true"></svg>').replace('<svg ', `<svg width="${size}" height="${size}" `);

// medalArt: first, second and third place on the leaderboard.
const MEDAL_ART = { 1: ['#ffe9a3', '#f0b429', '#a86c0a', '#5b3703'], 2: ['#ffffff', '#c3ccd8', '#7c8898', '#364150'], 3: ['#ffd9b8', '#d08a55', '#8a4f24', '#4a240b'] };
const medalArt = (place, size = 26) => {
  const [hi, mid, lo, ink] = MEDAL_ART[place], g = artId('md');
  return `<svg viewBox="0 0 32 32" width="${size}" height="${size}" aria-hidden="true"><defs>${artGrad(g, [[0, hi], [0.55, mid], [1, lo]])}</defs>
    <path d="M7 1.500h7l4.500 11-6 2.500Z" fill="#c2452f"/><path d="M25 1.500h-7l-4.500 11 6 2.500Z" fill="#e2603f"/><path d="M9.300 1.500h2.200l4.500 11-1.900.8Z" fill="#fff" opacity=".35"/>
    <circle cx="16" cy="20.500" r="10" fill="url(#${g})" stroke="${lo}" stroke-width="1"/><circle cx="16" cy="20.500" r="7.400" fill="none" stroke="${ink}" stroke-opacity=".35" stroke-width="1"/><path d="M8.800 16.600A8.300 8.300 0 0 1 16 12.200" fill="none" stroke="#fff" stroke-opacity=".75" stroke-width="1.400" stroke-linecap="round"/>
    <text x="16" y="24.600" text-anchor="middle" font-size="11.500" font-weight="800" fill="${ink}" font-family="inherit">${place}</text></svg>`;
};

// newThingsArt: a crate just opened and what it holds ("New in DayZ").
const newThingsArt = (size = 92) => {
  const g = artId('nt'), k = artId('nw'), r = artId('nr'), c = artId('np');
  const plank = (y, c) => `<path d="M22 ${y} H98 V${y + 9} H22Z" fill="${c}"/><path d="M22 ${y + 8.6} H98" stroke="#2c1c10" stroke-width="1"/>`;
  return artLand('dusk', `<circle cx="62" cy="66" r="50" fill="url(#${g})"/><ellipse cx="60" cy="109" rx="46" ry="5" fill="#000" opacity=".4"/>
    <path d="M25 76 L34 49 H92 L96 76Z" fill="#5d3f26"/><path d="M34 49 H92 M31 58 H93.5 M28 67 H95" stroke="#2c1c10" stroke-width="1.2"/><path d="M34 49 H92 L92.5 52 H33Z" fill="#a87a4b"/>
    <g clip-path="url(#${c})"><g transform="translate(23 93) rotate(-40) scale(.335)" fill="url(#${r})" stroke="#ffcf8a" stroke-opacity=".55" stroke-width="2.6"><path d="M8 52 L14 46 L58 47 L74 45 L76 62 L64 66 L46 70 L30 88 L13 90 Q6 72 8 52Z M74 44 L92 40 H176 L190 42 V64 L176 68 H128 L122 70 L112 100 Q110 105 104 103 L97 100 Q93 98 95 93 L102 68 L78 66Z M190 42 L252 44 V60 L192 65Z M252 48 H296 V55 H252Z M278 36 h5 l2 12 h-9Z M294 45 H314 Q318 45 318 51.5 Q318 58 314 58 H294Z M151 69 H174 Q175 92 188 110 L166 118 Q152 98 151 69Z M122 16 h14 l6 4 h28 l6 -4 h16 v20 h-16 l-6 -4 h-28 l-6 4 h-14Z"/></g></g>
    <path d="M62 80 C60 64 68 55 79 55 C90 55 97 64 95 80Z" fill="#56643f"/><path d="M62 80 C60 64 68 55 79 55 C73 58 69 66 69 80Z" fill="#fff" opacity=".12"/><path d="M61 76 Q78 70 96 76 L97 81 H60Z" fill="#3d4a2d"/>
    <path d="M29 80 V72 q0 -7 7 -8 h5 q7 1 7 8 V80Z" fill="#8c4a35"/><path d="M29 80 V72 q0 -7 7 -8 h1 q-4 2 -4 8 V80Z" fill="#fff" opacity=".16"/><path d="M34.5 65 v-5 h8 v5Z" fill="#c9cfd6"/>
    <path d="M22 77 H98 V106 H22Z" fill="#2c1c10"/>
    ${plank(77, '#a3713f')}${plank(87, '#8f6136')}${plank(97, '#7d532d')}<path d="M22 77 H98 V106 H22Z" fill="url(#${k})"/>
    <path d="M22 77 h7 v29 h-7Z M91 77 h7 v29 h-7Z" fill="#4c5560"/><g fill="#c6ced6"><circle cx="25.5" cy="81" r="1.1"/><circle cx="25.5" cy="102" r="1.1"/><circle cx="94.5" cy="81" r="1.1"/><circle cx="94.5" cy="102" r="1.1"/></g>
    <path d="m60 82 2.8 6 6.5 .8 -4.8 4.5 1.3 6.5 -5.8 -3.2 -5.8 3.2 1.3 -6.5 -4.8 -4.5 6.5 -.8Z" fill="#ffe2a6" opacity=".9"/>`,
    { w: 120, h: 120, seed: 21, light: false, defs: `<clipPath id="${c}"><path d="M0 0 H120 V80 H0Z"/></clipPath>` + artGlow(g, '#ffdf9c', 0.8) + artGrad(k, [[0, '#fff', 0.16], [0.4, '#fff', 0], [1, '#000', 0.34]]) + artGrad(r, [[0, '#4a5261'], [1, '#1c2029']]) }).replace('<svg ', `<svg width="${size}" height="${size}" `);
};
