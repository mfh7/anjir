# DONE — PF Fix 3

Authority: `docs/evidence/pf/qa-1-astra.md` (head `a195381`) findings 1 and 2, accepted as Fix 3 in
`docs/evidence/pf/qa-1-pm-answers.md`; the pm answers govern where the two differ. Spec
`docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2 (§2.1 line 60: only LF or CRLF line endings are
removed) and plan `docs/plans/2026-10-18-anjir-pf.md` revision 1 still bind; nothing else changed.
Writable root: this copy (branch `pf`, base `aebe02b`, Fix 2's head). TMPDIR unchanged: `/private/tmp/pf-d3`.
No push, no other remote action, no install, no network, no live-session read.

## Commits (local branch `pf` only)

| sha | subject |
| --- | --- |
| `55b43d1` | `fix(pf): strip a brief CR only when a consumed LF followed it` |
| `02f2500` | `test(pf): build the adapter socket fixture under the run's temporary root` |

`55b43d1` carries the product change, both test files and finding 1's evidence (`docs/evidence/pf/fix-3/`,
files through `method-count.*`). `02f2500` carries `tests/test_adapters.py`, finding 2's evidence and the
final-check evidence. `git diff aebe02b.. -- anjirlib anjir.py scripts` names only
`anjirlib/core/preflight.py`.

## Baseline (before any change)

`env -u CLAUDE_CONFIG_DIR /Users/user/.anjir/venv/bin/python -B -m unittest discover -s tests < /dev/null`
→ exit 0, **`Ran 835 tests in 231.759s`**, **`OK`** (`docs/evidence/pf/fix-3/baseline.out:343,345`).

## Finding 1 (blocking, product + tests): a standalone CR at EOF satisfied the P1 exemption

**Tests (new cases are subTests; no new test method, suite count stays 835).**

| file | method | new subTest |
| --- | --- | --- |
| `tests/test_preflight.py:355` | `PreflightTest.test_p1_literal_brief_matrix` | `case='the exact sentence followed by a standalone CR at EOF refuses'` — `EXEMPT + "\r"`, expects `brief-token` line 1 |
| `tests/test_preflight.py:357` | same | `case='a standalone CR inside a non-final segment refuses'` — `EXEMPT + "\r" + "x" + "\n"`, expects `brief-token` line 1 |
| `tests/test_pf_recorder.py:986` | `PFRecorderWiredTest.test_pf_refusal_is_durable_no_spawn` | `case='a P1 brief ending in a standalone CR refuses durably with no spawn'` |

Passing controls kept: `exact exemption line` (LF), `exemption line without a trailing newline`,
`exemption line with CRLF`, and `one terminal CR of a CRLF ending is removed` (`a\r\r\n…`). Inventory
(`method-count.out`): `test_preflight.py` 4 → 4 methods, `test_pf_recorder.py` 6 → 6; subTest call sites
79 → 79 and 104 → 105.

**Red** (`red.out`, tests present, verifier at its pre-fix behaviour, file restored byte-for-byte afterwards):

- `red.out:9` — `AssertionError: Lists differ: [] != [('brief-token', 'P1: brief line 1 contains forbidden token TMPDIR')]` in subTest `case='the exact sentence followed by a standalone CR at EOF refuses'`; `red.out:19,21` `Ran 4 tests`, `FAILED (failures=1)`.
- `red.out:30` — recorder `AssertionError: 0 != 2 : anjir: seat-run: pf: P4 inactive; manual containment check required` in subTest `case='a P1 brief ending in a standalone CR refuses durably with no spawn'`; `red.out:34,36` `Ran 6 tests`, `FAILED (failures=1)`. Exit 0 plus a P4 notice is the wrongly accepted launch: the exempted brief spawned a child.
- `red.out:38-39` — `cmp: byte-equal`, sha256 `9f294a25…b2e8` before and after.

**Code change:** `anjirlib/core/preflight.py:157-162`, one condition in `lint_brief`:

```python
segments = text.split("\n")
for number, line in enumerate(segments, start=1):
    if number < len(segments) and line.endswith("\r"):
        line = line[:-1]
```

