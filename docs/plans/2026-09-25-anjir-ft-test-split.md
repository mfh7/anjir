# ANJIR FT: split test_anjir.py into anjir/tests/ — Implementation Plan

Plan revision 3 (rev 2: Luna Maya `m-cd626b748c9c`, Task 0 for the host `CODEX_THREAD_ID` leak; rev 3: Fabian `m-166c8996437c` notes 1-4). Luna Maya OK `m-cca0966e26f8`, Fabian OK `m-166c8996437c`.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the 4899-line `anjir/test_anjir.py` with `anjir/tests/`: shared fixtures in `tests/support.py` and one test file per responsibility, grouped by the modules F3-F11 will extract. It is a pure move: the same 449 test ids, pass on both interpreters.

**Architecture:** A one-shot script (`tests/_split.py`, deleted in the same commit) parses `test_anjir.py` with `ast`. It copies each top-level class and helper **verbatim** by line range into its target file. A test-id diff (before vs after) proves nothing was lost or renamed. The only hand edit is one path line in `TestFoundationNet`.

**Tech Stack:** Python 3.12 stdlib (`ast`, `unittest` discovery).

**Spec:** `docs/superpowers/specs/2026-09-25-anjir-foundation-design.md` rev 11.2, §5 "Tests move with the code (slice FT)".

**Approval scope:** the user approved writing this plan and its review (2026-09-25 21:03, "tulis plan FT"). **Execution needs a separate approval.**

## Global Constraints

- Pure move: no test body changes, except the one `HERE` line in Task 2 Step 3 and the one line of Task 0. No renamed test, no new test, no deleted test.
- New test command, run from `anjir/`: `python3.12 -m unittest discover -s tests -t tests > /tmp/t.log 2>&1; grep -E "^(Ran|OK|FAILED)" /tmp/t.log`, and the same with `python3`. Output goes to a file because the shell filters output, and `grep` because tests also write to stdout.
- Expected count: 449 before and after, on both interpreters, 0 skips, after Task 0. The gate is also run once with `CODEX_THREAD_ID=x` set, because reviewers run the suite from Codex sessions. Where `/usr/bin/python3` is absent the old-python guard test skips: 1 skip, the same as before.
- Work in worktree `~/work/worktrees/agent-orchestrator/ft`, branch `ft` from `master` (`78b2261` or later).

## Review Focus

1. A test id that exists before but not after, or a new one: the id diff in Task 2 must be empty.
2. A module-level helper or constant that a test file needs but did not get. It would show as a `NameError` at import, which discovery reports as a failed import, not as a lower count; the gate checks for `FAILED` and for any `ImportError`/`NameError` in the log.
3. Class order inside a file changes the inheritance order: a subclass must come after its base. All bases live in `support.py`, so test files only contain leaf classes.
4. `from support import *` does not export names that start with `_`, so `_OLD_USR_PY3` and `_old_usr_python3` are imported explicitly.

---

### Task 0: fix a host-environment leak in one F1 test (found by Luna Maya's dry run)

`TestFoundationNet.test_read_only_database_refusals` sets `CLAUDE_CODE_SESSION_ID` but inherits the host's `CODEX_THREAD_ID`. Run from a Codex session, `wrap` then takes the Codex outbox path and exits 0 instead of 1. pm reproduced it on master `f79eb22`: with `CODEX_THREAD_ID=x`, the suite gives `Ran 449, FAILED (failures=1)`, only this test, `0 != 1 : wrap`. Without it, the test passes. This is a test bug from F1, not an effect of the split.

- [ ] **Step 1: red.** From `anjir/`: `CODEX_THREAD_ID=x python3.12 -m unittest test_anjir.TestFoundationNet.test_read_only_database_refusals > /tmp/r.log 2>&1; grep -E "^(OK|FAILED)" /tmp/r.log` gives `FAILED`.
- [ ] **Step 2: fix.** In that test, directly after `os.environ["CLAUDE_CODE_SESSION_ID"] = "sid"`, add:

