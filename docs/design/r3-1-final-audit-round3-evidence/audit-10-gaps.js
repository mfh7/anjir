// Round-3 audit, script 10: blank space under the main column at 1280/1440, Competence height below 72rem,
// Tab walk of the one state the matrix skipped (disconnected, full) at 1280 and 360, both schemes.
// Run with Playwright MCP browser_run_code_unsafe. Server: python3 -m http.server 8811 --directory docs/design
async (page) => {
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  const out = { gap: {}, comp: {}, walk: [] };
  for (const w of [1152, 1280, 1440, 1920]) {
    await page.setViewportSize({ width: w, height: 900 }); await page.goto(U + '?scheme=light'); await page.waitForTimeout(500);
    out.gap[w] = await page.evaluate(() => { const last = document.querySelector('#runs-table tbody tr:last-child').getBoundingClientRect(), s = document.querySelector('.surface').getBoundingClientRect(), rail = document.querySelector('.rail').getBoundingClientRect(), main = document.querySelector('.maincol').getBoundingClientRect();
      return { blankBelowLastRunRow: Math.round(s.bottom - last.bottom), railHeight: Math.round(rail.height), mainContentHeight: Math.round(last.bottom - main.top) }; });
  }
  for (const w of [360, 768, 1024]) {
    await page.setViewportSize({ width: w, height: 900 }); await page.goto(U + '?scheme=light'); await page.waitForTimeout(400);
    out.comp[w] = await page.evaluate(() => { const c = document.querySelector('[data-region=competence]').getBoundingClientRect(), s = document.querySelector('[data-region=projects]').getBoundingClientRect(); return { competenceHeight: Math.round(c.height), stripTopFromPageTop: Math.round(s.top + scrollY) }; });
  }
  for (const scheme of ['light', 'dark']) for (const w of [1280, 360]) {
    await page.setViewportSize({ width: w, height: 900 }); await page.goto(`${U}?scheme=${scheme}&connection=disconnected`); await page.waitForTimeout(250);
    const path = [];
    for (let i = 0; i < 60; i++) { await page.keyboard.press('Tab');
      const r = await page.evaluate(() => { const e = document.activeElement; if (!e || e === document.body) return null; const lab = e.matches('input[type=radio]') ? e.closest('label') : null; const b = (lab || e).getBoundingClientRect(), c = getComputedStyle(lab || e);
        return { grp: e.closest('.skip') ? 0 : e.closest('.top') ? 1 : e.closest('.rail') ? 2 : e.closest('.maincol') ? 3 : e.closest('.foot') ? 4 : 9, y: Math.round(b.top + scrollY), name: (e.getAttribute('aria-label') || e.textContent || '').trim().slice(0, 24), ok: e.matches(':focus-visible') && c.outlineStyle === 'solid' && parseFloat(c.outlineWidth) >= 2 }; });
      if (!r || (path.length && path[0].name === r.name && path[0].y === r.y)) break; path.push(r); }
    let bad = 0, prev = null; for (const p of path) { if (!p.ok) bad++; if (prev && (p.grp < prev.grp || (w < 1152 && p.grp >= 2 && p.y < prev.y - 2) || (p.grp === prev.grp && p.grp > 1 && p.y < prev.y - 2))) bad++; prev = p; }
    out.walk.push(`${scheme} ${w} disconnected/full: ${path.length} stops, ${bad} order or ring breaks`);
  }
  return out;
}
