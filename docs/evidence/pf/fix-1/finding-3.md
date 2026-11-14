# Fix 1 — finding 3 (major): an unresolvable Claude child HOME must fail closed

Finding: `docs/evidence/pf/cr-2-sol.md` finding 3; accepted as written in `docs/evidence/pf/cr-2-pm-answers.md`
("resolve the child HOME before either account branch, fail closed, no reader, no spawn; correct
`tests/test_preflight.py:536-538`").

## Cause

`anjirlib/core/preflight.py::resolve_lane_account` returned account `a` for an unset or cleared
`CLAUDE_CONFIG_DIR` *before* looking at `HOME`. A missing, empty or relative HOME therefore selected account `a`
and could launch. R5 requires a resolvable child account context for account `a` too and says HOME/account
resolution failures refuse rather than selecting another account. The suite pinned the wrong behavior at
`tests/test_preflight.py:536-538` ("an unset config directory needs no HOME (account a)").

## Fix

`anjirlib/core/preflight.py:238-247` — new `_child_home(env)` resolves the child HOME and refuses with
`P2: cannot resolve Claude child HOME <unset|empty|value>` when HOME is missing, empty, relative or not a
directory. `resolve_lane_account` (`:249-286`) now calls it immediately after the empty-config-dir
normalization and **before** either account branch, so an invalid HOME refuses for unset, cleared and explicitly
default config-dir alike; the process HOME is never consulted. Account `a`/`b` selection is otherwise unchanged.

`tests/test_preflight.py:536-538` corrected: the contrary assertion ("an unset config directory needs no HOME")
now asserts refusal with the exact message, plus the positive case with a valid HOME.

## Tests added/corrected (red first)

- `tests/test_preflight.py::PreflightTest.test_p2_contract_parser`:
  - new subTest `an unresolvable child HOME fails closed before either account branch`: for config-dir
    unset / `""` / `<home>/.claude` × HOME unset / empty / relative / missing directory / regular file, asserts
    `(lane, account) == (None, None)`, code `account`, the exact `cannot resolve Claude child HOME …` message and
    no normalized account; plus "the process HOME is never a fallback".
  - corrected subTest `an unset config directory still needs a resolvable child HOME (account a)`.
  - new subTest `a non-Claude lane never resolves a Claude HOME` (other lanes still ignore HOME).
  - the lane-prefix fixtures now use a real HOME directory (Claude resolves it first).
- `tests/test_pf_recorder.py::PFRecorderWiredTest.test_p2_model_and_child_account_binding`:
  - new subTest `an invalid child HOME fails closed for unset, cleared and default config-dir`: nine wired
    launches (3 HOME values × 3 config-dir states) each exit 2 with the exact message, `reader_mock.call_count
    == 0`, null capacity fields, P2 `fail`, a refusal row and no harness capture (no spawn).
  - the existing `an unresolvable child HOME refuses …` subTest now expects the new message.

## Red

`f3-red-preflight.err` — `Ran 4 tests`, `FAILED (failures=17)`; decisive
`AssertionError: Tuples differ: ('claude', 'a') != (None, None)` for every invalid-HOME case and
`('claude', 'a', {}) != (None, None, {})` for the corrected contrary assertion.
`f3-red-recorder.err` — `Ran 6 tests`, `FAILED (failures=10)`; decisive
`AssertionError: 0 != 2 : anjir: seat-run: pf: P4 inactive; manual containment check required` (the launch
spawned on an invalid HOME) and the old message mismatch.

## Green

`f3-green-preflight.err` — `Ran 4 tests in 0.494s`, `OK`.
`f3-green-recorder.err` — `Ran 6 tests in 10.972s`, `OK`.

## Manual mutations of the new code

| id | subedit | mutant | restored |
| --- | --- | --- | --- |
| `F3-a` | move the HOME resolution after the `config is None` branch (the original defect) | `rc=1`, `FAILED`, `('claude', 'a') != (None, None)` for unset/empty/relative HOME (`F3-a-mutant.err`) | `cmp` byte-equal, rerun `Ran 4 tests`, `OK` (`F3-a-rerun.err`) |
| `F3-b` | accept any non-empty HOME (drop the absolute/directory checks) | `rc=1`, `FAILED`, `('claude', 'a') != (None, None)` for relative/missing/file HOME (`F3-b-mutant.err`) | `cmp` byte-equal, rerun `Ran 4 tests`, `OK` (`F3-b-rerun.err`) |

Full suite after the fix: `Ran 835 tests in 223.920s`, `OK` (`.devrun/pf/dev/f3-suite.*`).
