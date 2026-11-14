OK

# BA spec review — LANE-PRUNE spec revision 1 vs the approved note and the pm answers

Target: `docs/specs/2026-11-07-anjir-lane-prune-design.md` (revision 1) against `docs/intent/lane-prune.md`
(SHA-256 verified: `dff5434657bcdc95cb974012f1f2d6b721bc22a580faef0c59d3e19c8b9912ab`, matches the spec
header), note review 2 (`docs/reviews/lane-prune-note-review-2.md`, OK), the pm answers
(`.devrun/lane-prune/facts/pm-answers-spec-1.md`) and the pm gate baseline
(`.devrun/lane-prune/facts/gate-a58d5921acdd-2.txt`).

Verdict: the spec, revised with the pm answers, would be right. Every decided choice and pm choice of the
note is carried with no scope added or dropped; every code fact I checked matches the source; each
requirement becomes buildable without guessing once the answers are folded in; the acceptance criteria pin
the behaviour, including the frozen human output, PF and the existing tests. The findings below are the
sections the revision must change (findings 1-5, all dictated by the pm answers) plus non-blocking
recommendations. No problem survives the answers, so nothing is blocking.

## Findings

### 1. minor (required revision, pm Correction A) — R5, AC5, AC15, R18, code-fact bullet "Atria endpoint"

- Evidence: R5 names `POST https://api.atria-asi.ai/v1/chat/completions`, model `Atria-Dawn-Preview`, and
  names no auth header; AC5 and AC15 speak of the `Authorization` header. The pm answers
  (`.devrun/lane-prune/facts/pm-answers-spec-1.md:5-19`) record that every measurement the note cites (the
  50-key scan, the 22:10 re-measure, the `x-rpm-limit` probe, the 429 body, the ~16-token cost) used
  `POST https://api.atria-asi.ai/v1/messages` with `x-api-key`, `anthropic-version: 2023-06-01`, model
  `Atria-Dawn`, body `{"model": "Atria-Dawn", "max_tokens": <n>, "messages": [{"role": "user", "content":
  "Reply with one word: ok"}]}`. The `/v1/chat/completions` figure comes from spike files
  (`docs/plans/2026-10-09-anjir-spike-harness-pm.md:555`, which used `Authorization: Bearer`;
  `docs/evidence/spike-harness-pm/facts/S0-parity-oc.md:15`) and was never measured for the pre-check, its
  429 body or its headers. As written, revision 1 would send the key in the wrong header to an endpoint
  whose quota pre-check is unverified — the measurements cannot be transferred to it.
- Change: rewrite R5's request as the measured one (endpoint, headers `x-api-key` + `anthropic-version`,
  model `Atria-Dawn`, the fixed one-word message, the probed `max_tokens`); in AC5 and AC15 replace
  `Authorization` with `x-api-key` (AC15's `rg` pattern should catch printing either header value); in R18
  add the `x-api-key` value to the never-logged list; re-anchor the "Atria endpoint" code-fact bullet and
  R7's cost/header facts on the corrected request (R7's substance — `x-rpm-limit: 50`, the 1.5 s pace, the
  60 s pause, refused-free/accepted-~16-tokens — was measured on `/v1/messages` and stands unchanged).

### 2. minor (required revision, pm answer 3) — R15, AC13, Open question 3

- Evidence: R15 makes the backup file's mtime the switch moment and AC13 drives it with `os.utime` on the
  backup. The pm measured the opposite (`.devrun/lane-prune/facts/pm-answers-spec-1.md:31-37`): the backup
  `atria-claude.key.bak-line4-2026-10-22` kept its original times (mtime and birth 2026-09-30 10:13:10
  WIB); the switch is the current key file's rewrite (mtime 2026-10-22 07:38:12 WIB); pm choice: the
  switch moment is recorded as data, not read from mtimes at report time — `atria-claude.key` held key 1
  until 2026-10-22T00:38:12Z, key 16 after. Both key files live in `~/Backups/omniroute/keys/`
  (`scripts/atria-usage.py:27`, `MAC_CLAUDE_KEY`), which R15 does not misstate.
