# PI1 plan review (Sol) round 3

Boundary: revision-3 contract changes, round-2 findings, and the PM fixture-probe rule, against the approved spec and so-tip code. Reference-only code blocks were excluded.

## Findings

### 1. Blocking — Task 1 requires a fresh message to become `stale` on unreadable facts, contrary to the unchanged fallback

- **Component:** Task 1, `test_p15_unmatched_mapping`.
- **Location:** `docs/plans/2026-10-15-anjir-pi1.md:217`, specifically “unparsable facts → `stale` either side”.
- **Evidence:** `.devrun/pi1/so-tip/anjirlib/core/views.py:103-104` returns `unacked` before `STALE_AFTER`, before calling either liveness method. Exceptions affect only the subsequent, old-message fallback at lines 106–116. The author's own output, `.devrun/pi1/facts/plan-3/probe-p15-fixture.txt:11`, says `reply_state (unparsable facts): unacked`, not `stale`.
- **Consequence:** Implementing that assertion literally fails against the existing view contract. Changing the view to satisfy it would violate R9's unchanged fallback and the decision selecting `unacked` before the window, then `stale`.
- **Fix:** Require `unacked` before `STALE_AFTER` even with unreadable facts; exercise the exception-to-`stale` assertion after the window. Correct the “either side” claim and its supporting fact summaries. Do not change `views.reply_state`.

### 2. Major — The new p15 probe does not prove the mapping or real-facts behaviour claimed in the plan

- **Location:** `docs/plans/2026-10-15-anjir-pi1.md:65,217`; `.devrun/pi1/facts/plan-3/probe-p15-fixture.py`.
- **Evidence:**
  - Lines 28–45 define `InTestPi` with constant liveness/model responses, no facts reader, and no `is_mid_turn`.
  - Lines 101–114 continue passing `InTestPi` to the views rather than a facts-reading adapter. Rewriting `facts.json` therefore cannot demonstrate unreadable-facts handling.
  - Line 25 hardcodes `msg_id=m-1`; the send at line 86 generates its own message ID. The probe neither derives the matching event header from that returned ID nor installs a Pi delivery parser.
  - The mapping results are printed, not asserted. The stored run reports **`unanswered_data after STALE_AFTER: 0 item(s)`** at `.devrun/pi1/facts/plan-3/probe-p15-fixture.txt:12`, yet the fact summaries claim that the message is surfaced.
- **Consequence:** “1 passed” proves the `sent` row and offset assertions, not AC25's mapping, unreadable-facts behaviour, or UNANSWERED membership. The revision relies on evidence that contradicts its summary.
- **Fix:** Use the actual returned message ID/header, assert each state and the specific message's before/after UNANSWERED membership, and exercise a facts-reading evaluation adapter. Where the not-yet-implemented Pi code prevents probing a property, identify that property as a dry-run assumption instead of claiming it was demonstrated. Replace the stored evidence and summaries accordingly.

### 3. Major — The p04 fixture probe omits the acknowledgement mechanism and does not meet the runner rule

- **Location:** `docs/plans/2026-10-15-anjir-pi1.md:32,64,328,778`; `.devrun/pi1/facts/plan-3/probe-send-states.py`.
- **Evidence:** `loop_accept_server`, lines 42–68, reads and records lines but never writes an acknowledgement. Its stored output is:
  ```text
  loop reader:      send result=failed, lines received=2
  loop reader, duplicate delivery: lines received=4
  ```
  Thus the probe does not demonstrate the specified ack → `sent` path or two successful duplicate writes. It also runs directly as a script, not under unittest or pytest; the author acknowledges this in `.devrun/pi1/facts/plan-3/DONE.md:103`.
- **Consequence:** The PM rule is not met for this socket fixture. The accept-loop correction is present in the contract, but its cited probe does not validate the fixture the developer is instructed to build.
- **Fix:** Probe the complete p04 reader shape with assertions: empty liveness connections ignored, matching ack → success, held-open no-ack → failure with exactly two delivery lines, and successful duplicate writes. Store unittest and pytest results as required by the review brief, and correct the current evidence claims.

## Round-2 findings

1. **Resolved in contract prose** — short socket roots and bind-only `PermissionError` skip: plan lines 30, 213, 328, 418, 585.
2. **Resolved for `sent`-row construction** — in-test sending adapter, then real Pi evaluation: line 217. New evidence defects are findings 1–2 above.
3. **Resolved** — patched stdin and returned exit codes: lines 31, 425, 427.
4. **Resolved in contract prose** — accept loop, ignored empty connections, line counting: line 328. Probe deficiency is finding 3 above.
5. **Resolved** — Task 3 creates `test_p11`; Task 4 extends it; mutation commands and ledger follow: lines 147–148, 427–429, 515, 730–731.
6. **Resolved** — direct Task 3 coverage of both Pi arms: lines 426, 431, 483.
7. **Resolved** — missing/non-string endpoint classification and assertions: lines 213, 273.
8. **Resolved** — incomplete/empty connections ignored without records or errors: line 651.
9. **Resolved** — `tell()` and full-content read assertions inside the stdin patch: line 429.

## Targeted dry-run evidence

Ran one isolated unittest through `~/.anjir/venv/bin/python -B -`, importing so-tip's actual `views.reply_state`. It used an in-memory database, a parser result of `None`, and a raising liveness adapter; no socket or external fixture files.

Output in `.devrun/pi1/dry/reply-state-probe.txt`:
```text
Ran 1 test in 0.002s
OK
raising adapter: fresh=unacked, after STALE_AFTER=stale
```

Exit 0. The whole suite was not run.

## Facts I could not verify

- The final SO-result code and baseline count; they remain PM step-0 obligations.
- Mutmut's stats-step treatment of the `-k` exclusions and residual Git subprocess.
- Live extension behaviour on Mac/VPS, including stored-context idle reads, restart lifecycle, and duplicate-id handling.
- Complete p04 fixture behaviour under the required runners; the supplied probe does not establish it.

blocking: Task 1 explicitly claims `stale` before STALE_AFTER on unreadable facts, contradicting the unchanged fallback; the p15 and p04 probe evidence also does not establish the behaviour claimed
