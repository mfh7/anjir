# PI2 plan review (GLM 5.3 -> GLM 5.3 Flash) round 2

Reviewed artifact: `docs/plans/2026-10-16-anjir-pi2.md` revision 3 (HEAD `5a0e86c`), author `openai/gpt-6.1-sol` — not the model filling this seat, so the review is admissible. Scope sources read in full by this seat: `docs/intent/pi2.md`, the pm binding scope decision (BRIEF: profile/handoff deliveries in scope with notices), `docs/specs/2026-10-15-anjir-pi1-design.md` (§§3.1–3.4, R1–R14, AC1–AC25), the PI1/PI2 rows of `docs/decisions.md` (`:306-343`), `docs/process.md` (§§2.1–2.6, 2.10–2.15, 2.18), `docs/evidence/pi2/pr-1-sol.md`, `.devrun/pi2/facts/release-vps-capture.md`, author reports `plan-1/`, `plan-2/`, `plan-3/DONE.md`, and the actual code (`anjirlib/core/adapters.py`, `notices.py`, `occupancy.py`, `handoffs.py`, `handover.py`, `envelope.py`, `send.py`, `pi-extension/anjir.ts`, all five touched test files and `tests/support.py`). Round-1 findings (all five) were re-checked against revision 3; none reproduces.

## Findings

1. **minor — anjir handover notices to a Pi session remain in the refused class the slice is named for.**
   - Location: plan Decision/"Rejected alternatives" C4 ("Generic arbitrary `[anjir …]` acceptance: unnecessary; enumerate the real producer heads"); R1; Task 2 scope.
   - Evidence: a fourth anjir-originated `deliver` path exists that sends text with **no** anjir head at all: `anjirlib/core/handover.py:291` `adapters[rcpt["harness"]].deliver(rcpt, text)`, with texts at `handover.py:150` ("offer … you still hold {seat}"), `:253`, `:347`, `:447` and `:484` (accepted/cancelled/timeout/sender_dead/refused notices). Against the fixed adapter these still raise `AnjirError: pi deliver needs an anjir envelope head` for a Pi recipient; `_handover_notice` catches it (`except Exception`, `handover.py:292-294`), deletes its claim row, and retries on the next check — the same permanent-refuse/retry loop as the captured `m-af90476b64ac`. Command: `grep -rn "\[anjir " anjirlib anjir.py | grep -v conv=` → exactly `notices.py:171`, `notices.py:202`, `occupancy.py:731`, `handoffs.py:581` (the three enumerated producers), confirming handover texts carry no head. The intent's binding scope names notices, `[anjir profile seat=…]` and `[anjir handoff seat=…]` only, so this is **not** a scope violation by the plan; it is the same user-visible defect surviving in an adjacent producer.
   - Fix: none required in PI2. Carry the handover-notice-to-Pi case as a roadmap backlog row (or fold it into the SO2a/PI follow-up), so it is a recorded disposition rather than a rediscovery.

2. **minor — the plan's mutation-row narration for the refusal mutant names the conv assertion; the observed fourth failure is the emptiness assertion that precedes it.**
   - Location: "Mutation classification and manual rows" table, row `Pi.deliver refusal guard`, "Observed failure" cell.
   - Evidence: applying the literal edit (side = `("", "unknown")`) and running `U(test_pi_adapter, test_n02_head_classes)` gives exit 1, `Ran 1`, **4 failures**: three `AssertionError: AnjirError not raised` (the three subtests against the live accepting endpoint, exactly as planned) plus `AssertionError: Lists differ: [{'id': 'unknown', 'header': '', 'text': '[111 chars]…}] != []` — the `inj.received()` emptiness assertion seeing the earlier unknown-id line, before the conv-delivery assertions. The plan's "subsequent conv assertion sees earlier unknown-id line" describes the same captured-line mechanism; the failing assertion in the literal test is the emptiness one. Mechanism, endpoint-before-invalid-inputs guarantee and kill property are all as claimed.
   - Fix: optionally reword the cell to "fourth failure: the received-lines assertion sees the earlier `unknown`-id line"; no behavioural change.

No blocking or major findings. Every checkable plan claim was verified by execution (below); the plan as written applies cleanly, delivers the approved scope (notice + profile + handoff to Pi, `m-af90476b64ac` reproduced at adapter and caller level, refusal/conv/ack pins, no production surface beyond `anjirlib/core/adapters.py`), preserves the PI1 contract (socket framing, single deadline, ack-only `sent`, extension unchanged — `cmp` of `pi-extension/anjir.ts`, `envelope.py`, `notices.py`, `occupancy.py`, `handoffs.py` against HEAD: identical), and its counts are correct.

## Dry-run record