```python
        os.environ.pop("CODEX_THREAD_ID", None)  # FT Task 0: a Codex host session must not turn wrap into the outbox path
```

(`Base.setUp` wraps `os.environ` in `mock.patch.dict`, so the host value comes back after the test.)
- [ ] **Step 3: green.** The Step 1 command gives `OK`. The full suite with `CODEX_THREAD_ID=x` set gives `Ran 449`, `OK` on both interpreters, and so does the suite without it.
- [ ] **Step 4: commit** `test(anjir): F1 read-only test ignores a host CODEX_THREAD_ID`.

Tasks 1-2 then start from a baseline that is green in any harness.

### Task 1: record the baseline ids

- [ ] **Step 1:** in the worktree, from `anjir/`:

```bash
python3.12 -c "
import unittest, sys
sys.path.insert(0, '.')
s = unittest.defaultTestLoader.loadTestsFromName('test_anjir')
def ids(t):
    for x in t:
        yield from (ids(x) if isinstance(x, unittest.TestSuite) else [x.id()])
print('\n'.join(sorted(i.split('.', 1)[1] for i in ids(s))))
" > /tmp/ft_before.txt && wc -l /tmp/ft_before.txt
```

Expected: `449 /tmp/ft_before.txt`. The ids have the form `Class.test_name`; the module prefix is stripped because it changes.

---

### Task 2: split

**Files:** Create `anjir/tests/support.py`, `anjir/tests/test_*.py` (13 files). Delete `anjir/test_anjir.py`. Modify `anjir/README.md` (test command).

- [ ] **Step 1: the mapping** (every top-level class of `test_anjir.py` appears exactly once):

| Target | Contents (verbatim, in source order) |
|---|---|
| `support.py` | the import lines (2-8, with line 7 changed as below), `_old_usr_python3`, `_OLD_USR_PY3`, `Base`, `Fake`, `FakeCodex`, `B2A_COLS`, `CLAUDE_PREFIX`, `FakeLog`, `jl`, `c_enqueue`, `c_user`, `C_DEQUEUE`, `C_END`, `x_user`, `X_DONE`, `FakeCodexLog`, `B2B_COLS`, `VBase`, `RBase`, `HFake`, `HBase`, `WBase` |
| `test_db.py` | `TestDb`, `TestB2aSchema`, `TestC3Schema` |
| `test_protocol.py` | `TestHops`, `TestHopBudget`, `TestEnvelope`, `TestVerdictParse`, `TestReplyState` |
| `test_adapters.py` | `TestAdapters`, `TestDeliveryState`, `TestPermissionMode` |
| `test_send.py` | `TestSend`, `TestResend`, `TestDeadline`, `TestB2aStates`, `TestSendScopeCli` |
| `test_outbox.py` | `TestCodexStop`, `TestMidTurnReply` |
| `test_notices.py` | `TestNotices`, `TestCodexSeen`, `TestWatcher`, `TestB2aReviewFixes` |
| `test_verdicts.py` | `TestOpenBlocks`, `TestVerdictSend`, `TestWaiveAdopt`, `TestGate`, `TestVerdictVisibility`, `TestB2bReviewFixes` |
| `test_roster.py` | `TestRoster`, `TestProfileDelivery`, `TestSeatInheritance`, `TestWhoami`, `TestRosterStatus`, `TestStandup`, `TestRosterExample` |
| `test_handover.py` | `TestHandoverOffer`, `TestHandoverChecks`, `TestHandoverAccept`, `TestHandoverWiring`, `TestHandoverStatus`, `TestSeatHandoff` |
| `test_handoffs.py` | `TestWrap`, `TestWrapCodex`, `TestTailLineage`, `TestSessionStart`, `TestSessionStartMain` |
| `test_cli.py` | `TestCli`, `TestDoctor` |
| `test_foundation.py` | `TestFoundationNet` |
| `test_api.py` | `TestApiRegistry`, `TestApiServer` |

The stray `if __name__ == '__main__': unittest.main()` at lines 141-142 is dropped; every file gets its own at the end.

