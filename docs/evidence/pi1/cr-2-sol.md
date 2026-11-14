# PI1 code review (Sol) round 2

**Boundary:** Reviewed `4ecad6f..8a0d4d7` across the five specified files against spec revision 4, plan revision 5, and the binding PM answers. This covers the changed delivery/error handling, session lifecycle, record/parser contract, identity fallback, and tests. The accepted PM rows bring their named failure paths into this review’s requirements. Live functional acceptance remains QA’s responsibility.

## Findings

### R2-1 — major: idle send failure writes a close-out the Python parser ignores

**Component:** Pi delivery record/parser contract.  
**Location:** `pi-extension/anjir.ts:93-105`; `anjirlib/core/adapters.py:115`.

**Evidence:** With Pi idle and `sendUserMessage` throwing, the new handler:
1. Writes `injected`.
2. Calls `sendUserMessage`, which throws.
3. Removes the delivery from the in-memory lists and writes `unmatched`.
4. Sends no acknowledgement.

The resulting records are `injected, unmatched`. However, `pi_delivery_state` handles `unmatched` only when `not delivered`. The preceding `injected` sets `delivered=True`, so this close-out is ignored and the parser returns **`busy` indefinitely**, even though the send failed and no turn took the message.

This is a newly reachable record sequence introduced by M1’s fix. It contradicts §3.1.3/R2/R9’s unmatched-with-no-later-injection fallback. Removing the delivery prevents the old false `seen`, but does not restore the intended unknown/unacked/stale state. The supplied send-throws probe uses `idle=false`, so it tests only `accepted, unmatched` and misses this interaction.

**Fix:** Make the failure close-out and parser agree: a matching `unmatched` must invalidate an earlier injection that the failed send rolled back, while a subsequent matching `injected` must restore `busy`. Preserve normal injected/turn-done behavior and the explicitly accepted FP4 shutdown behavior. Add coverage for idle send failure, subsequent settlement without false `seen`, parser fallback, and successful retry.

### R2-2 — minor: the total deadline does not bound the send phase

**Component:** `Pi.deliver`.  
**Location:** `anjirlib/core/adapters.py:196-205`.

**Evidence:** The deadline is established before connecting, but `connect` and `sendall` both run under the unchanged `settimeout(10)`. Remaining time is calculated only before `recv`.

If connecting consumes part of the budget and a large delivery then blocks against a non-reading peer, `sendall` can consume another ten seconds. The later receive guard reports failure only after the promised total deadline has already been exceeded. The trickle test establishes a bounded **receive loop**, not a total connect/send/ack deadline. The corresponding assumption in `DONE.md` and “Fix run 1” therefore does not satisfy the binding M3 wording.

**Fix:** Use a monotonic absolute deadline and set each phase’s timeout to its remaining budget, checking expiration before sending and receiving. Add a deterministic test in which connecting consumes most of the budget and verify that sending receives only the remainder.

## PM-answer disposition

| Row | Disposition and evidence |
|---|---|
| **M1** | **Not resolved completely.** Exception containment, delayed `seenIds.add`, list removal, and no-ack behavior are implemented, but idle failure’s `injected, unmatched` sequence is misread by the parser; see R2-1. |
| **M2** | **Resolved.** `Delivery.eventsPath` captures the accepting session’s log; `record` uses it; shutdown closes pending deliveries into their own logs, clears both lists, and preserves `seenIds` (`pi-extension/anjir.ts:15,38-40,188-195`). |
| **M3** | **Not resolved completely.** Endpoint validation, byte reads, the 65536-byte cap, and decode/JSON failure conversion are implemented; the total deadline leaves sending insufficiently bounded; see R2-2. |
| **M4** | **Resolved.** Accepted sockets use `setEncoding("utf8")`, and the listener appends decoded strings (`pi-extension/anjir.ts:136-138`). |
| **m1** | **Resolved.** The idle branch requires `isIdle() && lastIdle !== false` (`pi-extension/anjir.ts:92`); supplied probe evidence exercises that guard. |
| **m2** | **Resolved as specified.** Required endpoint/ack subcases were added; the root-only PID case is skipped; supplied probes include record/send throws and `/new` with pending work. The additional idle-failure gap is R2-1. |
| **m3** | **Resolved.** The register error names Pi, and `current_model` returns `None` for non-string models (`anjirlib/cli/main.py:712`; `anjirlib/core/adapters.py:143-146`). |
| **FP5** | **Resolved.** `_caller_ident` adds Pi last, the wrap guard names Pi, and `test_p11` covers unregistered Pi attribution and wrap behavior. |
| **FP7** | **Resolved.** Nonzero numeric execution codes and thrown errors are surfaced through UI notification or console fallback without withdrawing facts/socket (`pi-extension/anjir.ts:67-75,157-166`). |
| **FP8** | **Resolved.** Missing `idle` returns `None`; tests cover it and unmatched followed by later injection. This does not cover R2-1’s inverse ordering. |

## Mutation and test assessment

The six reported `Pi.deliver` survivors have acceptable equivalence justifications:
- `_4`: neither fallback string matches the required envelope.
- `_30`: `ensure_ascii=None` and `False` produce the same behavior.
- `_45`: equivalent on the supported hosts where `AF_UNIX == SOCK_STREAM == 1`.
- `_46`: the default socket type is `SOCK_STREAM`.
- `_83`: UTF-8 codec names are case-insensitive.
- `_84`: both replacement values fail the dictionary acknowledgement check.

These equivalences do **not** establish complete behavioral coverage: R2-2 remains untested despite the mutant results. The unchanged parser survivors’ stated equivalences remain valid; R2-1 is a missing record-sequence case, not a refutation of those equivalences.

No existing assertion was weakened in the diff. The root skip occurs at the final liveness case, after the other checks have executed. The remaining developer assumptions concerning session-owned paths, injected-not-done shutdown behavior, registration reporting, and preserved wrap-message wording are consistent with the PM decisions.

**Independent execution:**
- `test_pi_adapter.py`: **10 tests, OK**.
- `test_pi_register.py`: **5 tests, OK**.
- No full-suite rerun; the supplied PM gate records **805 tests, OK**, and frozen-items verification passing.
- Did not execute the supplied Node probe: its relocated `../../../pi-extension/anjir.ts` import does not resolve within this copy. Reviewed its source and supplied 39/39 execution evidence instead.

No product files were edited and no git writes were performed.

blocking: M1’s idle-send rollback produces `injected, unmatched`, which the Python parser incorrectly retains as permanently busy.