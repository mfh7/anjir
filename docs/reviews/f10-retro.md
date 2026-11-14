# F10 retro (developer seat report, 2026-09-29)

Written by the developer seat from the F10 record set in `docs/reviews/f10-*.md`, the 2026-09-29 rows
of `docs/decisions.md`, the slice commits, and the gate logs under `/private/tmp` and the run
scratchpad. F10 is not merged and not tagged; the pm tags `v0.16.0` on the approved merge commit after
the user merges PR #12.

## Outcome

- PR #12 (`https://github.com/mfh7/anjir/pull/12`), branch `f10`, worktree
  `~/work/worktrees/anjir/f10`. Baseline `5845795` (merge of PR #10, package 0.15.1).
- Four product commits, range `5845795..13e49a1`, plus the docs commit:
  - `b15c6b4` `refactor(anjir): extract handoff rules` (Commit A, pure move + four structural tests) —
    6 files.
  - `b2da173` `feat(anjir): add handoff operations` (Commit B, AD3 `handoffs_list`/`wrap`/`claim`) —
    4 files.
  - `40f0b53` `test(anjir): F10 scanner catches string and setattr facade patches` (code-review round-1
    blocking fix) — 1 file.
  - `13e49a1` `test(anjir): F10 scanner catches keyword, multiple and dynamic facade patches`
    (code-review round-2 minor) — 1 file.
- Release **0.16.0** (minor, operations added). F10/F11 run before F9 (user 2026-09-29 10:44); F11
  starts from master only after F10 merges. `pyproject.toml`/`uv.lock` 0.15.1 -> 0.16.0, prepared in the
  PM-owned docs working set, not in a product commit.
- Start 2026-09-29 10:46 WIB (user GO 10:44); done 2026-09-29 (QA OK 14:55, code review OK 15:18 WIB).
  Not merged, not tagged.
- Tests: baseline **513**; Commit A adds exactly four structural methods for **517**; Commit B adds the
  six operation methods for **523**; the two code-review test fixes keep **523**. Count sequence
  **513 -> 517 -> 523 -> 523 -> 523**.
- Interpreter/focused/full gates ran under
  `env -i HOME="$HOME" PATH="$PATH" UV_CACHE_DIR="$PWD/.uv-cache"` on python3 3.14.7 and python3.12
  3.12.14. Focused controls (`test_handoffs`, `test_handover`, `test_sessions`, foundation
  import/direct-script, packaging) were `OK` on both interpreters; the full discovery ran but ended
  `FAILED` in the developer sandbox (below).
- Host TCP evidence: the developer sandbox refuses TCP binds, so `tests/test_api.py` cannot pass here.
  The pm reran the gates on the host outside the sandbox, in the slice worktree: Commit A 517 OK on
  both interpreters (13:43-13:44 WIB), Commit B 523 OK (14:36-14:37), and 523 OK after each
  code-review fix (15:01-15:02 for `40f0b53`, 15:12-15:13 for `13e49a1`). The 513 baseline on the host
  is the pm's PR #10 gate on the same tree as `5845795` (11:38-11:39). *(pm correction: the developer
  draft cited 11:52/12:16/12:23/12:27 as host slice gates; those times belong to the plan-review and
  dry-run copies, not to the slice worktree.)*
  The final 523 OK on both interpreters is the merge gate. The developer did not claim a sandbox full
  pass where TCP was denied.

## Sandbox limitation

- The developer sandbox refuses TCP loopback binds. The full discovery in the sandbox ended
  `Ran 513 tests ... FAILED (errors=27, skipped=2)` at baseline and Commit A, and
  `Ran 523 tests ... FAILED (errors=30, skipped=2)` at Commit B and after both fixes. Every error is
  `PermissionError: [Errno 1] Operation not permitted` at socket `bind`/`server_bind`; no other error
  type appears. The count is 27 pre-existing baseline HTTP tests at A, plus the 3 new HTTP route tests
  at B. The 2 skips are the pre-existing narrow AF_UNIX skip.
- The plan said "Only known sandbox AF_UNIX-bind `PermissionError` may defer to PM host"; the sandbox
  in fact blocks TCP as well. The developer did not skip or mask anything: the new HTTP tests fail for
  the same environment reason as the existing ones, and the write-guard behaviour was verified
  out-of-band (mutation M7 below) because the host must rerun those gates.

## Review trail

