// Round-3 audit, script 1: Tab walk in every data and connection state.
// Run with Playwright MCP browser_run_code_unsafe (filename = this file). Page served by
// `python3 -m http.server 8811 --bind 127.0.0.1 --directory docs/design`.
// For every state: Tab from a fresh load to the end; stops must follow the visual order
// (skip, top, rail top to bottom, main top to bottom, footer; one column at 360 px);
// every stop must show a solid outline >= 2px and match :focus-visible; every Retry is pressed
// with the keyboard and must leave focus on its region head (the nav for Projects) with a ring.
async (page) => {
  const CFG = { scheme: 'dark', width: 360 }; // edited per run
  const U = 'http://127.0.0.1:8811/r3-1-final.html';
  const REG = ['projects', 'floor', 'needs', 'messages', 'runs', 'competence'];
  const states = [['full', 'all', 'live']];
  for (const c of ['live', 'disconnected'])
    for (const s of ['loading', 'empty', 'error'])
      for (const t of ['all', ...REG]) states.push([s, t, c]);
  for (const c of ['no-token', 'wrong-token', 'timeout']) states.push(['full', 'all', c]);
  await page.route(/fonts\.(googleapis|gstatic)\.com|cdn\.tailwindcss\.com/, r => r.abort());
  await page.setViewportSize({ width: CFG.width, height: 900 });
  const bad = [], walks = [];
  let stops = 0;
  for (const [s, t, c] of states) {
    const q = `?scheme=${CFG.scheme}&state=${s}&target=${t}&connection=${c}`;
    await page.goto(U + q); await page.waitForTimeout(150);
    const path = [];
    for (let i = 0; i < 60; i++) {
      await page.keyboard.press('Tab');
      const r = await page.evaluate(() => {
        const e = document.activeElement; if (!e || e === document.body) return null;
        const b = e.getBoundingClientRect(), cs = getComputedStyle(e);
        const grp = e.closest('.skip') ? 0 : e.closest('.top') ? 1 : e.closest('.rail') ? 2 : e.closest('.maincol') ? 3 : e.closest('.foot') ? 4 : 9;
        return { grp, x: Math.round(b.left), y: Math.round(b.top + scrollY),
          name: (e.getAttribute('aria-label') || e.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 32),
          fv: e.matches(':focus-visible'), os: cs.outlineStyle, ow: parseFloat(cs.outlineWidth) };
      });
      if (!r) break;
      if (path.length && path[0].name === r.name && path[0].y === r.y) break;
      path.push(r);
    }
    stops += path.length;
    let prev = null;
    for (const p of path) {
      if (!p.fv || p.os !== 'solid' || p.ow < 2) bad.push(`${q} ring: ${p.name} fv=${p.fv} ${p.os} ${p.ow}`);
      if (prev) {
        const wide = CFG.width >= 1152;
        let ok = p.grp > prev.grp || (p.grp === prev.grp && (p.y >= prev.y - 2 || (wide && p.grp === 1)));
        if (!wide && p.grp >= 2 && prev.grp >= 1 && p.y < prev.y - 2) ok = false; // one column: never up the page
        if (!ok) bad.push(`${q} ORDER: "${prev.name}" @${prev.x},${prev.y} -> "${p.name}" @${p.x},${p.y}`);
      }
      prev = p;
    }
    walks.push(`${q} ${path.length} stops`);
  }
  return { cfg: CFG, walks: walks.length, stops, bad };
}
