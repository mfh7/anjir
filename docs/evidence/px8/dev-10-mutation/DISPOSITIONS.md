# PX8 Task 10 mutation dispositions (M21, class (b))

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 10, step 4 (`M21`). Every changed module of this task
— `anjirlib/core/seat_runner.py`, `anjirlib/core/seat_recorder.py`, `anjirlib/cli/main.py`, `tests/support.py` and
the five migrated socket-fixture test modules — is class **(b)** by the plan's own table
(`docs/plans/2026-10-18-anjir-px8.md:342-343,349,352-353`: socket/spawn/daemon boundary, CLI boundary, and
"real sockets/child fixture cleanup"). No class-(a) module changes in Task 10, so there is **no mutmut run** for
this task; the manual table is the whole mutation evidence. Task 1–9's mutmut evidence for the class-(a) modules
this task reads (`db.py`, `seat_runs.py`, `seat_sandbox.py`'s expansion) is unchanged and still stands.

## Procedure and artifacts

Driver `mutate.py`, edit set `edits.json`, raw per-edit runs `runs/` (`*.saved` original bytes, `*.mut.err` the
focused failing run, `*.rerun.err` the identical passing run after restore, `SUMMARY-manual.jsonl`). Each edit:
save bytes → assert every anchor occurs exactly once → apply **one** edit → run the named focused `U` command
under a `perl -e 'alarm …'` wall-clock bound → restore by file write (never `git checkout`) → verify SHA-256 byte
equality → rerun the identical command. Every run inherits the brief's `TMPDIR`, so every fixture endpoint,
ledger, home and child stays below it.

Runs (one command each, all under `.devrun/px8/dev/`): `M21-batch1` (first pass, 6), `M21-area-mode` (re-edit),
`M21-batch2` (first pass, 6), `M21-resume` (re-edits), `M21-batch3` (first pass, 10), `M21-bind-unchecked`
(re-edit), then the **final** full pass on the final bytes in three commands: `20261020T181957Z-M21-final-a`,
`20261020T183206Z-M21-final-b`, `20261020T184429Z-M21-final-c` — **22 edits, 22 kills, 0 survivors, 0 timeouts,
0 `failed-no-named-assertion`, every `restore_equal=True`, every `rerun_rc=0`.**

## Table

| id | target | mutated property | focused command | killed by |
| --- | --- | --- | --- | --- |
| `M21-omit-socket-budget` | `tests/support.py` | the 103-byte `sun_path` check in `fixture_socket` | `U test_seat_runner.py` | `SuiteTmpdirTest.test_suite_tmpdir` over-budget subtest (the `assertRaises(AssertionError)` for a 120-byte path and for `_PiInjector` on it) |
| `M21-unsafe-prefix` | `anjirlib/core/seat_runner.py` | `allocate_area` goes through `seat_sandbox.area_path` (the prefix validator) | `U test_seat_runner.py` | `test_area_lifecycle` unsafe-prefix matrix (13 named assertion lines, one per bad prefix) |
| `M21-mkdir-collision` | `anjirlib/core/seat_runner.py` | exclusive `os.mkdir` (no `exist_ok`) | `U test_seat_runner.py` | `test_area_lifecycle` collision subtest (`"exists"` refusal, marker kept, second run id still created) |
| `M21-ancestor-owner` | `anjirlib/core/seat_runner.py` | foreign-owned ancestor refusal | `U test_seat_runner.py` | `test_area_lifecycle` patched `_owner_uid` subtest (`"owned by uid"`) |
| `M21-ancestor-symlink` | `anjirlib/core/seat_runner.py` | symlinked ancestor refusal | `U test_seat_runner.py` | `test_area_lifecycle` symlink subtest (`"symlink"`) |
| `M21-area-mode` | `anjirlib/core/seat_runner.py` | mode 0700 on both the `mkdir` mode and the trailing `chmod` (one edit, two sites) | `U test_seat_runner.py` | `test_area_lifecycle` mode assertions on the area and its prefix directory |
| `M21-suite-tmpdir-inside-git` | `tests/test_seat_runner.py` | TMPDIR outside every git tree | `U test_seat_runner.py` | `test_suite_tmpdir` outside-git subtest |
| `M21-resume-uses-own-area` | `anjirlib/core/seat_runner.py` | A→B→C at A's stored directory (not B's own area) | `U test_seat_runner.py` | `test_pi_continuation` A→B→C subtest (`B follows A's stored directory`, C at A) |
| `M21-resume-accept-empty` | `anjirlib/core/seat_runner.py` | empty/relative stored directory refusal | `U test_seat_runner.py` | `test_pi_continuation` empty-directory refusal subtest |
| `M21-resume-accept-foreign` | `anjirlib/core/seat_runner.py` | ended same-project/slice/seat Pi row required | `U test_seat_runner.py` | `test_pi_continuation` foreign-project / foreign-seat / active / non-Pi refusal subtests |
| `M21-resume-accept-moved` | `anjirlib/core/seat_runner.py` | a moved (Trash) directory refuses | `U test_seat_runner.py` | `test_pi_continuation` moved-directory refusal subtest (`"is gone"`) |
| `M21-resume-accept-no-jsonl` | `anjirlib/core/seat_runner.py` | at least one regular `*.jsonl` required | `U test_seat_runner.py` | `test_pi_continuation` no-jsonl refusal subtest |
| `M21-pi-cleanup-deletes-area` | `tests/support.py` | Pi cleanup removes only the owned child | `U test_seat_runner.py` | `test_suite_tmpdir` retained-area subtest |
| `M21-extra-random-parent` | `tests/support.py` | inside a seat the run area itself is the root | `U test_seat_runner.py` | `test_suite_tmpdir` retained-area subtest (`no extra random parent inside the area`) |
| `M21-pi-adapter-hardcoded-tmp` | `tests/test_pi_adapter.py` | `PiBase` root not under `/tmp` | `U test_seat_runner.py` | `test_suite_tmpdir` source subtest |
| `M21-pi-send-hardcoded-tmp` | `tests/test_send.py` | `TestPiSend` root not under `/tmp` | `U test_seat_runner.py` | `test_suite_tmpdir` source subtest |
| `M21-pi-register-hardcoded-tmp` | `tests/test_pi_register.py` | `PiRegBase` root not under `/tmp` | `U test_seat_runner.py` | `test_suite_tmpdir` source subtest |
| `M21-adapters-hardcoded-tmp` | `tests/test_adapters.py` | adapters socket not under `/tmp` | `U test_seat_runner.py` | `test_suite_tmpdir` method-source subtest |
| `M21-verdicts-hardcoded-tmp` | `tests/test_verdicts.py` | verdicts socket not under `/tmp` | `U test_seat_runner.py` | `test_suite_tmpdir` method-source subtest |
| `M21-adapters-restores-skip` | `tests/test_adapters.py` | no incidental `PermissionError` bind skip | `U test_seat_runner.py` | `test_suite_tmpdir` method-source subtest |
| `M21-verdicts-restores-skip` | `tests/test_verdicts.py` | no incidental `PermissionError` bind skip | `U test_seat_runner.py` | `test_suite_tmpdir` method-source subtest |
| `M21-adapter-bind-unchecked` | `tests/test_pi_adapter.py` | the injector re-checks the byte budget at its own bind | `U test_seat_runner.py` | `test_suite_tmpdir` over-budget subtest (`_PiInjector(over)` raises, nothing bound) |

