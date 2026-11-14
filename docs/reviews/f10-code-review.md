# F10 code review (Opus 5.5, `claude -p` plan mode), commits b15c6b4 + b2da173

Run 2026-09-29 14:38-14:46 WIB in throwaway clone `cr-f10` at `b2da173` (slice worktree unchanged afterwards: pm checked status and HEAD `b2da173`). Report verbatim:

blocking: the F10 patch-target scanner misses string-form facade patches such as `mock.patch("anjir._seat_of")`. The spec asks for an exhaustive patch classification, and this is the most common way a test patches a name.

**Gates:** the full suite passed on the Commit B tree: 523/523 on Python 3.14.7 and 523/523 on Python 3.12.14, both under `env -i`. `git diff --check 5845795 b2da173` is clean. No sandbox socket refusal occurred.

**What checks out:**
- **Commit A is a pure move.** I compared every moved definition between `anjir.py@5845795` and `anjirlib/core/handoffs.py@b15c6b4` using their parsed source. The only differences are:
  - collaborators now qualified by their owner module (`db.`, `sessions.`, `roster.`, `adapters_module.`);
  - the new callback wrapper;
  - one comment text change.
- **Facade routes match plan A.4.** The facade re-exports the moved names by identity, and the callback is bound after the F8 binds.
- **Commit B matches the spec.** `claim_data` keeps the old `claim_text` behaviour, including the winner case, where the pre-claim row is still what gets injected.
- **HTTP rules hold.** The write refusal happens before the request body is read and before `registry.call`. The list operation runs on a read-only connection.
- **Developer's open question.** The ambiguity the developer raised (the `claimed_by_other` state for read-only or no-identity open rows) is acceptable. The operation can never reach that path, because the operation always passes a Claude identity and never sets `readonly`.

**Findings**

1. **major** (blocking before merge, as the brief asks): `tests/test_handoffs.py:716`, in `test_f10_patch_target_scan`.
   - **Evidence:** the scanner only classifies `*.object(receiver, "name")` calls and `Assign`/`AnnAssign` targets. It ignores:
     - `mock.patch("anjir.<name>")` and `patch("anjir.<name>")` string targets;
     - `setattr(anjir, "<name>", ...)`.
   - **Reproduction:** in a scratch copy of `tests/`, I added a test file containing `with mock.patch("anjir._seat_of", return_value=None): pass`. `test_f10_patch_target_scan` still passed. The control mutation, `mock.patch.object(anjir, "_seat_of", ...)`, failed as expected, so the scanner was reading the copy.
   - **Effect:** a future test can patch a moved name on the facade and the moved code will never see the patch. That is exactly what spec §3 says this test must catch ("dynamic patch strings", "exhaustive patch classification").
   - **Fix:**
     - For every `Call` whose function is `patch` or `*.patch`, check each string argument. A value `"anjir.<n>"` with `n` in the watched set counts as a facade hit. A value `"<other module>.<n>"` other than `anjirlib.core.handoffs.<n>` counts in `wrong_core`.
     - Treat `setattr(anjir, "<n>", ...)` as a facade hit.
     - Record both mutations (string patch and `setattr`) in the test docstring and run each one until it fails.

Scratch files I created under `.review/` in the clone have been removed. The working tree is back to its starting state (only the PM-owned docs changes are present).

---

# Re-review after fix 40f0b53 (Opus 5.5, `claude -p` plan mode)

Run 2026-09-29 15:01-15:08 WIB in throwaway clone `cr-f10-r2` at `40f0b53`. Verdict OK with one minor (fixed before merge). Report verbatim:

OK

The fix closes finding 1 from the first review. I found one remaining minor gap in the same scanner. Nothing else in the slice blocks merge.

**How I checked**
- **Gates:** 523/523 OK on `python3` and on `python3.12`, both under `env -i`. `git diff --check 5845795 40f0b53` is clean. No sandbox refused a socket bind.
- **Fix scope:** `40f0b53` changes only `tests/test_handoffs.py`. The product code is unchanged since `b2da173`, so my first-round results for Commits A and B still hold:
  - Commit A is a pure move.
  - The facade re-exports each moved name as the same object.
  - `claim_data` keeps the old behaviour.
  - Writes are refused before the request body is read and before `registry.call`.
  - The `claimed_by_other` question the developer raised cannot happen through the operation.
- **Mutations:** I ran `test_f10_patch_target_scan` in memory against a virtual extra test file. Nothing was written to disk.

| Test file content | Result |
|---|---|
| empty file (control) | PASS |
| `mock.patch('anjirlib.core.handoffs._seat_of')` (control) | PASS |
| `mock.patch('anjir._seat_of', return_value=None)` | **FAIL** (the scanner catches it) |
| `from unittest.mock import patch; patch('anjir._seat_of')` | **FAIL** (the scanner catches it) |
| `setattr(anjir, '_seat_of', None)` | **FAIL** (the scanner catches it) |
| `mock.patch(target='anjir._seat_of')` | PASS (gap) |
| `mock.patch.multiple(anjir, _seat_of=None)` | PASS (gap) |
| `for n in ['_seat_of']: mock.patch(f'anjir.{n}')` | PASS (gap) |

