// Round-3 audit, script 4: overflow, clipped content, 200% text, tap targets, cursors, hover/active cues, no-CDN, reduced motion.
// Run with Playwright MCP browser_run_code_unsafe. Server: python3 -m http.server 8811 --directory docs/design
async (page) => {
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  const out = { overflow: [], clipped: [], targets360: [], cursor: [], hover: [], cdn: {}, motion: {}, fonts: {} };
  const measure = () => page.evaluate(() => {
    document.documentElement.style.overflowX = 'visible'; document.body.style.overflowX = 'visible';
    document.querySelectorAll('details').forEach(d => d.open = true);
    document.querySelectorAll('button.msg').forEach(b => b.setAttribute('aria-expanded', 'true'));
    const docOver = Math.max(0, document.documentElement.scrollWidth - innerWidth);
    const clipped = [];
    for (const e of document.querySelectorAll('body *')) {
      if (e.closest('.sr-only, noscript, thead, script, style') || e.matches('.sr-only')) continue;
      const own = [...e.childNodes].some(n => n.nodeType === 3 && n.textContent.trim());
      const isCtl = e.matches('button, a, input, select, summary, .chip, .btn');
      if (!own && !isCtl) continue;
      const b = e.getBoundingClientRect(); if (b.width < 1 || b.height < 1) continue;
      let hid = false; for (let n = e; n; n = n.parentElement) { const s = getComputedStyle(n); if (s.display === 'none' || s.visibility === 'hidden') { hid = true; break; } } if (hid) continue;
      for (let a = e.parentElement; a && a !== document.documentElement; a = a.parentElement) {
        const s = getComputedStyle(a); if (s.overflowX === 'visible' && s.overflowY === 'visible') continue;
        if (a === document.body) continue;
        const r = a.getBoundingClientRect();
        if (b.right > r.right + 1 || b.left < r.left - 1 || (s.overflowY !== 'visible' && (b.bottom > r.bottom + 1 || b.top < r.top - 1))) {
          if (e.matches('.msg .text, button.msg .text') && getComputedStyle(e).textOverflow === 'ellipsis') break; // intended ellipsis
          clipped.push((e.className || e.tagName).toString().slice(0, 20) + ' "' + e.textContent.trim().slice(0, 24) + '" in ' + (a.className || a.tagName).toString().slice(0, 18) + ` (${Math.round(b.right)} > ${Math.round(r.right)})`);
        }
        break;
      }
    }
    return { docOver, clipped: [...new Set(clipped)].slice(0, 8) };
  });
  const STATES = ['', 'state=error', 'state=loading', 'state=empty', 'connection=timeout', 'connection=disconnected'];
  for (const scheme of ['light', 'dark']) for (const w of [320, 360, 390, 768, 1024, 1151, 1152, 1280, 1920]) {
    await page.setViewportSize({ width: w, height: 900 });
    for (const st of ['', 'state=error&target=floor', 'connection=timeout']) {
      await page.goto(`${U}?scheme=${scheme}${st ? '&' + st : ''}`); await page.waitForTimeout(250);
      const m = await measure();
      if (m.docOver > 0) out.overflow.push(`${scheme} ${w} ${st}: ${m.docOver}px`);
      if (m.clipped.length) out.clipped.push(`${scheme} ${w} ${st} 100%: ${m.clipped.join(' | ')}`);
    }
  }
  out.overflow.length || out.overflow.push('none: 0 px at 9 widths x 2 schemes x 3 states, overflow-x clip removed, everything open');
  // 200% text
  for (const scheme of ['light', 'dark']) for (const w of [320, 360, 768, 1280, 1920]) {
    await page.setViewportSize({ width: w, height: 900 });
    for (const st of ['', 'state=error', 'state=loading', 'connection=timeout', 'connection=disconnected', 'dead=1&old=1']) {
      await page.goto(`${U}?scheme=${scheme}${st ? '&' + st : ''}`); await page.waitForTimeout(150);
      await page.addStyleTag({ content: 'html{font-size:200% !important}' }); await page.waitForTimeout(150);
      const m = await measure();
      if (m.docOver > 0) out.overflow.push(`200% ${scheme} ${w} ${st}: ${m.docOver}px`);
      if (m.clipped.length) out.clipped.push(`200% ${scheme} ${w} ${st}: ${m.clipped.join(' | ')}`);
    }
  }
  // tap targets at 360, full state
  await page.setViewportSize({ width: 360, height: 900 });
  await page.goto(U + '?scheme=light'); await page.waitForTimeout(250);
  out.targets360 = await page.evaluate(() => {
    document.querySelectorAll('details').forEach(d => d.open = true);
    const res = [];
    for (const e of document.querySelectorAll('a[href], button, summary, select, input[type=text], label:has(> input[type=radio])')) {
      const b = e.getBoundingClientRect(); if (b.width < 1) continue;
      const af = getComputedStyle(e, '::after');
      const ext = af.content !== 'none' && af.position === 'absolute' ? [parseFloat(af.top) || 0, parseFloat(af.bottom) || 0, parseFloat(af.left) || 0, parseFloat(af.right) || 0] : [0, 0, 0, 0];
      const h = b.height - Math.min(0, ext[0]) - Math.min(0, ext[1]); const wd = b.width - Math.min(0, ext[2]) - Math.min(0, ext[3]);
      if (h < 43.5 || wd < 43.5) res.push(`${(e.id || e.className || e.tagName).toString().slice(0, 20)} "${e.textContent.trim().slice(0, 22)}" ${Math.round(b.width)}x${Math.round(b.height)} hit ${Math.round(wd)}x${Math.round(h)}`);
    }
    return res;
  });
  // cursors
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(U + '?scheme=light'); await page.waitForTimeout(250);
  out.cursor = await page.evaluate(() => {
    const bad = [], seen = {};
    for (const e of document.querySelectorAll('a[href], button, summary, select, label[for], label:has(> input), input')) {
      const b = e.getBoundingClientRect(); if (b.width < 1 && !e.matches('input[type=radio]')) continue;
      const c = getComputedStyle(e).cursor, k = e.tagName + (e.type ? ':' + e.type : ''); seen[k] = c;
      const want = e.disabled ? 'not-allowed' : 'pointer'; if (c !== want) bad.push(`${k} ${(e.id || e.textContent.trim().slice(0, 18))}: ${c} (want ${want})`);
    }
    return { bad, seen };
  });
  // disabled slice-clear
  out.disabledClear = await page.evaluate(() => { const e = document.getElementById('slice-clear'); const cs = getComputedStyle(e); return { dis: e.disabled, cur: cs.cursor, bs: cs.borderTopStyle }; });
  // hover / active cues: something other than colour must change
  const targets = ['#t-dead', 'a.cell[href="#p-anjir"]', 'summary:has(.rname)', 'button.msg', '.seg label:nth-of-type(2)', '#slice', '#slice-clear', 'a.go', '.study > summary'];
  await page.goto(U + '?scheme=light&slice=r3'); await page.waitForTimeout(250);
  for (const sel of targets) {
    const el = page.locator(sel).first(); await el.scrollIntoViewIfNeeded(); const snap = () => el.evaluate(e => { const c = getComputedStyle(e); return { bg: c.backgroundColor, td: c.textDecorationLine, bs: c.boxShadow, tf: c.transform, bc: c.borderTopColor }; });
    await page.mouse.move(0, 0); const rest = await snap();
    await el.hover(); await page.waitForTimeout(300); const hov = await snap();
    const inner = sel.includes('summary:has') || sel.includes('cell') || sel === 'button.msg';
    const innerTd = inner ? await el.evaluate(e => { const t = e.querySelector('.rname, .name, .text'); return t ? getComputedStyle(t).textDecorationLine : '-'; }) : '-';
    const bb = await el.boundingBox(); await page.mouse.move(bb.x + bb.width / 2, bb.y + bb.height / 2); await page.mouse.down(); await page.waitForTimeout(300); const act = await snap(); await page.mouse.up();
    out.hover.push(`${sel}: hover bg ${rest.bg}->${hov.bg} underline ${rest.td}->${hov.td} (inner ${innerTd}) shadow ${rest.bs === hov.bs ? 'same' : 'changed'} | active shadow ${act.bs === rest.bs ? 'same' : 'changed'} transform ${act.tf}`);
  }
  // fonts, CDN, reduced motion
  out.fonts = await page.evaluate(async () => { await document.fonts.ready; return { plexSans: document.fonts.check('16px "IBM Plex Sans"'), plexMono: document.fonts.check('16px "IBM Plex Mono"'), tailwind: typeof window.tailwind }; });
  const boxes = () => page.evaluate(() => [...document.querySelectorAll('body *')].map(e => { const b = e.getBoundingClientRect(); return [Math.round(b.x), Math.round(b.y), Math.round(b.width), Math.round(b.height)].join(','); }));
  await page.goto(U + '?scheme=light'); await page.waitForTimeout(1200); const withCdn = await boxes(); const twWith = await page.evaluate(() => typeof window.tailwind);
  const ctx = page.context(); const p2 = await ctx.newPage(); await p2.route(/cdn\.tailwindcss\.com/, r => r.abort()); await p2.setViewportSize({ width: 1280, height: 900 });
  await p2.goto(U + '?scheme=light'); await p2.waitForTimeout(1200);
  const without = await p2.evaluate(() => [...document.querySelectorAll('body *')].map(e => { const b = e.getBoundingClientRect(); return [Math.round(b.x), Math.round(b.y), Math.round(b.width), Math.round(b.height)].join(','); }));
  out.cdn = { tailwindWith: twWith, tailwindWithout: await p2.evaluate(() => typeof window.tailwind), boxes: withCdn.length, differ: withCdn.filter((v, i) => v !== without[i]).length };
  await p2.emulateMedia({ reducedMotion: 'reduce' }); await p2.goto(U + '?scheme=dark'); await p2.waitForTimeout(300);
  out.motion = await p2.evaluate(() => { const bad = []; for (const e of document.querySelectorAll('*')) { const c = getComputedStyle(e); const d = c.transitionDuration.split(',').map(parseFloat); const a = c.animationName; if (d.some(x => x > 0) || (a && a !== 'none')) bad.push(e.className || e.tagName); } return { bad: bad.slice(0, 5), count: bad.length }; });
  await p2.close();
  return out;
}
