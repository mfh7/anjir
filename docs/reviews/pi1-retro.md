# PI1 retro (pm report, 2026-10-16)

Rules: docs/process.md §2.18.

## Outcome

PI1 (Pi day-0: a Pi session talks with anjir both ways) is PR-ready on branch `pi`, base `9281e30` (0.23.0). Delivered: the `Pi` adapter (facts, liveness, delivery-state parser, socket delivery), `register --harness pi`, the `PI_SESSION_ID` identity paths, the `pi-<id8>` default name, and the one extension `pi-extension/anjir.ts`. Suite 789 -> 805 (16 named methods). Code review closed at Sol round 3 (`OK`), QA closed at Terra round 4 (`OK`), including hands-on runs on the Mac (AC15) and the VPS `dev` account (AC16, AC24). Release 0.24.0 by `scripts/release.sh`; merge and tag wait for the user. After the merge: the official install path on the VPS `dev` account (decision row 2026-10-16, user 13:35 WIB).

## Seat-run data

Verbatim `anjir metrics pi1` (`.devrun/pi1/metrics-pi1.txt`, not recomputed):

# Seat runs: pi1

Runs: 27 (open: 0). Projects: 1. First start: 2026-10-15 14:55. Last end: 2026-10-16 14:05. Wall: 1389.9 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 4 | 12.7 | 198.9 | 1 | 3 | 0 | 0 | 0 | 0 |
| plan | 7 | 39.5 | 702.5 | 2 | 3 | 0 | 2 | 0 | 0 |
| develop | 6 | 170.9 | 202.3 | 0 | 0 | 0 | 6 | 0 | 0 |
| first-pass | 1 | 54.6 | 54.6 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | 5 | 121.5 | 136.0 | 1 | 0 | 0 | 4 | 0 | 0 |
| qa | 4 | 13.8 | 48.4 | 0 | 0 | 0 | 4 | 0 | 0 |
| total | 27 | 413.1 | 1389.9 | 4 | 6 | 0 | 17 | 0 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | claude-opus-5-5 | 4 | 12.7 | 1 | 3 | 0 | 0 | 0 | 0 |
| plan | plan-author | zai/glm-5.3 | 1 | 11.2 | 0 | 0 | 0 | 1 | 0 | 0 |
| plan | plan-review | claude-opus-5-5 | 2 | 13.7 | 0 | 2 | 0 | 0 | 0 | 0 |
| plan | plan-review | openai/gpt-6.1-sol | 4 | 14.6 | 2 | 1 | 0 | 1 | 0 | 0 |
| develop | developer | kenari/deepseek-v4-1-flash | 6 | 170.9 | 0 | 0 | 0 | 6 | 0 | 0 |
| first-pass | code-review | kenari/glm-5-3-flash | 1 | 54.6 | 0 | 0 | 0 | 1 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 1 | 4.5 | 1 | 0 | 0 | 0 | 0 | 0 |
| code-review | code-review | openai/gpt-6.1-sol | 2 | 4.6 | 0 | 0 | 0 | 2 | 0 | 0 |
| code-review | developer | kenari/deepseek-v4-1-flash | 2 | 112.4 | 0 | 0 | 0 | 2 | 0 | 0 |
| qa | luna-maya | openai/gpt-5.6-terra | 4 | 13.8 | 0 | 0 | 0 | 4 | 0 | 0 |

## Runs