- **Spec (Fabian, claude-fable-5-1), four rounds.** Revision 1 blocked with five F10 findings
  (step (b) missing without a logged decision; `wrap_main` moves but calls F9's `outbox_write` with no
  route; `HANDOVER_CHECK_BUDGET` stays facade while moved `session_start_main` reads it; the stored
  callback breaks the facade patches the table keeps; the "no other existing patch target names a
  moved F10 object" claim is false) plus majors/minors. Revision 2 resolved findings 1-14 in form.
  Revision 3 blocked: `handoffs_list` is a read that needs an HTTP schema test, but the identity rule
  refused the only identity the HTTP layer can supply. Revision 4 cleared it: **F10 OK, F11 OK**.
  Fabian's rev-4 majors/minors were applied as spec edits in revision 5 with no further round.
- **Plan (Opus 5.5).** Revision 1 blocked: Commit A step 1's source ranges would move F11 handover
  code and facade-owned `wrap_main`/`_caller_ident`/`_connect_any` into `handoffs`, and the same ranges
  left out about half the inventory. Revision 2 **OK** with seven minors (scanner scope, the no-name
  `TestSeatHandoff` case, the structural class name/fixture, the C ordering and rebase cases,
  decision-row labels, the C staging list, the `TestSessionStart.start` removal evidence). They went
  into revision 3 as written, without a further review round or a new dry run.
- **Dry run (DeepSeek V4.1 Flash via opencode).** Literal dry run of plan revision 1 in throwaway clone
  `dry-copy-1`, verdict **OK**: 513 -> 517 -> 523 on both interpreters, every A and B mutation bit. Its
  findings were plan defects, not blockers: the wrong step-1 ranges, the ambiguous bind anchor, the
  under-specified test-4 route (which forced the extra `FACADE_ADAPTER_TESTS` entry), the stale Commit
  C step 3 (base already post-PR-#10), and `tests/support.py` needing no edit.
- **Code review (Opus 5.5, headless read-only), three rounds.**
  - Round 1 on `b2da173`: **blocking** — the patch-target scanner misses string-form facade patches
    (`mock.patch("anjir._seat_of")`, `setattr`). Fixed in `40f0b53`.
  - Round 2 on `40f0b53`: **OK** with one minor — the scanner still missed the `target=` keyword,
    `patch.multiple`, and dynamic string forms. Fixed in `13e49a1`.
  - Round 3 on `13e49a1`: **OK**, no findings. Every scanner mutation from all three rounds makes the
    test fail; controls still pass.
- **QA (Luna Maya seat, GLM 5.3 via `codex-p zai-codex`).** **OK** on `b15c6b4` + `b2da173`: verified
  Commit A as a pure extraction, moved CLI/hook routes, the three operation schemas, identity and
  pre-write refusals, claim semantics, and review-history consistency.

## Code-review findings

1. **blocking** `tests/test_handoffs.py` `test_f10_patch_target_scan` only classified
   `patch.object(receiver, "name")` calls and `Assign`/`AnnAssign` targets; it ignored string-form
   `mock.patch("anjir.<name>")`/`patch("anjir.<name>")` and `setattr(anjir, "<name>", ...)`. A future
   test could patch a moved name on the facade and the moved code would never see it. Fixed in
   `40f0b53` by classifying string-form patch arguments (`"anjir.<n>"` -> facade hit; any other module
   than `anjirlib.core.handoffs` -> `wrong_core`) and `setattr(anjir, "<n>", ...)` as a facade hit.
2. **minor** the same scanner still missed the `target=` keyword, `patch.multiple(anjir, <n>=...)`, and
   dynamic string forms (`f"anjir.{n}"`, `"anjir." + n`). Fixed in `13e49a1`: the string-form branch
   also reads `kw.arg == "target"`; `patch.multiple` adds each watched keyword name when
   `node.args[0]` is `Name("anjir")`; a `JoinedStr`/`BinOp` whose first constant part starts with
   `"anjir."` is recorded as a dynamic facade target only when the enclosing test's `call_kwargs` or
   `literal_iters` contain a moved name. Import aliases (`patch as p`) are out of scope and stated in
   the docstring.
3. No other findings in any round. Round 3 confirmed Commit A is a pure move, the facade re-exports
   each moved name by identity, the callback is bound late, `claim_data` keeps the old `claim_text`
   behaviour, a write is refused before the request body is read and before `registry.call`, and the
   list operation runs on a read-only connection.

## Mutations reverted (all failed as required, then reverted)

- **Commit A:** restore a facade `def claim_text`; assign facade `AUTO_KEY`; `import anjir` in
  `handoffs`; bypass the wrapper guard (no `RuntimeError`); capture the callback at definition;
  target-side tuple/list facade assignment; stale dynamic callback string; reached facade patch
  `mock.patch.object(anjir, "_seat_of", ...)`; drop the explicit `adapters=ADAPTERS` at the facade
  register route; remove the wrapper call from `session_start_main`; add an extra drain facade
  `claim_text` duplicate.
- **Commit B:** drop required `cwd`; expose the forbidden `body` field; permit an unregistered/Codex
  write; omit validation; raw/truncated claim text; duplicate the claim logic in `ops_handoffs`; move
  the HTTP write guard below `registry.call`.
- **Code-review fixes:** string-form `mock.patch("anjir._seat_of")`; `setattr(anjir, "_seat_of", None)`;
  `target=` keyword; `patch.multiple(anjir, _seat_of=None)`; `for n in ["_seat_of"]: mock.patch(f"anjir.{n}")`.
- **Mutations that needed a stronger test before they bit:**
  - Commit A test 4 (adapter/wrapper route): the first 4a/4b cuts did **not** bite against direct
    calls; the test was strengthened to drive the real facade `register` route and the real
    `session_start_main`, after which they bit. Driving the real route is what also forced the extra
    `FACADE_ADAPTER_TESTS` entry.
  - Commit A mutation 3a: the naive "tuple/list on the value side" form did not bite; only the
    target-side form (`anjir._auto_name, x = ...`) did.
  - Commit B mutation 5 (raw/truncated claim): did **not** bite at first, because the test only
    compared the operation `text` to `claim_text` and both now share `claim_data`. The test gained
    independent structural assertions (starts with the injected delimiter, contains the body, ends
    with the closing tag), after which it bit.
  - Commit B mutation 7 (HTTP guard below `registry.call`): the route test cannot bind a socket in the
    sandbox, so it was observed directly through `Handler._route` with `registry.call` spied — baseline
    `403, registry.call invoked: False`; mutated `403, registry.call invoked: True`; then reverted.

## Process lessons

- **The scanner drove the code review, not the product code.** Both code-review rounds were about the
  F10 patch-target scanner in `tests/test_handoffs.py`, not the move or the operations. The product
  code was unchanged from `b2da173` through `13e49a1`. Same shape as F6/F7/F8: the whole-suite patch
  scanner is the fragile part of a pure move, and each slice discovers one more patch form.
- **The plan's source ranges were wrong and the name inventory was right.** Step 1's ranges both
  included facade/F11 names and omitted inventory swaths; the exact name list was complete and
  mutually exclusive. The dry run and the developer both resolved by following the name list, and
  `_seat_of` was `1102-1106`, not `1102-1105` (the plan range dropped the `return None` line).
- **Test-count-as-a-gate worked.** 513 -> 517 -> 523 -> 523 -> 523 matched the plan table exactly on
  both interpreters; an unexpected count would have caught a lost or duplicated test.
- **Falsy/dynamic test doubles stay a repeat theme.** The scanner's first drafts passed because the
  gap forms were not present in the suite; only the reviewer's in-memory virtual-file mutations proved
  the misses. Guarding a structural test needs the mutation, not the green gate.
- **The sandbox boundary was broader than the plan assumed.** The plan allowed only the AF_UNIX skip;
  TCP was refused too. The developer recorded the exact `PermissionError`, ran every non-TCP focused
  control, proved the HTTP-only mutation out-of-band, and left the full pass to the host.

## Follow-ups (not F10 scope)

- **FA carry-overs (logged, decisions row 57):** unkeyed `wrap` through the operation (the CLI
  `--unkeyed` path stays; the operation drops the input), and the sender's watcher start for
  `handover_offer` through the operation (the CLI arm keeps starting it, as F7 did for `send`).
  `_send_profile` stays a facade definition through F11. These are the only carried items the reviews
  name; no review named any other open follow-up.
- **F11 duties (starts from master only after F10 merges):** F11 binds
  `handoffs._bind_handover_checks(handover._handover_checks_safely)`, imports `_auto_name` from
  `handoffs`, and moves the F11 handover names; the F10 callback seam is a new F10 name, not a move,
  and the facade `_handover_checks_safely` definition stays until F11.

Never claimed: merge, tag, or a sandbox full pass over HTTP.
