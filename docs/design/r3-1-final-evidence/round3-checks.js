// Round-3 checks for r3-1-final.html with the real fonts and CDN (Playwright MCP browser_run_code_unsafe, filename =
// this file; page served from docs/design on 127.0.0.1:8762 with Cache-Control: no-store).
// Built from layout-check.js and render-check.js (same clip, overflow and contrast methods) plus the round-3 items:
// the sticky rail, the Competence panel (profiles, restack, ledger rows), the all-fail top line (finding 5), slashed
// zero on ids, hashes and strip figures (finding 3, measured as the property and as pixels), no scripting, reduced motion.
async (page) => {
  const U = 'http://127.0.0.1:8762/r3-1-final.html';
  const EV = '/Users/user/work/r31-merge/docs/design/r3-1-final-evidence/';
  const out = {};
  // round3-matrix.js blocks fonts and the CDN with page.route on the same tab; those routes outlive the script, so
  // clear them first and prove the real fonts and Tailwind are loaded (a first run of this script missed that)
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  const go = async (q, w = 1280, h = 900) => { await page.setViewportSize({ width: w, height: h }); await page.goto(U + q); await page.waitForTimeout(500); };
  await go('?scheme=light'); await page.waitForTimeout(1500);
  out.realAssets = await page.evaluate(() => ({ tailwind: typeof window.tailwind, plexMono: document.fonts.check('16px "IBM Plex Mono"'), plexSans: document.fonts.check('16px "IBM Plex Sans"') }));
  const openAll = (pct) => page.evaluate((pct) => {
    document.documentElement.style.fontSize = pct + '%';
    document.querySelectorAll('details').forEach(d => d.open = true);
    document.querySelectorAll('button.msg').forEach(b => b.setAttribute('aria-expanded', 'true'));
    for (const id of ['t-dead', 't-old']) { const b = document.getElementById(id); if (!b.disabled && b.getAttribute('aria-pressed') !== 'true') b.click(); }
  }, pct);

  // 1. layout: document overflow (clip removed) and clipped content inside any clipping ancestor
  const clipCheck = () => page.evaluate(() => {
    const EXEMPT = el => el.closest('.sr-only, .seg legend, .skel, [hidden], .tbl thead') || (el.matches('.msg .text, .msg .text *') && el.closest('.msg').getAttribute('aria-expanded') !== 'true') || (getComputedStyle(el).position === 'absolute' && el.matches('.seg input'));
    const bad = [];
    for (const el of document.querySelectorAll('body *')) {
      if (EXEMPT(el)) continue;
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height) continue;
      for (let a = el.parentElement; a && a !== document.documentElement; a = a.parentElement) {
        const cs = getComputedStyle(a);
        if (cs.overflowX === 'visible' && cs.overflowY === 'visible') continue;
        if (a === document.body) break;
        const ar = a.getBoundingClientRect();
        const bl = parseFloat(cs.borderLeftWidth), br = parseFloat(cs.borderRightWidth), bt = parseFloat(cs.borderTopWidth), bb = parseFloat(cs.borderBottomWidth);
        if (r.left < ar.left + bl - 0.5 || r.right > ar.right - br + 0.5 || r.top < ar.top + bt - 0.5 || r.bottom > ar.bottom - bb + 0.5)
          bad.push(`${el.tagName.toLowerCase()}.${el.className || ''} "${(el.textContent || '').trim().slice(0, 30)}" in ${a.tagName.toLowerCase()}.${a.className}`);
        break;
      }
      const cs = getComputedStyle(el);
      if (cs.overflowX !== 'visible' && el.scrollWidth > el.clientWidth + 1 && !el.matches('html, body')) bad.push(`scroll ${el.tagName.toLowerCase()}.${el.className} ${el.scrollWidth}>${el.clientWidth}`);
    }
    return bad;
  });
  const docOverflow = () => page.evaluate(() => {
    document.documentElement.style.overflowX = 'visible'; document.body.style.overflowX = 'visible';
    const w = document.documentElement.scrollWidth - document.documentElement.clientWidth;
    document.documentElement.style.overflowX = ''; document.body.style.overflowX = '';
    return w;
  });
  const STATES = ['', '&state=loading', '&state=empty', '&state=error', '&connection=disconnected', '&connection=timeout', '&connection=no-token', '&profile=thrifty&slice=zz'];
  let layoutRuns = 0; const layoutBad = [];
  for (const scheme of ['light', 'dark']) for (const [pct, widths] of [[100, [320, 360, 768, 1024, 1280, 1440, 1920]], [200, [320, 360, 768, 1024, 1280, 1440]]]) for (const w of widths) for (const s of STATES) {
    await go('?scheme=' + scheme + s, w);
    await openAll(pct); await page.waitForTimeout(120);
    const o = await docOverflow(), c = await clipCheck(); layoutRuns++;
    if (o > 0 || c.length) layoutBad.push(`${scheme} ${w} ${pct}% ${s || 'full'}: overflow ${o}, ${c.slice(0, 4).join(' | ')}`);
  }
  out.layout = { runs: layoutRuns, bad: layoutBad };

  // 2. tap targets at 360 (Competence radios and the ledger summary included)
  await go('?scheme=light', 360, 800);
  await page.evaluate(() => { document.querySelector('.study').open = true; });
  out.targetsUnder44 = await page.evaluate(() => {
    const small = [];
    document.querySelectorAll('a[href], button, summary, select, input:not([type=radio]), .seg label').forEach(e => {
      if (e.offsetParent === null) return;
      const r = e.getBoundingClientRect(), af = getComputedStyle(e, '::after');
      let h = r.height;
      if (af.content !== 'none' && af.position === 'absolute') h = r.height - parseFloat(af.top) - parseFloat(af.bottom);
      if (h < 43.5) small.push(`${e.tagName}.${e.className} "${e.textContent.trim().slice(0, 20)}" ${Math.round(h)}`);
    });
    return small;
  });

  // 3. the rail: sticky only where it fits, never sticky below 72rem; the empty ground under it
  const railAt = async (q, w, h, y) => { await go(q, w, h); await page.evaluate(y => scrollTo(0, y), y); await page.waitForTimeout(80);
    return page.evaluate(() => { const r = document.querySelector('.rail-in'); return { fits: r.hasAttribute('data-fits'), pos: getComputedStyle(r).position, top: Math.round(r.getBoundingClientRect().top), h: Math.round(r.offsetHeight), main: Math.round(document.querySelector('.maincol').offsetHeight) }; }); };
  out.rail = {
    '1280x900 scrolled 1200': await railAt('?scheme=light', 1280, 900, 1200),
    '1440x900 scrolled 1200': await railAt('?scheme=dark', 1440, 900, 1200),
    '1280x600 scrolled 1200 (rail taller than window)': await railAt('?scheme=light', 1280, 600, 1200),
    '1280x900 old messages on': await railAt('?scheme=light&old=1', 1280, 900, 1200),
    '1024x900 (one column)': await railAt('?scheme=light', 1024, 900, 1200)
  };
  // the old empty card under the runs table (round-3 finding 4): gap between the last run row and the runs panel bottom
  await go('?scheme=light', 1280);
  out.runsGapPx = await page.evaluate(() => { const p = document.querySelector('[data-region=runs]').getBoundingClientRect(); const t = document.querySelector('#runs-table').getBoundingClientRect(); return Math.round(p.bottom - t.bottom); });
  out.mainOrder = await page.evaluate(() => [...document.querySelectorAll('.rail [data-region]')].map(r => r.dataset.region).join(',') + ' | ' + [...document.querySelectorAll('.maincol > [data-region]')].map(r => r.dataset.region).join(','));

  // 4. Competence: profiles, URL, restack at 360, values against score-simulation.txt
  const comp = async () => page.evaluate(() => ({ weights: document.getElementById('weights').textContent, cells: [...document.querySelectorAll('#comp-table tbody tr')].map(tr => tr.querySelector('.nm').textContent + ' ' + [...tr.querySelectorAll('td')].map(td => (td.querySelector('.score, .score-none') || td).textContent).join(' / ')), url: location.search }));
  out.competence = {};
  for (const p of ['balanced', 'urgent', 'thrifty']) { await go('?scheme=light&profile=' + p); out.competence[p] = await comp(); }
  await go('?scheme=light');
  await page.click('.seg label:has(input[value=urgent])');
  out.competence.clickUrgent = { ...(await comp()), announce: await page.evaluate(() => document.getElementById('announce').textContent) };
  await go('?scheme=light', 360);
  out.competence.restack360 = await page.evaluate(() => { const tr = document.querySelector('#comp-table tbody tr'); return { display: getComputedStyle(tr).display, theadClipped: getComputedStyle(document.querySelector('#comp-table thead')).position, label: getComputedStyle(tr.querySelector('td'), '::before').content }; });

  // 5. top line in every connection, with every panel failed (finding 5)
  out.topLine = {};
  for (const q of ['', '&state=error', '&state=error&target=floor', '&state=loading', '&connection=disconnected&state=error', '&connection=timeout']) { await go('?scheme=light' + q); out.topLine[q || 'full'] = await page.evaluate(() => document.getElementById('conn-line').textContent); }

  // 6. slashed zero (finding 3): the property on every mono element holding a 0, and the glyph (pixels with and without)
  await go('?scheme=light');
  out.slashedZero = await page.evaluate(() => {
    const miss = [];
    for (const e of document.querySelectorAll('body *')) {
      const cs = getComputedStyle(e);
      if (!/Plex Mono/.test(cs.fontFamily) || ![...e.childNodes].some(n => n.nodeType === 3 && /0/.test(n.textContent))) continue;
      if (!/slashed-zero/.test(cs.fontVariantNumeric)) miss.push(e.className + ' "' + e.textContent.trim().slice(0, 16) + '"');
    }
    return miss;
  });
  const zeroShot = async (sz) => { await page.evaluate(sz => { let p = document.getElementById('zz-probe'); if (!p) { p = document.createElement('p'); p.id = 'zz-probe'; p.className = 'm'; p.style.cssText = 'position:fixed;left:0;top:0;z-index:99;font-size:48px;background:#fff;color:#000;padding:4px;margin:0'; p.textContent = '0'; document.body.appendChild(p); } p.style.fontVariantNumeric = sz ? 'slashed-zero' : 'normal'; }, sz); await page.waitForTimeout(100); return (await page.locator('#zz-probe').screenshot()).toString('base64'); };
  const withSlash = await zeroShot(true), without = await zeroShot(false);
  out.slashedZeroGlyphDiffers = withSlash !== without;
  await zeroShot(true); await page.locator('#zz-probe').screenshot({ path: EV + 'r3-zero-slashed.png' });
  await zeroShot(false); await page.locator('#zz-probe').screenshot({ path: EV + 'r3-zero-normal.png' });

  // 7. no CDN: every element box with and without Tailwind
  const boxes = () => page.evaluate(() => [...document.querySelectorAll('body *')].map(e => { const r = e.getBoundingClientRect(); return [Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height)].join(','); }));
  await go('?scheme=light'); const withCdn = await boxes();
  await page.route('**/cdn.tailwindcss.com/**', r => r.abort());
  await go('?scheme=light'); const noCdn = await boxes();
  out.noCdn = { tailwind: await page.evaluate(() => typeof window.tailwind), differ: withCdn.reduce((n, b, i) => n + (b !== noCdn[i] ? 1 : 0), 0) + ' of ' + withCdn.length };
  await page.unroute('**/cdn.tailwindcss.com/**');

  // 8. rendered text contrast (canvas readback), every state, Competence profiles and ledger rows open, hover states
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
      const fg = rgb(cs.color), bg = ground(el), size = parseFloat(cs.fontSize), weight = +cs.fontWeight;
      const large = size >= 24 || (size >= 18.66 && weight >= 700);
      const k = hex(fg) + ' on ' + hex(bg), r = Math.round(ratio(fg, bg) * 100) / 100;
      if (!seen[k] || seen[k].size > size) seen[k] = { ratio: r, size, large, sample: n.textContent.trim().slice(0, 24) };
    }
    return seen;
  });
  const cStates = ['', '&state=empty', '&state=loading', '&state=error', '&connection=disconnected', '&connection=no-token', '&dead=1&old=1', '&slice=zz', '&profile=urgent', '&profile=thrifty'];
  out.textContrast = {};
  for (const scheme of ['light', 'dark']) {
    const all = {};
    for (const s of cStates) {
      await go('?scheme=' + scheme + s);
      await page.evaluate(() => { document.querySelectorAll('details').forEach(d => d.open = true); document.querySelectorAll('button.msg').forEach(b => b.click()); });
      Object.assign(all, await walk());
      for (const sel of ['.btn:not(:disabled)', '.cell', '.room > summary', 'button.msg', '.seg label:not(:has(input:checked))', '.study > summary', '.ledger > summary', '#st-state', '#slice']) {
        const h = page.locator(sel).first();
        if (await h.count() && await h.isVisible()) { await h.hover(); await page.waitForTimeout(260); Object.assign(all, await walk()); }
      }
      await page.mouse.move(0, 0);
    }
    const list = Object.entries(all).map(([k, v]) => ({ pair: k, ...v })).sort((a, b) => a.ratio - b.ratio);
    out.textContrast[scheme] = { pairs: list.length, below: list.filter(p => p.ratio < (p.large ? 3 : 4.5)), lowest: list.slice(0, 5).map(p => p.pair + ' ' + p.ratio + ' "' + p.sample + '"') };
  }

  // 9. reduced motion: no transition longer than 0 s
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await go('?scheme=dark');
  out.reducedMotionTransitions = await page.evaluate(() => [...document.querySelectorAll('*')].filter(e => getComputedStyle(e).transitionDuration.split(',').some(d => parseFloat(d) > 0)).length);
  await page.emulateMedia({ reducedMotion: null });

  // 10. screenshots
  const shots = [
    ['r3-1280-light-full.png', '?scheme=light', 1280, true], ['r3-1280-dark-full.png', '?scheme=dark', 1280, true],
    ['r3-1440-light-full.png', '?scheme=light', 1440, true], ['r3-1024-dark-full.png', '?scheme=dark', 1024, true],
    ['r3-768-light-full.png', '?scheme=light', 768, true], ['r3-360-light-full.png', '?scheme=light', 360, true],
    ['r3-360-dark-full.png', '?scheme=dark', 360, true], ['r3-1280-light-error-all.png', '?scheme=light&state=error', 1280, true],
    ['r3-1280-dark-empty-all.png', '?scheme=dark&state=empty', 1280, true], ['r3-1280-dark-timeout.png', '?scheme=dark&connection=timeout', 1280, true]
  ];
  for (const [name, q, w, full] of shots) { await go(q, w); await page.screenshot({ path: EV + name, fullPage: full }); }
  await go('?scheme=light', 1280); await page.evaluate(() => scrollTo(0, 1250)); await page.waitForTimeout(100);
  await page.screenshot({ path: EV + 'r3-1280-light-scrolled.png' });
  for (const [scheme, p] of [['light', 'balanced'], ['dark', 'thrifty']]) {
    await go('?scheme=' + scheme + '&profile=' + p, 1280);
    await page.evaluate(() => document.querySelector('.ledger').open = true);
    await page.locator('[data-region=competence]').screenshot({ path: EV + `r3-competence-1280-${scheme}-${p}.png` });
  }
  await go('?scheme=light&profile=urgent', 360);
  await page.locator('[data-region=competence]').screenshot({ path: EV + 'r3-competence-360-light-urgent.png' });
  await go('?scheme=light', 360); await page.evaluate(() => document.documentElement.style.fontSize = '200%'); await page.waitForTimeout(200);
  await page.locator('[data-region=competence]').screenshot({ path: EV + 'r3-competence-360-text200-light.png' });
  await go('?scheme=dark', 1280);
  await page.focus('input[name=profile]:checked'); await page.keyboard.press('Shift+Tab'); await page.keyboard.press('Tab');
  await page.locator('.comp-ctl').screenshot({ path: EV + 'r3-focus-profile-dark.png' });
  await page.focus('.ledger > summary'); await page.keyboard.press('Shift+Tab'); await page.keyboard.press('Tab');
  await page.locator('.ledger').screenshot({ path: EV + 'r3-focus-ledger-summary-dark.png' });
  await go('?scheme=light&state=error', 1280);
  await page.locator('header.top').screenshot({ path: EV + 'r3-top-line-all-error-light.png' });
  return out;
}