| Id | Phase | Seat | Model | Start | End | Min | Exit | Verdict | Verdict line | Override |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| r-66f0fe66dfee | spec | fabian | claude-opus-5-5 | 2026-10-15 14:55 | 2026-10-15 14:58 | 3.7 | 0 | blocking | blocking: the follow-up `injected`/`turn_done` trigger is unspecified and contra |  |
| r-6e8f1a0f2df3 | spec | fabian | claude-opus-5-5 | 2026-10-15 16:22 | 2026-10-15 16:26 | 3.6 | 0 | blocking | blocking: the follow-up `injected` rule rests on spike evidence that doesn't sho |  |
| r-c3533ad7e032 | spec | fabian | claude-opus-5-5 | 2026-10-15 17:47 | 2026-10-15 17:50 | 3.0 | 0 | blocking | blocking: the `unmatched` mark that N1 relies on has nowhere to render: `status` | claude-two-blocks: §2.2 design review of PI1 spec components (a) injected rule and (b) harness order recorded in docs/decisions.md at 8eb001a |
| r-2ae31fbd56d9 | spec | fabian | claude-opus-5-5 | 2026-10-15 18:11 | 2026-10-15 18:14 | 2.5 | 0 | ok | OK | claude-two-blocks: PI1 second §2.2 design review of component (a) unmatched display recorded in docs/decisions.md at aa0c3bb |
| r-0d3c382e19d6 | plan | plan-review | claude-opus-5-5 | 2026-10-15 18:43 | 2026-10-15 18:51 | 8.5 | 0 | blocking | blocking: Task 1 `Pi.is_alive` uses `os.path.exists`, which turns a permission e |  |
| r-77826ee68810 | plan | plan-review | claude-opus-5-5 | 2026-10-15 20:54 | 2026-10-15 21:00 | 5.2 | 0 | blocking | blocking: the socket test fixtures (`test_p03`, `test_p04`, `test_p13`) build Un |  |
| r-13d87639feee | plan | plan-review | openai/gpt-6.1-sol | 2026-10-15 22:08 | 2026-10-15 22:10 | 2.6 | 0 | blocking | blocking: Task 1 explicitly claims `stale` before STALE_AFTER on unreadable fact |  |
| r-bf1770be4f0a | plan | plan-review | openai/gpt-6.1-sol | 2026-10-15 23:07 | 2026-10-15 23:08 | 0.6 | 0 | ok | OK |  |
| r-54e8f3f5cc60 | plan | plan-review | openai/gpt-6.1-sol | 2026-10-16 06:01 | 2026-10-16 06:12 | 10.9 | 0 | none |  |  |
| r-e73515e94261 | plan | plan-author | zai/glm-5.3 | 2026-10-16 06:13 | 2026-10-16 06:24 | 11.2 | 0 | none |  |  |
| r-9ae75cb8964d | plan | plan-review | openai/gpt-6.1-sol | 2026-10-16 06:25 | 2026-10-16 06:25 | 0.5 | 0 | ok | OK |  |
| r-6872b1e27bce | develop | developer | kenari/deepseek-v4-1-flash | 2026-10-16 06:29 | 2026-10-16 06:58 | 28.3 | 0 | none |  |  |
| r-2c5f3d6b7ca9 | develop | developer | kenari/deepseek-v4-1-flash | 2026-10-16 07:10 | 2026-10-16 07:37 | 26.8 | 0 | none |  |  |
| r-1e2cb4e88eee | develop | developer | kenari/deepseek-v4-1-flash | 2026-10-16 07:41 | 2026-10-16 08:41 | 60.0 | 0 | none |  |  |
| r-968ed4962678 | develop | developer | kenari/deepseek-v4-1-flash | 2026-10-16 08:46 | 2026-10-16 09:01 | 15.2 | 0 | none |  |  |
| r-0668fca1e503 | develop | developer | kenari/deepseek-v4-1-flash | 2026-10-16 09:06 | 2026-10-16 09:36 | 30.3 | 0 | none |  |  |
| r-77d14134fe27 | develop | developer | kenari/deepseek-v4-1-flash | 2026-10-16 09:41 | 2026-10-16 09:52 | 10.2 | 0 | none |  |  |
| r-b42d70e89ee0 | first-pass | code-review | kenari/glm-5-3-flash | 2026-10-16 10:03 | 2026-10-16 10:57 | 54.6 | 0 | none |  |  |
| r-33ddc7204b91 | code-review | code-review | claude-opus-5-5 | 2026-10-16 10:58 | 2026-10-16 11:03 | 4.5 | 0 | ok | OK |  |
| r-2a576211540f | code-review | developer | kenari/deepseek-v4-1-flash | 2026-10-16 11:05 | 2026-10-16 12:23 | 78.2 | 0 | none |  |  |
| r-bb7f29944d22 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-16 12:28 | 2026-10-16 12:31 | 2.6 | 0 | none |  |  |
| r-d6ac3792ecef | code-review | developer | kenari/deepseek-v4-1-flash | 2026-10-16 12:32 | 2026-10-16 13:06 | 34.2 | 0 | none |  |  |
| r-8181522b2ec6 | code-review | code-review | openai/gpt-6.1-sol | 2026-10-16 13:12 | 2026-10-16 13:14 | 2.1 | 0 | none |  |  |
| r-7dd084500197 | qa | luna-maya | openai/gpt-5.6-terra | 2026-10-16 13:16 | 2026-10-16 13:22 | 6.0 | 0 | none |  |  |
| r-039de0eda362 | qa | luna-maya | openai/gpt-5.6-terra | 2026-10-16 13:42 | 2026-10-16 13:47 | 4.3 | 0 | none |  |  |
| r-a224c134af32 | qa | luna-maya | openai/gpt-5.6-terra | 2026-10-16 13:59 | 2026-10-16 14:01 | 1.8 | 0 | none |  |  |
| r-4e85e3763c01 | qa | luna-maya | openai/gpt-5.6-terra | 2026-10-16 14:03 | 2026-10-16 14:05 | 1.7 | 0 | none |  |  |

## Unrecorded runs

- pm-driven hands-on runs (no seat run): Mac AC15 session `01a1435f-8155...` in the user's pane; VPS sessions `01a1436d` to `01a14385` on the `dev` account; their records are `.devrun/pi1/facts/qa-ac15-mac/` and `.devrun/pi1/facts/qa-ac16-vps/`. The VPS AC24 probes ran under `anjir seat-run` in the isolated QA home (`r-ff40fda44b4d` error: no kenari key in a plain ssh shell; `r-6a0a4689c58b` exit 0); they are in that home's ledger, not in the metrics above.

## Commits

