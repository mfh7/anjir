// Round-3 audit, script 3: rendered contrast walk (text, control edges, focus rings), both schemes, many states.
// Colours are read back through a canvas, so the browser's own OKLCH conversion is used.
// Run with Playwright MCP browser_run_code_unsafe. Server: python3 -m http.server 8811 --directory docs/design
async (page) => {
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  await page.setViewportSize({ width: 1280, height: 900 });
  const STATES = ['', 'state=loading', 'state=empty', 'state=error', 'connection=disconnected', 'connection=timeout', 'connection=no-token', 'dead=1&old=1'];
  const res = { text: {}, nontext: {}, lowestText: [], lowestNonText: [] };
  for (const scheme of ['light', 'dark']) {
    const seen = new Map(), nt = new Map();
    for (const st of STATES) {
      await page.goto(`${U}?scheme=${scheme}${st ? '&' + st : ''}`); await page.waitForTimeout(500);
      const rows = await page.evaluate(() => {
        document.querySelectorAll('details').forEach(d => d.open = true);
        document.querySelectorAll('button.msg').forEach(b => b.setAttribute('aria-expanded', 'true'));
        const cv = document.createElement('canvas'); cv.width = cv.height = 1; const cx = cv.getContext('2d', { willReadFrequently: true });
        const rgba = c => { cx.clearRect(0, 0, 1, 1); cx.fillStyle = '#000'; cx.fillStyle = c; cx.fillRect(0, 0, 1, 1); const d = cx.getImageData(0, 0, 1, 1).data; return [d[0], d[1], d[2], d[3] / 255]; };
        const over = (f, b) => [0, 1, 2].map(i => Math.round(f[i] * f[3] + b[i] * (1 - f[3])));
        const ground = (e) => { const stack = []; for (let n = e; n; n = n.parentElement) { const c = rgba(getComputedStyle(n).backgroundColor); if (c[3] > 0) { stack.push(c); if (c[3] === 1) break; } } let g = [255, 255, 255]; for (let i = stack.length - 1; i >= 0; i--) g = over(stack[i], g); return g; };
        const hex = a => '#' + a.map(v => v.toString(16).padStart(2, '0')).join('').toUpperCase();
        const lum = a => { const l = a.map(v => { v /= 255; return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4); }); return 0.2126 * l[0] + 0.7152 * l[1] + 0.0722 * l[2]; };
        const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
        const vis = e => { const b = e.getBoundingClientRect(); if (b.width < 1 || b.height < 1) return false; for (let n = e; n; n = n.parentElement) { const s = getComputedStyle(n); if (s.display === 'none' || s.visibility === 'hidden' || +s.opacity === 0) return false; } return true; };
        const out = [], nont = [];
        const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
        for (let t; (t = w.nextNode());) {
          if (!t.textContent.trim()) continue; const e = t.parentElement; if (!vis(e) || e.closest('.sr-only, noscript, script, style')) continue;
          const cs = getComputedStyle(e); const g = ground(e); const fg = over(rgba(cs.color), g);
          const px = parseFloat(cs.fontSize), wt = +cs.fontWeight; const large = px >= 24 || (px >= 18.66 && wt >= 700);
          out.push({ fg: hex(fg), bg: hex(g), r: ratio(fg, g), large, px, sample: t.textContent.trim().slice(0, 36), cls: (e.className || e.tagName).toString().slice(0, 24) });
        }
        // control edges and ring grounds
        for (const e of document.querySelectorAll('button:not(:disabled), select, input[type=text], .seg')) {
          if (!vis(e)) continue; const cs = getComputedStyle(e); if (cs.borderTopStyle === 'none') continue;
          const par = e.parentElement; const g = ground(par); const ed = over(rgba(cs.borderTopColor), g);
          const own = rgba(cs.backgroundColor);
          nont.push({ kind: 'edge', el: (e.id || e.className || e.tagName).toString().slice(0, 22), edge: hex(ed), ground: hex(g), r: ratio(ed, g), pressed: e.getAttribute('aria-pressed') });
        }
        const ring = rgba(getComputedStyle(document.documentElement).getPropertyValue('--ring').trim() || '#000');
        for (const e of document.querySelectorAll('a[href], button, summary, select, input, h2[tabindex], main, nav[tabindex]')) {
          if (!vis(e)) continue; const g = ground(e); nont.push({ kind: 'ring', el: (e.id || e.className || e.tagName).toString().slice(0, 22), ring: hex(ring.slice(0, 3)), ground: hex(g), r: ratio(ring.slice(0, 3), g) });
        }
        return { out, nont };
      });
      for (const r of rows.out) { const k = r.fg + '|' + r.bg + '|' + r.large; const p = seen.get(k); if (!p) seen.set(k, { ...r, states: [st || 'full'] }); else if (!p.states.includes(st || 'full')) p.states.push(st || 'full'); }
      for (const r of rows.nont) { const k = r.kind + '|' + (r.edge || r.ring) + '|' + r.ground; if (!nt.has(k)) nt.set(k, { ...r, states: [st || 'full'] }); }
    }
    const t = [...seen.values()].sort((a, b) => a.r - b.r), n = [...nt.values()].sort((a, b) => a.r - b.r);
    res.text[scheme] = { pairs: t.length, below: t.filter(x => x.r < (x.large ? 3 : 4.5)).map(x => `${x.fg} on ${x.bg} ${x.r.toFixed(2)} "${x.sample}" ${x.px}px [${x.states.join(',')}]`), lowest5: t.slice(0, 6).map(x => `${x.fg} on ${x.bg} ${x.r.toFixed(2)} "${x.sample}" ${x.cls} ${x.px}px`) };
    res.nontext[scheme] = { n: n.length, below3: n.filter(x => x.r < 3).map(x => `${x.kind} ${x.el} ${x.edge || x.ring} on ${x.ground} ${x.r.toFixed(2)} [${x.states.join(',')}]`), lowest5: n.slice(0, 6).map(x => `${x.kind} ${x.el} ${x.edge || x.ring} on ${x.ground} ${x.r.toFixed(2)}`) };
    res.lowestText.push(...t.slice(0, 12).map(x => [x.fg, x.bg]));
  }
  return res;
}
