# F11 code review (Opus 5.5, `claude -p` plan mode), commits 6c0e4a3 + 62c5200

Run 2026-09-29 18:05-18:21 WIB in throwaway clone `cr-f11` at `62c5200` (slice worktree unchanged afterwards: pm checked status and HEAD `62c5200`). Report verbatim:

blocking: `handover_offer` input schema lets `file` be omitted, but spec §3 makes it a required field. The fileless success path (`handoff:<id>`) and the `""` path have no tests.

Gates: 533/533 OK on python3 and python3.12 under `env -i`. I ran both myself, in the clone at `62c5200`; exit code 0 each time. The gate stderr is saved as `.gate-python3.err` and `.gate-python3.12.err` in the clone. Commit A matches the original facade code: same SQL, same event order, same refusal order, same best-effort loop. Adapters are passed explicitly at every CLI call site, so behavior is preserved. The core module never imports the facade, and `handoffs` never imports `handover`.

1. **major**, `anjirlib/api/ops_handover.py:20`
   - Evidence: `_OFFER_INPUT` has `"required": ["seat"]`. Spec §3 gives the closed input as `{seat: string, file: string|null, model?: …}`. In F10 notation (`handoffs_list` `days?`), `?` marks an optional field, and `file` has none. The §3 defaults list also leaves `file` out. I checked it: `registry.check(input, {"seat":"pm"})` returns `[]`. An offer without `file` is accepted and silently takes the handoff path.
   - Fix: set `"required": ["seat", "file"]`. Add a prewrite test that `{"seat":"pm"}` raises `ValueError` and leaves the ledger unchanged.

2. **major** (test coverage), `tests/test_api.py:871`
   - Evidence: spec rev-4 minors 1 and 2 define the null and `""` success paths: `file == "handoff:<id>"`, and a launch that says `continue as pm from the handoff it prints`. The test only checks the null-with-no-handoff `AnjirError`. It never covers `""`, and it does not check the ledger after that error. Mutating the null/`""` branch in `_offer_request`/`_offer_launch` would still pass.
   - Fix: write an open seat handoff. For `file: None` and `file: ""`, assert `out["file"] == f"handoff:{hid}"`, the handoff prompt in `launch`, and the stored row. Assert `_ledger()` is unchanged on the no-handoff `AnjirError`.

3. **minor**, `tests/test_api.py:938`
   - Evidence: the full-text case checks `startswith(...)` plus `assertIn("PM-HANDOFF")`. Spec §3 and the plan require `text` to be exactly the CLI core return. Extra or reordered content after the first line would pass.
   - Fix: run the same scenario through core `handover_accept(..., env=...)` in a mirrored state, or build the expected string from `handoffs._claim_seat_handoff_text` output. Then `assertEqual` the full text.

4. **minor**, `tests/test_api.py:959`
   - Evidence: the comment says "refusal event/notice", and plan B.2 says it keeps the refusal event/notice. Only the `handover_refused` event is asserted. Dropping the `_handover_notice` call in the refusal path would pass.
   - Fix: assert that the `handover_notices` row for `refused:not alive` exists for the offer, and that the sender's fake recorded the delivery.

5. **minor**, `tests/test_api.py:897,975,1009`
   - Evidence: spec §3 says missing, non-string or unregistered identity raises `ValueError`. The tests cover only terminal, `agent_http`, Codex, and `name:"nope"`. Missing `name`, non-string `name` (for example `7`), and empty or non-string `native_id` never reach `_claude_session`'s checks (`ops_handover.py:42-45`). Deleting those guards would pass all tests.
   - Fix: add these identities to all three operations' subTests, with the unchanged-ledger assertion.

6. **minor**, `tests/test_handover.py:891` (also `:864`, `:1058-1064`)
   - Evidence: `call_kwargs` is keyed by callee name (line 837) but looked up by the `(function, class)` tuple from `_f11_enclosing`. The lookup is always empty, so keyword-map dynamic detection is dead code and only `literal_iters` works. `is_multiple` only matches receiver `anjir`, so `mock.patch.multiple(core_notices, handover_accept=...)` is not flagged as wrong-core. The plan names `anjir.handover.<n>` wrong-core, but there is no virtual mutation for it.
   - Fix: key `call_kwargs` by the enclosing function. Classify `patch.multiple` for any receiver. Add virtual mutations for `mock.patch("anjir.handover.handover_offer")`, a non-core `patch.multiple`, and a keyword-map dynamic facade patch.

