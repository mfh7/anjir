# F5 code review: code-review seat (claude-opus-5-5, headless read-only), commits 169b0e5 and 0cd19c7

Run 2026-09-28 11:36-11:39 WIB (rerouted from gpt-5.6-terra after the Codex usage limit; see docs/decisions.md). Report verbatim:

blocking: structural test (b) does not check literal `"anjir.<moved-name>"` patch targets. That branch can never run, so a requirement in plan Task 2.2 and spec §5.2(c) is not enforced.

**Findings**

1. **blocking** — `tests/test_protocol.py:372` and `:384`. The walk loop runs `if not isinstance(node, ast.Call): continue` first. The later check `isinstance(node, ast.Constant)` therefore never matches, so the literal-string check is dead code.
   - Evidence: I made a mutation copy of `0cd19c7` in `/tmp` and added `mock.patch("anjir.reserve")` to a new test file. `TestProtocolExtraction` still printed `Ran 3 tests ... OK`. The control mutation `mock.patch.object(anjir, "reserve")` gave `FAILED (failures=1)`, so only the `patch.object` form is enforced.
   - Fix: check the Call's string arguments instead. For example, when `fn.attr == "patch"` or the call is `patch(...)`, inspect `node.args[0]` as an `ast.Constant` string. Another option is to handle `ast.Constant` nodes before the `ast.Call` filter. Rerun the mutation to confirm the test now fails, then remove the mutation.

2. **minor** — `tests/test_protocol.py:351`. The no-redefinition check only scans top-level `tree.body`. The facade re-export sits inside the top-level `try:` (`anjir.py:20-30`). A copied `HOP_UNIT = 6` or a `def reserve` placed inside that `try` or inside any `if` block would not be detected.
   - Fix: walk `ast.walk(tree)` but skip function and class bodies, or recurse into `Try`/`If` bodies.

3. **minor** — `anjirlib/core/protocol.py:10`. The `# noqa: F401  facade re-exports (spec §5)` comment on `AnjirError` is wrong here: protocol uses `AnjirError` directly, and the facade imports it from `core.errors`, not from protocol. It was copied from the facade line. Cosmetic.

**Verified correct**

- **Commit 1 is a pure move.** I diffed every removed `anjir.py` line against `protocol.py`, ignoring the `db.` qualifier. The only differences are:
  - the module docstring and imports;
  - `tx`/`event`/`_col` becoming `db.tx`/`db.event`/`db._col`;
  - realigned continuation lines under the `db.`-qualified calls.

  No SQL, event, error or signature changed. Protocol has no unqualified DB calls.
- **Facade (`anjir.py:24-27`).** It imports exactly the 18 names inside the hook-safe `try`, with no copies left behind. Remaining facade users (`anjir.py:521, 1617, 2450, 2890`) resolve to the re-exported names. `STALE_AFTER` stays in the facade, as the spec requires for F4.
- **Imports.** Protocol imports only `os`, `sys`, `time`, `core.errors` and `core.db as db`, as §2.1 and §3 require.
- **Tests.** Test-only changes preserve all assertions. The `TestEnvelope` to `TestProtocolReplies` rename and the `TestOpenBlocks` move match the plan exactly. `TestVerdictParse` and `TestReplyState` were not touched.
- **Reported deviation accepted.** `VBase.blocks` (`tests/support.py:186`) calls `anjir.open_blocks`. The local override in `TestOpenBlocks` points only the moved class at `protocol`, and the facade classes keep testing the compatibility path. This does what plan Task 1.3 asks and leaves `support.py` unchanged.
- **Test (c).** It really checks late binding: the patched `db.event` sees `conv_open`, nothing reaches the DB, and the module attribute is restored. The AST import boundary is enforced.
- **Rerun on a `/tmp` copy of `0cd19c7`.** `python3.12` full suite: `Ran 489 tests ... OK`. Focused run (`test_protocol test_verdicts test_send test_outbox`): `Ran 145 tests ... OK`, which is 142 + 3. I deleted all my temp files afterwards.

Only finding 1 needs fixing before QA or the PR. It is a small change to one test, it stays inside `tests/test_protocol.py`, and the test count stays at 489.

---

# Targeted re-review of fix commit fe3708b (claude-opus-5-5, headless read-only), 2026-09-28 12:1x WIB. Report verbatim:

OK

Findings 1-3 from `docs/reviews/f5-code-review.md` are closed. The fix commit `0cd19c7..fe3708b` changes only `tests/test_protocol.py` and one comment in `anjirlib/core/protocol.py:10`, and nothing else broke.

**Closed findings**

1. **Finding 1 (blocking): closed.** `tests/test_protocol.py:396-404` now checks the string arguments of `patch(...)` and `mock.patch(...)` calls. The dead `ast.Constant` branch that ran after the `ast.Call` filter is gone. I reran the checks in memory, patching `open` and `os.listdir` with no files written, against `test_no_protocol_definition_or_facade_patch_target`:
   - Unchanged tree: OK.
   - `@mock.patch("anjir.reserve")`: FAILED.
   - `patch("anjir.extend")`: FAILED.
   - `mock.patch.object(anjir, "reserve")` (control): FAILED.
   - `mock.patch("anjir.STALE_AFTER")` (not a moved name): OK, so no false positive.
2. **Finding 2 (minor): closed.** `module_bindings` (`tests/test_protocol.py:349-367`) now looks inside top-level `Try` blocks (body, else, finally and every except handler) and inside `If` and `else` bodies. It still stops at function and class bodies. Mutations:
   - `HOP_UNIT = 6` inside a `try`: FAILED.
   - `def reserve` inside an `if`: FAILED.
   - `COUNTED = 1` in the facade's `except ImportError` handler: FAILED.
3. **Finding 3 (minor): closed.** `anjirlib/core/protocol.py:10` no longer carries the `noqa: F401` comment. `AnjirError` is used at lines 32, 44, 129 and 135, so the import is live.

**New findings (minor, no fix needed)**

- `tests/test_protocol.py:349-367`: `With`, `For` and `While` statements at the top of `anjir.py` are still not scanned. None bind a moved name today.
- `tests/test_protocol.py:397`: the literal check does not cover `patch.dict` or `patch.multiple`. No test uses them with `anjir.`.

**Unexpected messages sent while I ran the suite (not caused by F5)**

- I ran the full suite twice: once with the plain environment, once with `env -i HOME PATH`. Neither run printed the unittest summary. Each run printed a real anjir send result from seat `Om Pusing (PM)` to `terra`: `m-dd7a2b67e0f4` and then `m-2f7b9a3a8773`. So these two messages may really have reached `terra`.
- I have not verified the cause. It could be a test that escapes isolation and uses the real `~/.anjir`, or a hook that relays Bash output. A read-only query on `~/.anjir/state.db` failed with "unable to open database file".
- I stopped after the second identical result, as the fail-fast rule requires.
- **Action for the PM:** look up these two message IDs in `state.db`, and tell `terra` to ignore them.
- This does not block F5. Until the cause is known, do not rerun the full suite from a live seat. The PM's host run (489 OK on python3 and python3.12) stands as the full-suite evidence. The tree has no changes apart from the docs that were already uncommitted.

PM check (12:25 WIB): neither m-dd7a2b67e0f4 nor m-2f7b9a3a8773 exists in the live ~/.anjir/state.db (query on messages.msg_id, and no message to a terra recipient in the last 2 h). The tests use temporary ANJIR_DB files with fixture seats pm "Om Pusing" and terra (tests/support.py:32-45,191-220), so the printed send results were test output, not real messages. The reviewer's "unable to open database file" came from its read-only plan-mode sandbox.