- Change: rewrite R15 around a recorded switch table (data constant: file, from-key, to-key, moment); a
  message's transcript `timestamp` selects the interval; no mtime is read at report time. AC13 drops the
  `os.utime` fixture and drives the recorded data instead. Open question 3 closes.

### 3. minor (required revision, pm answers 1-2) — R16, R17, Open questions 1, 2

- Evidence: the spec's own Open question 1 says "until then R16 cannot be wired", and Open question 2 says
  the ssh reach of the VPS users "is not recorded". Answers 1-2
  (`.devrun/lane-prune/facts/pm-answers-spec-1.md:23-30`) supply both: the Pi key file is
  `~/.config/opencode/atria-pi.key` on every machine (read by Pi through `ATRIA_PI_KEY`), and the VPS users
  are reached by the `~/.ssh/config` aliases `vps` (user) and `vps-dev` (dev), alongside the existing
  `vps-admin`/`ubuntu@168.110.192.238` target (`scripts/atria-usage.py:29`); VPS `dev` holds
  `~/.codex/sessions` and `~/.config/opencode/atria-codex.key`.
- Change: name the Pi key file path in R16 and the `vps`/`vps-dev` aliases (plain `ssh`, no `sudo`) in R16
  and R17; close Open questions 1 and 2. With that, R16/R17 are fully wired and their warning rule matches
  the existing `warn()` shape (`atria-usage: warning: …`, `scripts/atria-usage.py:249-250`).

### 4. minor (required revision, pm answer 9) — "Facts directory" preamble, Open question 9

- Evidence: the preamble still points at the invalid seat run `baseline-suite.txt`. The baseline is the pm
  gate `gate-a58d5921acdd-2.txt`: I read it — `Ran 2234 tests`, `FAILED (failures=3)`, all three failures
  `test_pi_pid_namespace` (socket-name length under the fallback TMPDIR; lines 962-1003 of the report),
  frozen check `OK: 15 frozen items byte-identical to e0129c1`, `RESULT: fail` from those three only.
  Answer 9 explains the environment cause and names run 3 with a short caller TMPDIR.
- Change: cite the gate report (runs 2 and 3) as the baseline in the preamble and close Open question 9.

### 5. minor (confirmation, pm answers 4-8) — Open questions 4-8; AC1

- Evidence: answers 4-8 confirm what the spec already chose: via-OmniRoute traffic keeps today's behaviour
  (R14, `charge_before_log` with infinite `log_start`, `scripts/atria-usage.py:307-308`); the Mac Codex key
  stays out of scope; R1's field locations are confirmed by the pm spike (answer 6:
  `organization.subscription_status`/`billing_type`, `account.has_claude_max`/`has_claude_pro` — matching
  `scripts/quota_lib.py:315-323` and every fixture, `tests/test_quota.py:82`,
  `tests/test_quota_lib.py:2224`); the narrower 401 reading stands; no fit label.
- Change: close Open questions 4-8 with no requirement change. Recommendation: store answer 6's two
  payloads as a fact file so AC1's test shapes are pinned to recorded payloads, not to prose.

### 6. minor (observation) — R3, R11 vs PF's reader deadline

- Evidence: a stale-cache `capacity.sh --machine` run now performs up to two liveness profile GETs in
  addition to the usage GETs (15 s timeout each, `scripts/quota_lib.py:343-358`, `:361-378`); PF's reader
  deadline is 60 s (`anjirlib/core/preflight.py:199`, `CAPACITY_DEADLINE = 60`). The pathological worst
  case (four concurrent 15 s hangs) now equals the deadline, and PF would refuse on timeout — a safe-side
  refusal, and R2's 6-hour cache bounds how often it can happen.
- Change: none required; a sentence in R3 noting the bound (cache first, one GET per account per 6 h)
  would keep an implementer from adding more.

### 7. minor (wording) — AC12

- Evidence: "`omni_connections` and `omni_history` no longer exist and their tests are removed", but the
  existing test that covers them (`tests/test_atria_usage.py:72`,
  `test_omniroute_labels_history_and_pre_log_charge`) also pins `charge_before_log` (`:85-87`), which R14
  and AC12 keep.
- Change: say the `charge_before_log` assertions move to a kept test while the `omni_*` coverage goes, so
  the kept behaviour does not lose its pin.