- `ac5fc0d` docs(pi1): intent PI1 (Pi day-0), roadmap row, frozen anjir-pi reference docs
- `068cf0a` docs(pi1): design-note checks and pre-spec spike
- `675e267` docs(pi1): pre-spec spike result (Pi 1.2.0 extension API facts)
- `d124818` docs(pi1): design note revision 2 (note review round 1 answered), evidence copies, routing decisions
- `4bbbd7d` docs(pi1): design note revision 3 (note review round 2 answered)
- `c6a2ec5` docs(pi1): record PM design review for the Pi adapter (two blocking rounds, §2.2)
- `bf25e23` docs(pi1): design note revision 4 (round 3 answered, second §2.2 design review first)
- `905a3a3` docs(pi1): note review round 4 OK; seat and kenari rule decision rows; note hash
- `5513a7f` spec(pi1): revision 1 proposed (kenari/glm-5-3 author, 75 min, $1.11; 14 R, 22 AC, traceability OK)
- `e8bbb98` docs(pi1): BA round 1 blocking, spike 2 evidence, pm answers and harness-order decision
- `4df57fc` spec(pi1): revision 2 resolves BA round 1 findings 1-12 (kenari/glm-5-3, 71 min incl. one -c resume, $1.30; 14 R, 23 AC, traceability OK)
- `514cd4d` docs(pi1): BA round 2 blocking; corrected harness-order decision; two wrong pm answers recorded
- `01e96cf` docs(pi1): spike 3 evidence and pm answers to BA round 2
- `b399d48` spec(pi1): revision 3 resolves BA round 2 N1-N7 (kenari/glm-5-3, 18 min, $0.28; 14 R, 24 AC, traceability OK)
- `f66fc2f` docs(pi1): record the §2.2 design review of the spec after two BA blocks, and the deviation
- `62cd756` docs(pi1): BA round 3 blocking, second design review on the unmatched display, pm answers
- `e572e4e` spec(pi1): revision 4 resolves BA round 3 findings 1-5 (zai/glm-5.3, 15 min; 14 R, 24 AC, traceability OK)
- `91b2905` docs(pi1): BA round 4 OK on spec revision 4; three minors as binding plan inputs U1-U3
- `8bddaec` docs(pi1): record reviewed spec revision 4 hash
- `52131a0` docs(pi1): plan inputs (baseline 789, expected 805, written-ahead) and plan author route
- `7bccccb` plan(pi1): revision 1 (kenari/glm-5-3, 24 min, $0.82; 8 tasks, traceability OK)
- `2b89dde` docs(pi1): plan review round 1 blocking (1 blocking, 5 major, 10 minor); answers pending
- `fd56bce` docs(pi1): pm answers to plan review round 1 (16 accepted, verified in so-tip + 3 probes)
- `d61cc6a` docs(pi1): plan code blocks are reference only (§2.12); revision 2 rerun
- `94fdb3d` docs(pi1): plan reviews skip the reference code blocks (user 19:40 WIB)
- `9fcb0c5` docs(pi1): correct pm answer 3 (spec test paths stay; split via mutmut test selection)
- `5645806` plan(pi1): revision 2 (16 pr-1 findings + answer 3 correction; code blocks reference only)
- `f7d83c5` docs(pi1): plan review round 2 blocking (1/5/3) + pm answers (9 accepted)
- `1881642` plan(pi1): revision 3 (9 pr-2 findings + fixture probes under unittest and pytest)
- `64f9cbe` docs(pi1): plan review round 3 blocking (1/2/0, Sol via Pi) + pm answers (3 accepted)
- `fb7dcec` docs(pi1): round 3 findings 2-3 out of scope (code), probe rule withdrawn; GLM/Kimi routing row
- `3a3f509` plan(pi1): revision 4 (round 3 finding 1 prose fix; probe claims -> named dry-run assumptions)
- `fb96c99` docs(pi1): plan review round 4 OK (Sol via Pi); plan revision 4 approved
- `2c227fa` docs(pi1): PM step 0 on SO result (blocking F1) + pm answers; AC22 verifier row
- `17b6219` plan(pi1): revision 5 (step 0 F1-F4 on the SO result)
- `108ae03` docs(pi1): plan review round 5 OK; plan revision 5 approved, step 0 complete
- `b9d64d7` feat(pi1): Task 1 Pi adapter (facts, liveness, delivery-state parser)
- `5c3a2ca` feat(pi1): Task 2 Pi.deliver (socket line, ack, send-path states)
- `b7324e1` feat(pi1): Task 3 register_pi, CLI --harness pi, caller_session Pi arm
- `76871b9` feat(pi1): Task 4 caller identity (from_env, _caller_row, _caller_name, whoami, PI_SESSION_ID marker)
- `d72bc3c` feat(pi1): Task 5 views default name, facade re-exports, owner map, MOVED
- `4ecad6f` feat(pi1): Task 6 Pi extension pi-extension/anjir.ts (Steps 1-2)
- `7291957` docs(pi1): first pass round 1, code review round 1 and pm answers
- `8a0d4d7` fix(pi1): code review round 1 fixes (M1-M4, m1-m3, FP5, FP7, FP8)
- `10a7b1f` docs(pi1): code review round 2 (Sol, blocking R2-1) and pm answers
- `f1a9505` fix(pi1): code review round 2 fixes (R2-1 parser order, R2-2 one deadline)
- `4d3206f` docs(pi1): Pi 1.3.0 upgrade on VPS and Mac, impact check
- `da9fa1e` docs(pi1): code review round 3 (Sol, OK, R2-1/R2-2 resolved)
- `2d5a150` docs(pi1): QA round 1 (Terra, OK) and AC15 Mac hands-on evidence
- `4860bd1` docs(pi1): AC16/AC24 VPS hands-on evidence (pm-captured)
- `299fe99` docs(pi1): QA round 2 (Terra, blocking on hands-on evidence) and pm answers
- `5c0609b` docs(pi1): QA round 3 (Terra, AC16 blocking) and pm answers
- `a4a5189` docs(pi1): QA round 4 (Terra, OK, AC16 resolved)

## Review trail

First pass GLM 5.3 Flash (`fp-1-glm-flash.md`, FP1-FP8); code review Opus round 1 (`cr-1-opus.md`, `OK` with M1-M2 major) -> fix run 1 `8a0d4d7`; Sol round 2 (`cr-2-sol.md`, `blocking` R2-1) -> fix run 2 `f1a9505`; Sol round 3 (`cr-3-sol.md`, `OK`). QA Terra round 1 (`qa-1-terra.md`, `OK` non-hands-on), round 2 (`blocking`: hands-on claims without raw records), round 3 (`blocking`: AC16 resume and `/new` commands outside the capture), round 4 (`OK`). pm answers: `cr-1-pm-answers.md`, `cr-2-pm-answers.md`, `qa-2-pm-answers.md`, `qa-3-pm-answers.md`.

## Baseline comparison

Base suite 789 (SO result, step 0) -> 805 after Task 5, unchanged through both fix runs (subtests only). Frozen items: 15 byte-identical to `e0129c1` at every gate.

## Process lessons

1. The recorder reads `verdict=none` for every Pi-harness run (Sol, Terra, DeepSeek, GLM Flash) although each report ends with `OK` or `blocking:`; the metrics above therefore show 17 `none`. The pm took each verdict from the report. Candidate fix: the seat-run verdict reader learns Pi `--mode json` output (FA backlog).
2. pm-driven hands-on evidence must be raw and timestamped from the start: two QA rounds were spent because the pm reported observations from its own transcript and later sent lifecycle commands outside the capture.
3. A long remote script failed in cascade three times (`pi -c` resumed the newest session file, a fresh session without a message has no file to resume, an empty handle, a wrong `seat-run` phase). One step per call with a check after each worked at once.
4. `pi --list-models` does not list extension providers; the pm concluded wrongly that the VPS Pi had no kenari provider until the user corrected it. Plain ssh shells lack the tmux environment (`KENARI_PI_KEY`).
5. A pm command wrote a stray `/tmp/pi1qa-before` on the VPS outside the agreed paths.

