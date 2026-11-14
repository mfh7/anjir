// Round-3 matrix check of r3-1-final.html (round2-matrix.js with three changes: port 8762, a `text=200` job key that
// sets the root font size to 200% after each load, and the Competence weighting radios clicked like the scheme ones):
// Tab order, visible focus (programmatic targets included) and "every link and button does something", in every data
// state and connection state, both schemes, at any widths.
// Run with Playwright MCP browser_run_code_unsafe (filename = this file) after navigating the tab to
//   http://127.0.0.1:8762/r3-1-final.html#scheme=light&conns=live&widths=1280,360&parts=tab,prog,click&text=100
// (the job is read from that hash, because this runner takes no arguments).
// Page served from docs/design on 127.0.0.1:8762 by Python's http.server with a `Cache-Control: no-store` header, so
// Chromium never tests a cached copy of the page.
// Google Fonts and the Tailwind CDN are blocked here for speed: the page does not need the CDN (0 boxes move), and
// order, focus and behaviour do not depend on the font. Layout and contrast with the real fonts: render-check.js.
async (page) => {
  const BASE = 'http://127.0.0.1:8762/r3-1-final.html';
  const job = new URLSearchParams(new URL(page.url()).hash.slice(1));
  const scheme = job.get('scheme') || 'light';
  const conns = (job.get('conns') || 'live').split(',');
  const widths = (job.get('widths') || '1280').split(',').map(Number);
  const parts = (job.get('parts') || 'tab,prog,click').split(',');
  const REGIONS = ['projects', 'floor', 'needs', 'messages', 'runs', 'competence'];
  const BLOCKED = ['no-token', 'wrong-token', 'timeout'];

  await page.route(/fonts\.googleapis|fonts\.gstatic|cdn\.tailwindcss/, r => r.abort());

  function combos(conn) {
    if (BLOCKED.includes(conn)) return [{ state: 'full', target: 'all', conn }];
    const list = [{ state: 'full', target: 'all', conn }];
    for (const state of ['loading', 'empty', 'error']) for (const target of ['all', ...REGIONS]) list.push({ state, target, conn });
    return list;
  }
  const url = c => BASE + '?scheme=' + scheme + (c.state !== 'full' ? '&state=' + c.state : '') + (c.target !== 'all' ? '&target=' + c.target : '') + (c.conn !== 'live' ? '&connection=' + c.conn : '');
  const label = c => c.conn + '/' + c.state + '/' + c.target;
  const text = job.get('text') || '100';
  const load = async (c, w) => {
    await page.setViewportSize({ width: w, height: 900 }); await page.goto(url(c));
    if (text !== '100') await page.evaluate(t => { document.documentElement.style.fontSize = t + '%'; }, text);
    await page.waitForTimeout(60);
  };

  // describe the focused element: zone, position, ring and its contrast with the ground it is drawn on
  const DESCRIBE = () => {
    const e = document.activeElement;
    if (!e || e === document.body || e === document.documentElement) return null;
    const cv = document.createElement('canvas'); cv.width = cv.height = 1; const cx = cv.getContext('2d', { willReadFrequently: true });
    const rgb = c => { cx.clearRect(0, 0, 1, 1); cx.fillStyle = '#000'; cx.fillStyle = c; cx.fillRect(0, 0, 1, 1); return Array.from(cx.getImageData(0, 0, 1, 1).data); };
    const lum = ([r, g, b]) => { const f = v => { v /= 255; return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
    const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
    const ground = n => { for (; n && n.nodeType === 1; n = n.parentElement) { const c = getComputedStyle(n).backgroundColor; if (rgb(c)[3] > 0 && !/rgba\(0, 0, 0, 0\)|transparent/.test(c)) return c; } return getComputedStyle(document.body).backgroundColor; };
    const ringEl = e.matches('.seg input') ? e.closest('label') : e;
    const cs = getComputedStyle(ringEl);
    const off = parseFloat(cs.outlineOffset) || 0;
    const g = off < 0 ? ground(ringEl) : ground(ringEl.parentElement);
    const r = ringEl.getBoundingClientRect();
    const zone = e.closest('.skip') ? 0 : e.closest('header.top') ? 1 : e.closest('.rail') ? 2 : e.closest('.maincol') ? 3 : e.closest('footer') ? 4 : (e.id === 'main' ? 2 : 9);
    const name = (e.getAttribute('aria-label') || ringEl.textContent || e.id || e.tagName).replace(/\s+/g, ' ').trim().slice(0, 40);
    return {
      key: e.tagName + '#' + (e.id || '') + ':' + name, tag: e.tagName.toLowerCase(), name, zone,
      x: Math.round(r.left + scrollX), y: Math.round(r.top + scrollY), h: Math.round(r.height),
      fv: e.matches(':focus-visible'), style: cs.outlineStyle, width: parseFloat(cs.outlineWidth) || 0, off,
      ring: +ratio(rgb(cs.outlineColor), rgb(g)).toFixed(2),
      inView: r.bottom > 0 && r.top < innerHeight
    };
  };
  const ringOk = s => s && s.fv && s.style === 'solid' && s.width >= 2 && s.ring >= 3;

  async function tabWalk() {
    const stops = [];
    for (let i = 0; i < 90; i++) {
      await page.keyboard.press('Tab');
      const s = await page.evaluate(DESCRIBE);
      if (!s || (stops.length && s.key === stops[0].key)) break;
      stops.push(s);
    }
    return stops;
  }
  function orderBreaks(stops) {
    const bad = [];
    for (let i = 1; i < stops.length; i++) {
      const a = stops[i - 1], b = stops[i];
      if (b.zone < a.zone) { bad.push(a.name + ' -> ' + b.name + ' (zone ' + a.zone + '->' + b.zone + ')'); continue; }
      if (b.zone > a.zone) continue;
      const sameRow = Math.abs(b.y - a.y) < Math.min(a.h, b.h) / 2;
      if (sameRow ? b.x <= a.x : b.y < a.y) bad.push(a.name + '@' + a.x + ',' + a.y + ' -> ' + b.name + '@' + b.x + ',' + b.y);
    }
    return bad;
  }
  async function tabTo(pred) { // Tab from a fresh load until the predicate matches the focused element
    for (let i = 0; i < 90; i++) {
      await page.keyboard.press('Tab');
      const hit = await page.evaluate(pred);
      if (hit === true) return true;
      if (hit === null) return false;
    }
    return false;
  }
  const FP = () => JSON.stringify({
    u: location.href, y: Math.round(scrollY), th: document.documentElement.dataset.theme || '',
    pr: [...document.querySelectorAll('[aria-pressed]')].map(b => b.getAttribute('aria-pressed')).join(),
    ex: [...document.querySelectorAll('[aria-expanded]')].map(b => b.getAttribute('aria-expanded')).join(),
    op: [...document.querySelectorAll('details')].map(d => d.open ? 1 : 0).join(''),
    busy: [...document.querySelectorAll('[data-region]')].map(r => r.getAttribute('aria-busy')).join(),
    act: document.activeElement ? (document.activeElement.id || document.activeElement.tagName) : ''
  });

  const out = { job: job.toString(), combos: 0, tab: { walks: 0, stops: 0, orderFails: [], ringFails: [] }, prog: { checks: 0, fails: [] }, click: { controls: 0, fails: [] }, samples: {} };

  for (const conn of conns) for (const c of combos(conn)) {
    out.combos++;
    for (const w of widths) {
      if (parts.includes('tab')) {
        await load(c, w);
        const stops = await tabWalk();
        out.tab.walks++; out.tab.stops += stops.length;
        const ob = orderBreaks(stops); if (ob.length) out.tab.orderFails.push(label(c) + '@' + w + ': ' + ob.join(' | '));
        stops.filter(s => !ringOk(s)).forEach(s => out.tab.ringFails.push(label(c) + '@' + w + ': ' + s.name + ' ' + JSON.stringify({ fv: s.fv, style: s.style, w: s.width, ring: s.ring })));
        if (label(c) === 'live/full/all' || label(c) === 'timeout/full/all' || label(c) === 'live/error/competence') out.samples[label(c) + '@' + w] = stops.map(s => s.name + '@' + s.x + ',' + s.y + ' z' + s.zone + ' r' + s.ring);
      }
      if (parts.includes('prog')) {
        // skip link -> main
        await load(c, w);
        await page.keyboard.press('Tab'); await page.keyboard.press('Enter'); await page.waitForTimeout(30);
        let s = await page.evaluate(DESCRIBE); out.prog.checks++;
        if (!s || s.key.indexOf('MAIN#main') !== 0 || !ringOk(s)) out.prog.fails.push(label(c) + '@' + w + ' skip: ' + JSON.stringify(s));
        // every Retry, by keyboard: focus during load and after, on the region head (or the Projects nav)
        await load(c, w);
        const retries = await page.$$eval('.state button', bs => bs.map(b => b.getAttribute('aria-label')));
        for (const name of retries) {
          await load(c, w);
          const ok = await tabTo(`(() => { const e = document.activeElement; if (!e || e === document.body) return null; return e.getAttribute('aria-label') === ${JSON.stringify(name)}; })()`);
          if (!ok) { out.prog.fails.push(label(c) + '@' + w + ' ' + name + ': not reached by Tab'); continue; }
          await page.keyboard.press('Enter'); await page.waitForTimeout(30);
          const during = await page.evaluate(DESCRIBE);
          await page.waitForTimeout(800);
          const after = await page.evaluate(DESCRIBE);
          out.prog.checks += 2;
          const head = n => n && (/^H2#h-/.test(n.key) || /^NAV#/.test(n.key));
          if (!head(during) || !ringOk(during) || !during.inView) out.prog.fails.push(label(c) + '@' + w + ' ' + name + ' during: ' + JSON.stringify(during));
          if (!head(after) || !ringOk(after) || !after.inView) out.prog.fails.push(label(c) + '@' + w + ' ' + name + ' after: ' + JSON.stringify(after));
        }
        // every link to a room, by keyboard: the room opens and is in view, or (Floor not full) the Floor head takes focus
        await load(c, w);
        const links = await page.$$eval('a[href^="#p-"]', as => as.filter(a => a.offsetParent).map(a => a.getAttribute('href') + '|' + a.textContent.replace(/\s+/g, ' ').trim().slice(0, 30)));
        for (const l of links) {
          const [href] = l.split('|');
          await load(c, w);
          const ok = await tabTo(`(() => { const e = document.activeElement; if (!e || e === document.body) return null; return e.getAttribute('href') === ${JSON.stringify(href)}; })()`);
          if (!ok) { out.prog.fails.push(label(c) + '@' + w + ' link ' + l + ': not reached'); continue; }
          await page.keyboard.press('Enter'); await page.waitForTimeout(40);
          const r = await page.evaluate((href) => {
            const floorFull = !document.getElementById('floor-data').hidden;
            const room = document.querySelector(href), rr = room.getBoundingClientRect();
            return { floorFull, open: room.open, roomInView: rr.top < innerHeight && rr.bottom > 0, hash: location.hash };
          }, href);
          const s2 = await page.evaluate(DESCRIBE); out.prog.checks++;
          const good = r.floorFull ? (r.open && r.roomInView && r.hash === href) : (s2 && s2.key.indexOf('H2#h-floor') === 0 && ringOk(s2) && s2.inView);
          if (!good) out.prog.fails.push(label(c) + '@' + w + ' link ' + l + ': ' + JSON.stringify({ r, s2 }));
        }
      }
    }
    if (parts.includes('click')) {
      // every link and button in the Tab path (plus every scheme radio, the slice input, the study selects) must change something
      const w = widths[0];
      await load(c, w);
      const path = (await tabWalk()).map(s => s.key);
      for (const key of path) {
        if (/^INPUT#:/.test(key) && /System|Light|Dark/.test(key)) continue; // radios handled below
        await load(c, w);
        const ok = await tabTo(`(() => { const e = document.activeElement; if (!e || e === document.body) return null; const d = (${DESCRIBE.toString()})(); return d && d.key === ${JSON.stringify(key)}; })()`);
        if (!ok) { out.click.fails.push(label(c) + ' ' + key + ': not reached'); continue; }
        const before = await page.evaluate(FP);
        const tag = key.split('#')[0];
        if (tag === 'INPUT' && key.startsWith('INPUT#slice')) await page.keyboard.type('zz');
        else if (tag === 'INPUT') await page.keyboard.press('ArrowRight');
        else await page.keyboard.press('Enter');
        await page.waitForTimeout(/Retry/.test(key) ? 100 : 40);
        const after = await page.evaluate(FP);
        out.click.controls++;
        const strip = s => { const o = JSON.parse(s); delete o.act; return JSON.stringify(o); };
        if (strip(before) === strip(after)) out.click.fails.push(label(c) + ' ' + key + ': no effect');
      }
      for (const v of ['light', 'dark', 'system']) {
        await load(c, w);
        const before = await page.evaluate(FP);
        await page.click('.seg label:has(input[value="' + v + '"])');
        const after = await page.evaluate(FP); out.click.controls++;
        if (before === after && v !== scheme && !(v === 'system' && scheme === 'system')) out.click.fails.push(label(c) + ' scheme ' + v + ': no effect');
      }
      // Competence weighting: each radio changes the URL, the weights line and (for Urgent, Thrifty) the scores
      for (const v of ['urgent', 'thrifty', 'balanced']) {
        await load(c, w);
        if (!(await page.evaluate(() => !!document.querySelector('input[name="profile"]').closest('label').offsetParent))) break;
        if (v === 'balanced') await page.click('.seg label:has(input[value="urgent"])');
        const snap = () => page.evaluate(() => location.search + '|' + document.getElementById('weights').textContent + '|' + [...document.querySelectorAll('[data-score]')].map(s => s.textContent).join());
        const before = await snap();
        await page.click('.seg label:has(input[value="' + v + '"])');
        const after = await snap(); out.click.controls++;
        if (before === after) out.click.fails.push(label(c) + ' profile ' + v + ': no effect');
      }
      await load(c, w);
      await page.evaluate(() => { document.querySelector('.study').open = true; });
      for (const [sel, val] of [['#st-state', c.state === 'empty' ? 'loading' : 'empty'], ['#st-target', c.target === 'floor' ? 'runs' : 'floor'], ['#st-conn', c.conn === 'disconnected' ? 'live' : 'disconnected']]) {
        const before = await page.evaluate(() => location.href);
        await page.selectOption(sel, val);
        const after = await page.evaluate(() => location.href); out.click.controls++;
        if (before === after) out.click.fails.push(label(c) + ' ' + sel + ': no effect');
      }
      // Clear slice: disabled while empty; after typing it clears and refocuses the input
      await load(c, w);
      const cs = await page.evaluate(async () => {
        const i = document.getElementById('slice'), b = document.getElementById('slice-clear');
        if (!i.offsetParent) return 'hidden with its region';
        const d0 = b.disabled; i.value = 'zz'; i.dispatchEvent(new Event('input')); const d1 = b.disabled;
        b.click(); return JSON.stringify({ d0, d1, after: i.value, focus: document.activeElement === i, rows: [...document.querySelectorAll('#runs-table tbody tr')].filter(r => !r.hidden).length });
      });
      out.click.controls++;
      if (cs !== 'hidden with its region' && cs !== JSON.stringify({ d0: true, d1: false, after: '', focus: true, rows: 5 })) out.click.fails.push(label(c) + ' Clear slice: ' + cs);
    }
  }
  return out;
}
