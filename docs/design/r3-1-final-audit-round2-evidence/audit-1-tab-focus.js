// Round-2 audit, script 1: screenshots, Tab path in several states, focus after Retry, console.
// Run with Playwright MCP browser_run_code_unsafe (filename = this file).
// Page served by `python3 -m http.server 8793 --bind 127.0.0.1 --directory docs/design`.
async (page) => {
  const U = 'http://127.0.0.1:8793/r3-1-final.html';
  const EV = '/Users/user/work/r31-final-audit-2/docs/design/r3-1-final-audit-evidence/';
  const out = {};
  const msgs = [];
  page.on('console', m => msgs.push(m.type() + ': ' + m.text()));
  page.on('pageerror', e => msgs.push('pageerror: ' + e.message));
  const go = async (q, w = 1280, h = 900) => { await page.setViewportSize({ width: w, height: h }); await page.goto(U + q); await page.waitForTimeout(900); };
  const shot = (n, o = {}) => page.screenshot({ path: EV + n, fullPage: true, ...o });

  for (const s of ['light', 'dark']) {
    await go('?scheme=' + s); await shot('1280-' + s + '-full.png');
    await go('?scheme=' + s, 360, 800); await shot('360-' + s + '-full.png');
  }

  async function tabPath(n = 60) {
    await page.evaluate(() => { document.activeElement && document.activeElement.blur(); window.scrollTo(0, 0); });
    const path = [];
    for (let i = 0; i < n; i++) {
      await page.keyboard.press('Tab');
      const s = await page.evaluate(() => {
        const e = document.activeElement; if (!e || e === document.body) return null;
        const r = e.getBoundingClientRect();
        const col = e.closest('.wait') ? 'RAIL' : e.closest('.maincol') ? 'MAIN' : e.closest('.comp') ? 'COMP(left)' : e.closest('.top') ? 'TOP' : e.closest('.foot') ? 'FOOT' : '-';
        const name = (e.getAttribute('aria-label') || e.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40);
        return { col, tag: e.tagName.toLowerCase(), name, x: Math.round(r.left), y: Math.round(r.top + scrollY) };
      });
      if (!s) break;
      if (path.length && path[0].name === s.name && path[0].y === s.y) break;
      path.push(s);
    }
    return path.map(p => `${p.col} ${p.tag} "${p.name}" @${p.x},${p.y}`);
  }

  await go('?scheme=light'); out.tab_full_1280 = await tabPath();
  await go('?scheme=light&state=error&target=competence'); out.tab_comp_error_1280 = await tabPath();
  await go('?scheme=light&connection=timeout'); out.tab_timeout_1280 = await tabPath();
  await shot('1280-comp-error-light.png');

  // focus ring after keyboard Retry for each region
  out.retry_focus = {};
  for (const k of ['projects', 'floor', 'needs', 'messages', 'runs', 'competence']) {
    await go('?scheme=light&state=error&target=' + k);
    await page.focus(`[data-region="${k}"] .state button`);
    await page.keyboard.press('Enter');
    await page.waitForTimeout(150);
    const during = await page.evaluate(() => { const e = document.activeElement, cs = getComputedStyle(e); return `${e.tagName}#${e.id || e.dataset.region} fv=${e.matches(':focus-visible')} outline=${cs.outlineStyle} ${cs.outlineWidth} ${cs.outlineColor} off=${cs.outlineOffset}`; });
    if (k === 'needs') await shot('retry-needs-loading-focus-light.png', { fullPage: false });
    await page.waitForTimeout(900);
    const after = await page.evaluate(() => { const e = document.activeElement, cs = getComputedStyle(e); return `${e.tagName}#${e.id || e.dataset.region} fv=${e.matches(':focus-visible')} outline=${cs.outlineStyle} ${cs.outlineWidth} ${cs.outlineColor}`; });
    if (k === 'needs') await shot('retry-needs-after-focus-light.png', { fullPage: false });
    out.retry_focus[k] = { during, after };
  }
  // same with a mouse click on Retry
  await go('?scheme=light&state=error&target=floor');
  await page.click('[data-region="floor"] .state button');
  await page.waitForTimeout(1000);
  out.retry_mouse_floor = await page.evaluate(() => { const e = document.activeElement, cs = getComputedStyle(e); return `${e.id} fv=${e.matches(':focus-visible')} outline=${cs.outlineStyle}`; });

  // Needs-you link while the Floor fails
  await go('?scheme=light&state=error&target=floor');
  const y0 = await page.evaluate(() => scrollY);
  await page.click('a.btn.go');
  await page.waitForTimeout(400);
  out.needs_link_floor_error = await page.evaluate((y0) => ({ hash: location.hash, scrollBefore: y0, scrollAfter: scrollY, active: document.activeElement.id || document.activeElement.tagName, targetHidden: !document.getElementById('p-ao').checkVisibility() }), y0);
  await go('?scheme=light&state=error&target=floor');
  await page.click('a.cell[href="#p-ao"]');
  await page.waitForTimeout(400);
  out.cell_link_floor_error = await page.evaluate(() => ({ hash: location.hash, active: document.activeElement.id }));

  // skip link
  await go('?scheme=light');
  await page.keyboard.press('Tab');
  out.skip_visible = await page.evaluate(() => { const r = document.activeElement.getBoundingClientRect(); return document.activeElement.textContent + ' top=' + Math.round(r.top); });
  await page.keyboard.press('Enter');
  await page.waitForTimeout(200);
  out.skip_target = await page.evaluate(() => { const e = document.activeElement, cs = getComputedStyle(e); return e.id + ' fv=' + e.matches(':focus-visible') + ' outline=' + cs.outlineStyle + ' ' + cs.outlineWidth + ' ' + cs.outlineColor; });

  out.console = msgs.filter((m, i, a) => a.indexOf(m) === i);
  return out;
}