A terminal CR is stripped only from a segment that a consumed LF followed. A final segment keeps its CR as
line content, so the exact sentence no longer matches and the line carries `brief-token`.

**Green:** `green-preflight.out:11,13` `Ran 4 tests`, `OK`; `green-recorder.out:14,16` `Ran 6 tests`, `OK`;
`probe.out` direct probe — LF `[]`, no ending `[]`, CRLF `[]`, standalone CR at EOF `brief-token` line 1,
`EXEMPT + "\r" + "x" + "\n"` `brief-token` line 1, `EXEMPT + "\r\r\n"` `brief-token`, trailing space
`brief-token`; `precommit1-suite.out:343,345` full suite `Ran 835 tests`, `OK`.

**Mutation and restore** (`mutation.out`): the new `number < len(segments)` condition dropped, i.e. back to
`if line.endswith("\r"):`.

- Mutant: `mutation.out:12` the new preflight subTest fails `[] != [('brief-token', …)]` (`:22,24` `Ran 4
  tests`, `FAILED (failures=1)`); `mutation.out:34` the new recorder subTest fails `0 != 2` (`:38,40` `Ran 6
  tests`, `FAILED (failures=1)`).
- Restore: byte copy of a pre-edit backup inside the script and again in a `trap ... EXIT`;
  `mutation.out:43-44` `cmp: byte-equal`, sha256 `9f294a25d340a67fccd98c968fce49cf35e954ac938ff793329db2b04708b2e8`
  before and after, `c13dcb2975703fc8a0725e380739467e6495ed9864b4c53d357ba808a79f788d` mutated.
- Passing rerun: `mutation.out:47` `Ran 4 tests … OK`, `mutation.out:52` `Ran 6 tests … OK`.

## Finding 2 (minor, test only): the socket fixture bound under hard-coded `/tmp`

**Test:** `tests/test_adapters.py` `TestAdapters.test_claude_deliver_over_socket` (existing method, no new
method). **Change:** `tests/test_adapters.py:76-79` — the path is
`os.path.join(tempfile.gettempdir(), f"anjir-test-{os.getpid()}.sock")`; if
`len(os.fsencode(path)) > 100` the test calls `self.skipTest(f"AF_UNIX socket path is {size} bytes, over the
100-byte bound: {path}")`. There is no `/tmp` fallback; the existing `PermissionError` skip is unchanged and
still follows the length check. `import tempfile` added at the top of the module.

**Run proof** (short inherited `TMPDIR=/private/tmp/pf-d3`, not skipped): `socket-run.out` —
`... test_claude_deliver_over_socket ... ok`, `Ran 1 test in 0.010s`, `OK`; the fixture's ResourceWarning names
`laddr=/private/tmp/pf-d3/anjir-test-28661.sock`, inside the temporary root.

**Skip proof** (a 109-byte directory created under `$TMPDIR`, socket path 131 bytes): `socket-skip.out` —
`skipped 'AF_UNIX socket path is 131 bytes, over the 100-byte bound:
/private/tmp/pf-d3/longtmpdir…/anjir-test-28916.sock'`, `Ran 1 test in 0.008s`, `OK (skipped=1)`.

**No outside-root socket now:** `outside-check.out` — no `/tmp/anjir-test-*.sock` and no
`/private/tmp/anjir-test-*.sock`; both final suite runs' ResourceWarnings name a socket under
`/private/tmp/pf-d3/`.

## Final checks

| check | result | evidence |
| --- | --- | --- |
| full suite, `env -u CLAUDE_CONFIG_DIR` | `Ran 835 tests in 231.946s`, `OK` (exit 0); `test_claude_deliver_over_socket ... ok` at line 4, **not skipped** | `final-suite-unset.out:4,1291,1293` |
| full suite, `CLAUDE_CONFIG_DIR="$TMPDIR/empty-cfg"` | `Ran 835 tests in 229.097s`, `OK` (exit 0); `test_claude_deliver_over_socket ... ok` at line 4, **not skipped** | `final-suite-setcfg.out:4,1291,1293` |
| traceability | exit 0, `OK: 10 requirements, 20 criteria, 9 tasks` | `traceability.out` |
| `git diff --check aebe02b..` | exit 0, no output (0 bytes) | `final-diff-check.out` |
| `git diff aebe02b.. -- anjirlib anjir.py scripts` | only `anjirlib/core/preflight.py` (one hunk in `lint_brief`) | `product-diff.out` |
| working tree | only the untracked `BRIEF.md` and this `DONE.md` | `containment-scan.out` tail |