7. **minor**, `tests/test_handover.py:945-955`
   - Evidence: the "mutation" blocks bind `None` or a lambda, then assert `assertIsNot(callback, real)`. That is true by construction, so these blocks prove nothing and are presented as mutation evidence.
   - Fix: delete them, or rerun the real binding assertions (lines 931-934) against the mutated state and assert they fail.

---

# Re-review after fix 98d7388 (Opus 5.5, `claude -p` plan mode)

Run 2026-09-29 18:48-18:55 WIB in throwaway clone `cr-f11-r2` at `98d7388`. Verdict OK, no findings. Report verbatim:

OK

**Status:** all seven findings from my first review are fixed. I found no new defects in `98d7388`. I rechecked Commits A and B (`6c0e4a3`, `62c5200`) together with the fix, and the slice is clear to merge.

**Gates** (clone at `98d7388`, `env -i`, `PYTHONDONTWRITEBYTECODE=1`): 533/533 OK on both python3 and python3.12, exit 0. No socket-bind refusals. The clone is unchanged afterwards: `git status --ignored` matches the pre-run state and I wrote no files.

**Per-finding recheck.** I applied each mutation with runtime patches in memory and ran the affected tests. Every mutation now fails the tests.

1. **Offer `file` is required: fixed.** `ops_handover.py:20` now has `required: ["seat","file"]`. The `{"seat":"pm"}` input is in the prewrite refusals with an unchanged-ledger check, and an explicit `op.input["required"]` equality assertion was added. Changing `required` back to `["seat"]` makes the offer test fail.
2. **`null` and `""` coverage: fixed.** Three mutations each fail the offer test:
   - making `_offer_launch` ignore the fileless case (2 failures);
   - refusing `""` in `_offer_request`;
   - writing an event on the no-handoff `AnjirError` path.
3. **Full accept `text`: fixed.** The test now compares the whole text with `assertEqual`, built from the captured `_claim_seat_handoff_text` output, and checks it ran exactly once. Appending an extra line to the `_accept_run` text fails the test.
4. **Refusal notice: fixed.** The test now checks the `handover_notices` row (`refused:not alive`, `sent`, recipient `pm`) and the fake's delivery. Making `_handover_notice` do nothing for `refused:*` fails the test.
5. **Identity guards: fixed.** `_bad_identities` now includes missing name, non-string name, empty `native_id` and non-string `native_id`. It asserts each guard's own message, so a generic "not registered" fallthrough no longer passes. It is applied to all three operations. Removing the `native_id` guard, or the name guard, gives 6 failures each.
6. **Scanner: fixed.** I ran the scanner from `62c5200` and the new one side by side on the same test inputs:
   - The keyword-map dynamic patch was not flagged before and is now flagged.
   - `patch.multiple(core_notices, …)` was not flagged before and is now flagged as wrong-core.
   - `anjir.handover.handover_offer` is flagged as wrong-core by both.
   - A legitimate `patch.multiple(core_handover, …)` stays unflagged.
   - Side effect: a string receiver, `patch.multiple('anjir', …)`, is now flagged as wrong-core instead of facade. The old scanner missed it entirely, so this only makes the check stricter.
7. **Binding mutation blocks: fixed as proposed.** The real `assertIs` binding assertions now run against each mutated state and must raise `AssertionError`.

**Open review of the fix:**
- The signature default `file=None` in `ops_handover.py:65` is now unreachable through the registry. It does no harm.
- No docs describe the operation's input schema as having an optional `file`.
- `call_kwargs` is now keyed by function name only. Test methods with the same name in different classes can therefore cause a false positive. That fails the suite loudly instead of hiding a patch, and the current suite passes, so it is not a defect.

---

pm note (2026-09-29 22:40 WIB): F11 was rebased on master `ccc6157` (PR #11 merged first, user 19:47 WIB). `git range-diff cdab2d6..973096e ccc6157..HEAD` shows `6c0e4a3 = 356a62b`, `62c5200 = bec60b2`, `98d7388 = 3f1e968` (identical diffs); only the docs commit changed (CHANGELOG/decisions/roadmap/version merges). The review and QA verdicts above cite the pre-rebase SHAs and hold for the identical diffs. Host gates after the rebase: rebased A 536 OK and HEAD 542 OK on python3 and python3.12 (PR #11 added 9 tests).
