# Task 6 PM gate (2026-11-05, Mac, author build)

Developer run r-66bf8c77c4be (09:16-09:40 WIB, kenari/deepseek-v4-1-flash, report `OK`).

| Check | Result |
|---|---|
| `ui/package.json`, `ui/pnpm-lock.yaml` | unchanged against HEAD |
| `python3 -m unittest discover -s tests -t tests -p test_ui.py` | Ran 90, OK |
| T `pnpm --dir ui test` | 66 pass, 0 fail |
| B `pnpm --dir ui build` x2 | exit 0; full static directory sha256 identical to the developer's tree both times (`t6-static-sha256.txt`, 9 files) |
| G `python3 scripts/ui_checks.py --root .` | `ok` |
| Full suite `TMPDIR=... python3 -m unittest discover -s tests -t tests` | Ran 2199 in 991 s, OK |
| Containment | one npm debug log outside the writable root from `npx tsc --noEmit`, no fetch (`t6-containment.md`) |

PM disposition of ambiguity note 1 (plan finding 9): accepted. The finding's own words are "without touching the
attempt count"; `Scheduler.done(panel, true)` resets the attempt count, so the developer's `release(panel)` is the
reading that keeps that sentence, and the plan's "always release slot and schedule latest dirty read". The code
reviewer judges it again.

## Fix 1 gate (r-fd4299355d6d, 10:10-16:55 WIB)

The run stood still 10:21-16:45: its mutation driver ran `pnpm --dir ui test` with no time limit and one `node --test` hung; the pm killed that `node --test` (pid 42736) at 16:46, the driver restored `ui/src/api.ts` from saved bytes, and the run finished (§2.22 #199).

| Check | Result |
|---|---|
| package files | unchanged |
| `-p test_ui.py` | Ran 95, OK |
| T | 70 pass, 0 fail |
| B x2 | identical full static set (9 files) |
| G | `ok` |
| Containment | clean: new npm debug logs since 10:10 all come from UI5/ABAP sessions (their `.npmrc` paths), none from this run |
| Full suite | fresh clone of `4d187e0` (`/private/tmp/pm-t6f/clone`, 16:58-17:13 WIB): `Ran 2204 tests in 973.049s`, `OK`, exit 0 |

## Fix 2 gate (r-c4b89e985b99 + continuations r-024518a2ce3c, r-b3cc6392686a, r-3dd31a8fb96d; 17:23-18:54 WIB)

The first run ended on kenari `400 upstream_rejected` after 59.1 min; it was resumed once with `pi -c` after the 5-minute wait (rule of 2026-10-15). Two continuations ended their turn early with `stopReason: stop` on a narration line ("Now the definitive full pass:", "Let me extract the per-row detail for the records:"); each was resumed with `-c` and a brief naming the next tool call (`t6-fix-2c/2e/2f-continuation-brief.md`). The last one reported `OK`.

| Check | Result |
|---|---|
| package files, `ui/src`, `anjirlib/` | unchanged (`git diff --quiet`) |
| `-p test_ui.py` | Ran 95, OK |
| T | 84 pass, 0 fail |
| B x2 | identical full static set (9 files), `git status --short anjirlib/ui/static` empty |
| G | `ok` |
| Mutations | 55 rows (O2, O4, O7, O8 and wiring rows W1-W51), all killed (`t6-mutations.md` "Fix 2", `t6-wiring-table.md`) |
| Containment | clean: new npm debug logs since 17:23 come from UI5/ABAP sessions (their `.npmrc` paths); other new files outside the root (UI5 ship files, `~/.claude-b`, opencode db) are named in none of the four run logs |
| Full suite, fresh clone `/private/tmp/pm-t6f2/clone` at `63c7852` | `Ran 2204 tests in 929.074s`, `OK` |

## Fix 3 gate (r-cab80b7fbce4, 19:35-20:21 WIB; design review 2 option B)

One kenari DeepSeek run, exit 0, final line `OK`, no resume needed.

| Check | Result |
|---|---|
| package files, `ui/src`, `anjirlib/` | unchanged (`git diff --quiet HEAD`) |
| `-p test_ui.py` | Ran 95, OK |
| T | 90 pass, 0 fail (84 + 6 new cases; new files `ui/test/halt-wiring.test.ts`, `ui/test/halt-health.test.ts`) |
| B x2 | exit 0, static set sha `5f658189…` identical, `git status --short anjirlib/ui/static` empty |
| G | `ok` |
| Developer mutations | 37 code-line rows (`t6-wiring-table.md` "Halt/token/abort lines"): 33 killed, 4 equivalent (X5, X7, `api.ts:326`, `api.ts:333`) |
| PM mutations (review 3's own mutants) | X1, X2, X3, X4, X6, X8 killed, files restored by sha (`t6-fix-3-pm-mutate.py`, `.log`) |
| Containment | clean: the three npm debug logs since 19:35 load `/Users/user/VSCode/UI5/.../.npmrc` (UI5 session); the run log shows no `npx`/`npm`/install/git write |
| Full suite | not rerun: no Python change (light-gate decision 2026-11-05); Task 13 runs it |