Scratch: `.devrun/pi2/dry/tree` from `git archive 5a0e86c < /dev/null | tar -x -C .devrun/pi2/dry/tree` (exit 0), made a standalone repo by copying `.git` (plain file copy, no git command) so the frozen-scanner/traceability tests and `verify_frozen_items.py` reach history; **no git writes to the reviewed root and no commits anywhere**. Containment: all runs under `.devrun/pi2/dry` with `TMPDIR=$DRY/tmp`, `PYTHONPATH=$DRY/shim`, `GIT_CEILING_DIRECTORIES=$DRY/tmp`, `GIT_CONFIG_GLOBAL=/dev/null`, stdin `< /dev/null`, interpreter `~/.anjir/venv/bin/python -B` (3.12.14). Test-only `sitecustomize.py` shim (not a product/test change) redirects the suite's legacy `/tmp/anjir-*` temp dirs and socket paths into short relative `.t/` paths, incl. the Python-3.12 `tempfile.mkdtemp` absolutization the plan's own revision-2 precedent documents, and `os.path.exists/unlink/remove` for the same paths. Two user-environment artefacts (not plan defects) needed accommodation and are recorded as reviewer facts: the Python 3.12 `mkdtemp` absolutization above, and the global `~/.gitignore_global` breaking `test_release`'s fixture commit (fixed by `GIT_CONFIG_GLOBAL=/dev/null`). With these, everything ran; no test was skipped by the accommodations. `P` = `~/.anjir/venv/bin/python -B`; `U(file, method)` = `P -m unittest discover -s tests -t tests -p file.py -k method < /dev/null`.

### Baseline (original production, no changes)

| Command | Exit | Key output |
| --- | ---: | --- |
| `U(test_pi_adapter)` | 0 | `Ran 10 tests … OK` |
| `U(test_notices)` | 0 | `Ran 34 tests … OK` |
| `U(test_occupancy)` | 0 | `Ran 34 tests … OK` |
| `U(test_handoffs)` | 0 | `Ran 52 tests … OK` |
| `P -m unittest discover -s tests -t tests` (full) | 0 | **`Ran 805 tests in 176.302s` / `OK`** — matches base 805 |

### Task 1 (plan steps 1–5, applied literally: n01/n02 added first, then the adapter edit)

| Command | Exit | Key output |
| --- | ---: | --- |
| `U(test_pi_adapter, test_n01_system_heads_to_pi_deliver)`, original adapter | 1 | `Ran 1`; `ERROR` at first delivery: `AnjirError: pi deliver needs an anjir envelope head` (original refusal, as planned) |
| `U(test_pi_adapter, test_n02_head_classes)`, original adapter | 0 | `Ran 1 … OK` (existing-behavior pin, as planned) |
| Adapter edit applied: `uuid` import, `_SIDE_HEAD_RE`/`_side_head`, `deliver` branch, `header` variable — byte-for-byte the plan's code |
| `U(test_pi_adapter, test_n01_system_heads_to_pi_deliver)`, fixed | 0 | `Ran 1 … OK` (release notice id/header/text, waive, profile `head:pm#m-`, handoff `head:x@p#m-`, identical-profile distinct ids, no-ack `OSError: pi ack deadline exceeded`) |
| `U(test_pi_adapter, test_n02_head_classes)`, fixed | 0 | `Ran 1 … OK` (3 refusals incl. `""`/`None`, live endpoint, conv pin) |
| `U(test_pi_adapter)` | 0 | `Ran 12 tests … OK` (plan: 12) |
| `U(test_notices, test_undeliverable_notice_is_recorded_not_raised)` | 0 | `Ran 1 … OK` (control) |

Mutations (each: apply literal edit → run → record → restore exact fixed file → rerun):

| Row | Command | Mutant | Restore |
| --- | --- | --- | --- |
| `_SIDE_HEAD_RE` branches → `(?!)` guards | `U(test_pi_adapter, test_n01…)` | 1, `Ran 1`, `FAILED (errors=1)`: `AnjirError: pi deliver needs an anjir envelope head` at the profile delivery; notice/waive passed first; **no IndexError** (3 groups retained) — as planned | 0, `Ran 1 … OK` |
| uuid suffix → `f"head:{s}"` | same | 1, `Ran 1`, 1 failure: `assertTrue(got[2]['id'].startswith('head:pm#m-'))` → `False is not true` | 0, `Ran 1 … OK` |
| notice id → `"notice"` | same | 1, `Ran 1`, 1 failure: `'notice' != 'm-af90476b64ac'` | 0, `Ran 1 … OK` |
| refusal guard → `side = "", "unknown"` | `U(test_pi_adapter, test_n02_head_classes)` | 1, `Ran 1`, 4 failures: 3× `AnjirError not raised` (live endpoint) + captured-`unknown`-line list mismatch (see finding 2) | 0, `Ran 1 … OK` |
| conv extraction swap `m.group(2), m.group(1)` | `U(test_pi_adapter, test_p04_deliver)` | 1, `Ran 1`, 1 failure: `'c1' != 'm-1'` | 0, `Ran 1 … OK` |

### Task 2 (n03/n04 in `TestNotices`, plan fixture + bodies verbatim)