## Plan ambiguities

Verbatim `.devrun/pi1/plan-ambiguities.md`:

# Plan ambiguities / assumptions — Task 1

- none

## Line-number drift found against the plan's Task 1 citations
- Plan Task 1 Step 1 item 10 cites "`TestB2aStates.setUp` — so-tip `tests/test_send.py:292-310`". On this SO result `class TestB2aStates(Base):` is at `tests/test_send.py:294` (the class body to `:312`). The shift is +2; the code is as the plan describes and the test uses it as it is.
- All other Task 1 line facts re-checked on this commit match, with one off-by-one: `views.reply_state`'s pre-window `unacked` return is at `views.py:107-108` (the plan's pr-3 correction cites `:106-108`; `:104` is the `delivery_state` call and `:105-106` its `if ds: return ds`), and the busy fallback is `:109-119` as cited. `adapters.py` `_home:18`, `_read_from:44-59`, `claude_delivery_state:62-76`, `DELIVERY_PARSERS:91`, `_log_size:256-265`, `_socket_accepts:268-278`, `_alive_cached:281-292`, `ADAPTERS:295`; `send.py` offset record `:120-123`, retry `:135-143`, `deliver` call `:137`; `tests/support.py` `run_main:596`; `tests/test_adapters.py:60-90` (short-path socket test) unchanged.

## Assumptions (named, checked at implementation)
- Dead-pid fixture (plan ambiguity 6): `test_p03_liveness` spawns a child that exits, `wait()`s it, and asserts `os.kill(pid, 0)` raises `ProcessLookupError` immediately before the call; if the pid was reused it skips the subtest. On this run it did not flake (test_p03 ran `OK`, not skipped).
- The class-(a) `-k` deselection behaved as the plan's plain-pytest probe recorded inside the mutmut copy: the mutmut run completed 808/808 with no selection error, and the same selection under `uvx --python 3.12 --with pytest` gave `8 passed, 1 deselected`.
- `test_p15`'s in-test-adapter row: `anjir.send` returned `(msg_id, {"piseat": "sent"})` and recorded `recipient_log_offset`; `views.reply_state` gave `unacked` fresh (also with unparsable facts) and `stale` past `STALE_AFTER`, per the pr-3-corrected clause.

## Task 2 — line-number drift and assumptions

