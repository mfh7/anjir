// Round-3 audit, script 8: System scheme follows the OS, zero glyph rule, amber only while waiting, skip link target.
// Run with Playwright MCP browser_run_code_unsafe. Server: python3 -m http.server 8811 --directory docs/design
async (page) => {
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.setViewportSize({ width: 1280, height: 900 });
  const out = {};
  for (const cs of ['light', 'dark']) {
    await page.emulateMedia({ colorScheme: cs }); await page.evaluate(() => localStorage.clear());
    await page.goto(U); await page.waitForTimeout(300);
    out['system_' + cs] = await page.evaluate(() => ({ theme: document.documentElement.dataset.theme || null, bg: getComputedStyle(document.body).backgroundColor, scheme: getComputedStyle(document.documentElement).colorScheme, checked: document.querySelector('input[name=scheme]:checked').value }));
  }
  await page.emulateMedia({ colorScheme: 'light' });
  // pinned scheme survives reload via localStorage
  await page.goto(U); await page.locator('.seg label', { hasText: 'Dark' }).click(); await page.goto(U + '?x=1'); await page.waitForTimeout(200);
  out.pinned = await page.evaluate(() => ({ theme: document.documentElement.dataset.theme, checked: document.querySelector('input[name=scheme]:checked').value }));
  await page.evaluate(() => localStorage.clear());
  // zero glyphs: font-variant-numeric on mono text
  await page.goto(U + '?scheme=light'); await page.waitForTimeout(300);
  out.variant = await page.evaluate(() => { const r = {}; for (const s of ['.id', '.m', '.hash', '.cell dd', '.score', '.reading']) { const e = document.querySelector(s); r[s] = e ? getComputedStyle(e).fontVariantNumeric : 'n/a'; } return r; });
  // amber only while something waits: the reading colour per state, and amber-using elements
  out.reading = {};
  for (const st of ['', 'state=empty&target=needs', 'state=loading&target=needs', 'state=error&target=needs']) {
    await page.goto(U + '?scheme=light' + (st ? '&' + st : '')); await page.waitForTimeout(250);
    out.reading[st || 'full'] = await page.evaluate(() => { const r = document.querySelector('[data-region=needs] .reading:not([hidden])'); const sec = document.querySelector('[data-region=needs]'); return { waiting: sec.dataset.waiting, color: r && r.offsetParent ? getComputedStyle(r).color : 'no reading shown', chip: [...sec.querySelectorAll('.chip--wait')].filter(c => c.offsetParent).length }; });
  }
  // skip link lands on main with a ring
  await page.goto(U + '?scheme=dark'); await page.waitForTimeout(300);
  await page.keyboard.press('Tab'); await page.keyboard.press('Enter'); await page.waitForTimeout(200);
  out.skip = await page.evaluate(() => { const e = document.activeElement, c = getComputedStyle(e); return { id: e.id, fv: e.matches(':focus-visible'), os: c.outlineStyle, ow: c.outlineWidth, oc: c.outlineColor, off: c.outlineOffset }; });
  // console after a long session
  return out;
}
