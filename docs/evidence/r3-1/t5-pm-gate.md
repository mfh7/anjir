# Task 5 PM gate (2026-11-05, Mac, author build)

Developer runs: r-982e596517c0 (orphaned by the ~05:40 WIB host crash, no exit recorded; tree checked clean of
mutations afterwards) and r-d7f28a41ac2e (t5-finish, 06:42-08:03 WIB, exit 0, verdict ok, 81.4 min).

| Check | Result |
|---|---|
| `python3 -m unittest discover -s tests -t tests -p test_ui.py` | Ran 90, OK |
| T `pnpm --dir ui test` | 41 pass, 0 fail |
| B `pnpm --dir ui build` x3 (before and after frozen install) | exit 0; full static directory sha256 identical to the tree each time (`t5-static-sha256.txt`, 9 files) |
| G `python3 scripts/ui_checks.py --root .` | `ok` |
| Frozen-lockfile install (user ran via `!`): `pnpm --dir ui install --frozen-lockfile --offline` | `Already up to date`; lock and package.json unchanged |
| Full suite `TMPDIR=... python3 -m unittest discover -s tests -t tests` | Ran 2199 in 998 s, OK |
| Containment | clean (`t5-containment.md`) |

Versions: pnpm 11.20.0, node v22.23.4, vite 8.3.5.
`ui/pnpm-lock.yaml` sha256 `bf249d14e813343ef27e2bdbee60d13511ce14e79557836fc52e8d1d159afc7f`;
`ui/package.json` sha256 `17cc7f28a10be4f21f6964e2c985fee59d2ffe7662702fa96b56942c954a3d03`.
The full suite also covers the review-minor commit `9c56f2c` (its full run was due at this gate).
