// Round-3 audit, script 5: no-CDN comparison (CDN and fonts really loaded in the reference), screenshots with real fonts.
// Run with Playwright MCP browser_run_code_unsafe. Server: python3 -m http.server 8811 --directory docs/design
async (page) => {
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  const EV = '/Users/user/work/r31-final-audit-3/docs/design/r3-1-final-audit-evidence/';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  const out = {};
  const boxes = p => p.evaluate(() => [...document.querySelectorAll('body *')].map(e => { const b = e.getBoundingClientRect(); return [Math.round(b.x), Math.round(b.y), Math.round(b.width), Math.round(b.height)].join(','); }));
  const ctx = page.context();
  const cmp = async (w) => {
    const a = await ctx.newPage(), b = await ctx.newPage();
    await b.route(/cdn\.tailwindcss\.com/, r => r.abort());
    for (const p of [a, b]) await p.setViewportSize({ width: w, height: 900 });
    await a.goto(U + '?scheme=light'); await b.goto(U + '?scheme=light'); await a.waitForTimeout(2500); await b.waitForTimeout(2500);
    const ba = await boxes(a), bb = await boxes(b);
    const r = { w, tailwindWith: await a.evaluate(() => typeof window.tailwind), tailwindWithout: await b.evaluate(() => typeof window.tailwind), fontsWith: await a.evaluate(() => [...document.fonts].filter(f => f.status === 'loaded').map(f => f.family + ' ' + f.weight).slice(0, 8)), n: ba.length, differ: ba.filter((v, i) => v !== bb[i]).length };
    await a.close(); await b.close(); return r;
  };
  out.cdn1280 = await cmp(1280); out.cdn360 = await cmp(360);
  // real-font screenshots
  const shot = async (n, q, w, h = 900) => { await page.setViewportSize({ width: w, height: h }); await page.goto(U + q); await page.waitForTimeout(1500); await page.screenshot({ path: EV + n, fullPage: true }); };
  await shot('1280-light-full.png', '?scheme=light', 1280);
  await shot('1280-dark-full.png', '?scheme=dark', 1280);
  await shot('360-light-full.png', '?scheme=light', 360);
  await shot('360-dark-full.png', '?scheme=dark', 360);
  await shot('1280-light-error-all.png', '?scheme=light&state=error', 1280);
  await shot('1280-dark-timeout.png', '?scheme=dark&connection=timeout', 1280);
  await shot('1280-light-loading-all.png', '?scheme=light&state=loading', 1280);
  await shot('1280-dark-empty-all.png', '?scheme=dark&state=empty', 1280);
  await shot('1280-light-filters-on.png', '?scheme=light&dead=1&old=1', 1280);
  await shot('1280-dark-disconnected-comp-error.png', '?scheme=dark&connection=disconnected&state=error&target=competence', 1280);
  await shot('360-light-error-all.png', '?scheme=light&state=error', 360);
  await shot('768-light-full.png', '?scheme=light', 768, 1000);
  return out;
}