### Line-number drift found against the plan's Task 2 citations (Task 1 added ~87 lines to `adapters.py`, so citations after `:88` moved; recorded per the brief)
- Plan Task 2 Files cites "`_read_from` at `:44-59`" — matches (`adapters.py:44`).
- Plan Task 2 Files cites "`Claude.deliver` framing at `:137-142`" — on this tree `Claude.deliver` is at `:248-254` (the plan's number is the pre-Task-1 so-tip number; Task 1 inserted the Pi block before `Claude`). Code is as the plan describes (`json.dumps` one object, trailing `"\n"`).
- Plan Task 2 Files cites "`envelope_header` at `anjirlib/core/envelope.py:55-57`" — matches (`:55`).
- Plan Task 2 Files cites "`build_envelope` head at `envelope.py:12`" — matches.
- Plan Task 2 Files cites "`send.py:120-123` the offset record, `send.py:135-143` the single retry, `send.py:137` `envelope + "\n\n" + text`" — matches (`:120`, `:135-143`, `:137`).
- Plan Task 2 Interfaces says `re` is "already imported at `adapters.py` top (so-tip `:6`)" — matches (`:6`).
- Plan Task 2 Step 5's stanza cites the class-(a) mutmut selection as Task 1; unchanged.
- Task 1's own drift note (`.devrun/pi1/plan-ambiguities.md`, Task 1 section) already records that all citations after `:88` moved; no Task 2 citation is wrong about the code, only shifted.

### Assumptions (named, checked at implementation)
- The socket framing round-trip (one JSON line, escaped, multi-line body whole) and the no-ack path (a socket timeout on `makefile().readline()` is an `OSError`) were checked with a throwaway probe under `.devrun/pi1/probe_p04.py` and `probe_p04b.py` before writing the test.
- The fake injector reader accepts in a loop and ignores connections that close without a line (pr-2 finding 4), so the `send.send` `is_alive` probe connect does not consume the accept that the delivery needs; it counts lines, not connections.
- `test_p04_deliver` uses two real 10-second ack deadlines (subtests 4 and 7); the focused run takes ~31 s. That is the plan's stated deadline ("a server that reads the line but never acks within the deadline"), not a new one; no literal deadline was changed.
- The direct framing subtests (1) and (5) synchronise on the reader's `wait_for(n)` before asserting, so the class-(b) manual mutant (return after `sendall`) is killed deterministically by the ack-rule assertion (subtest 4) rather than by a reader race on subtest (1). No test method was added; the count stays 800.

## Task 3 — line-number drift and assumptions

### Line-number drift found against the plan's Task 3 citations
- Plan Task 3 Files cites `handle_for` at `:358-370` with the `base = …` line at `:369` — matches (`sessions.py:358`, `:369`).
- Plan Task 3 Files cites `register_claude` at `:438-465` (`validate_new_handle` `:432-435` called at `:457`) — matches (`:438`, `:432`, `:457`).
- Plan Task 3 Files cites `caller_session` at `:468-473` — matches (`:468`).
- Plan Task 3 Files cites `register_operation_data` at `:512-530`, `upsert_session` at `:321-347`, `_bind_session` at `:373-399` — all match (`:512`, `:321`, `:373`).
- Plan Task 3 Files cites the CLI register arm at `:688-710` and the parser at `:413` — matches (`cli/main.py:688`, `:413`).
- Plan Task 3 Step 1 item 1 cites the Codex `ValueError` at SO-result `sessions.py:522-523` — on this HEAD the pair is `:520-521` (`if harness == "codex":` at `:520`, the `raise ValueError(...)` at `:521`); the code is as the plan describes, the citation is off by +2. Used as it is.
- No other drift in any Task 3 citation on this clone (the base is the SO result the plan was substituted against): `handle_for` `:358`, base line `:369`; `_free_handle` `:350`; `_bind_session` `:373`; `validate_new_handle` `:432` called at `:457`; `register_claude` `:438`; `caller_session` `:468`; `SESSION_ROW_FIELDS` `:496` with the docstring `:499-503`; `register_operation_data` `:512`; `upsert_session` `:321`; CLI register arm `:688`; parser `:413`.

### Assumptions (named, checked at implementation)
- **`PI_SESSION_ID` isolation.** Task 4 appends `PI_SESSION_ID` to `protocol.HARNESS_ENV_MARKERS`; until then the shared `support.py` isolation wrapper (`_ISOLATED_ENV_NAMES = HARNESS_ENV_MARKERS + ("TMUX","TMUX_PANE")`) does **not** clear `PI_SESSION_ID`, so a Pi-hosted run (this run's own process sets it) leaks it into the `caller_session` and register subtests. `PiRegBase.setUp` pops `PI_SESSION_ID` and restores it in cleanup, and `run_main` clears all three markers before applying `env`. Recorded here because the plan's `run_main` shape (SO-result `tests/support.py:596-603`) clears only the two markers the code read before PI1.
- **Seat roster fixture.** `occupancy.is_installation_seat` resolves through `config.effective`; an `actors` list whose actors have no `model` (or `model="auto"`) makes the roster invalid (`roster_error: actors.<id>.model must be a model id other than auto`), so the fixture's seat roster names `model="gpt-6-luna"` for its actor. The SO-result seat fixture shape is otherwise as `tests/test_occupancy.py`'s `ActorBase` writes it.
- **`register_pi` non-seat NAME.** The plan says a non-seat `name` with `--actor` is exit 2 and otherwise the name becomes the handle with `release=True`; both are asserted, including that a later non-seat NAME ends a seat occupancy (`release=True`) while a no-name re-registration keeps it (`release=False`).
- **The `handle_for` three survivors.** mutmut_17/18 (SQL keyword case) and mutmut_21 (`Row["NAME"]`) are SQLite-equivalent; justified in `.devrun/pi1/facts/task-3-mutmut.txt`, not killed. They are in the pre-existing socket branch the task did not change.
- **Class-(a) selection.** The `-k "not test_p12_marker_and_default_name and not test_p13_views"` clause names methods not yet written; the mutmut run completed 1391/1391 with no selection error, so the dry-run assumption holds.
- **`test_p09` projection vs stored row (F2).** The `register_operation_data` projection asserts `harness == "pi"` and the seven-field set only; `socket is None` is asserted on the stored row via `session_by_native`, as the plan's F2 split requires. No `anjirlib/api/ops_sessions.py` change.

## Task 4 — line-number drift and assumptions

### Line-number drift found against the plan's Task 4 citations
- Plan Task 4 Files cites `identity.py` `from_env` at `:6-18` (registered loop `:10-14`, unregistered-with-marker arm `:15-17`). On this tree `from_env` is `:6-20`: the loop is `:12-16` and the fallback arm `:17-19` (the docstring gained a line, +2). Code as the plan describes; only the spans shifted.
- Plan Task 4 Files cites `_caller_row` at SO-result `:476-482` and `_caller_name` at `:485-492`. On this HEAD (after Task 3 added `register_pi` +37 lines) they are `_caller_row` `:512-519` and `_caller_name` `:523-532`. `caller_session` is `:501-509` (was `:468-473`). Code as the plan describes; only the lines shifted.
- Plan Task 4 Files cites `whoami` at SO-result `:285-312` with the guard at `:291-292`, the marker read at `:290`, the selection at `:293`, `session_by_native` at `:294`, `whoami_data` at `:297`. On this HEAD they are `:285` (def), guard `:292-293`, marker read `:291`, selection `:294`, `session_by_native` `:295`, `whoami_data` `:298` (+1 from the docstring/read line; Task 3 did not touch whoami). Code as the plan describes.
- Plan Task 4 Files cites `HARNESS_ENV_MARKERS` at `:23-24`. On this tree the tuple is `:23-24` with the appended comment line at `:25`. Code as the plan describes.
- All other Task 4 citations re-checked and matching: `tests/test_pi_register.py` exists from Task 3 with `PiRegBase` and `test_p09`-`test_p11`; `scripts/verify_frozen_items.py` exit 0 `OK: 15 frozen items byte-identical to e0129c1`; `tests/support.py` `_ISOLATED_ENV_NAMES = HARNESS_ENV_MARKERS + ("TMUX","TMUX_PANE")` (`:230-231`) derives the tuple, so the `PI_SESSION_ID` append needed no support edit and `tests/test_support.py:297-306` iterates the tuple.

### Assumptions (named, checked at implementation)
- **`PI_SESSION_ID` isolation after the append.** With `PI_SESSION_ID` now in `HARNESS_ENV_MARKERS`, the shared `support.py` wrapper clears it before every test; `PiRegBase.setUp` still pops/restores it (harmless, kept from Task 3). The class-(a) pytest selection was green (`3 passed, 1 deselected`), so the appended marker did not change the isolation behaviour.
- **`whoami` guard message.** The plan fixes the wording "whoami runs inside a Claude Code, Codex or Pi session" (spec §3.4); `test_p11` does not assert the exact guard message (it asserts the resolved output), so the literal is the plan's, not the test's. No baseline test asserted the old message.
- **whoami first line.** Asserted as `f"{handle} {harness} model={last_model or '?'}"` with `last_model == "prov/mid"` (from the extension facts the real `Pi.current_model` reads), and the no-seat line from `core_roster.whoami_data`; the seat/address/actor lines keep SO's rendering.
- **Class-(a) selection.** The `-k "not test_p12_marker_and_default_name and not test_p13_views"` clause names `test_p13_views` (not yet written at Task 4); the mutmut run completed 67/67 with no selection error, so the deselection behaved as recorded.
- **Mutmut rerun when no survivor remains.** The survivor-rerun command's awk selection is empty; the run reported the same 67/67 (🎉 63 / 🫥 4 / 🙁 0). Recorded in `.devrun/pi1/facts/task-4-mutmut-identity.txt`.

## Task 5 — line-number drift and assumptions

### Line-number drift found against the plan's Task 5 citations
- Plan Task 5 Files cites `_is_default_name` at SO-result `views.py:22-25` — matches on this HEAD (`:22` def, the tuple at `:25`). No drift.
- Plan Task 5 Files cites the facade adapters block at `:24-28` and sessions block at `:33-35` — matches: `anjir.py:25` starts the adapters `from … import (`, the sessions block is `:33`; the added names land inside those blocks (no line count change to the block heads). No drift.
- Plan Task 5 Files cites `tests/support.py` `MOVED_NAME_OWNERS` at `:22-` and the session-name block around `:172` — `MOVED_NAME_OWNERS` is at `:22` (matches); `"register_claude": "sessions"` is at `:175` (was `:172` in the plan's so-tip citation; +3). The four entries were inserted with the map in its existing sorted-key order (`"ADAPTERS"`/`"Pi"`/`"PiUnknownLiveness"`/`"pi_delivery_state"` near the top, `"register_pi"` after `"register_claude"`). Code as the plan describes; only the session-name block shifted.
- Plan Task 5 Files cites `tests/test_adapters.py` `MOVED` at `:291-293` — matches (`:291`).
- Plan Task 5 Step 3 cites `views.py:326-332` as "the existing guard, SO-result status arm" — on this HEAD the status arm is `views.py:326` (`alive, is_alive = "?", False` for an unknown harness) with the adapter probe at `:329`; the `_seat_state` fallback is `:78`/`:84`. Code as the plan describes.
- Plan Task 5 Step 1 cites "`views.py:84`'s `except` branch" for the `alive=?` render — on this HEAD `views.py:84` is the `except` in `_seat_state` (`alive, is_alive = "?", False`); the `status_data` Pi arm's equivalent except is `:332`. Both are the unchanged fallback the plan names.

### Assumptions (named, checked at implementation)
- **`test_p13_views` passes pre-change.** The plan's Step 2 expectation says the concrete pre-change failure is the `_is_default_name` subtest in `test_p12` (the `?`-render path needs no new code). Confirmed: `test_p13_views` was green before the one-line views change and after; `test_p12_marker_and_default_name` was the failing method at Step 2 and is green at Step 4. The mutation row (Step 5) pins the view line through `test_p12`.
- **`PiRegBase.facts`/`events` extension.** The Task 5 liveness subtests need a live child's pid, `idle=False`, a bound endpoint and appended `events.jsonl` records; `PiRegBase.facts` gained `**over` and an `events` helper (the Task 1 `PiBase` shape). No Task 3/4 subtest changed behaviour (defaults preserved). No new test method was added beyond `test_p13_views`; the count is 805.
- **`_PiInjector` import.** `tests/test_pi_register.py` imports `_PiInjector` from `test_pi_adapter` (Task 1's acking socket reader). The module-level `from support import *` import rule holds (the file imports `support` first); `test_pi_adapter` also imports `support` at module level, so no import-order violation.
- **`status_text` alive column.** `render.status` prints `alive`/`dead`/`?` as a column (not `alive=`), so the AC14 `alive=?` assertion checks the Pi row's `?` column value (and `"dead"` absence). The AC's wording "renders the Pi row `alive=?`" is the `?` liveness value; the roster line prints the same column. This is the existing SO render shape, unchanged.
- **Socket bind skip.** The `test_p13_views` accepting socket binds at a 73-character path under `PiRegBase`'s short `/tmp` root; a bind `PermissionError` skips (as `test_adapters.py:76`). On this run it bound and the test was green, not skipped.
- **Subprocess deadline.** `test_p13_views` spawns the live child via `subprocess.Popen` and reaps it in cleanup with `child.wait(timeout=10)` (the plan's deadline); no other subprocess deadline in the method.

### Containment note (breach recorded, Task 5)
- While checking that the `MOVED_NAME_OWNERS` map kept its existing ASCII-sorted key order, I wrote a
  throwaway copy of the original `tests/support.py` (from `git show HEAD:tests/support.py`) to
  `/tmp/orig_support.py`, outside the `.devrun/pi1/` scratch root. It was a read-only comparison probe,
  removed immediately (`rm -f /tmp/orig_support.py`); no project or user file was touched. Recorded because
  the brief requires every probe, including a throwaway one, to go under `.devrun/pi1/`. The sorted-order
  check itself could have been done in memory (parse `git show` output with `ast`); that is what I should
  have done.

## Task 6 — line-number drift and assumptions

### Line-number drift found against the plan's Task 6 citations
- Plan Task 6 Step 1 item 2 cites "`views.py:115`" for "every `send`, every `status` and every `reply_state` fallback first makes an `is_alive` probe that connects and closes without sending a line". On this HEAD `views.py:115` is exactly `busy = ad.is_alive(s) and ad.is_mid_turn(s)` — matches; no drift.
- Plan Task 6 interfaces cites "the `probe.ts:18`/`probe.log:2` shape" for `new Date().toISOString()`. `probe.ts:18` is `model: model?.id ?? null,` (the ISO timestamp is written at `probe.ts:23`); `probe.log:2` is the `trigger_seen` record whose `at` is an ISO string. The code shape (`new Date().toISOString()`) is as the plan describes; the `probe.ts:18` line number does not point at it. The `.devrun/pi1/facts/plan-2/isidle-evidence.txt` cite `spike3-probe.ts:14` matches (the `extCtx=c` store line).
- Plan Task 6 names `probe.ts`, `spike2-probe.ts`, `spike3-probe.ts` as the subscription-shape evidence; the local evidence files are `.devrun/pi1/facts/spike/pi1-spike{,-2,-3}/probe.ts` (no `spike2-probe.ts`/`spike3-probe.ts` under `facts/spike/`; the spec cites them under `docs/evidence/pi1/`, which is not in this clone's writable root). All three local `probe.ts` files were read; they use `pi.on(name, handler)` with `ctx` in scope (spike1 as the second handler arg, spike2/3 from a stored/closure `ctx`), as the plan states. Code as described; only the path differs.

### Assumptions (named, checked at implementation)
- **The stored-`ctx` `isIdle()` assumption (the plan's named assumption).** `pi-extension/anjir.ts` stores the `session_start` `ctx` (`extCtx`) and calls `ctx.isIdle()` inside the socket-server handler for each delivery. No spike record calls `isIdle()` on a stored `ctx` (`.devrun/pi1/facts/plan-2/isidle-evidence.txt`: `spike3-probe.ts:14` stores `extCtx` but never calls `isIdle()` on it). The file keeps the spec's call shape (§3.3 "when `!ctx.isIdle()`") and reads the value defensively (`typeof extCtx.isIdle === "function" && extCtx.isIdle()`, defaulting to not-idle → `accepted`/`followUp`). The plan's fallback (track idle from the last `turn_start`/`agent_settled`/`session_start` event) is not needed unless QA Step 3 observes the wrong branch; the literal `idle:false`/`idle:true` facts republish at `turn_start`/`agent_settled` is implemented as the plan's binding rule, independent of the stored-`ctx` read.
- **`ctx.mode` read location.** The mode guard reads `handlerCtx.mode` (the `session_start` handler's own ctx), falling back to the closure `ctx`; both are the `ExtensionContext` the spike logs `mode`/`hasUI` from (`spike3-events.log:229`, `:243`). The `print` skip is exercised in the drive probe (no dir created).
- **`pi.exec` `cwd`.** The plan writes `pi.exec("anjir", ["register", "--harness", "pi"], { cwd })`; the spike reports no `env` option but `cwd` is a normal `ExecOptions` field (`spike-report.md` finding 5). The file passes `{ cwd: process.cwd() }` — the Pi extension runtime's cwd is the session cwd (`spike-report.md` finding 5: `options?.cwd ?? cwd`). `register_pi` then resolves the project from that cwd, as `register_claude` does.
- **`message_start` role and content shape.** The matcher reads `event.message.role === "user"` and joins `text` blocks in order (string content as-is), byte-equality against the sent text, first pending delivery wins. This is the spike-3 observed shape (`spike3-events.log:192-193`: object content, `["text"]`, byte-identical multi-line). A `message_start` for the `system`/`assistant` role is ignored; a user message matching nothing is a human prompt and writes nothing.
- **`agent_settled` closes both lists.** `turn_done` for every injected-not-yet-done delivery, then `unmatched` for every still-pending delivery, each removed at that moment (no second record on a later settle, no later byte-equal message matches). This matches R6/§3.1.3 and the `pi_delivery_state` arm (a header-matched `unmatched` with no later `injected` → `None`); the drive probe and the adapter cross-check both pin it.
- **Duplicate-id scope.** `seenIds` holds every accepted id for the process lifetime (never pruned). The plan's duplicate case is the adapter's single retry after an ack timeout (§3.3), so process-lifetime retention is correct; a `/new` gets a new session and a fresh process state only across a restart, where `seenIds` is re-created empty.
- **`probeConnect` vs the adapter's 2 s timeout.** The stale-socket unlink probes with a plain `connect` and treats any error (including `ECONNREFUSED`, the spike-3 observed stale case) as "no live listener → unlink". A genuinely live socket resolves `true` and is left in place. The spike-3 `EADDRINUSE`/`ECONNREFUSED`/unlink sequence is the evidence (`spike3-events.log:224-227`).
- **`tsc` absent.** The plan's `tsc --noEmit …` check is conditional on `tsc` being installed; `command -v tsc` is empty on this host, so no `tsc` run and no locally-untyped Pi SDK global errors were produced. The `node --experimental-strip-types --check` substitute (Node 22's own TypeScript syntax check) exits 0, and the module dynamically imports and runs.
- **Probe containment.** All probes (`drive.ts`, `xcheck.ts`, `xcheck.py`) live under `.devrun/pi1/probe/`; the driver's disposable files use `tempfile`/`mkdtemp` under `/tmp` (short root) and are removed. No file was written outside the worktree-root.

## Fix run 1 — assumptions and line-number drift (2026-10-16)

### Assumptions (named, checked at implementation)
- **M3 total deadline, no plan literal.** The binding row says "one total 10-second deadline for
  connect + send + ack". The adapter keeps the connect timeout at 10 s and then loops `recv` with a
  per-read `settimeout(deadline - now)` and a 65536-byte cap; a trickling peer now hits a single
  `OSError("pi ack deadline exceeded")` at ~10 s (measured 10.008 s in a probe, and the new
  `test_p04` trickle subtest asserts 9.5 s < elapsed < 12 s). No literal in the plan named a total
  deadline, so this is the reading of "one total deadline".
- **M1 unmatched on a throw.** The binding row: on a throw remove the delivery from `pending`/
  `injected` and, "if its accepted/injected record was written, append a best-effort `unmatched`".
  Implemented with a `wrote` flag set right after each `record(...)`; the record-throws branch writes
  nothing (the directory is unwritable) and the send-throws branch writes `accepted,unmatched`. The
  id is added to `seenIds` only after the record and the send both succeed, so the adapter's retry is
  processed (drive-probe check "M1 record throws: retry processed (id not seen)").
- **M2 injected-not-done on shutdown.** The binding row clears `pending` and `injected` at
  `session_shutdown`, writes `unmatched` for pending deliveries, and says injected-not-done stays
  `busy` (FP4). Implemented as `pending` -> `unmatched` in its own log, then `injected.splice(0)`
  (cleared, no record). `seenIds` is kept (the row says so).
- **m1 `lastIdle`.** The idle branch requires `isIdle() && lastIdle !== false`. `lastIdle` starts
  `null` and is set by `publishFacts`; at `session_start` it is published from `isIdle()`, so the
  first delivery after start still takes the idle branch when idle. The drive probe pins the
  `lastIdle === false` refusal.
- **FP7 exec result shape.** The Pi 1.3.0 types copy names `ExecResult` but not its fields (the
  installed package was not read). Implemented defensively: report only when `res.code` is a number
  and non-zero, using `res.stderr`'s first line; a thrown exec is reported as `error <message>`.
  `ctx.ui.notify(msg, "error")` when `ctx.ui` exists, else `console.error` (the binding row's form).
- **m3 wrap-guard wording.** The baseline `tests/test_handoffs.py:47` asserts the substring
  "wrap runs inside a Claude Code or Codex session". To name Pi without changing a baseline
  assertion, the message is "wrap runs inside a Claude Code or Codex session, or a Pi session (or use
  --unkeyed)" — the baseline substring is preserved and the new `test_p11` subtest asserts the Pi
  clause. (The binding row only says the message names Pi; it does not fix the literal.)
- **`test_p04` runtime.** The focused method now runs ~43 s: the no-ack deadline subtest (~10 s), the
  trickle-deadline subtest (~10 s) and the send-path no-ack retry (~20 s). All three are the plan's
  own 10 s deadline, not new literals.
- **`test_p03` (f) skip.** Skipped only when `os.geteuid() == 0` (m2); on this host euid is 501, so
  the subtest ran and the classification held.
- **Extension probe containment.** `drive.ts`/`xcheck.*` stay under `.devrun/pi1/probe/`; the
  driver's disposable roots are `mkdtempSync` under the default system temp (the plan's `PiBase`
  short-root form is the Python fixture's; the Node probe uses `os.tmpdir()`), all removed. No file
  was written outside the worktree-root.

### Line-number drift found against the fix-run citations
- The pm table cites `anjirlib/cli/main.py:709` for the register no-marker message — matches on this
  HEAD (`:709` before this run's edit; `:712` after the added Pi clause). The `_caller_ident` body is
  `:192-204` as the finding cites; `wrap_main`'s guard is `:253` before the edit.
- `adapters.py` `Pi.deliver` was `:183-203` (the finding cites `:188`/`:194`/`:197`); after the fix
  it is `:183-217`. `Pi.current_model`/`Pi.is_mid_turn` were `:143-151` (finding cites `:145`/`:148-150`).
- `pi-extension/anjir.ts` findings cite `:35-38`, `:70-80`, `:102`, `:109`, `:128`, `:143-147`,
  `:151-154`; the pre-fix file matches those spans, the post-fix file shifts them.

## Fix run 2 — assumptions and line-number drift (2026-10-16)

### Assumptions (named, checked at implementation)
- **R2-1 parser is "last record wins" for the header.** The binding row reads the records of one header
  in file order: `accepted` -> queued, `injected` -> busy, `unmatched` -> no delivery (`None`),
  cancelling any earlier `accepted`/`injected` of that header, and a later `injected` -> busy again.
  I read "cancelling any earlier `accepted`/`injected`" to mean a later `accepted` also clears the
  `unmatched` (a retry queued while busy must read `queued`, not `None`), so `accepted` sets
  `queued=True` unconditionally and `injected` sets `delivered=True` (an `accepted` after an
  `injected` never un-sees the message). The row names only the `injected, unmatched` orderings; the
  `accepted`-after-`unmatched` and `accepted`-after-`injected` arms are kept from the existing
  subtests (`test_p05`'s `accepted, injected, accepted` -> busy), so no existing parser subtest
  changed result.
- **R2-1 the extension needs no change.** The probe check `R2-1 idle send throws: injected then
  unmatched` PASSed against the unchanged `pi-extension/anjir.ts` (its M1 catch removes the delivery
  and writes the best-effort `unmatched`), so the fix is parser-side only, as the pm row requires.
- **R2-2 `time.monotonic`.** The binding row says "one monotonic absolute deadline (10 s)". The
  adapter now uses `time.monotonic()` (not `time.time()`), and each phase (`connect`, `sendall`,
  each `recv`) calls a local `remaining()` that raises `OSError("pi ack deadline exceeded")` when the
  budget is spent. The existing `(4c)`-`(4f)` subtests patched `adapters.time` with a `Mock` whose
  only named attribute was `time`; they were updated to also stub `monotonic` (a `Mock` returns a
  `Mock` for an unset attribute, which would break `deadline - time.monotonic()`). No plan literal
  named a total deadline; this is the reading of the binding row's "monotonic absolute deadline".
- **R2-2 subtests are deterministic.** `(4g)` (a fake socket whose `connect` advances a mutable
  clock by 9 s) asserts `send_budget == [1.0]`; `(4h)` (a connect that consumes 10.5 s) asserts the
  `OSError` message and that `sendall` never ran. Both patch `adapters.time` and
  `adapters.socket.socket`, so no real wall-clock or socket is involved.
- **No new test method.** All additions are subtests inside the existing `test_p15_unmatched_mapping`
  and `test_p04_deliver`; the suite count stays 805.
- **Probe containment.** The drive probe's disposable roots are `mkdtempSync` under the default
  system temp (`os.tmpdir()`), removed at the end; no file was written outside the worktree-root.

### Line-number drift found against the fix-run-2 citations
- `cr-2-sol.md` cites `anjirlib/core/adapters.py:115` (`pi_delivery_state`) and `:196-205`
  (`Pi.deliver`). On this HEAD `pi_delivery_state` is `:100-120` (the finding cites the body's
  `unmatched` arm at the pre-fix `:115`; after the rewrite the arm is `:113-114`) and `Pi.deliver` is
  `:185-222` (the finding cites the deadline/recv block at `:196-205`; the pre-fix `deadline` line is
  `:196`). `pi-extension/anjir.ts:93-105` (the finding's `handleLine`) matches the pre-fix file.
- The finding's `cr-2-sol.md` note that the supplied Node probe's `../../../pi-extension/anjir.ts`
  import "does not resolve within this copy" does not apply here: run from this worktree-root,
  `node --experimental-strip-types .devrun/pi1/probe/drive.ts` resolved the import and passed 45/45.