Both mutations named in the fix now fail the test. The `setattr` hit gets the `!` prefix, so no allowlist entry can excuse it, the same as a direct assignment. String patches on `anjirlib.core.handoffs.<n>` are still allowed. Any other module path for a moved name goes into `wrong_core`.

**Findings**

1. **minor** — `tests/test_handoffs.py:734-746`: the scanner still misses the keyword form and the dynamic form of patching a moved name on the facade.
   - **Evidence:** the three "gap" rows above pass.
     - Spec §3 requires "exhaustive patch classification (including keyword, loop/list/tuple and dynamic forms)" and a scanner that expands "dynamic patch strings".
     - The scanner handles those forms for `patch.object`: it uses `call_kwargs` and `literal_iters` to decide whether a dynamic target really drives a moved name. The string form and `patch.multiple` get no such handling.
     - None of these forms are in the suite today, so the gate is green. A future test could still use one and escape the scan.
   - **Fix:**
     - **`target=` keyword:** in the string-form branch, also check the `target=` keyword as well as the positional arguments.
     - **`patch.multiple`:** when `attr == "multiple"` and `node.args[0]` is `Name("anjir")`, add each keyword name that is in the watched set to `facade_hits`.
     - **Dynamic strings:** when a `patch` argument is a `JoinedStr` or `BinOp` whose first constant part is `"anjir."`, treat it as a dynamic facade target. Apply the same test as the `.object` branch: record it in `dynamic_receivers` only when `call_kwargs` or `literal_iters` for the enclosing test contain a moved name.
     - List these three mutations in the test docstring and run each one until it fails.
     - Import aliases (`patch as p`) can stay out of scope. If so, say that in the docstring.

I left two gate logs in the clone, `.gate-python3.log` and `.gate-python3.12.log`. I did not delete them because deleting needs your approval.

---

# Re-review round 3 after fix 13e49a1 (Opus 5.5, `claude -p` plan mode)

Run 2026-09-29 15:11-15:18 WIB in throwaway clone `cr-f10-r3` at `13e49a1`. Verdict OK, no findings. Report verbatim:

OK

The round-2 minor is fixed, and every scanner mutation from all three rounds now makes the test fail. I found no defect in the slice (`b15c6b4`, `b2da173`, `40f0b53`, `13e49a1`), so there are no findings.

**Gates:** `env -i`, with `PYTHONDONTWRITEBYTECODE=1` added so no `__pycache__` was written.
- `python3` (3.14.7): Ran 523 tests, OK.
- `python3.12` (3.12.14): Ran 523 tests, OK.
- No sandbox refused a socket bind.
- `git diff --check 5845795 HEAD` is clean.

**Scope:** `b2da173..13e49a1` changes only `tests/test_handoffs.py`. The product code is unchanged since round 1, so these round-1 results still hold:
- Commit A is a pure move.
- The facade re-exports each moved name as the same object, and the callback is bound late.
- `claim_data` keeps the old behaviour.
- A write is refused before the request body is read and before `registry.call`.
- The list operation runs on a read-only connection.
- The developer's `claimed_by_other` question cannot happen through the operation.

**Mutations:** I ran `test_f10_patch_target_scan` in memory against a virtual extra test file, by patching `os.listdir` and `open`. Nothing was written to disk.

| Virtual file content | Result |
|---|---|
| empty (control) | PASS |
| `mock.patch('anjirlib.core.handoffs._seat_of')` (control) | PASS |
| `mock.patch(target='anjirlib.core.handoffs._seat_of')` (control) | PASS |
| `for n in ['ADAPTERS']: mock.patch(f'anjir.{n}')` (control) | PASS |
| `mock.patch.multiple(anjir, ADAPTERS=None)` (control) | PASS |
| `mock.patch.object(anjir, '_seat_of', None)` | FAIL |
| `mock.patch('anjir._seat_of', return_value=None)` | FAIL |
| `patch('anjir._seat_of')` (bare `patch` name) | FAIL |
| `setattr(anjir, '_seat_of', None)` | FAIL |
| `anjir.x, anjir._seat_of = 1, 2` | FAIL |
| `mock.patch.object(anjir, k, v)` inside a keyword-map loop, called with `_seat_of=` | FAIL |
| `mock.patch('anjirlib.core.db._seat_of')` | FAIL |
| **new:** `mock.patch(target='anjir._seat_of')` | FAIL |
| **new:** `mock.patch.multiple(anjir, _seat_of=None)` | FAIL |
| **new:** `for n in ['_seat_of']: mock.patch(f'anjir.{n}')` | FAIL |
| extra: `for n in ['_seat_of']: mock.patch('anjir.' + n)` | FAIL |

All three mutations the fix names now fail. So do the extra `BinOp` form and every earlier mutation. The controls still pass, which shows the scanner read the virtual file and does not over-match non-moved names or the correct core target. The docstring (`tests/test_handoffs.py:680-684`) lists the three new mutations and puts import aliases out of scope, as round 2 asked.

**Clone state:** I created no files.
- The only untracked items are the pm-owned `docs/` changes and `.remember/`.
- The `remember` plugin's SessionStart hook created `.remember/` at 15:14:01. It is gitignored. I did not delete it because deleting needs your approval.
- The round-2 gate logs are not in this clone. They were in the `cr-f10-r2` clone.
