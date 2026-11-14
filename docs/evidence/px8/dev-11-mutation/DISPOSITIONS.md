# PX8 Task 11 mutation dispositions (M22, class (b))

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 11, step 4 (`M22`). Every changed module of this task
— `anjirlib/cli/main.py`, `anjirlib/core/handoffs.py`, `anjirlib/core/outbox.py`, and the three touched test
files — is class **(b)** by the plan's own table: `docs/plans/2026-10-18-anjir-px8.md:341` gives
`core/handoffs.py, core/outbox.py` the measured stats-step frozen-scanner failure (dry-run-3 §5/F5) with "Task 11
manual M22", and `:343` lists `cli/main.py` as the "CLI/hooks/spawn boundary; M19, M22–M24". Task 11 changes no
class-(a) module, so there is **no mutmut run** and the manual table is the whole mutation evidence. As the plan
requires, the frozen structural scanners (`tests/test_outbox.py:test_f9_whole_suite_patch_target_scan`,
`tests/test_handoffs.py:test_f10_patch_target_scan`, `tests/test_handover.py:test_f11_loop_and_cli_stub_patch_scan`)
were **not** edited, retargeted or exempted, and no scanner-exempt copy was attempted; the full suite runs them
unmodified and green.

## Procedure and artifacts

Driver `mutate.py`, edit set `edits.json` (17 independent single edits), raw per-edit runs `runs/`
(`*.saved` original bytes, `*.<test>.mut.err`/`.mut.out` the focused failing run per named command,
`*.<test>.rerun.err` the identical passing run after restore, `SUMMARY-manual.jsonl` the machine summary).
Each edit: save bytes → assert every anchor occurs exactly once → apply **one** edit → run each named focused
`U` command under a `perl -e 'alarm …'` wall-clock bound → restore by file write (never `git checkout`) → verify
SHA-256 byte equality → rerun the identical commands. Every run inherits the brief's `TMPDIR`, so every fixture
ledger, home and child stays below it.

Runs (one command each, all recorded under `.devrun/px8/dev/`): `M22-batch1-cli`, `M22-batch2-cli`,
`M22-cli-bootstrap-re`, `M22-batch3-handoffs`, `M22-handoffs-move-re`, `M22-batch4-outbox`,
`M22-outbox-conn-re`, `M22-batch5-outbox`, `M22-outbox-empty-re`, then the **final** full pass on the final
bytes in three commands: `20261021T024344Z-M22-final-a`, `20261021T024353Z-M22-final-b`,
`20261021T024459Z-M22-final-c` — **17 edits, 17 kills, 0 survivors, 0 timeouts,
0 `failed-no-named-assertion`, every `restore_equal=True`, every `rerun_rc=0`.** `shasum -a 256 -c` of the seven
changed files against the hashes taken before the final pass: all `OK` after the last restore.

## Table

