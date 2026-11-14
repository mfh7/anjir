// Screenshots, the no-CDN comparison and a rendered text-contrast walk for r3-1-final.html.
// Run with Playwright MCP browser_run_code_unsafe (filename = this file).
async (page) => {
  const U = 'http://127.0.0.1:8761/r3-1-final.html';
  const EV = '/Users/user/work/r31-merge/docs/design/r3-1-final-evidence/';
  const out = {};
  const shot = async (name, opts = {}) => page.screenshot({ path: EV + name, fullPage: true, ...opts });
  const go = async (q, w = 1280) => { await page.setViewportSize({ width: w, height: 900 }); await page.goto(U + q); await page.waitForTimeout(700); };

  // screenshots
  await go('?scheme=light'); await shot('1280-light-full.png');
  await go('?scheme=dark'); await shot('1280-dark-full.png');
  await go('?scheme=light', 360); await shot('360-light-full.png');
  await go('?scheme=dark', 360); await shot('360-dark-full.png');
  await go('?scheme=light&state=empty'); await shot('1280-empty-all-light.png');
  await go('?scheme=dark&state=loading'); await shot('1280-loading-all-dark.png');
  await go('?scheme=dark&state=error&target=floor'); await shot('1280-error-floor-dark.png');
  await go('?scheme=light&connection=disconnected'); await shot('1280-disconnected-light.png', { fullPage: false });
  await go('?scheme=dark&connection=no-token'); await shot('1280-no-token-dark.png');
  await go('?scheme=light&dead=1&old=1'); await shot('1280-filters-on-light.png');
  await go('?scheme=light');
  await page.focus('a.cell[href="#p-ao"]'); await page.keyboard.press('Shift+Tab'); await page.keyboard.press('Tab');
  await page.screenshot({ path: EV + 'focus-strip-cell.png', clip: { x: 400, y: 100, width: 880, height: 240 } });
  await page.focus('.seg input:checked'); await page.keyboard.press('Shift+Tab'); await page.keyboard.press('Tab');
  await page.hover('.seg label:has(input[value=dark])');
  await page.screenshot({ path: EV + 'scheme-focus-hover-light.png', clip: { x: 560, y: 20, width: 720, height: 80 } });
  await page.evaluate(() => { document.querySelector('.study').open = true; window.scrollTo(0, document.body.scrollHeight); });
  await page.hover('#st-target'); await page.waitForTimeout(300);
  await page.screenshot({ path: EV + 'select-hover-light.png', clip: { x: 0, y: 900 - 220, width: 700, height: 220 } });

  // no CDN: compare the box of every element with and without Tailwind
  const boxes = () => page.evaluate(() => [...document.querySelectorAll('body *')].map(e => { const r = e.getBoundingClientRect(); return [Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height)].join(','); }));
  await go('?scheme=light');
  const withCdn = await boxes();
  out.tailwindLoaded = await page.evaluate(() => typeof window.tailwind);
  await page.route('**/cdn.tailwindcss.com/**', r => r.abort());
  await go('?scheme=light');
  out.tailwindBlocked = await page.evaluate(() => typeof window.tailwind);
  const noCdn = await boxes();
  out.noCdnBoxesDiffer = withCdn.reduce((n, b, i) => n + (b !== noCdn[i] ? 1 : 0), 0) + ' of ' + withCdn.length;
  await shot('1280-no-tailwind-light.png');
  await page.unroute('**/cdn.tailwindcss.com/**');

  // rendered text contrast: every visible text node, its colour and the nearest opaque ground, read back through
  // a canvas so the browser's own oklch-to-sRGB conversion is used
  const walk = () => page.evaluate(() => {
    const cv = document.createElement('canvas'); cv.width = cv.height = 1; const cx = cv.getContext('2d', { willReadFrequently: true });
    const rgb = c => { cx.clearRect(0, 0, 1, 1); cx.fillStyle = '#000'; cx.fillStyle = c; cx.fillRect(0, 0, 1, 1); const d = cx.getImageData(0, 0, 1, 1).data; return [d[0], d[1], d[2], d[3]]; };
    const lum = ([r, g, b]) => { const f = v => { v /= 255; return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; }; return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b); };
    const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
    const hex = c => '#' + c.slice(0, 3).map(v => v.toString(16).padStart(2, '0')).join('').toUpperCase();
    const ground = el => { for (let e = el; e; e = e.parentElement) { const c = rgb(getComputedStyle(e).backgroundColor); if (c[3] === 255) return c; } return rgb(getComputedStyle(document.body).backgroundColor); };
    const seen = {};
    const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n; (n = tw.nextNode());) {
      if (!n.textContent.trim()) continue;
      const el = n.parentElement; if (!el || el.closest('.sr-only, [hidden], script, style, noscript, .seg legend')) continue;
      if (!el.getClientRects().length) continue;
      const cs = getComputedStyle(el);
      if (cs.visibility === 'hidden' || +cs.opacity === 0) continue;
      const fg = rgb(cs.color), bg = ground(el);
      const size = parseFloat(cs.fontSize), weight = +cs.fontWeight;
      const large = size >= 24 || (size >= 18.66 && weight >= 700);
      const k = hex(fg) + ' on ' + hex(bg);
      const r = Math.round(ratio(fg, bg) * 100) / 100;
      if (!seen[k] || seen[k].size > size) seen[k] = { ratio: r, size, large, sample: n.textContent.trim().slice(0, 24) };
    }
    return seen;
  });
  const states = ['', '&state=empty', '&state=loading', '&state=error', '&connection=disconnected', '&connection=no-token', '&dead=1&old=1', '&slice=zz'];
  const pairs = {};
  for (const scheme of ['light', 'dark']) {
    const all = {};
    for (const s of states) {
      await go('?scheme=' + scheme + s);
      await page.evaluate(() => { document.querySelector('.study').open = true; document.querySelectorAll('.msg').forEach(b => b.click()); });
      Object.assign(all, await walk());
      // hover states of each control type
      for (const sel of ['.btn:not(:disabled)', '.cell', '.room > summary', '.msg', '.seg label:not(:has(input:checked))', '.study > summary', '#st-state', '#slice']) {
        const h = page.locator(sel).first();
        if (await h.count() && await h.isVisible()) { await h.hover(); await page.waitForTimeout(260); Object.assign(all, await walk()); }
      }
      await page.mouse.move(0, 0);
    }
    const list = Object.entries(all).map(([k, v]) => ({ pair: k, ...v })).sort((a, b) => a.ratio - b.ratio);
    pairs[scheme] = { count: list.length, below: list.filter(p => p.ratio < (p.large ? 3 : 4.5)), lowest: list.slice(0, 8) };
  }
  out.textContrast = pairs;
  return out;
}
