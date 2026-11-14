// Round-2 audit, script 2: rendered text-contrast walk, hover states, token readback, both schemes.
// Colours are read back through a canvas (the browser's own OKLCH to sRGB result). Every distinct
// text/ground pair is returned as hex so it can also be run through Anti Slop's contrast-check.py.
async (page) => {
  const U = 'http://127.0.0.1:8793/r3-1-final.html';
  const go = async (q, w = 1280) => { await page.setViewportSize({ width: w, height: 900 }); await page.goto(U + q); await page.waitForTimeout(900); };
  const walk = () => page.evaluate(() => {
    const cv = document.createElement('canvas'); cv.width = cv.height = 1; const cx = cv.getContext('2d', { willReadFrequently: true });
    const hex = c => { cx.clearRect(0, 0, 1, 1); cx.fillStyle = '#000'; cx.fillStyle = c; cx.fillRect(0, 0, 1, 1); const d = cx.getImageData(0, 0, 1, 1).data; return { h: '#' + [d[0], d[1], d[2]].map(v => v.toString(16).padStart(2, '0')).join('').toUpperCase(), a: d[3] }; };
    const lum = h => { const c = [1, 3, 5].map(i => parseInt(h.substr(i, 2), 16) / 255).map(v => v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4); return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2]; };
    const ratio = (a, b) => { const x = lum(a), y = lum(b); return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05); };
    const ground = e => { for (let n = e; n; n = n.parentElement) { const b = getComputedStyle(n).backgroundColor; const r = hex(b); if (r.a === 255 && b !== 'rgba(0, 0, 0, 0)' && b !== 'transparent') return { h: r.h, who: n.className || n.tagName }; } return { h: hex(getComputedStyle(document.body).backgroundColor).h, who: 'body' }; };
    const pairs = {};
    const tw = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    let t;
    while ((t = tw.nextNode())) {
      if (!t.textContent.trim()) continue;
      const e = t.parentElement; if (!e || !e.checkVisibility({ opacityProperty: true, visibilityProperty: true })) continue;
      if (e.closest('.sr-only, legend, [aria-hidden="true"], noscript, script, style')) continue;
      const r = e.getBoundingClientRect(); if (r.width < 2 || r.height < 2) continue;
      const cs = getComputedStyle(e);
      const fg = hex(cs.color).h, bg = ground(e);
      const px = parseFloat(cs.fontSize), large = px >= 24 || (px >= 18.66 && +cs.fontWeight >= 700);
      const k = fg + ' on ' + bg.h;
      const rat = ratio(fg, bg.h);
      if (!pairs[k] || pairs[k].px > px) pairs[k] = { ratio: +rat.toFixed(2), px, large, need: large ? 3 : 4.5, sample: t.textContent.trim().slice(0, 30), cls: (e.className || e.tagName) + ' / ' + bg.who };
    }
    return pairs;
  });
  const out = { pairs: {}, worst: {}, tokens: {} };
  const states = ['', '&state=loading', '&state=empty', '&state=error', '&connection=disconnected', '&connection=no-token', '&connection=timeout', '&dead=1&old=1', '&slice=zz'];
  for (const s of ['light', 'dark']) {
    const all = {};
    for (const st of states) {
      await go('?scheme=' + s + st);
      await page.evaluate(() => { document.querySelectorAll('details').forEach(d => d.open = true); document.querySelectorAll('.msg').forEach(b => b.click()); });
      Object.assign(all, await walk());
    }
    // hover states on control types
    await go('?scheme=' + s + '&dead=1');
    await page.evaluate(() => { document.querySelector('.study').open = true; });
    for (const sel of ['#t-dead', '#t-old', '.seg label:nth-of-type(1)', 'a.cell[href="#p-anjir"]', 'a.cell[href="#p-ao"]', '#p-ui5 > summary', '.msg', 'a.btn.go', '#slice-clear', '#st-state', '#slice', '.study > summary']) {
      await page.hover(sel); await page.waitForTimeout(300);
      for (const [k, v] of Object.entries(await walk())) if (!all[k]) all[k] = { ...v, hover: sel };
    }
    out.pairs[s] = Object.entries(all).sort((a, b) => a[1].ratio / a[1].need - b[1].ratio / b[1].need).map(([k, v]) => `${v.ratio.toFixed(2)} (need ${v.need}, ${v.px}px) ${k} "${v.sample}" [${v.cls}]${v.hover ? ' hover ' + v.hover : ''}`);
    out.worst[s] = out.pairs[s].slice(0, 4);
    out.fails = (out.fails || []).concat(Object.entries(all).filter(([, v]) => v.ratio < v.need).map(([k, v]) => s + ' ' + k + ' ' + v.ratio));
    out.tokens[s] = await page.evaluate(() => {
      const cv = document.createElement('canvas'); cv.width = cv.height = 1; const cx = cv.getContext('2d');
      const cs = getComputedStyle(document.documentElement);
      const r = {};
      for (const t of ['background', 'card', 'secondary', 'foreground', 'foreground-2', 'muted-foreground', 'border', 'border-strong', 'input', 'ring', 'primary', 'primary-foreground', 'warning', 'warning-soft', 'info', 'info-soft', 'success', 'success-soft', 'destructive', 'destructive-soft']) {
        const el = document.createElement('i'); el.style.color = `var(--${t})`; document.body.appendChild(el); const c = getComputedStyle(el).color; el.remove();
        cx.clearRect(0, 0, 1, 1); cx.fillStyle = c; cx.fillRect(0, 0, 1, 1); const d = cx.getImageData(0, 0, 1, 1).data;
        r[t] = '#' + [d[0], d[1], d[2]].map(v => v.toString(16).padStart(2, '0')).join('').toUpperCase();
      }
      return r;
    });
  }
  return out;
}