Both final suites ran on the working tree whose code equals HEAD's: `git status --porcelain -- anjirlib tests
anjir.py scripts` is empty (`code-same-as-runhead.out`), so the measured code is the committed code. The only
uncommitted paths are `BRIEF.md` and this `DONE.md`, which the pm moves.

Every command was bounded with `perl -e 'alarm shift; exec @ARGV' <seconds>` and given `< /dev/null>`, logged
under `.devrun/pf/dev/` with a UTC start stamp, the bound, the exact command and the exit code (`run.sh`).
Captured output is byte-verbatim except that trailing whitespace is stripped at capture time, because
unittest's verbose line ends with a space that `git diff --check` would otherwise flag.

## Writes outside the copy and TMPDIR

**None by this seat.** Check: `containment-scan.out` (a `find` for `/private/tmp` top-level entries newer than
2026-10-20 01:43 UTC, the `$TMPDIR` top-level listing, and `git status --short`), plus `outside-check.out`
showing no `/tmp/anjir-test-*.sock` and no `/private/tmp/anjir-test-*.sock`. Every file I created is under this
copy or `/private/tmp/pf-d3` (the long-TMPDIR directory, `empty-cfg`, and two preflight byte backups used by the
red/mutation scripts). The `/private/tmp` listing contains foreign hits that are not mine:
`/private/tmp/cc-socks`, `new_cot.txt`, `old_cot.txt`, `oldq.txt`, `px8-d8`, `px8-d8b`, `px8-g8`, and several
`zeb_def_ipc_*` entries — other seats/harnesses writing concurrently; the pm owns the attribution. I did not
read `~/work`, `~/.anjir` (only executed `/Users/user/.anjir/venv/bin/python`), `~/.pi`, `~/.claude`,
`~/.codex`, `~/.cache`, or any live anjir or Pi session.

## Mistakes in this run

1. **Dropped a neighbouring subTest header.** My first edit of the recorder test consumed the line
   `with self.subTest(case="one P2 fit failure refuses with its exact message"):`, folding the P2 body into my
   new case. The `method-count` inventory check caught the count dropping (104 instead of 105); I restored the
   header, confirmed the subTest list differs from `aebe02b` by exactly one added line, and re-ran red, green
   and mutation so the stored evidence matches the corrected file.
2. **First red capture leaked state.** My first version of the recorder subTest left an executed row behind
   when the launch was wrongly accepted, so the following P2 case also failed (`failures=2`) and the red was not
   isolated. I moved the brief restore and `self.reset()` into a `finally`; the stored `red.out` shows exactly
   one failure, in the new case.
3. **Commit boundary mixed, then split.** I first amended the finding-2 commit with finding-1 content by
   accident. I reset the branch to `aebe02b`, re-staged per finding, and committed twice; the final history is
   the two commits above with the intended file sets.
4. **`git diff --check` failed on my own evidence twice.** `method-count.cmd` and later
   `containment-scan.cmd`/`outside-check.cmd` embedded a multi-line `sh -c` script whose lines `run.sh` padded,
   leaving trailing whitespace. I replaced both inline scripts with committed `.sh` files invoked as
   `sh <file>`, re-captured, and re-ran the check clean.
5. **Evidence numbers churned.** I re-captured the two final suite runs several times while settling the commit
   split, and rewrote `README-final.md`/`DONE.md` to the last run's exact `Ran 835 … s` figures each time. The
   stored captures and the quoted figures agree; earlier runs remain uncommitted under `.devrun/pf/dev/`.

OK
