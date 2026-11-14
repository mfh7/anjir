// Click-through of r3-1-final.html, run with Playwright MCP browser_run_code_unsafe (filename = this file).
// Page served by `python3 -m http.server 8761 --bind 127.0.0.1 --directory docs/design`.
async (page) => {
  const U = 'http://127.0.0.1:8761/r3-1-final.html';
  const EV = '/Users/user/work/r31-merge/docs/design/r3-1-final-evidence/';
  const out = {};
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.goto(U + '?scheme=light');
  await page.waitForTimeout(600);

  // finding 1: cursor on scheme labels
  out.f1_cursor = await page.evaluate(() => [...document.querySelectorAll('.seg label')].map(l => l.textContent.trim() + ':' + getComputedStyle(l).cursor));

  // finding 4: hover cues on the selects and the slice input
  await page.evaluate(() => { document.querySelector('.study').open = true; });
  const hov = {};
  for (const sel of ['#st-state', '#st-target', '#st-conn', '#slice']) {
    const before = await page.$eval(sel, e => getComputedStyle(e).boxShadow);
    await page.hover(sel);
    await page.waitForTimeout(300);
    const after = await page.$eval(sel, e => getComputedStyle(e).boxShadow + ' | bg ' + getComputedStyle(e).backgroundColor);
    hov[sel] = { before, after };
  }
  out.f4_hover = hov;
  await page.mouse.move(0, 0);

  // finding 5: Tab path with document positions, 1280 and 360
  async function tabPath() {
    await page.evaluate(() => { document.activeElement && document.activeElement.blur(); window.scrollTo(0, 0); });
    await page.focus('body');
    const stops = [];
    for (let i = 0; i < 30; i++) {
      await page.keyboard.press('Tab');
      const s = await page.evaluate(() => {
        const e = document.activeElement; if (!e || e === document.body) return null;
        const r = e.getBoundingClientRect();
        const cs = getComputedStyle(e.matches('input[type=radio]') ? e.closest('label') : e);
        const name = (e.getAttribute('aria-label') || e.textContent || e.value || e.id || '').trim().replace(/\s+/g, ' ').slice(0, 28);
        return `${e.tagName.toLowerCase()} "${name}" @${Math.round(r.left + scrollX)},${Math.round(r.top + scrollY)} ring:${cs.outlineStyle} ${cs.outlineWidth}`;
      });
      if (!s) break; stops.push(s);
      if (s.startsWith('select') && s.includes('"LiveDisc')) break;
    }
    return stops;
  }
  out.f5_tab_1280 = await tabPath();
  await page.setViewportSize({ width: 360, height: 800 });
  await page.waitForTimeout(200);
  out.f5_tab_360 = await tabPath();
  await page.setViewportSize({ width: 1280, height: 900 });

  // finding 2: Retry Projects by keyboard
  await page.goto(U + '?scheme=light&state=error');
  await page.waitForTimeout(400);
  await page.focus('button[aria-label="Retry Projects"]');
  await page.keyboard.press('Enter');
  await page.waitForTimeout(100);
  const focusInfo = () => page.evaluate(() => { const e = document.activeElement, r = e.getBoundingClientRect(), cs = getComputedStyle(e); return { el: e.tagName + '[' + (e.dataset.region || e.id) + ']', w: Math.round(r.width), h: Math.round(r.height), outline: cs.outlineStyle + ' ' + cs.outlineWidth + ' ' + cs.outlineColor + ' offset ' + cs.outlineOffset, focusVisible: e.matches(':focus-visible'), busy: e.getAttribute('aria-busy'), announce: document.getElementById('announce').textContent }; });
  out.f2_loading = await focusInfo();
  await page.screenshot({ path: EV + 'retry-projects-loading-focus-light.png', clip: { x: 0, y: 0, width: 1280, height: 500 } });
  await page.waitForTimeout(900);
  out.f2_after = await focusInfo();
  await page.screenshot({ path: EV + 'retry-projects-after-light.png', clip: { x: 0, y: 0, width: 1280, height: 500 } });

  // finding 7: timeout, then one Retry, then the rest
  await page.goto(U + '?scheme=light&connection=timeout');
  await page.waitForTimeout(400);
  await page.click('button[aria-label="Retry Floor"]');
  await page.waitForTimeout(1000);
  const connInfo = () => page.evaluate(() => ({ conn: document.getElementById('st-conn').value, banner: document.getElementById('banner').hidden ? '(hidden)' : document.getElementById('banner').textContent, line: document.getElementById('conn-line').textContent, errors: document.querySelectorAll('.state--error:not([hidden])').length, firstWhy: (document.querySelector('.state--error:not([hidden]) .why') || {}).textContent || '', state: document.getElementById('st-state').value, url: location.search, deadDisabled: document.getElementById('t-dead').disabled, deadCount: document.querySelector('[data-count=dead]').textContent }));
  out.f7_one_retry = await connInfo();
  await page.screenshot({ path: EV + 'timeout-one-retry-light.png', clip: { x: 0, y: 0, width: 1280, height: 700 } });
  for (const n of ['Projects', 'Needs you', 'Unanswered', 'Recent seat runs', 'Competence']) {
    await page.click(`button[aria-label="Retry ${n}"]`);
    await page.waitForTimeout(150);
  }
  await page.waitForTimeout(1000);
  out.f7_all_retried = await connInfo();

  // findings 6c, 11: disconnected banner, live regions, announcement
  await page.goto(U + '?scheme=light');
  await page.waitForTimeout(400);
  await page.evaluate(() => { document.querySelector('.study').open = true; });
  await page.selectOption('#st-conn', 'disconnected');
  await page.waitForTimeout(200);
  out.f11_disconnected = await page.evaluate(() => ({ banner: document.getElementById('banner').textContent, role: document.getElementById('banner').getAttribute('role'), liveRegions: [...document.querySelectorAll('[aria-live],[role=alert],[role=status]')].map(e => e.id || e.tagName), announce: document.getElementById('announce').textContent, line: document.getElementById('conn-line').textContent }));
  await page.selectOption('#st-conn', 'live');
  await page.waitForTimeout(200);
  out.f11_back_live = await page.evaluate(() => document.getElementById('announce').textContent);

  // findings 6a, 6b: dead filter and the unplaced 6
  await page.click('#t-dead');
  out.f6_dead_on = await page.evaluate(() => ({ notes: [...document.querySelectorAll('[data-dead-note]')].map(n => n.textContent), unplaced: document.getElementById('dead-unplaced').textContent, archives: document.querySelectorAll('[data-dead]:not([hidden])').length, filterNote: document.getElementById('filter-note').textContent, label: document.getElementById('t-dead').textContent, pressed: document.getElementById('t-dead').getAttribute('aria-pressed'), sum: [...document.querySelectorAll('[data-dead-note]')].reduce((a, n) => a + +n.dataset.deadNote, 0) + 6, moreRoom: document.querySelector('#p-more').textContent.replace(/\s+/g, ' ').trim(), url: location.search }));
  await page.click('#t-dead');
  out.f6_dead_off = await page.evaluate(() => [document.getElementById('dead-unplaced').textContent, location.search]);
  out.f6_msg_when = await page.evaluate(() => [...document.querySelectorAll('.trail .when')].map(e => e.textContent));
  await page.click('#t-old');
  out.old_on = await page.evaluate(() => [document.getElementById('old-messages').hidden, document.getElementById('old-count').textContent, document.getElementById('filter-note').textContent]);
  await page.click('#t-old');

  // finding 13: message rows are buttons with aria-expanded
  const m = page.locator('.msg').nth(1);
  const h0 = await m.evaluate(e => Math.round(e.getBoundingClientRect().height));
  await m.focus(); await page.keyboard.press('Enter');
  const h1 = await m.evaluate(e => [e.getAttribute('aria-expanded'), Math.round(e.getBoundingClientRect().height), e.querySelector('[lang=id]') ? 'lang id' : 'no lang']);
  await page.keyboard.press('Space');
  const h2 = await m.evaluate(e => [e.getAttribute('aria-expanded'), Math.round(e.getBoundingClientRect().height)]);
  out.f13_msg = { closedHeight: h0, afterEnter: h1, afterSpace: h2, el: await m.evaluate(e => e.tagName + ' cursor ' + getComputedStyle(e).cursor) };

  // finding 8: caret, selection, mono in the footer, outline offsets inside the surface
  out.f8 = await page.evaluate(() => {
    const offs = {};
    document.querySelectorAll('.surface button, .surface a, .surface summary, .surface input, [data-region="projects"]').forEach(e => {
      if (e.offsetParent === null) return;
      e.focus({ focusVisible: true });
      const k = e.tagName.toLowerCase() + (e.classList[0] ? '.' + e.classList[0] : '');
      offs[k] = getComputedStyle(e).outlineOffset;
    });
    return { caret: getComputedStyle(document.body).caretColor, footMono: [...document.querySelectorAll('.foot *')].filter(e => getComputedStyle(e).fontFamily.includes('Mono')).map(e => e.textContent.slice(0, 20)), outlineOffsets: offs };
  });

  // finding 9: no Tailwind utility class left in the markup
  out.f9_utilities = await page.evaluate(() => [...document.querySelectorAll('[class]')].filter(e => /\b(flex|mt-\d|text-(xs|sm|lg)|font-medium|gap-\d|items-|justify-)\b/.test(e.className)).length);

  // strip link, floor in error
  await page.goto(U + '?scheme=light');
  await page.waitForTimeout(300);
  await page.click('a.cell[href="#p-more"]');
  out.strip_more = await page.evaluate(() => [document.getElementById('p-more').open, location.hash]);
  await page.goto(U + '?scheme=light&state=error&target=floor');
  await page.waitForTimeout(300);
  await page.click('a.cell[href="#p-ui5"]');
  out.strip_floor_error = await page.evaluate(() => [document.activeElement.id, location.hash]);

  // slice
  await page.goto(U + '?scheme=light');
  await page.waitForTimeout(300);
  await page.fill('#slice', 'zz');
  out.slice_zz = await page.evaluate(() => [document.getElementById('runs-table').hidden, document.getElementById('slice-empty').textContent.replace(/\s+/g, ' ').trim(), location.search]);
  await page.click('#slice-clear');
  out.slice_clear = await page.evaluate(() => [document.querySelectorAll('#runs-table tbody tr:not([hidden])').length, document.activeElement.id, location.search]);

  // scheme radios
  const sch = [];
  for (const v of ['dark', 'light', 'system']) {
    await page.click(`.seg label:has(input[value=${v}])`);
    sch.push(await page.evaluate(() => [document.documentElement.dataset.theme || '(none)', location.search, localStorage.getItem('anjir-r31-scheme')]));
  }
  out.scheme = sch;

  // every state on every region
  const st = {};
  for (const s of ['loading', 'empty', 'error']) {
    await page.goto(U + '?scheme=light&state=' + s);
    await page.waitForTimeout(300);
    st[s] = await page.evaluate(() => ({ boxes: [...document.querySelectorAll('[data-box]:not([hidden])')].map(b => b.textContent.replace(/\s+/g, ' ').trim().slice(0, 70)), busy: document.querySelectorAll('[aria-busy=true]').length, waiting: document.querySelector('[data-region=needs]').dataset.waiting, dead: document.querySelector('[data-count=dead]').textContent, deadDisabled: document.getElementById('t-dead').disabled }));
  }
  out.states = st;
  for (const c of ['no-token', 'wrong-token']) {
    await page.goto(U + '?scheme=light&connection=' + c);
    await page.waitForTimeout(300);
    out[c] = await page.evaluate(() => ({ banner: document.getElementById('banner').textContent, line: document.getElementById('conn-line').textContent, retry: document.querySelectorAll('[data-box] button').length, first: document.querySelector('[data-box] .what').textContent }));
  }
  return out;
}
