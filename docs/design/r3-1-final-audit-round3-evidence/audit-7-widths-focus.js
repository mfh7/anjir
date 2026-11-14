// Round-3 audit, script 7: Tab order at the widths the designer did not walk (768, 1024, 1151, 1152), the one state my
// matrix skipped (disconnected, full), hover on an unchecked scheme segment, focus screenshots.
// Run with Playwright MCP browser_run_code_unsafe. Server: python3 -m http.server 8811 --directory docs/design
async (page) => {
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  const EV = '/Users/user/work/r31-final-audit-3/docs/design/r3-1-final-audit-evidence/';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  const out = { bad: [], walks: 0, stops: 0 };
  const QS = ['', 'connection=disconnected', 'state=error', 'state=error&target=competence', 'connection=timeout', 'state=empty', 'state=loading', 'connection=disconnected&state=error&target=floor'];
  for (const w of [768, 1024, 1151, 1152]) for (const scheme of ['light', 'dark']) {
    await page.setViewportSize({ width: w, height: 900 });
    for (const qs of QS) {
      await page.goto(`${U}?scheme=${scheme}${qs ? '&' + qs : ''}`); await page.waitForTimeout(250);
      const path = [];
      for (let i = 0; i < 60; i++) {
        await page.keyboard.press('Tab');
        const r = await page.evaluate(() => { const e = document.activeElement; if (!e || e === document.body) return null; const lab = e.matches('input[type=radio]') ? e.closest('label') : null; // the radio itself is 1px and absolutely placed: measure its label
          const b = (lab || e).getBoundingClientRect(), cs = getComputedStyle(lab && !e.matches(':focus-visible') ? e : (lab || e)); const csr = getComputedStyle(e);
          return { grp: e.closest('.skip') ? 0 : e.closest('.top') ? 1 : e.closest('.rail') ? 2 : e.closest('.maincol') ? 3 : e.closest('.foot') ? 4 : 9, x: Math.round(b.left), y: Math.round(b.top + scrollY), name: (e.getAttribute('aria-label') || e.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 30), ok: e.matches(':focus-visible') && cs.outlineStyle === 'solid' && parseFloat(cs.outlineWidth) >= 2 }; });
        if (!r || (path.length && path[0].name === r.name && path[0].y === r.y)) break; path.push(r);
      }
      out.walks++; out.stops += path.length;
      let prev = null; const wide = w >= 1152;
      for (const p of path) {
        if (!p.ok) out.bad.push(`${w} ${scheme} ${qs} ring: ${p.name}`);
        if (prev) { let ok = p.grp > prev.grp || (p.grp === prev.grp && (p.y >= prev.y - 2 || (wide && p.grp === 1))); if (!wide && p.grp >= 2 && prev.grp >= 1 && p.y < prev.y - 2) ok = false; if (!ok) out.bad.push(`${w} ${scheme} ${qs} ORDER ${prev.name}@${prev.x},${prev.y} -> ${p.name}@${p.x},${p.y}`); }
        prev = p;
      }
    }
  }
  // hover on an unchecked segment (System is checked by default), light
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(U + '?scheme=light'); await page.waitForTimeout(300);
  const seg = page.locator('.seg label', { hasText: 'Dark' });
  const snap = () => seg.evaluate(e => { const c = getComputedStyle(e); return { bg: c.backgroundColor, td: c.textDecorationLine, checked: e.querySelector('input').checked }; });
  await page.mouse.move(0, 0); const rest = await snap(); await seg.hover(); await page.waitForTimeout(300); const hov = await snap();
  out.segHover = { rest, hov };
  // focus screenshots
  await page.goto(U + '?scheme=dark'); await page.waitForTimeout(500);
  await page.keyboard.press('Tab'); await page.keyboard.press('Tab'); // skip -> scheme
  for (let i = 0; i < 6; i++) await page.keyboard.press('Tab');
  await page.screenshot({ path: EV + 'focus-dark-top.png', clip: { x: 0, y: 0, width: 1280, height: 160 } });
  await page.goto(U + '?scheme=dark'); await page.waitForTimeout(300);
  await page.focus('a.cell[href="#p-ao"]'); await page.keyboard.press('Tab'); await page.keyboard.press('Shift+Tab');
  await page.screenshot({ path: EV + 'focus-dark-strip-cell.png', clip: { x: 430, y: 110, width: 850, height: 220 } });
  await page.goto(U + '?scheme=light&state=error&target=needs'); await page.waitForTimeout(300);
  await page.getByRole('button', { name: 'Retry Needs you' }).focus(); await page.keyboard.press('Enter'); await page.waitForTimeout(1000);
  await page.screenshot({ path: EV + 'focus-light-needs-head-after-retry.png', clip: { x: 0, y: 110, width: 460, height: 260 } });
  return out;
}