- [ ] **Step 2: the split script** `anjir/tests/_split.py` (run once from `anjir/`, then deleted):

```python
"""FT one-shot: split test_anjir.py verbatim by ast line ranges (plan 2026-09-25-anjir-ft-test-split)."""
import ast, os

SRC = "test_anjir.py"
SUPPORT = ["_old_usr_python3", "_OLD_USR_PY3", "Base", "Fake", "FakeCodex", "B2A_COLS", "CLAUDE_PREFIX", "FakeLog",
           "jl", "c_enqueue", "c_user", "C_DEQUEUE", "C_END", "x_user", "X_DONE", "FakeCodexLog", "B2B_COLS",
           "VBase", "RBase", "HFake", "HBase", "WBase"]
FILES = {
    "test_db.py": ["TestDb", "TestB2aSchema", "TestC3Schema"],
    "test_protocol.py": ["TestHops", "TestHopBudget", "TestEnvelope", "TestVerdictParse", "TestReplyState"],
    "test_adapters.py": ["TestAdapters", "TestDeliveryState", "TestPermissionMode"],
    "test_send.py": ["TestSend", "TestResend", "TestDeadline", "TestB2aStates", "TestSendScopeCli"],
    "test_outbox.py": ["TestCodexStop", "TestMidTurnReply"],
    "test_notices.py": ["TestNotices", "TestCodexSeen", "TestWatcher", "TestB2aReviewFixes"],
    "test_verdicts.py": ["TestOpenBlocks", "TestVerdictSend", "TestWaiveAdopt", "TestGate", "TestVerdictVisibility",
                         "TestB2bReviewFixes"],
    "test_roster.py": ["TestRoster", "TestProfileDelivery", "TestSeatInheritance", "TestWhoami", "TestRosterStatus",
                       "TestStandup", "TestRosterExample"],
    "test_handover.py": ["TestHandoverOffer", "TestHandoverChecks", "TestHandoverAccept", "TestHandoverWiring",
                         "TestHandoverStatus", "TestSeatHandoff"],
    "test_handoffs.py": ["TestWrap", "TestWrapCodex", "TestTailLineage", "TestSessionStart", "TestSessionStartMain"],
    "test_cli.py": ["TestCli", "TestDoctor"],
    "test_foundation.py": ["TestFoundationNet"],
    "test_api.py": ["TestApiRegistry", "TestApiServer"],
}
HEADER = ('"""{doc}"""\nfrom support import *  # noqa: F401,F403  shared imports, fixtures and fakes (FT)\n'
          "from support import _OLD_USR_PY3, _old_usr_python3  # noqa: F401  underscore names skip the star import\n\n")
FOOTER = '\n\nif __name__ == "__main__":\n    unittest.main()\n'

lines = open(SRC, encoding="utf-8").read().split("\n")
tree = ast.parse("\n".join(lines))
blocks = {}
for node in tree.body:
    if isinstance(node, (ast.ClassDef, ast.FunctionDef)):
        name = node.name
    elif isinstance(node, ast.Assign) and isinstance(node.targets[0], ast.Name):
        name = node.targets[0].id
    else:
        continue
    start = min([node.lineno] + [d.lineno for d in getattr(node, "decorator_list", [])])
    blocks[name] = "\n".join(lines[start - 1:node.end_lineno])

wanted = SUPPORT + [c for cs in FILES.values() for c in cs]
classes = {n.name for n in tree.body if isinstance(n, ast.ClassDef)}
missing = classes - set(wanted)
assert not missing, f"unmapped classes: {sorted(missing)}"
assert len(wanted) == len(set(wanted)), "a name is mapped twice"

imports = "\n".join(lines[1:8]).replace("sys.path.insert(0, os.path.dirname(__file__))",
    "sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))  # anjir/ (FT)")
os.makedirs("tests", exist_ok=True)
with open("tests/support.py", "w", encoding="utf-8") as f:
    f.write('"""Shared test support for anjir (FT): imports, Base, fakes, fixtures and helpers moved verbatim '
            'from test_anjir.py."""\n')
    f.write(imports + "\n\n\n" + "\n\n\n".join(blocks[n] for n in SUPPORT) + "\n")
for fname, names in FILES.items():
    with open(os.path.join("tests", fname), "w", encoding="utf-8") as f:
        f.write(HEADER.format(doc=f"anjir tests: {', '.join(names)} (moved verbatim from test_anjir.py, FT)."))
        f.write("\n\n\n".join(blocks[n] for n in names) + FOOTER)
print("ok", len(SUPPORT), "support names,", sum(len(v) for v in FILES.values()), "classes")
```

