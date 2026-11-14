// Round-2 audit, script 5: click-through of every control (R-35), round-1 reproductions, System scheme,
// the dark-scheme focus on the Needs you head, labelled names. Independent of the designer's click-through.js.
async (page) => {
  const U = 'http://127.0.0.1:8793/r3-1-final.html';
  const EV = '/Users/user/work/r31-final-audit-2/docs/design/r3-1-final-audit-evidence/';
  const o = {};
  const go = async (q, w = 1280, h = 900) => { await page.setViewportSize({ width: w, height: h }); await page.goto(U + q); await page.waitForTimeout(900); };
  const q = () => page.evaluate(() => location.search + location.hash);
  const ann = () => page.$eval('#announce', e => e.textContent);
  const txt = s => page.$eval(s, e => e.textContent.trim().replace(/\s+/g, ' '));

  // scheme
  await go('');
  await page.click('.seg label:nth-of-type(3)'); o.dark = [await page.evaluate(() => document.documentElement.dataset.theme + ' ls=' + localStorage.getItem('anjir-r31-scheme')), await q()];
  await page.reload(); await page.waitForTimeout(600); o.darkAfterReload = await page.evaluate(() => document.documentElement.dataset.theme);
  await page.click('.seg label:nth-of-type(1)'); o.system = [await page.evaluate(() => String(document.documentElement.dataset.theme) + ' ls=' + localStorage.getItem('anjir-r31-scheme')), await q()];
  await page.emulateMedia({ colorScheme: 'dark' }); await page.waitForTimeout(300);
  o.systemFollowsOsDark = await page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  await page.emulateMedia({ colorScheme: 'light' });
  await page.hover('.seg label:nth-of-type(2)'); await page.waitForTimeout(300);
  o.segUncheckedHover = await page.$eval('.seg label:nth-of-type(2)', e => getComputedStyle(e).textDecorationLine + ' ' + getComputedStyle(e).backgroundColor);

  // filters
  await go('?scheme=light');
  await page.click('#t-dead');
  o.deadOn = [await txt('#t-dead'), await page.$eval('#t-dead', e => e.getAttribute('aria-pressed')), await txt('#p-anjir .dead-note'), await txt('#dead-unplaced'), await txt('#filter-note'), await q(), await ann()];
  o.deadArchiveShown = await page.$$eval('[data-dead]', n => n.filter(e => !e.hidden).length);
  await page.click('#t-dead'); o.deadOff = [await page.$eval('#t-dead', e => e.getAttribute('aria-pressed')), await q()];
  await page.click('#t-old'); o.oldOn = [await txt('#old-count'), await page.$eval('#old-messages', e => !e.hidden), await q()];
  await page.screenshot({ path: EV + '1280-filters-light.png', fullPage: true });

  // message rows, keyboard
  await page.focus('.msg'); await page.keyboard.press('Enter');
  o.msgEnter = await page.$eval('.msg', e => e.getAttribute('aria-expanded') + ' h=' + Math.round(e.getBoundingClientRect().height));
  await page.keyboard.press(' ');
  o.msgSpace = await page.$eval('.msg', e => e.getAttribute('aria-expanded') + ' h=' + Math.round(e.getBoundingClientRect().height));

  // strip cell, room summary, floor link
  await go('?scheme=light');
  await page.click('a.cell[href="#p-more"]'); await page.waitForTimeout(300);
  o.cellMore = [await page.$eval('#p-more', e => e.open), await q()];
  await page.click('#p-ui5 > summary'); o.summaryToggle = await page.$eval('#p-ui5', e => e.open);
  await page.click('a.btn.go'); await page.waitForTimeout(300); o.floorLink = [await q(), await page.$eval('#p-ao', e => Math.round(e.getBoundingClientRect().top))];

  // slice
  await page.fill('#slice', 'zz'); o.sliceZz = [await page.$eval('#runs-table', e => e.hidden), await txt('#slice-empty .what'), await q()];
  await page.click('#slice-clear'); o.sliceClear = [await page.$$eval('#runs-table tbody tr', r => r.filter(x => !x.hidden).length), await page.evaluate(() => document.activeElement.id), await q()];

  // study controls: every state for every region, and connections
  o.states = {};
  for (const st of ['loading', 'empty', 'error']) {
    await go('?scheme=light&state=' + st);
    o.states[st] = await page.$$eval('[data-region]', rs => rs.map(r => r.dataset.region + ': ' + (r.getAttribute('aria-busy') === 'true' ? '[busy] ' : '') + ([...r.querySelectorAll(':scope > .state[data-box]')].map(b => b.textContent.trim().replace(/\s+/g, ' ')).join('') || 'FULL').slice(0, 90)));
    o.states[st + '_filters'] = [await txt('#t-dead'), await page.$eval('#t-dead', e => e.disabled), await txt('#filter-note')];
  }
  await go('?scheme=light&state=empty');
  o.needsEmpty = await page.$eval('[data-region="needs"]', r => r.dataset.waiting + ' reading color ' + getComputedStyle(r.querySelector('.reading')).color);
  for (const c of ['disconnected', 'no-token', 'wrong-token', 'timeout']) {
    await go('?scheme=light');
    await page.evaluate(() => { document.querySelector('.study').open = true; });
    await page.selectOption('#st-conn', c); await page.waitForTimeout(200);
    o['conn_' + c] = [await txt('#conn-line'), await page.$eval('#banner', b => b.hidden ? 'banner hidden' : b.textContent), await ann(), await page.$$eval('.state button', b => b.length + ' retry buttons'), await page.$eval('#banner', b => b.getAttribute('role') + ' live=' + b.getAttribute('aria-live')), await q()];
  }
  await page.screenshot({ path: EV + '1280-timeout-light.png', fullPage: true });
  // timeout: one Retry, then all
  await page.click('[data-region="projects"] .state button'); await page.waitForTimeout(1000);
  o.timeoutOneRetry = [await txt('#conn-line'), await page.$eval('#banner', b => b.hidden), await page.$$eval('.state--error', b => b.length + ' errors'), await txt('[data-region="floor"] .state .why')];
  for (const k of ['floor', 'needs', 'messages', 'runs', 'competence']) { await page.click(`[data-region="${k}"] .state button`); await page.waitForTimeout(1000); }
  o.timeoutAllRetried = [await txt('#conn-line'), await page.$eval('#banner', b => b.hidden), await page.$$eval('.state--error', b => b.length), await page.$eval('#t-dead', e => e.disabled), await q()];

  // error on one region with a live connection: what the top line says
  await go('?scheme=light&state=error&target=floor');
  o.floorErrorLive = [await txt('#conn-line'), await txt('[data-region="floor"] .state .why'), await txt('[data-region="projects"] .strip .cell .name')];

  // dark: focus on Needs you head after keyboard Retry
  await go('?scheme=dark&state=error&target=needs');
  await page.focus('[data-region="needs"] .state button'); await page.keyboard.press('Enter'); await page.waitForTimeout(1000);
  o.darkNeedsHeadFocus = await page.evaluate(() => { const e = document.activeElement, c = getComputedStyle(e); return e.id + ' ' + c.outlineStyle + ' ' + c.outlineWidth + ' ' + c.outlineColor; });
  await page.screenshot({ path: EV + 'retry-needs-after-focus-dark.png' });

  // labelled names
  await go('?scheme=light');
  o.names = await page.evaluate(() => ({
    deskSeat: [...document.querySelectorAll('.desk')].map(d => d.textContent.trim().replace(/\s+/g, ' ')).slice(0, 2),
    deskSeatWeight: getComputedStyle(document.querySelector('.desk .seat')).fontWeight,
    runCell: document.querySelector('#runs-table tbody tr td[data-label="Seat, actor, model"]').textContent.trim().replace(/\s+/g, ' '),
    refused: document.querySelector('#runs-table tr.refused').textContent.trim().replace(/\s+/g, ' '),
    needs: document.querySelector('.need .asked').innerHTML,
    unanswered: [...document.querySelectorAll('.trail .who')].map(w => w.innerHTML),
  }));
  await go('?scheme=light', 360, 800);
  await page.locator('#runs-table').screenshot({ path: EV + 'labels-runs-360-light.png' });
  await page.locator('.wait').screenshot({ path: EV + 'names-rail-360-light.png' });

  // no-JS
  return o;
}
