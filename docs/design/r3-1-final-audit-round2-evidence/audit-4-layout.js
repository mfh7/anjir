// Round-2 audit, script 4: overflow, clipped content, 200% text, tap targets, cursor, hover/active cues,
// no-CDN render, mono use, reduced motion. Written independently of the designer's layout-check.js.
async (page) => {
  const U = 'http://127.0.0.1:8793/r3-1-final.html';
  const EV = '/Users/user/work/r31-final-audit-2/docs/design/r3-1-final-audit-evidence/';
  const out = { overflow: [], clipped: {}, targets: [], cursor: [], hover: {}, active: {} };
  const go = async (q, w = 1280, h = 900) => { await page.setViewportSize({ width: w, height: h }); await page.goto(U + q); await page.waitForTimeout(900); };
  const openAll = (big) => page.evaluate((big) => {
    if (big) document.documentElement.style.fontSize = '200%';
    document.querySelectorAll('details').forEach(d => d.open = true);
    document.querySelectorAll('.msg').forEach(b => b.setAttribute('aria-expanded', 'true'));
  }, big);
  // clipped: any visible element whose box leaves the padding box of an ancestor that clips
  const clipCheck = () => page.evaluate(() => {
    const bad = [];
    const skip = e => e.closest('.sr-only, .seg legend, .meter, .skip') || (e.closest('.msg .text') && e.closest('.msg').getAttribute('aria-expanded') !== 'true');
    for (const e of document.querySelectorAll('body *')) {
      if (!e.checkVisibility() || skip(e)) continue;
      const r = e.getBoundingClientRect(); if (!r.width || !r.height) continue;
      for (let a = e.parentElement; a && a !== document.documentElement; a = a.parentElement) {
        const cs = getComputedStyle(a);
        if (cs.overflowX === 'visible' && cs.overflowY === 'visible') continue;
        if (a === document.body) break;
        const ar = a.getBoundingClientRect();
        const bl = parseFloat(cs.borderLeftWidth), br = parseFloat(cs.borderRightWidth);
        if (r.left < ar.left + bl - 1 || r.right > ar.right - br + 1) {
          bad.push(`${e.tagName.toLowerCase()}.${e.className} "${(e.textContent || '').trim().slice(0, 30)}" x ${Math.round(r.left)}-${Math.round(r.right)} in ${a.className || a.tagName} ${Math.round(ar.left)}-${Math.round(ar.right)}`);
        }
        break;
      }
    }
    return bad.slice(0, 12);
  });

  for (const s of ['light', 'dark']) for (const w of [320, 360, 414, 600, 768, 1024, 1152, 1280, 1440, 1920]) {
    await go('?scheme=' + s + '&dead=1&old=1', w);
    await openAll(false);
    const o = await page.evaluate(() => { document.documentElement.style.overflowX = 'visible'; document.body.style.overflowX = 'visible'; return document.documentElement.scrollWidth - innerWidth; });
    if (o > 0) out.overflow.push(`${s} ${w}: ${o}px`);
  }
  for (const big of [false, true]) for (const w of [320, 360, 768, 1280, 1920]) for (const st of ['', '&state=error', '&connection=timeout', '&state=loading']) {
    await go('?scheme=light&dead=1&old=1' + st, w);
    await openAll(big);
    await page.waitForTimeout(200);
    const c = await clipCheck();
    if (c.length) out.clipped[(big ? '200% ' : '100% ') + w + st] = c;
    if (big && w === 360 && st === '') await page.screenshot({ path: EV + '360-text200-light.png', fullPage: true });
    if (big && w === 1280 && st === '') await page.screenshot({ path: EV + '1280-text200-light.png', fullPage: true });
  }

  // tap targets at 360, including ::after hit boxes
  await go('?scheme=light', 360, 800);
  await page.evaluate(() => { document.querySelector('.study').open = true; });
  out.targets = await page.evaluate(() => {
    const small = [];
    for (const e of document.querySelectorAll('a[href], button, summary, select, input:not([type=radio]), .seg label')) {
      if (!e.checkVisibility()) continue;
      const r = e.getBoundingClientRect();
      const af = getComputedStyle(e, '::after');
      let h = r.height, w = r.width;
      if (af.content !== 'none' && af.position === 'absolute') { h = r.height - parseFloat(af.top) - parseFloat(af.bottom); w = r.width - parseFloat(af.left) - parseFloat(af.right); }
      if (h < 44 || w < 44) small.push(`${e.tagName.toLowerCase()} "${(e.textContent || e.id).trim().slice(0, 25)}" ${Math.round(w)}x${Math.round(h)}`);
    }
    return small;
  });

  // cursor on every enabled control, disabled cursor
  await go('?scheme=light&state=error&target=floor');
  await page.evaluate(() => { document.querySelector('.study').open = true; });
  out.cursor = await page.evaluate(() => [...document.querySelectorAll('a[href], button, summary, select, input, label')].filter(e => e.checkVisibility() || e.type === 'radio').map(e => `${e.tagName.toLowerCase()}${e.disabled ? '(disabled)' : ''} "${(e.textContent || e.id || e.value).trim().slice(0, 18)}": ${getComputedStyle(e).cursor}`).filter((v, i, a) => a.indexOf(v) === i));

  // hover and active cues per control type: what changes besides colour
  await go('?scheme=light');
  await page.evaluate(() => { document.querySelector('.study').open = true; });
  const types = { 'filter toggle': '#t-dead', 'scheme segment': '.seg label:nth-of-type(2)', 'strip cell': 'a.cell[href="#p-anjir"]', 'waiting cell': 'a.cell[href="#p-ao"]', 'room summary': '#p-ui5 > summary', 'message row': '.msg', 'floor link': 'a.btn.go', 'clear slice': '#slice-clear', 'select': '#st-state', 'slice input': '#slice', 'study summary': '.study > summary' };
  const look = sel => page.evaluate(sel => {
    const e = document.querySelector(sel), cs = getComputedStyle(e);
    const deco = n => { const c = getComputedStyle(n); return c.textDecorationLine; };
    const kids = [...e.querySelectorAll('*')].map(deco).filter(d => d !== 'none');
    return { bg: cs.backgroundColor, deco: cs.textDecorationLine, kidDeco: kids.join(','), shadow: cs.boxShadow, border: cs.borderColor, transform: cs.transform };
  }, sel);
  for (const [n, sel] of Object.entries(types)) {
    await page.mouse.move(0, 0); await page.waitForTimeout(250);
    const a = await look(sel);
    await page.hover(sel); await page.waitForTimeout(350);
    const b = await look(sel);
    out.hover[n] = Object.keys(a).filter(k => a[k] !== b[k]).map(k => `${k}: ${a[k]} -> ${b[k]}`).join(' | ') || 'NO CHANGE';
    const box = await page.locator(sel).first().boundingBox();
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2); await page.mouse.down(); await page.waitForTimeout(60);
    const c = await look(sel);
    await page.mouse.up();
    out.active[n] = Object.keys(b).filter(k => b[k] !== c[k] && k !== 'bg').map(k => `${k}: ${c[k]}`).join(' | ') || 'NO SHAPE CHANGE';
    await go('?scheme=light'); await page.evaluate(() => { document.querySelector('.study').open = true; });
  }

  // without the Tailwind CDN: compare every element box
  const boxes = () => page.evaluate(() => [...document.querySelectorAll('body *')].map(e => { const r = e.getBoundingClientRect(); return [r.x, r.y, r.width, r.height].map(Math.round).join(','); }));
  await go('?scheme=light'); const withCdn = await boxes();
  await page.route('**/cdn.tailwindcss.com/**', r => r.abort());
  await go('?scheme=light'); const noCdn = await boxes();
  out.noCdn = { tailwind: await page.evaluate(() => typeof window.tailwind), elements: withCdn.length, differ: withCdn.filter((b, i) => b !== noCdn[i]).length };
  await page.screenshot({ path: EV + '1280-no-tailwind-light.png', fullPage: true });
  await page.unroute('**/cdn.tailwindcss.com/**');

  // mono use: every visible text element set in Plex Mono, with its text
  await go('?scheme=light');
  out.mono = await page.evaluate(() => [...new Set([...document.querySelectorAll('body *')].filter(e => e.checkVisibility() && [...e.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()) && getComputedStyle(e).fontFamily.startsWith('"IBM Plex Mono"')).map(e => `${e.className || e.tagName}: ${[...e.childNodes].filter(n => n.nodeType === 3).map(n => n.textContent.trim()).join(' ').slice(0, 30)}`))]);
  out.fonts = await page.evaluate(async () => { await document.fonts.ready; return [...document.fonts].filter(f => f.status === 'loaded').map(f => f.family + ' ' + f.weight).filter((v, i, a) => a.indexOf(v) === i); });

  // reduced motion
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await go('?scheme=light');
  out.reducedMotion = await page.evaluate(() => [...new Set([...document.querySelectorAll('.btn, .cell, .caret, .msg')].map(e => getComputedStyle(e).transitionDuration))]);
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  return out;
}
