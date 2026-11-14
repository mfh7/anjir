# PI2 QA (Terra) round 1

- R1 — pass: real socket/ack caller verifiers `test_n03_flush_to_pi_sends_notice`, `test_n04_flush_to_pi_notices_are_sent_once`, `test_n07_send_profile_to_pi_delivers`, and `test_n08_seat_handoff_to_pi_delivers` each exited 0, `Ran 1 test ... OK` (logs `devrun-review/test_*.stderr`). They exercise notice sent/status/back-reference/rate suppression, profile success event, and handoff claimed state through `Pi.deliver`, not copied literals. Live evidence independently confirms profile/handoff injection and sent notices: `devrun-facts/qa-mac/events.jsonl:1-13`; notice rows/status in `capture.md:139-156,162-171`.
- R2 — pass: `test_n01_system_heads_to_pi_deliver` exited 0, `Ran 1 test in 10.318s, OK` (`devrun-review/test_pi_adapter-test_n01_system_heads_to_pi_deliver.stderr`). Its assertions at `tests/test_pi_adapter.py:775-815` retain `m-af90476b64ac`, preserve waive id/text, generate `head:<seat>#m-...`, and prove repeated identical profiles use distinct ids. Live profile ids also differ (`events.jsonl:1,4`); duplicate-id replay was acked without an added event or transcript text (`capture.md:208-213`).
- R3 — pass: `test_n02_head_classes` exited 0, `Ran 1 test in 0.225s, OK` (`devrun-review/test_pi_adapter-test_n02_head_classes.stderr`). `tests/test_pi_adapter.py:824-841` first publishes an accepting endpoint, then pins refusal of arbitrary, empty, and None text with `pi deliver needs an anjir envelope head`, while preserving normal conv id/header. Production branch is narrowly enumerated at `anjirlib/core/adapters.py:130-142,198-242`.
- R4 — pass: diff `46be1ed..HEAD` changes only Pi parsing/delivery plus six PI-focused tests; no extension, producer, Claude, or Codex production path changed. Existing Pi socket ack/deadline remains at `anjirlib/core/adapters.py:214-242`; `n01` proves no-ack raises `pi ack deadline exceeded`; n04 proves rate/dedup behavior. Full suite passed: `~/.anjir/venv/bin/python -B -m unittest discover -s tests -t tests < /dev/null` exit 0, `Ran 811 tests in 187.308s`, `OK` (`devrun-review/full-suite.stderr`; stderr separated from stdout).

- Hands-on A (profile registration) — pass: captured command `capture.md:36` is followed by accepted/injected/turn_done for `head:dev#m-c86e1d989bcd` at `capture.md:39-41` / `events.jsonl:1-3`; the raw Pi transcript contains the profile system message at `pi-session.jsonl:9`.
- Hands-on B1 (write handoff) — pass (setup): captured command `capture.md:65`; its B1 output records open handoff `w-aa5ce224dbb1` (capture lines 66-70), providing the later real delivery input.
- Hands-on B2 (profile plus handoff on re-register) — pass: captured command `capture.md:72`; raw events show distinct profile id and handoff id, then injected and turn_done (`events.jsonl:4-9`), and the raw transcript carries the handoff body unchanged (`pi-session.jsonl:28-29`). Capture output records the handoff `claimed` state (`capture.md:84-96`).
- Hands-on C (dead-recipient probe) — pass as a negative setup/control: captured command `capture.md:98` produced `failed not_alive` (`capture.md:99-127`) and no Pi notice; it correctly does not claim notice delivery.
- Hands-on E (seen/no-reply notice) — pass: captured command `capture.md:134`; capture records notice row `m-83d9c1156884` status `sent` and notice tracking (`capture.md:139-156`), raw events record injected/turn_done (`events.jsonl:10-11`), and raw Pi transcript contains the complete notice (`pi-session.jsonl:38`). This directly demonstrates the `m-af90476b64ac` defect class fixed in a live Pi session.
- Hands-on F (expired notice and rate suppression) — pass: raw capture records `notice_suppressed` at +57 seconds and the expired notice sent after the 300-second window (`capture.md:162-174`); raw events show injection/turn_done for `m-3a14acba4c8f` (`events.jsonl:12-13`) and transcript contains it (`pi-session.jsonl:40`).
- Hands-on G (extension duplicate identity) — pass: captured socket request/reply has `{"ok":true,"id":"head:dev#m-0961623122fe"}` (`capture.md:208-211`); the subsequent check reports 13 events before/after and zero `DUPLICATE-HEAD resend` transcript occurrences (`capture.md:213-217`).

## Findings

- No blocking, major, or minor findings. Test warnings were pre-existing `ResourceWarning` output during the otherwise successful full-suite run and do not evidence a PI2 regression.

OK

## pm note (2026-10-17 00:13 WIB)

Run `terra-qa1-pi2`, `openai/gpt-5.6-terra` via Pi, `r-2aeead764f93`, 5.5 min, exit 0, copy at `3c93a79`. Verdict `OK`, no findings; nothing to answer. QA closed.