Run it: `cd anjir && python3.12 tests/_split.py`. Expected: `ok 22 support names, 51 classes` (61 classes in total: 51 test classes plus the 10 fixture classes in `support.py`). Line 1 of `test_anjir.py` is the comment `# anjir/test_anjir.py` (dropped). Lines 2-8 are the imports, `sys.path.insert` and `import anjir`. If they differ from what the script assumes, adjust only the slice bounds, and say so in the commit message.

- [ ] **Step 3: the one hand edit.** In `tests/test_foundation.py`, `TestFoundationNet.HERE` pointed at the test file's directory, which used to be `anjir/`:

```python
    HERE = os.path.dirname(os.path.abspath(__file__))
```
becomes
```python
    HERE = os.path.dirname(os.path.abspath(anjir.__file__))  # FT: tests moved to anjir/tests/; HERE is still anjir/
```

- [ ] **Step 4: delete** `anjir/test_anjir.py` and `anjir/tests/_split.py`. In `anjir/README.md`, change the test line to `- Tests: \`cd anjir && python3 -m unittest discover -s tests -t tests\` (run on python3.12 and python3).`

- [ ] **Step 5: the id diff**, from `anjir/`:

```bash
python3.12 -c "
import unittest
s = unittest.defaultTestLoader.discover('tests', top_level_dir='tests')
def ids(t):
    for x in t:
        yield from (ids(x) if isinstance(x, unittest.TestSuite) else [x.id()])
print('\n'.join(sorted(i.split('.', 1)[1] for i in ids(s))))
" > /tmp/ft_after.txt && diff /tmp/ft_before.txt /tmp/ft_after.txt && echo SAME && grep -c . /tmp/ft_after.txt
```

Expected: `SAME` and `449`. If discovery hits an import error, `unittest` puts a `unittest.loader._FailedTest` id into the list and the diff shows it.

- [ ] **Step 6: gate** on both interpreters with the Global Constraints command: `Ran 449 tests`, `OK`; and `grep -c -E "ImportError|NameError" /tmp/t.log` = 0.

- [ ] **Step 7: commit** `refactor(anjir): FT split test_anjir.py into anjir/tests/ (pure move, 449 ids identical)`.

---

### Task 3: references to the old command

- [ ] Update the gate command in the **approved foundation spec's** §5.5 note only if it names `test_anjir`. Old plans stay as history.
- [ ] `grep -rn "unittest test_anjir\|test_anjir.py" --include="*.md" --exclude-dir=.scratch . | grep -v docs/superpowers/plans` lists what else mentions it. Update `anjir/README.md` (done in Task 2) and leave historical handoff files untouched.
- [ ] Commit only if something changed: `docs(anjir): FT test command`.

### Task 4 (pm): review and merge

- [ ] Opus review of the branch: the id diff, the mapping, the support imports.
- [ ] Merge `ft` into `master`; gate on master with the new command on both interpreters.
- [ ] Future plans (F3-F11) move a module's tests into its `tests/test_<module>.py` in commit (a), and use the new command. Rule (Fabian FT review 4): fixture base classes in `support.py` never define `test_*` methods, because `from support import *` puts every base into every test file and such a test would run once per file.
- [ ] The one test command, used everywhere (README, spec, plans): `cd anjir && python3 -m unittest discover -s tests -t tests`. A bare `python3 -m unittest discover` in `anjir/` finds nothing, because `tests/` has no `__init__.py` (Fabian FT review 3).