| Command | Exit | Key output |
| --- | ---: | --- |
| `U(test_notices, test_n03_flush_to_pi_sends_notice)`, fixed | 0 | `Ran 1 … OK` (Pi sender flushed back to Pi; row `(anjir, notice, 0, sent, None, pip)`; socket id/header/text; `notices` back-reference `(nid, now)`; hops unchanged; `fake.sent` clean) |
| `U(test_notices, test_n04_flush_to_pi_notices_are_sent_once)`, fixed | 0 | `Ran 1 … OK` (dedup, suppression inside NOTICE_RATE, delivery at +301 s with ids `[nid, nid2]`, back-references, hops, pending 0) |
| Same two, separate scratch tree, **original adapter** | 1 / 1 | `Ran 1` each: `('anjir','notice',0,'failed',None,'pip') != (…'sent'…)` and `'failed' != 'sent'` — exactly the plan's red mechanism |
| Same two, scratch with fixed adapter restored | 0 / 0 | `Ran 1 … OK` each |
| `U(test_notices)` | 0 | `Ran 36 tests … OK` (plan: 36) |
| `U(test_pi_adapter)` | 0 | `Ran 12 … OK` |

### Task 3 (n07 in `TestProfileDelivery`)

| Command | Exit | Key output |
| --- | ---: | --- |
| `U(test_occupancy, test_n07_send_profile_to_pi_delivers)`, fixed | 0 | `Ran 1 … OK` (real `occupancy`+`send_profile`; `head:dev#m-` id, `[anjir profile seat=dev] ` header, `profile_sent` event, stdout line) |
| Same, separate scratch, original adapter | 1 | `Ran 1`: `AssertionError: False is not true` at the `send_profile` success assertion — as planned |
| Same, fixed adapter restored | 0 | `Ran 1 … OK` |
| `U(test_occupancy)` | 0 | `Ran 35 tests … OK` (plan: 35) |

### Task 4 (n08 in `TestWrap`; frozen gate)

| Command | Exit | Key output |
| --- | ---: | --- |
| `U(test_handoffs, test_n08_seat_handoff_to_pi_delivers)`, fixed | 0 | `Ran 1 … OK` (real `write_handoff` + re-key + `_deliver_seat_handoff`; `head:pi2seat@p#m-` id, `[anjir handoff seat=pi2seat@p] ` header, `HANDOFF-BODY` in text, state `claimed`, no `handoff_delivery_failed`, stdout line) |
| Same, separate scratch, original adapter | 1 | `Ran 1`: `AssertionError: False is not true` at the `_deliver_seat_handoff` success assertion — as planned |
| Same, fixed adapter restored | 0 | `Ran 1 … OK` |
| `U(test_handoffs)` | 0 | `Ran 53 tests … OK` (plan: 53) |
| `U(test_pi_adapter)` | 0 | `Ran 12 … OK` |
| `P scripts/verify_frozen_items.py < /dev/null` | 0 | `OK: 15 frozen items byte-identical to e0129c1` |

### Final suite and self-checks (scratch tree, Tasks 1–4 applied)

| Command | Exit | Key output |
| --- | ---: | --- |
| `P -m unittest discover -s tests -t tests < /dev/null` | 0 | **`Ran 811 tests in 191.299s` / `OK`** — matches the plan's final expected count exactly |
| `P scripts/traceability.py docs/plans/2026-10-16-anjir-pi2.md docs/plans/2026-10-16-anjir-pi2.md < /dev/null` | 0 | `OK: 4 requirements, 6 criteria, 6 tasks` |
| `git diff --check < /dev/null` | 0 | clean |
| `rg -n 'notice_head\|system_head_id' anjirlib tests` | 1 | no matches (revision-2 helpers absent, as the plan states) |
| `-k test_n05_absent_method_check` (missing-method control) | 5 | `NO TESTS RAN` — confirms the plan's Global-Constraints claim |
| `git status --short` (scratch, after all tasks) | 0 | exactly `M anjirlib/core/adapters.py`, `M tests/{test_pi_adapter,test_notices,test_occupancy,test_handoffs}.py` — the plan's declared file set, nothing else |

`scripts/release.sh` usage (`VERSION SLICE-CODE`) and `scripts/gate.sh` usage (`SLICE SCRATCH REF EXPECTED_TESTS [OVERRIDE]`) match the Task 5/6 command shapes; the commands themselves are pm-owned and were not executed.

## Facts not verified

- No live Pi/VPS injection, TypeScript runtime behaviour, busy-turn queue timing or duplicate-id handling in the real extension was exercised (brief forbids live sessions/network); the extension source was read (`anjir.ts:86-101` id/header/text validation and dedup, `:38-39` verbatim header/id, `:170-174` byte-equal text match) and is consistent with the plan's claims, but only the Python socket/ack/caller contracts are execution-proven. Live confirmation stays QA-owned per the plan.
- The author's own dry-run logs under `.devrun/pi2/facts/plan-3/` were read but not re-validated line by line; this seat re-derived every claim independently (the table above).
- Tasks 5–6 (pm host gate at 811, first-pass/code review/QA, commits, `release.sh 0.24.1`, PR) were not executed — pm scope.
- The no-install/no-network constraint was kept; mutmut remains unavailable and unneeded (class-(b) manual mutations only, all five executed here).

OK
