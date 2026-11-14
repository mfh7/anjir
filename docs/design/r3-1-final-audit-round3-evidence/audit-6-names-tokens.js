// Round-3 audit, script 6: names (seat / actor / model / session) with their words, one look per kind,
// token readback against DESIGN.md, document semantics, mono use, no-JS state.
// Run with Playwright MCP browser_run_code_unsafe. Server: python3 -m http.server 8811 --directory docs/design
async (page) => {
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.setViewportSize({ width: 1280, height: 900 });
  const out = {};
  const DESIGN = { // copied from DESIGN.md "Tokens" (light / dark hex)
    '--background': ['#F5F3EF', '#0D1013'], '--card': ['#FCFAF7', '#15191C'], '--secondary': ['#ECE9E4', '#06080B'],
    '--foreground': ['#17130F', '#ECEFF2'], '--foreground-2': ['#322D29', '#C3C8CC'], '--muted-foreground': ['#5A544F', '#9DA2A8'],
    '--border': ['#D7D4CE', '#2D3135'], '--border-strong': ['#A8A49E', '#484E54'], '--input': ['#75716A', '#7B8187'],
    '--ring': ['#945000', '#F7B83D'], '--primary': ['#F0B135', '#F7B83D'], '--primary-foreground': ['#1C0E00', '#1C0E00'],
    '--warning': ['#A15C00', '#F7B83D'], '--warning-soft': ['#F7E6C3', '#38280A'], '--info': ['#0365AF', '#6EBCFC'], '--info-soft': ['#D8EBFB', '#142E43'],
    '--success': ['#0F6A31', '#61CB7C'], '--success-soft': ['#D8EFDC', '#162519'], '--destructive': ['#B02A2D', '#F66D67'], '--destructive-soft': ['#FFE0DC', '#2F1A18'] };
  out.tokens = { diff: [] };
  for (const [i, scheme] of ['light', 'dark'].entries()) {
    await page.goto(`${U}?scheme=${scheme}`); await page.waitForTimeout(300);
    const got = await page.evaluate((names) => { const cv = document.createElement('canvas'); cv.width = cv.height = 1; const cx = cv.getContext('2d', { willReadFrequently: true }); const cs = getComputedStyle(document.documentElement); const r = {};
      for (const n of names) { cx.clearRect(0, 0, 1, 1); cx.fillStyle = '#000'; cx.fillStyle = cs.getPropertyValue(n).trim(); cx.fillRect(0, 0, 1, 1); const d = cx.getImageData(0, 0, 1, 1).data; r[n] = '#' + [...d].slice(0, 3).map(v => v.toString(16).padStart(2, '0')).join('').toUpperCase(); } return r; }, Object.keys(DESIGN));
    for (const [k, v] of Object.entries(DESIGN)) if (got[k] !== v[i]) out.tokens.diff.push(`${scheme} ${k}: page ${got[k]} vs DESIGN.md ${v[i]}`);
  }
  out.tokens.checked = Object.keys(DESIGN).length * 2;

  await page.goto(U + '?scheme=light'); await page.waitForTimeout(500);
  out.names = await page.evaluate(() => {
    const SEATS = ['code-writer', 'project-manager', 'spec-reviewer'], ACTORS = ['code-writer-budget', 'code-writer-high', 'code-writer-low', 'opus'];
    const MODELS = ['kenari/deepseek-v4-1-flash', 'claude-sonnet-5-5', 'claude-haiku-5-5', 'claude-opus-5-5', 'gpt-5.6-terra', 'muse-spark'];
    const looks = {}, unlabelled = [], all = [];
    const vis = e => e.getBoundingClientRect().width > 0;
    const w = document.createTreeWalker(document.querySelector('main'), NodeFilter.SHOW_TEXT);
    for (let t; (t = w.nextNode());) {
      const s = t.textContent.trim(); const e = t.parentElement; if (!s || !vis(e)) continue;
      const kind = /^claude-[0-9a-f]{8}$/.test(s) || s === 'momo-poc' ? 'session' : ACTORS.includes(s) ? 'actor' : SEATS.includes(s) ? 'seat' : MODELS.includes(s) ? 'model' : null;
      if (!kind) continue;
      const cs = getComputedStyle(e);
      // label: the previous text in the same unit (dt, or .lbl sibling)
      let label = '';
      const dd = e.closest('dd'); if (dd && dd.previousElementSibling) label = dd.previousElementSibling.textContent.trim();
      else { const named = e.closest('.named, p'); const l = named && named.querySelector('.lbl'); label = l ? l.textContent.trim() : ''; }
      const look = `${cs.fontFamily.split(',')[0].replace(/"/g, '')} ${cs.fontWeight} ${cs.color}`;
      (looks[kind] = looks[kind] || {})[look] = (looks[kind][look] || 0) + 1;
      all.push(`${kind}:${s} <- "${label}" in ${e.closest('[data-region]')?.dataset.region}`);
      const okLabel = { session: /^session$/i, seat: /^seat$/i, actor: /^actor$/i, model: /^model$/i }[kind].test(label);
      if (!okLabel) unlabelled.push(`${kind} ${s} label="${label}" in ${e.closest('[data-region]')?.dataset.region}`);
    }
    return { count: all.length, unlabelled, looks, sample: all.slice(0, 6) };
  });
  // text that uses mono, grouped by class, to compare with DESIGN.md "mono only for what the ledger wrote"
  out.mono = await page.evaluate(() => { const m = {}; for (const e of document.querySelectorAll('body *')) { if (!e.getBoundingClientRect().width) continue; const own = [...e.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()); if (!own) continue; if (/Plex Mono|monospace/.test(getComputedStyle(e).fontFamily)) { const k = (e.className || e.tagName).toString().split(' ').slice(0, 2).join('.'); (m[k] = m[k] || []).push(e.textContent.trim().slice(0, 22)); } } return Object.fromEntries(Object.entries(m).map(([k, v]) => [k, v.length + ': ' + [...new Set(v)].slice(0, 3).join(' | ')])); });
  // document semantics
  out.doc = await page.evaluate(() => ({ lang: document.documentElement.lang, title: document.title, viewport: document.querySelector('meta[name=viewport]').content,
    h1: document.querySelectorAll('h1').length, headings: [...document.querySelectorAll('h1,h2,h3')].map(h => h.tagName + ':' + h.textContent.trim().slice(0, 20)).join(' '),
    landmarks: ['header', 'nav', 'main', 'footer'].map(t => t + '=' + document.querySelectorAll(t).length).join(' '),
    badHashes: [...document.querySelectorAll('a[href^="#"]')].filter(a => !document.getElementById(a.getAttribute('href').slice(1))).map(a => a.getAttribute('href')),
    ariaControls: [...document.querySelectorAll('[aria-controls]')].map(e => e.id + '->' + e.getAttribute('aria-controls') + ':' + !!document.getElementById(e.getAttribute('aria-controls'))),
    imgs: document.querySelectorAll('img, video, iframe, svg').length, liveRegions: [...document.querySelectorAll('[aria-live], [role=alert], [role=status]')].map(e => e.id || e.tagName) }));
  // no-JS
  const ctx = await page.context().browser().newContext({ javaScriptEnabled: false, viewport: { width: 360, height: 800 } });
  const p = await ctx.newPage(); await p.goto(U); await p.waitForTimeout(800);
  out.noJs = await p.evaluate(() => ({ htmlClass: document.documentElement.className, msgButtons: document.querySelectorAll('button.msg').length, msgP: document.querySelectorAll('p.msg').length, controlsShown: !!document.querySelector('.needs-js') && getComputedStyle(document.querySelector('.controls')).display, filterNoteShown: getComputedStyle(document.getElementById('filter-note')).display,
    tabbable: [...document.querySelectorAll('a[href], button, summary, select, input, [tabindex]')].filter(e => e.getBoundingClientRect().width > 0 && e.tabIndex >= 0).map(e => (e.id || e.textContent.trim().slice(0, 18))), roomsOpen: [...document.querySelectorAll('details')].map(d => d.id + ':' + d.open) }));
  await p.screenshot({ path: '/Users/user/work/r31-final-audit-3/docs/design/r3-1-final-audit-evidence/360-no-js-light.png', fullPage: true });
  await ctx.close();
  return out;
}
