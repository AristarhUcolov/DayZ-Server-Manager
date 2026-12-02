// Copyright (c) 2026 Aristarh Ucolov.
//
// The Types page's helpers: the problems a row has, its tier chips, and the
// summary line above the table with its charts (nominal by category and the
// tier spread; a click filters the table). The table, its edits and Save are
// in Views.types.

const TYPES_TIERS = ['Tier1', 'Tier2', 'Tier3', 'Tier4'];

// typesIssues: what is wrong with a row, its unsaved edits included.
function typesIssues(r) {
  const n = Number(r.nominal) || 0, mn = Number(r.min) || 0;
  const out = [];
  if (n > 0 && mn > n) out.push('minOverNominal');
  if (n > 0 && !(Number(r.lifetime) > 0)) out.push('noLifetime');
  const qa = r.quantmin, qb = r.quantmax;
  if (qa != null && qb != null && Number(qa) >= 0 && Number(qb) >= 0 && Number(qa) > Number(qb)) out.push('quant');
  if (r.restock != null && Number(r.restock) < 0) out.push('negRestock');
  // No usage and no tier is not a problem: such items spawn on infected,
  // as cargo or by events (vanilla WaterBottle, Flashlight).
  return out;
}

// typesTierChips: Tier1–4 as four small chips (lit when the row has them),
// then any other value by name.
function typesTierChips(values) {
  const set = new Set((values || []).map(v => String(v).toLowerCase()));
  const kids = TYPES_TIERS.map((tier, i) => h('span', { class: 'types-tier' + (set.has(tier.toLowerCase()) ? ' on' : ''), text: String(i + 1), title: tier }));
  for (const v of values || []) if (!TYPES_TIERS.some(x => x.toLowerCase() === String(v).toLowerCase())) kids.push(h('span', { class: 'types-tier other', text: v }));
  return h('span', { class: 'types-tiers' }, kids);
}

// typesOverview: cb = { onCat(cat|null), onTier(value|null), onIssues() }.
// One line of the file's numbers above the table; the charts (nominal by
// category, the tier spread — a click filters) open from it.
// paint(rows, { cat, tier, issuesOnly }) draws it for the file's rows.
function typesOverview(cb) {
  const line = h('div', { class: 'types-sum' });
  const cats = h('div', { class: 'types-cbars' });
  const tiers = h('div', { class: 'types-tbars' });
  const panel = (titleKey, hintKey, body) => h('div', { class: 'types-ov-panel' }, [
    h('div', { class: 'types-ov-head' }, [h('b', { text: t(titleKey) }), h('span', { class: 'types-ov-hint', text: t(hintKey) })]), body]);
  const charts = h('div', { class: 'types-ov-charts' }, [panel('types.ov.byCat', 'types.ov.clickHint', cats), panel('types.ov.tiers', 'types.ov.tiers.hint', tiers)]);
  let open = false;
  try { open = localStorage.getItem('dzm.types.overview') === '1'; } catch {}
  const toggle = h('button', { type: 'button', class: 'secondary small types-ov-toggle', 'aria-expanded': 'false', onclick: () => {
    open = !open;
    try { localStorage.setItem('dzm.types.overview', open ? '1' : '0'); } catch {}
    sync();
  } });
  const sync = () => {
    charts.hidden = !open;
    toggle.replaceChildren(h('span', { html: svgIcon('i-economy', 14) }), h('span', { text: t(open ? 'types.ov.hide' : 'types.ov.show') }));
    toggle.setAttribute('aria-expanded', String(open));
  };
  sync();
  const el = h('section', { class: 'card types-ov' }, [h('div', { class: 'types-sum-row' }, [line, toggle]), charts]);
  const num = (v) => fmtCount(Math.round(v));
  const stat = (key, val) => h('span', { class: 'types-sum-i' }, [h('span', { text: t(key) + ':' }), h('b', { text: val })]);

  function paint(rows, st) {
    let total = 0, issues = 0;
    const byCat = new Map(), byTier = new Map();
    for (const r of rows) {
      const n = Number(r.nominal) || 0;
      total += n;
      const c = String(r.category || '').toLowerCase();
      byCat.set(c, (byCat.get(c) || 0) + n);
      for (const v of r.values || []) byTier.set(v, (byTier.get(v) || 0) + 1);
      if (typesIssues(r).length) issues++;
    }
    const issuesBtn = h('button', { type: 'button', class: 'types-sum-btn' + (issues ? ' bad' : '') + (st.issuesOnly ? ' on' : ''),
      disabled: !issues && !st.issuesOnly, title: t(st.issuesOnly ? 'types.ov.issues.all' : 'types.ov.issues.show'), onclick: () => cb.onIssues() },
      [h('span', { text: t('types.ov.issues') + ':' }), h('b', { text: num(issues) })]);
    line.replaceChildren(
      stat('types.ov.types', num(rows.length)),
      stat('types.ov.nominal', num(total)),
      stat('types.ov.cats', num([...byCat.keys()].filter(Boolean).length)),
      h('span', { class: 'types-sum-i' }, issuesBtn),
    );
    const catRows = [...byCat.entries()].filter(([, n]) => n > 0).sort((a, b) => b[1] - a[1]).slice(0, 12);
    const maxC = Math.max(1, ...catRows.map(x => x[1]));
    cats.replaceChildren(...(catRows.length ? catRows.map(([c, n]) => h('button', {
      type: 'button', class: 'types-cbar' + (st.cat === c ? ' on' : ''), 'aria-pressed': String(st.cat === c),
      onclick: () => cb.onCat(st.cat === c ? null : c),
    }, [
      h('span', { class: 'types-cbar-l', text: c || t('types.ov.noCat') }),
      h('span', { class: 'types-cbar-t' }, h('span', { class: 'types-cbar-f', style: { width: (n / maxC * 100) + '%' } })),
      h('span', { class: 'types-cbar-n', text: num(n) }),
    ])) : [h('p', { class: 'hint', text: t('types.ov.none') })]));
    const tierNames = [...TYPES_TIERS.filter(x => byTier.has(x)),
      ...[...byTier.keys()].filter(x => !TYPES_TIERS.includes(x)).sort((a, b) => byTier.get(b) - byTier.get(a))].slice(0, 8);
    const maxT = Math.max(1, ...tierNames.map(x => byTier.get(x)));
    tiers.replaceChildren(...(tierNames.length ? tierNames.map(v => h('button', {
      type: 'button', class: 'types-tbar' + (st.tier === v ? ' on' : ''), 'aria-pressed': String(st.tier === v), title: v,
      onclick: () => cb.onTier(st.tier === v ? null : v),
    }, [
      h('span', { class: 'types-tbar-n', text: num(byTier.get(v)) }),
      h('span', { class: 'types-tbar-t' }, h('span', { class: 'types-tbar-f', style: { height: (byTier.get(v) / maxT * 100) + '%' } })),
      h('span', { class: 'types-tbar-l', text: /^Tier\d$/i.test(v) ? 'T' + v.slice(4) : v }),
    ])) : [h('p', { class: 'hint', text: t('types.ov.noTier') })]));
  }
  return { el, paint };
}
