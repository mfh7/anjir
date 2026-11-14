# Fix 3, finding 1 (blocking): a standalone CR at EOF must not satisfy the P1 exemption

Authority: `docs/evidence/pf/qa-1-astra.md` finding 1, accepted as Fix 3 in
`docs/evidence/pf/qa-1-pm-answers.md`. Spec `docs/specs/2026-10-18-anjir-pf-design.md` revision 2.2 §2.1 R4
("LF or CRLF line endings removed, no whitespace trimming"). Base commit `aebe02b` (Fix 2's head).

## Defect

`lint_brief` split on LF and then unconditionally removed a terminal CR from **every** segment, including the
final segment, which has no following LF. `EXEMPT + "\r"` therefore normalized to the exact exemption and P1
returned `()`, so a launch was authorized and a child spawned.

## Change

`anjirlib/core/preflight.py:157-162` — one condition in `lint_brief`:

```python
segments = text.split("\n")
for number, line in enumerate(segments, start=1):
    if number < len(segments) and line.endswith("\r"):
        line = line[:-1]
```

A terminal CR is removed only from a segment that a consumed LF followed, i.e. a real CRLF ending. The final
segment keeps its CR as line content, so the exemption sentence no longer matches it and the line carries its
`brief-token` reason. No other behaviour changes: LF, CRLF, no-ending and the `\r\r\n` "one terminal CR" cases
are unchanged. The new non-final case (`EXEMPT + "\r" + "x" + "\n"`) pins that a CR which is not immediately
before the consumed LF is content: the segment ends with `x`, nothing is stripped, and the exemption does not
match.

## Tests (new cases are subTests; the suite count stays 835)

| file | method | new subTest |
| --- | --- | --- |
| `tests/test_preflight.py:355` | `PreflightTest.test_p1_literal_brief_matrix` | `case='the exact sentence followed by a standalone CR at EOF refuses'` |
| `tests/test_preflight.py:357` | same | `case='a standalone CR inside a non-final segment refuses'` |
| `tests/test_pf_recorder.py:986` | `PFRecorderWiredTest.test_pf_refusal_is_durable_no_spawn` | `case='a P1 brief ending in a standalone CR refuses durably with no spawn'` |

Passing controls stay in the matrix: `exact exemption line` (LF), `exemption line without a trailing newline`,
`exemption line with CRLF`, plus `one terminal CR of a CRLF ending is removed` (`a\r\r\n...`).

Method counts are unchanged (`method-count.out`): `test_preflight.py` 4 → 4, `test_pf_recorder.py` 6 → 6, and
the discovered suite is `Ran 835 tests` before and after.

## Red (tests first, verifier at its pre-fix behaviour)

`red.sh` reverts only the new condition, runs the two focused verifiers, and restores the file byte-for-byte
from a backup taken before the edit, in the script and again in a `trap ... EXIT`.

- `red.out:9` — `AssertionError: Lists differ: [] != [('brief-token', 'P1: brief line 1 contains forbidden token TMPDIR')]`, subTest `case='the exact sentence followed by a standalone CR at EOF refuses'`; `red.out:19,21` `Ran 4 tests`, `FAILED (failures=1)`.
- `red.out:30` — recorder `AssertionError: 0 != 2 : anjir: seat-run: pf: P4 inactive; manual containment check required`, subTest `case='a P1 brief ending in a standalone CR refuses durably with no spawn'`; `red.out:34,36` `Ran 6 tests`, `FAILED (failures=1)`. Exit 0 and a P4 notice is the real acceptance path: the wrongly exempted brief launched a child.
- `red.out:38-39` — `cmp: byte-equal`, sha256 `9f294a25…b2e8` before and after the revert.

The new recorder subTest cleans up in a `finally`, so a red isolates to that case instead of leaking an executed
row into the following P2 case. My first red capture did leak (two failures); the stored `red.out` is from the
cleaned-up version.

## Green

- `green-preflight.out:11,13` — `Ran 4 tests`, `OK`.
- `green-recorder.out:14,16` — `Ran 6 tests`, `OK`.
- `probe.out` — direct `lint_brief` probe: LF `[]`, no ending `[]`, CRLF `[]`, standalone CR at EOF
  `brief-token` line 1, `EXEMPT + "\r" + "x" + "\n"` `brief-token` line 1, `EXEMPT + "\r\r\n"` `brief-token`,
  trailing space `brief-token`.
- `precommit1-suite.out` — full suite: `Ran 835 tests`, `OK`.

## Mutation and restore

- **Target:** the added `number < len(segments)` condition. **Edit:** drop it, i.e. back to
  `if line.endswith("\r"):` (the pre-fix behaviour). **Focused commands:** `test_preflight.py` and
  `test_pf_recorder.py`.
- **Mutant:** `mutation.out:12` `AssertionError: Lists differ: [] != [('brief-token', …)]` in
  `case='the exact sentence followed by a standalone CR at EOF refuses'` (`mutation.out:22,24` `Ran 4 tests`,
  `FAILED (failures=1)`), and `mutation.out:34` the recorder subTest
  `case='a P1 brief ending in a standalone CR refuses durably with no spawn'` failing with
  `AssertionError: 0 != 2` (`mutation.out:38,40` `Ran 6 tests`, `FAILED (failures=1)`).
- **Restore:** byte copy from a pre-edit backup, inside the script and again in a `trap ... EXIT`; `cmp:
  byte-equal`; sha256 `9f294a25d340a67fccd98c968fce49cf35e954ac938ff793329db2b04708b2e8` before and after,
  `c13dcb2975703fc8a0725e380739467e6495ed9864b4c53d357ba808a79f788d` mutated.
- **Restored rerun:** `mutation.out:43-44` `cmp: byte-equal`; `Ran 4 tests … OK` (`:47`) and
  `Ran 6 tests … OK` (`:52`).
- Record: `mutation.cmd`, `mutation.sh`, `mutation.out`.

## Files

`baseline.*` (pre-change suite), `red.sh`/`red.*`, `green-preflight.*`, `green-recorder.*`, `probe.py`/`probe.*`,
`mutation.sh`/`mutation.*`, `method-count.sh`/`method-count.*`, `precommit1-suite.*`, `run.sh` (the
timestamped bounded runner).

Every command was bounded with `perl -e 'alarm shift; exec @ARGV' <seconds>` and given `< /dev/null`; each
`.cmd` carries a UTC start stamp, the bound, the exact command and the exit code. Captured output is
byte-verbatim except that trailing whitespace is stripped at capture time (`run.sh`), because unittest's verbose
line ends with a space that `git diff --check` would flag.
