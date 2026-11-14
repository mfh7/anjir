# PI1 code review (Sol) round 3

**Boundary:** Delta review of `8a0d4d7..f1a9505` in `anjirlib/core/adapters.py` and `tests/test_pi_adapter.py`, against spec revision 4, plan revision 5, and the binding decisions in `docs/evidence/pi1/cr-2-pm-answers.md`. Reviewed the changed parser/deadline behavior, preserved delivery invariants, tests, developer assumptions, probe evidence, and mutation results. Functional acceptance remains QA’s responsibility.

## Findings

No blocking, major, or minor defects found in the reviewed delta. No existing assertion was weakened, and no unrelated product change was introduced.

## PM-answer disposition

| Row | Disposition and evidence |
|---|---|
| **R2-1** | **Resolved.** `anjirlib/core/adapters.py:100-120` now resets both queued and delivered state on a matching `unmatched`; a later matching `injected` restores `busy`, and only a subsequent `turn_done` yields `seen`. `tests/test_pi_adapter.py:747-757` covers all three required sequences. The supplied drive-probe source and `devrun-facts/fix-2/fix-2-probe.txt` establish idle failure → `injected,unmatched`, no acknowledgement, no false `turn_done` at settlement, and successful retry → `injected,turn_done`. |
| **R2-2** | **Resolved.** `anjirlib/core/adapters.py:197-212` uses one monotonic absolute deadline and recalculates the timeout before connecting, sending, and each receive. Expiration raises `OSError`. Deterministic cases in `tests/test_pi_adapter.py:582-638` verify that a nine-second connect leaves sending one second, and an exhausted connect budget prevents sending altogether. |

## Assumptions and invariants

- **Parser ordering:** Restoring `queued` on a later `accepted` is consistent with the binding chronological transition rule and a retry accepted while busy. An `accepted` following injection cannot downgrade `busy`; `seen` remains terminal once a valid `turn_done` is encountered. Thus “last record wins” in the developer’s notes is shorthand, not an unconditional implementation rule.
- **Unchanged extension:** The claim that no extension change was needed is supported by `pi-extension/anjir.ts:93-105` and the six added idle-failure/retry probe checks. Recording still precedes sending; failure removes the delivery from both lists and records the rollback without acknowledging it.
- **Preserved invariants:** Matching remains by full header. A cancelled injection cannot cause a later stray `turn_done` to produce `seen`. Normal injected/turn-done behavior and accepted injected-not-done shutdown behavior remain intact. Delivery success still requires a valid matching acknowledgement; deadline failures propagate.
- **Test preservation:** Existing fake-clock tests were adapted for `monotonic` without dropping their assertions. Added coverage stays within existing test methods.

## Mutation assessment

The supplied rerun retains three parser survivors and six `Pi.deliver` survivors. Their equivalence claims are acceptable:

- Parser `_1` and `_15`: `None` and `False` are interchangeable in these exclusively truth-tested state variables.
- Parser `_21`: queued state is unobservable while delivered is true; any later rollback resets both.
- Deliver `_4`, `_30`, `_52`, `_53`, `_83`, `_84`: respectively nonmatching fallback strings, equivalent falsy JSON option, equivalent socket constants on supported hosts, default stream socket type, case-insensitive UTF-8 codec name, and values equally rejected by the dictionary acknowledgement check.

The changed-function survivor explanations do not conceal an uncovered acceptance property identified in this review.

## Verification

- Independently ran `test_pi_adapter.py`: **10 tests, OK**, in 43.094 seconds.
- Reviewed fail-then-pass evidence for both fixes.
- Reviewed supplied probe output: **45/45 checks passed**.
- Did not execute the relocated Node probe: its `../../../pi-extension/anjir.ts` import does not resolve within this detached copy.
- Did not rerun the full suite. The supplied PM gate on `f1a9505` records **805 tests, OK**, and **15 frozen items byte-identical**.
- No product edits or git writes performed.

My round-2 block is cleared.

OK
