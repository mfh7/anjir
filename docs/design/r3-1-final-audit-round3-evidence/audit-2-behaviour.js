// Round-3 audit, script 2: Retry, links, filters, scheme, slice, message rows, top line, study controls.
// Run with Playwright MCP browser_run_code_unsafe. Server: python3 -m http.server 8811 --directory docs/design
async (page) => {
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  const REG = ['projects', 'floor', 'needs', 'messages', 'runs', 'competence'];
  const out = { retry: [], link: [], top: {}, filters: {}, misc: {}, bad: [] };
  const msgs = [];
  page.on('pageerror', e => msgs.push('pageerror: ' + e.message));
  page.on('console', m => { if (m.type() === 'error' && !/ERR_FAILED|net::/.test(m.text())) msgs.push(m.text()); });
  await page.route(/fonts\.(googleapis|gstatic)\.com|cdn\.tailwindcss\.com/, r => r.abort());
  await page.setViewportSize({ width: 1280, height: 900 });
  const act = () => page.evaluate(() => { const e = document.activeElement; const cs = getComputedStyle(e);
    return { id: e.id || e.tagName.toLowerCase() + (e.getAttribute('data-region') ? '[' + e.getAttribute('data-region') + ']' : ''),
      fv: e.matches(':focus-visible'), os: cs.outlineStyle, ow: cs.outlineWidth, oc: cs.outlineColor, off: cs.outlineOffset,
      inView: (() => { const b = e.getBoundingClientRect(); return b.bottom > 0 && b.top < innerHeight; })() }; });

  // 1. Retry per region by keyboard, in timeout and in a single-region error; both schemes
  for (const scheme of ['light', 'dark']) for (const key of REG) {
    await page.goto(`${U}?scheme=${scheme}&state=error&target=${key}`); await page.waitForTimeout(150);
    const btn = page.getByRole('button', { name: /^Retry / });
    const n = await btn.count();
    if (n !== 1) { out.bad.push(`${scheme} ${key}: ${n} Retry buttons`); continue; }
    await btn.focus(); await page.keyboard.press('Enter');
    const during = await act(); await page.waitForTimeout(900); const after = await act();
    const want = key === 'projects' ? 'nav[projects]' : { floor: 'h-floor', needs: 'h-need', messages: 'h-msg', runs: 'h-runs', competence: 'h-comp' }[key];
    for (const [w, s] of [['during', during], ['after', after]]) {
      const ok = s.id === want && s.fv && s.os === 'solid' && parseFloat(s.ow) >= 2;
      out.retry.push(`${scheme} ${key} ${w}: ${s.id} fv=${s.fv} ${s.os} ${s.ow} ${s.oc} off=${s.off} inView=${s.inView}${ok ? '' : '  <-- BAD'}`);
      if (!ok) out.bad.push(`retry ${scheme} ${key} ${w}`);
    }
  }

  // 2. Links into the Floor in every Floor state
  for (const st of ['full', 'loading', 'empty', 'error']) {
    await page.goto(`${U}?scheme=dark&state=${st}&target=floor`); await page.waitForTimeout(150);
    for (const sel of ['a.go', 'a.cell[href="#p-ao"]', 'a.cell[href="#p-more"]']) {
      await page.evaluate(() => { window.scrollTo(0, 0); });
      const y0 = await page.evaluate(() => scrollY);
      await page.focus(sel); await page.keyboard.press('Enter'); await page.waitForTimeout(250);
      const r = await page.evaluate(() => { const e = document.activeElement; return { y: scrollY, id: e.id || e.tagName, openAo: document.getElementById('p-ao').open, openMore: document.getElementById('p-more').open,
        floorVisible: !!document.querySelector('#p-ao') && document.querySelector('#p-ao').offsetParent !== null }; });
      out.link.push(`floor=${st} ${sel}: focus=${r.id} scroll ${y0}->${r.y} ao.open=${r.openAo} more.open=${r.openMore} roomVisible=${r.floorVisible}`);
      const moved = r.y !== y0 || r.id === 'h-floor' || (sel.includes('a.cell') || sel === 'a.go') && st === 'full';
      if (!moved) out.bad.push(`link ${sel} floor=${st} did nothing`);
    }
  }

  // 3. Top line wording per state
  for (const q of ['', '?state=error&target=floor', '?state=error', '?state=loading&target=floor', '?connection=disconnected', '?connection=disconnected&state=error&target=floor', '?connection=timeout', '?connection=no-token', '?connection=wrong-token']) {
    await page.goto(U + q); await page.waitForTimeout(150);
    out.top[q || 'live-full'] = await page.evaluate(() => ({ line: document.getElementById('conn-line').textContent, banner: document.getElementById('banner').hidden ? '(hidden)' : document.getElementById('banner').textContent }));
  }
  // timeout: Retry every region one by one
  await page.goto(U + '?connection=timeout'); await page.waitForTimeout(150);
  const seq = [];
  for (let i = 0; i < 6; i++) {
    await page.getByRole('button', { name: /^Retry / }).first().click(); await page.waitForTimeout(850);
    seq.push(await page.evaluate(() => ({ line: document.getElementById('conn-line').textContent, banner: !document.getElementById('banner').hidden, retries: document.querySelectorAll('button.btn[aria-label^=Retry]').length })));
  }
  out.top.timeoutSequence = seq;

  // 4. Filters
  await page.goto(U + '?scheme=light'); await page.waitForTimeout(150);
  const snap = () => page.evaluate(() => ({ dead: document.getElementById('t-dead').getAttribute('aria-pressed'), old: document.getElementById('t-old').getAttribute('aria-pressed'),
    note: document.getElementById('filter-note').textContent, deadNotes: [...document.querySelectorAll('[data-dead-note]')].map(n => n.textContent), unplaced: document.getElementById('dead-unplaced').textContent,
    archive: [...document.querySelectorAll('[data-dead]')].map(n => !n.hidden), old_hidden: document.getElementById('old-messages').hidden, oldc: document.getElementById('old-count').textContent, url: location.search,
    ddis: document.getElementById('t-dead').disabled, odis: document.getElementById('t-old').disabled, labels: [document.getElementById('t-dead').textContent.trim(), document.getElementById('t-old').textContent.trim()] }));
  out.filters.off = await snap();
  await page.click('#t-dead'); await page.click('#t-old'); out.filters.on = await snap();
  await page.click('#t-dead'); out.filters.deadOff = await snap();
  await page.goto(U + '?dead=1&old=1&state=error&target=floor'); await page.waitForTimeout(150); out.filters.errFloorWithParams = await snap();
  await page.goto(U + '?dead=1&old=1&state=empty'); await page.waitForTimeout(150); out.filters.emptyAll = await snap();

  // 5. Scheme, slice, message rows
  await page.goto(U); await page.waitForTimeout(150);
  await page.locator('.seg label', { hasText: 'Dark' }).click(); out.misc.dark = await page.evaluate(() => ({ t: document.documentElement.dataset.theme, ls: localStorage.getItem('anjir-r31-scheme'), url: location.search }));
  await page.locator('.seg label', { hasText: 'System' }).click(); out.misc.system = await page.evaluate(() => ({ t: document.documentElement.dataset.theme || null, ls: localStorage.getItem('anjir-r31-scheme'), url: location.search }));
  await page.fill('#slice', 'zz'); out.misc.zz = await page.evaluate(() => ({ empty: !document.getElementById('slice-empty').hidden, echo: document.getElementById('slice-echo').textContent, url: location.search, clearDisabled: document.getElementById('slice-clear').disabled, table: !document.getElementById('runs-table').hidden }));
  await page.click('#slice-clear'); out.misc.clear = await page.evaluate(() => ({ rows: [...document.querySelectorAll('#runs-table tbody tr')].filter(r => !r.hidden).length, focus: document.activeElement.id, disabled: document.getElementById('slice-clear').disabled, url: location.search }));
  await page.fill('#slice', 'r3'); out.misc.r3 = await page.evaluate(() => [...document.querySelectorAll('#runs-table tbody tr')].filter(r => !r.hidden).length);
  const rows = page.locator('button.msg'); out.misc.msgButtons = await rows.count();
  const hs = [];
  for (let i = 0; i < await rows.count(); i++) {
    const b = rows.nth(i); const h0 = (await b.boundingBox()).height; await b.focus(); await page.keyboard.press('Enter');
    const h1 = (await b.boundingBox()).height; const e1 = await b.getAttribute('aria-expanded'); await page.keyboard.press('Space');
    hs.push(`row${i}: ${Math.round(h0)} -> ${Math.round(h1)} (${e1}) -> ${await b.getAttribute('aria-expanded')}`);
  }
  out.misc.msgRows = hs;
  // strip cells open rooms and the room-open state
  await page.goto(U); await page.waitForTimeout(150);
  await page.click('a.cell[href="#p-more"]'); out.misc.moreOpen = await page.evaluate(() => document.getElementById('p-more').open);
  // study control
  await page.click('.study > summary');
  await page.selectOption('#st-state', 'error'); await page.selectOption('#st-target', 'floor');
  out.misc.study = await page.evaluate(() => ({ url: location.search, errs: document.querySelectorAll('.state--error').length, line: document.getElementById('conn-line').textContent }));
  out.console = msgs;
  return out;
}
