// Round-3 audit, script 9: remaining reproductions of round-1 and round-2 findings (select hover/active, caret, footer fonts, banner roles, mouse-focus ring).
// Run with Playwright MCP browser_run_code_unsafe. Server: python3 -m http.server 8811 --directory docs/design
async (page) => {
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  await page.setViewportSize({ width: 1280, height: 900 });
  const out = {};
  await page.goto(U + '?scheme=light'); await page.waitForTimeout(300);
  await page.click('.study > summary');
  out.selects = [];
  for (const id of ['#st-state', '#st-target', '#st-conn', '#slice']) {
    const el = page.locator(id); await el.scrollIntoViewIfNeeded();
    const snap = () => el.evaluate(e => { const c = getComputedStyle(e); return { bg: c.backgroundColor, bs: c.boxShadow, bc: c.borderTopColor }; });
    await page.mouse.move(0, 0); const a = await snap(); await el.hover(); await page.waitForTimeout(300); const h = await snap();
    const bb = await el.boundingBox(); await page.mouse.move(bb.x + 8, bb.y + bb.height / 2); await page.mouse.down(); const ac = await snap(); await page.mouse.up();
    out.selects.push(`${id}: hover shadow ${a.bs === h.bs ? 'same' : 'changed -> ' + h.bs.slice(0, 40)}; active shadow ${ac.bs === h.bs ? 'same' : 'changed'} (native select active not reported by headless Chromium)`);
  }
  out.caret = await page.evaluate(() => getComputedStyle(document.getElementById('slice')).caretColor + ' | ink ' + getComputedStyle(document.body).color);
  out.footerMono = await page.evaluate(() => [...document.querySelectorAll('.foot, .foot *')].filter(e => e.getBoundingClientRect().width && [...e.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()) && /Mono|monospace/.test(getComputedStyle(e).fontFamily)).map(e => e.tagName + ':' + e.textContent.trim().slice(0, 20)));
  await page.goto(U + '?connection=disconnected'); await page.waitForTimeout(300);
  out.banner = await page.evaluate(() => { const b = document.getElementById('banner'); return { role: b.getAttribute('role'), live: b.getAttribute('aria-live'), announce: document.getElementById('announce').textContent }; });
  // mouse click on Retry: focus lands on head, no ring (browser-intended)
  await page.goto(U + '?state=error&target=messages'); await page.waitForTimeout(300);
  await page.getByRole('button', { name: 'Retry Unanswered' }).click(); await page.waitForTimeout(1000);
  out.mouseRetry = await page.evaluate(() => { const e = document.activeElement; const c = getComputedStyle(e); return { id: e.id, fv: e.matches(':focus-visible'), os: c.outlineStyle }; });
  // scheme radios by keyboard: arrow keys move selection
  await page.goto(U + '?scheme=light'); await page.waitForTimeout(300);
  await page.keyboard.press('Tab'); await page.keyboard.press('Tab'); // skip, then the checked radio
  const r1 = await page.evaluate(() => document.activeElement.value); await page.keyboard.press('ArrowRight');
  out.radioKeys = { start: r1, after: await page.evaluate(() => ({ v: document.activeElement.value, theme: document.documentElement.dataset.theme })) };
  // console errors across the page (real run, CDN and fonts loaded)
  const msgs = []; page.on('console', m => { if (m.type() === 'error') msgs.push(m.text()); }); page.on('pageerror', e => msgs.push('pageerror ' + e.message));
  await page.goto(U + '?scheme=light&dead=1&old=1'); await page.waitForTimeout(1500);
  out.consoleErrors = msgs;
  return out;
}
