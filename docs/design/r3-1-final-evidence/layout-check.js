// Layout checks for r3-1-final.html, run with Playwright MCP browser_run_code_unsafe (filename = this file).
// 1. Tab path at 360 px. 2. Horizontal overflow with overflow-x: clip removed, every disclosure open, both filters
// on, 320 to 1920 px, both schemes. 3. Clipped content: every element whose box leaves the padding box of an
// ancestor that clips (overflow other than visible), at 100% and 200% text, 320 and 360 px. Intended clips are
// listed and excluded by name: .sr-only, the one-line message ellipsis (.msg .text, which expands), the meter fill.
// 4. Tap targets at 360 px.
async (page) => {
  const U = 'http://127.0.0.1:8761/r3-1-final.html';
  const EV = '/Users/user/work/r31-merge/docs/design/r3-1-final-evidence/';
  const out = {};

  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto(U + '?scheme=light');
  await page.waitForTimeout(500);
  const stops = [];
  for (let i = 0; i < 26; i++) {
    await page.keyboard.press('Tab');
    const s = await page.evaluate(() => { const e = document.activeElement; if (!e || e === document.body) return null; const r = e.getBoundingClientRect(); return `${e.tagName.toLowerCase()}#${e.id || e.className.split(' ')[0]} @${Math.round(r.left + scrollX)},${Math.round(r.top + scrollY)}`; });
    if (!s) break; stops.push(s);
  }
  out.tab_360 = stops;
  out.tab_360_monotonic_y = stops.every((s, i) => i === 0 || +s.split(',').pop() >= +stops[i - 1].split(',').pop() - 60);

  async function prep(textPct) {
    await page.evaluate((pct) => {
      document.documentElement.style.fontSize = pct + '%';
      document.querySelectorAll('details').forEach(d => d.open = true);
      document.querySelectorAll('.msg').forEach(b => b.setAttribute('aria-expanded', 'true'));
      for (const id of ['t-dead', 't-old']) { const b = document.getElementById(id); if (b.getAttribute('aria-pressed') !== 'true') b.click(); }
    }, textPct);
    await page.waitForTimeout(150);
  }
  const clipCheck = () => page.evaluate(() => {
    const EXEMPT = el => el.closest('.sr-only, .seg legend, .meter, .skel, [hidden], .tbl thead') || (el.matches('.msg .text, .msg .text *') && el.closest('.msg').getAttribute('aria-expanded') !== 'true') || getComputedStyle(el).position === 'absolute' && el.matches('.seg input');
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
        if (r.left < ar.left + bl - 0.5 || r.right > ar.right - br + 0.5 || r.top < ar.top + bt - 0.5 || r.bottom > ar.bottom - bb + 0.5) {
          bad.push(`${el.tagName.toLowerCase()}.${el.className || ''} "${(el.textContent || '').trim().slice(0, 30)}" [${Math.round(r.left)}..${Math.round(r.right)}] in ${a.tagName.toLowerCase()}.${a.className} [${Math.round(ar.left)}..${Math.round(ar.right)}]`);
        }
        break;
      }
      // text clipped inside its own box
      const cs = getComputedStyle(el);
      if ((cs.overflowX !== 'visible') && el.scrollWidth > el.clientWidth + 1 && !el.matches('html, body')) bad.push(`scroll ${el.tagName.toLowerCase()}.${el.className} ${el.scrollWidth}>${el.clientWidth}`);
    }
    return bad;
  });
  const docOverflow = () => page.evaluate(() => {
    document.documentElement.style.overflowX = 'visible'; document.body.style.overflowX = 'visible';
    const w = document.documentElement.scrollWidth - document.documentElement.clientWidth;
    document.documentElement.style.overflowX = ''; document.body.style.overflowX = '';
    return w;
  });

  const sweep = {};
  for (const scheme of ['light', 'dark']) {
    for (const w of [320, 360, 600, 768, 1024, 1152, 1280, 1440, 1920]) {
      await page.setViewportSize({ width: w, height: 900 });
      await page.goto(U + '?scheme=' + scheme);
      await page.waitForTimeout(250);
      await prep(100);
      const clipped = await clipCheck();
      sweep[`${scheme} ${w} 100%`] = { overflow: await docOverflow(), clipped };
    }
    for (const w of [320, 360, 768, 1280, 1920]) {
      await page.setViewportSize({ width: w, height: 900 });
      await page.goto(U + '?scheme=' + scheme);
      await page.waitForTimeout(250);
      await prep(200);
      sweep[`${scheme} ${w} 200%`] = { overflow: await docOverflow(), clipped: await clipCheck() };
      if (w === 360 && scheme === 'light') await page.screenshot({ path: EV + '360-text200-light.png', fullPage: false, clip: { x: 0, y: 0, width: 360, height: 900 } });
    }
  }
  out.sweep = sweep;

  // 200% at 360 for the error, empty, loading and timeout states too
  const states = {};
  for (const q of ['state=error', 'state=empty', 'state=loading', 'connection=timeout', 'connection=disconnected']) {
    await page.setViewportSize({ width: 360, height: 900 });
    await page.goto(U + '?scheme=light&' + q);
    await page.waitForTimeout(250);
    await page.evaluate(() => { document.documentElement.style.fontSize = '200%'; document.querySelector('.study').open = true; });
    states[q] = { overflow: await docOverflow(), clipped: await clipCheck() };
  }
  out.states200 = states;

  // tap targets at 360
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto(U + '?scheme=light');
  await page.waitForTimeout(300);
  await page.evaluate(() => { document.querySelector('.study').open = true; });
  out.targets_under_44 = await page.evaluate(() => {
    const small = [];
    document.querySelectorAll('a[href], button, summary, select, input:not([type=radio]), .seg label').forEach(e => {
      if (e.offsetParent === null) return;
      const r = e.getBoundingClientRect();
      const af = getComputedStyle(e, '::after');
      let h = r.height;
      if (af.content !== 'none' && af.position === 'absolute') h = r.height - parseFloat(af.top) - parseFloat(af.bottom);
      if (h < 44 - 0.5) small.push(`${e.tagName}.${e.className} ${Math.round(h)}`);
    });
    return small;
  });
  return out;
}