### 8. minor (observation) — R4 mechanism

- Evidence: R4 pins the outcome ("absent from `render`: no heading, no rows, no stamp") but not the
  mechanism: `lane_tick` only ever stores or error-stores an entry (`scripts/quota:469-489`), so making a
  lane absent requires a new path (skip-and-delete the state entry, or a sentinel render skips), and a
  previously stored entry must be removed or the stale rows would keep showing.
- Change: none required (AC4 pins the observable behaviour, including the return); naming the chosen
  mechanism in R4 removes the one remaining guess.

### 9. minor (robustness note) — R13

- Evidence: only basename `claude`/`claude-b` and a `CLAUDE_CONFIG_DIR` resolving to `<HOME>/.claude-b`
  select an account; any other `claude-*` executable gets no guard. That covers the recorded mechanism
  (process rule 45, `docs/process.md:381`: refresh through `~/.local/bin/claude-b`) and matches PF's
  account rule (`anjirlib/core/preflight.py:273-315`).
- Change: none required; a one-line note that a renamed profile wrapper would bypass the guard (safe-side
  per I1: nothing is refused on a non-definite answer) would help future readers.

## Facts checked (all pass)

- Traceability: `python3 scripts/traceability.py docs/specs/2026-11-07-anjir-lane-prune-design.md` →
  `OK: 19 requirements, 15 criteria`.
- Note identity: `shasum -a 256 docs/intent/lane-prune.md` → `dff54346…12ab`, as the spec header records.
- Code citations verified against source: `quota_lib.py:175-177, 315-323, 343-358, 767, 783-785,
  829-842, 845-852, 863-873, 1185-1188`; `capacity.sh:8`; `scripts/quota:33, 302-303, 324-340, 343-348,
  351-353, 376-427 (draw at :383), 469-489, 836`; `atria-usage.py:23-30, 72-84, 144-160, 210-215, 278,
  287-292, 294-308`; `pm_launcher.py:152, 159, 167, 180` and `_session_script` (`anjir-pm-claude-<run>.sh`
  whose `exec` line ends `-- <executable> "$@"`, `pm_launcher.py:56-87`); `pm_start.py:215-227`;
  `refresh.py:404, 420, 440, 445`; `preflight.py:198, 273-315, 318-336, 499-505`; `seat_sandbox.py:645-647`;
  `docs/process.md:381`; quota-lib freeze `docs/specs/2026-10-18-quota-lib-design.md:123` (§6); spike
  citations `docs/plans/2026-10-09-anjir-spike-harness-pm.md:555`,
  `docs/evidence/spike-harness-pm/facts/S0-parity-oc.md:15`.
- Test counts (`rg -c 'def test'`) match `rg-test-counts.txt` for all ten files; account-b pin file has 57
  lines; no code reads `subscription_status`/`billing_type` today; the existing subprocess case AC7 leans
  on exists (`tests/test_capacity_machine.py:540`, sections `zai`/`kenari`, so no prober is reachable).
- Frozen contracts stay protected: the frozen list pins functions/constants in
  `test_sessions/test_protocol/test_notices/test_outbox/test_handoffs/test_handover` only
  (`scripts/verify_frozen_items.py:23-40`), so AC3's added `test_preflight.py` case and the unchanged
  `tests/test_capacity_human.py` break nothing; I3's claims re-verified (`human_fetchers` reads account a
  only; machine `LANES` has no Atria lane).
- Baseline gate report read: 2234 ran, 3 failures (all `test_pi_pid_namespace`), frozen check OK — matches
  pm answer 9; the suite was not re-run (per brief).
- Note coverage: decided choices 1-9 and the pm choices (6 h re-check, binary search 1..65,536 with ~256
  tolerance, 1.5 s pace) are all carried (R2, R3, R4, R5/R6, R8, R9, R10, R11/R12, R14-R17); note review 2
  N1 (401 stays definite) and N2 (50/min is the pm's measurement) are carried in I1/R5/AC5 and the Outcome
  facts/R7; the advisory harness fit (I2) and the "no balance endpoint" background are carried; nothing
  from the note is dropped and no behaviour beyond it is added (R2's cache file, R13's account rules and
  the R11/R12 refusal texts are the detail needed to build the note's choices).