## Two rows that survived on the first pass and how they were killed

Neither was waived, and neither disposition was edited:

1. **`M21-area-mode`** first edited only the `mkdir(path, 0o700)` mode. It survived because `allocate_area` ends
   with an explicit `os.chmod(path, 0o700)`, which re-imposes the mode. The edit was widened to **both** sites in
   one mutation (they are one property: "the area is mode 0700"), and the row then failed the mode assertions.
2. **`M21-adapter-bind-unchecked`** (an extra row added after `M21-adapter-bind-unchecked` first survived: the
   `_PiInjector.__init__` bind without `fixture_socket`) survived because no carrier passed an over-budget path
   through the injector itself. I strengthened `test_suite_tmpdir` (it now calls `_PiInjector(over)` and asserts
   the refusal plus that nothing was bound) rather than accepting a survivor.

One first-pass row (`M21-resume-accept-moved`) was reported `failed-no-named-assertion`: the missing-directory
check let `FileNotFoundError` escape `handle_request` instead of producing a `refused` frame. That is a real
product bug, not a carrier weakness: `refused()` in `test_pi_continuation` now fails a named assertion if any
exception escapes, and the product `resolve_pi_session`/`handle_request` path was already correct (`os.path.isdir`
runs before `listdir`); the mutant's `os.path.isdir` removal is what the named assertion catches. The row is
killed by that assertion.

## Not mutation-covered here (by the plan's own assignment)

- Native backend precedence, real bwrap/strace behaviour, actual EROFS/EPERM and whole-tree completion remain
  Tasks 16/17 hands-on (`docs/plans/2026-10-18-anjir-px8.md` Review Focus 5, AC13's `pi-resume.md`).
- The full in-seat suite inventory (every remaining `$TMPDIR`-rooted fixture) is Tasks 16/17's S; this task
  migrates the five named sites and `test_suite_tmpdir` checks exactly those five (plan line 185).
- `tests/support.py` frozen inventories/scanners are byte-identical (`scripts/verify_frozen_items.py`).
