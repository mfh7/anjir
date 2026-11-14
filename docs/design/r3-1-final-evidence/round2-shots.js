// Round-2 screenshots and spot checks for r3-1-final.html (real fonts and CDN), run with Playwright MCP
// browser_run_code_unsafe (filename = this file). Page served on 127.0.0.1:8761 from docs/design.
async (page) => {
  const U = 'http://127.0.0.1:8761/r3-1-final.html';
  const EV = '/Users/user/work/r31-merge/docs/design/r3-1-final-evidence/';
  const out = {};
  const go = async (q, w = 1280, h = 900) => { await page.setViewportSize({ width: w, height: h }); await page.goto(U + q); await page.waitForTimeout(700); };
  const tabTo = async (pred) => { for (let i = 0; i < 60; i++) { await page.keyboard.press('Tab'); if (await page.evaluate(pred)) return true; } return false; };
  const focusInfo = () => page.evaluate(() => { const e = document.activeElement, cs = getComputedStyle(e); return { el: e.tagName + '#' + e.id, fv: e.matches(':focus-visible'), outline: cs.outlineStyle + ' ' + cs.outlineWidth + ' ' + cs.outlineColor + ' ' + cs.outlineOffset }; });

  // finding 2: Retry Needs you by keyboard, ring on the Needs you head, both schemes; skip link target, both schemes
  for (const scheme of ['light', 'dark']) {
    await go('?scheme=' + scheme + '&state=error&target=needs');
    await tabTo(() => document.activeElement.getAttribute('aria-label') === 'Retry Needs you');
    await page.keyboard.press('Enter'); await page.waitForTimeout(900);
    out['needs_head_' + scheme] = await focusInfo();
    const r = await page.evaluate(() => { const b = document.getElementById('h-need').getBoundingClientRect(); return { x: b.x, y: b.y }; });
    await page.screenshot({ path: EV + 'r2-needs-head-focus-' + scheme + '.png', clip: { x: Math.max(0, r.x - 16), y: Math.max(0, r.y - 16), width: 360, height: 72 } });
    await go('?scheme=' + scheme);
    await page.keyboard.press('Tab'); await page.keyboard.press('Enter'); await page.waitForTimeout(200);
    out['skip_target_' + scheme] = await focusInfo();
    await page.screenshot({ path: EV + 'r2-skip-target-focus-' + scheme + '.png', clip: { x: 0, y: 0, width: 1280, height: 420 } });
  }

  // finding 1: Competence in error sits in the rail and its Retry comes before the right column
  await go('?scheme=light&state=error&target=competence');
  await page.screenshot({ path: EV + 'r2-1280-comp-error-light.png', fullPage: true });
  await go('?scheme=light&connection=timeout');
  await page.screenshot({ path: EV + 'r2-1280-timeout-light.png', fullPage: true });

  // finding 3: Floor not full, the Needs you link goes to the Floor head
  out.needs_link = {};
  for (const st of ['error', 'loading', 'empty']) {
    await go('?scheme=dark&state=' + st + '&target=floor');
    await tabTo(() => document.activeElement.matches('a.btn[href="#p-ao"]'));
    const y0 = await page.evaluate(() => scrollY);
    await page.keyboard.press('Enter'); await page.waitForTimeout(200);
    out.needs_link[st] = { ...(await focusInfo()), scrollFrom: y0, scrollTo: await page.evaluate(() => scrollY), hash: await page.evaluate(() => location.hash) };
    if (st === 'error') await page.screenshot({ path: EV + 'r2-needs-link-floor-error-dark.png' });
  }

  // finding 4: the top line with one panel failed, live and disconnected
  out.top_line = {};
  for (const q of ['?state=error&target=floor', '?state=error&target=floor&connection=disconnected', '?state=error', '?state=loading&target=floor', '']) {
    await go(q + (q ? '&' : '?') + 'scheme=light');
    out.top_line[q || 'full'] = await page.evaluate(() => document.getElementById('conn-line').textContent);
  }
  await go('?scheme=light&state=error&target=floor');
  await page.screenshot({ path: EV + 'r2-top-line-floor-error-light.png', clip: { x: 0, y: 0, width: 1280, height: 120 } });
  await page.click('button[aria-label="Retry Floor"]'); await page.waitForTimeout(900);
  out.top_line.after_retry = await page.evaluate(() => document.getElementById('conn-line').textContent);

  // finding 5 and 8: labelled names, one style for session ids
  out.names = await page.evaluate(() => ({
    asked: document.querySelector('.need .asked').textContent,
    who: [...document.querySelectorAll('.trail .who')].map(e => e.textContent.replace(/\s+/g, ' ').trim()),
    desks: [...document.querySelectorAll('.desk')].map(d => [...d.querySelectorAll('p')].map(p => p.textContent).join(' / ')).slice(0, 2),
    sessionIdStyles: [...new Set([...document.querySelectorAll('.lbl')].filter(l => l.textContent.trim().toLowerCase() === 'session').map(l => { const n = l.nextElementSibling, cs = getComputedStyle(n); return n.className + ' ' + cs.fontFamily.split(',')[0] + ' ' + cs.color; }))],
    seatWeights: [...new Set([...document.querySelectorAll('.lbl')].filter(l => l.textContent.trim().toLowerCase() === 'seat').map(l => { const n = l.nextElementSibling; return n.className + ' ' + getComputedStyle(n).fontWeight; }))],
    bareNames: [...document.querySelectorAll('.nm, .id')].filter(n => !n.closest('.tbl td[data-label="Run"], #conn-line, dd') && !(n.previousElementSibling && n.previousElementSibling.matches('.lbl'))).map(n => n.textContent)
  }));
  for (const scheme of ['light', 'dark']) {
    await go('?scheme=' + scheme, 360, 1000);
    const y = await page.evaluate(() => document.querySelector('.need .asked').getBoundingClientRect().top + scrollY - 40);
    await page.screenshot({ path: EV + 'r2-inbox-labels-360-' + scheme + '.png', clip: { x: 0, y, width: 360, height: 520 }, fullPage: true });
  }
  await go('?scheme=light');
  const dr = await page.evaluate(() => { const b = document.querySelector('#p-anjir .desks').getBoundingClientRect(); return { x: b.x, y: b.y + scrollY, w: b.width, h: b.height }; });
  await page.screenshot({ path: EV + 'r2-desk-labels-1280-light.png', clip: { x: dr.x - 8, y: dr.y - 8, width: dr.w + 16, height: dr.h + 16 }, fullPage: true });

  // finding 6: scripting off, message bodies are text, not buttons
  const ctx = await page.context().browser().newContext({ javaScriptEnabled: false, viewport: { width: 360, height: 900 } });
  const p2 = await ctx.newPage();
  await p2.goto(U); await p2.waitForTimeout(700);
  out.no_js = await p2.evaluate(() => ({ msgTags: [...document.querySelectorAll('.msg')].map(m => m.tagName + ' expanded=' + m.getAttribute('aria-expanded') + ' tabindex=' + m.tabIndex + ' ws=' + getComputedStyle(m.querySelector('.text')).whiteSpace), buttonsInTrail: document.querySelectorAll('.trail button').length }));
  const ty = await p2.evaluate(() => document.querySelector('.trail').getBoundingClientRect().top + scrollY - 60);
  await p2.screenshot({ path: EV + 'r2-360-no-js-messages-light.png', clip: { x: 0, y: ty, width: 360, height: 420 }, fullPage: true });
  await p2.setViewportSize({ width: 360, height: 900 });
  await p2.screenshot({ path: EV + '360-no-js-light.png', fullPage: true });
  await ctx.close();

  // the label screenshots of the earlier pass, retaken from the current page
  const clipOf = sel => page.evaluate(s => { const b = document.querySelector(s).getBoundingClientRect(); return { x: Math.max(0, b.x - 4), y: b.y + scrollY - 4, width: b.width + 8, height: b.height + 8 }; }, sel);
  for (const scheme of ['light', 'dark']) {
    await go('?scheme=' + scheme, 1280, 900);
    await page.screenshot({ path: EV + 'labels-runs-1280-' + scheme + '.png', clip: await clipOf('[data-region="runs"]'), fullPage: true });
    await page.screenshot({ path: EV + 'labels-competence-1280-' + scheme + '.png', clip: await clipOf('[data-region="competence"]'), fullPage: true });
  }
  await go('?scheme=light');
  await page.screenshot({ path: EV + 'labels-desks-1280-light.png', clip: await clipOf('#p-anjir .desks'), fullPage: true });
  await go('?scheme=light', 360, 900);
  await page.screenshot({ path: EV + 'labels-runs-row-360-light.png', clip: await clipOf('#runs-table tbody tr:first-child'), fullPage: true });
  await page.screenshot({ path: EV + 'labels-runs-refused-360-light.png', clip: await clipOf('#runs-table tbody tr.refused'), fullPage: true });
  return out;
}