| id | target | mutated property | focused commands | killed by |
| --- | --- | --- | --- | --- |
| `M22-cli-remove-codex-stop-arm` | `anjirlib/cli/main.py` | the CLI guard covers `codex-stop` | `U test_pm_launcher.py` | `test_hook_noop` subtest `CLI codex-stop` (poison access) |
| `M22-cli-remove-session-start-arm` | `anjirlib/cli/main.py` | the CLI guard covers `session-start` | `U test_pm_launcher.py` | `test_hook_noop` subtests `CLI session-start claude`/`codex` + the arbitrary-tag case |
| `M22-cli-remove-guard` | `anjirlib/cli/main.py` | both CLI hooks are suppressed by one early return | `U test_pm_launcher.py` | all four CLI subtests (`note_venv_was_broken` poison + stdin/`session_start_main`/`codex_stop` poisons) |
| `M22-cli-move-after-marker` | `anjirlib/cli/main.py` | the guard precedes `note_venv_was_broken` | `U test_pm_launcher.py` | `test_hook_noop` CLI subtests (`note_venv_was_broken` recorded) |
| `M22-cli-move-after-bootstrap-input` | `anjirlib/cli/main.py` | the `codex-stop` arm's guard precedes its bootstrap/`sys.stdin.read` | `U test_pm_launcher.py` | `test_hook_noop` `CLI codex-stop` (poison stdin / `db.connect`) |
| `M22-cli-empty-tag-suppresses` | `anjirlib/cli/main.py` | the guard keys on a **nonempty** tag | `U test_pm_launcher.py` | `test_hook_noop` `positive='CLI codex-stop with no/empty tag', tag=''` |
| `M22-handoffs-remove-return` | `anjirlib/core/handoffs.py` | the direct `session_start_main` caller is suppressed | `U test_pm_launcher.py`, `U test_handoffs.py` | `test_hook_noop` direct subtest; `test_session_start_controlled_attended_zero` seat-tag subtests |
| `M22-handoffs-move-after-deadline-input` | `anjirlib/core/handoffs.py` | the guard precedes `_deadline`/the stdin read | `U test_pm_launcher.py`, `U test_handoffs.py` | both carriers (`_deadline`/`stdin.read` recorded) |
| `M22-handoffs-move-after-state` | `anjirlib/core/handoffs.py` | the guard precedes `db.connect` | `U test_pm_launcher.py`, `U test_handoffs.py` | both carriers (`db.connect` recorded / `fake_db.connect.assert_not_called`) |
| `M22-handoffs-empty-tag-suppresses` | `anjirlib/core/handoffs.py` | the guard keys on a nonempty tag | `U test_pm_launcher.py`, `U test_handoffs.py` | `positive='direct session_start_main …', tag=''`; handoffs `seat_tag=''`/`None` |
| `M22-outbox-remove-return` | `anjirlib/core/outbox.py` | the direct `codex_stop` caller is suppressed | `U test_pm_launcher.py`, `U test_outbox.py` | `test_hook_noop` direct subtest; `test_outbox_in_turn_is_delivered_and_removed` seat-tag subtests |
| `M22-outbox-move-after-adapters-now` | `anjirlib/core/outbox.py` | the guard precedes the adapter/clock defaults | `U test_pm_launcher.py`, `U test_outbox.py` | both carriers (`adapters`/`now` poison / adapter double) |
| `M22-outbox-move-after-payload` | `anjirlib/core/outbox.py` | the guard precedes every payload read | `U test_pm_launcher.py`, `U test_outbox.py` | both carriers (`payload.get` poison / queued file survives) |
| `M22-outbox-move-after-connection` | `anjirlib/core/outbox.py` | the guard precedes the caller-connection access | `U test_pm_launcher.py`, `U test_outbox.py` | both carriers (`RecordingConn` records `session_by_native`; outbox `touched` list) |
| `M22-outbox-empty-tag-suppresses` | `anjirlib/core/outbox.py` | the guard keys on a nonempty tag | `U test_pm_launcher.py`, `U test_outbox.py` | `positive='direct codex_stop …', tag=''`; outbox `seat_tag=''`/`None` (outbox is drained) |
| `M22-outbox-touch-caller-conn` | `anjirlib/core/outbox.py` | a suppressed call never touches the caller-owned connection | `U test_pm_launcher.py`, `U test_outbox.py` | `RecordingConn`/`touched` (`in_transaction` read) |
| `M22-outbox-close-caller-conn` | `anjirlib/core/outbox.py` | a suppressed call never closes the caller-owned connection | `U test_pm_launcher.py`, `U test_outbox.py` | `RecordingConn`/`touched` (`close`) |

## Edits that survived a first pass and how they were killed

Neither was waived, and no disposition was softened; each was a **wrong mutation**, not a test gap, and the edit
was corrected and re-run:

1. **`M22-cli-move-after-bootstrap-input`** first moved the whole two-command guard behind `note_venv_was_broken`
   *and* left `session-start`'s own arm unguarded in a way that produced an `IndentationError`. An import/syntax
   failure is not a kill (it names no property), so it was recorded `failed-no-named-assertion` and re-edited to
   the property under test: the `codex-stop` arm's guard moved below its `sys.stdin.read`/`db.connect`. That edit
   is killed by the poison access in the `CLI codex-stop` subtest.
2. **`M22-handoffs-move-after-deadline-input`**, **`M22-handoffs-move-after-state`** and
   **`M22-outbox-move-after-connection`** first placed the guard at the end of a `try:` body without re-indenting
   the following block, again a `SyntaxError` (`failed-no-named-assertion`, not a kill). Each was re-edited to move
   the guard *inside* the enclosing `with`/after the accessed statement, preserving valid syntax; all three are
   then killed by the named poison/`touched` assertions.

## Two behaviours deliberately **not** mutated, with the reason

* The **CLI** guard's `return 0` is mutated indirectly (`M22-cli-remove-guard` and the two arm edits) rather than
  by changing `0` to another integer: the CLI hook contract is "exit 0", and `test_hook_noop` asserts the exact
  `(rc, out, err)` triple, so a non-zero return is already a named failure of the same subtests. Adding a separate
  edit for the literal would duplicate that property without a new acceptance behaviour.
* No edit mutates `tests/support.py`'s poison doubles: they are the **measurement instrument** for every row
  above, so a mutated instrument would report on itself. The plan's M22 row names only the CLI/handoffs/outbox
  product edits (plan:389), which is what the 17 edits cover.
