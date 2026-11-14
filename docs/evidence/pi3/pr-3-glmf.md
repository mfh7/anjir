# PI3 plan review (targeted, revision 3) — round 3

Reviewed artifact: `docs/plans/2026-10-17-anjir-pi3.md` revision 3, author `openai/gpt-6.1-sol`, SHA-256 `e2f375cf8d37be81be46699f3689b26d1fb56b4dcc686086a3a3d13b57a418f3` (recomputed at review start; matches the brief and `.devrun/pi3/facts/plan-3/sha256.txt`). Scope of this seat: the changed lines `git diff 66a9092 aca645b -- docs/plans/2026-10-17-anjir-pi3.md` (exactly two hunks: revision header line 3 and Task 1 Step 3 line 97; `.devrun/pi3/facts/plan-3/byte-check.txt` confirms only old lines 3 and 97 changed, 205 lines retained), each against `docs/evidence/pi3/pr-2-pm-answers.md` (the one accepted round-2 clarification), against the actual code, and by a literal dry run of Task 1 on a fresh scratch tree of `aca645b`. Author seat (`openai/gpt-6.1-sol`) and this seat (`anthropic/pi-coding-agent`) are different models; review admissible. Unchanged lines are out of scope unless a change makes them wrong. Review boundary per `docs/process.md` §2.1.

## Changed-line review

### Revision header (line 3)

- **Resolves the finding as the pm answer words it?** Yes. `pr-2-pm-answers.md` answer 1 accepts round-2 finding 1 and fixes it by naming both expected strings in Task 1 Step 3. The header records exactly that change, states the no-change guarantee ("no scope, requirements, task boundaries, files, test names or suite counts, final 818"), and lists the evidence with the author's checked output `.devrun/pi3/facts/plan-3/source-check.txt` (present in the review root; I re-verified the same lines myself, below).
- **True against the code?** Yes, verified directly on `aca645b`:
  - `anjirlib/core/handover.py:206-213` — `_handover_recipient` returns the sender when `_alive_cached(sender) is not False`, else the live backup, else `None`.
  - `anjirlib/core/handover.py:238-241` — `_display(offer)` returns the seat id (`pm`) from `offer["seat"].rsplit("@", 1)`.
  - `anjirlib/core/handover.py:272-275` — `if (rcpt["harness"], rcpt["native_id"]) != (offer["from_harness"], offer["from_native"]): text = f"(as backup for {_display(offer)}) " + text`, i.e. only a recipient that is not the sender gets the `(as backup for pm) ` prefix.
  - `tests/test_handover.py:181-190` — `test_dead_sender_notice_goes_to_the_live_backup` pins the exact prefix `(as backup for pm) ` on the backup delivery (lines 186-188).
  - `tests/support.py:507-509` — HBase registers the sender `claude-aaaa1111` (claude, `aaaa1111-pm`) and `terra` (codex, `t1`); `tests/support.py:529-530` — `offer()` offers seat `pm` from `aaaa1111-pm`.
- **Breaks another part of the plan?** No. The header changes no counts, file, test name or task boundary; the count ledger (811 base + 2 + 2 + 3 = 818) and Tasks 2–3 are untouched by this diff.

### Task 1 Step 3 (line 97)

- **Resolves the finding as the pm answer words it?** Yes. Round-2 finding 1 asked for exactly: "the Claude-sender sub-case delivers the bare body; the Codex-backup sub-case delivers `(as backup for pm) ` + body (the existing C3 backup prefix)." The new Step 3 sentence names both expected strings, the sub-case liveness conditions (sender alive / sender dead with backup `terra` alive), byte-identity, and the no-`[anjir`-prefix invariant. This is the fix verbatim.
- **True against the code?** Yes:
  - Alive Claude sender, no prefix: `handover.py:272` — the recipient **is** the sender, so the prefix branch does not fire; `Claude.deliver` (`anjirlib/core/adapters.py:288-294`) sends the text verbatim (no head injection). Dry-run green: delivered line was byte-identical `"body:alive" + HANDOVER_TAIL` and `assertNotIn("[anjir", line)` passed.
  - Dead sender, live Codex backup `terra`, prefix: `handover.py:272-275` fires (recipient `terra`/codex/t1 ≠ sender claude/`aaaa1111-pm`), `_display(offer)` → `pm` (line 240-241). Dry-run green: delivered line was exactly `"(as backup for pm) body:terra" + HANDOVER_TAIL`, no `[anjir` prefix, for every one of the five conditions on the first offer (`body:{condition}` + HANDOVER_TAIL bodies), and for the dedicated `terra` sub-case.
  - The prefix composes with Task 1 Step 4's transport head without conflict: my dry-run Step 4 edit produced wire text `[anjir notice msg_id=m-{fresh} to=pib]\n` + (possibly backup-prefixed) body, and `Pi._side_head` on that text still parses (verified by execution), so the same sentence stays true after Task 2's builder replaces the temporary head literal (Task 3).
- **Breaks another part of the plan?** No. The change is inside one existing sentence of Step 3; the red expectation ("existing Pi attempts return False (not a timeout/endpoint setup error)"), the conditions list, the retry/no-ack half and the counts in Step 5 are unchanged and were all executed as written (see dry-run record).

No changed line makes an unchanged line wrong.

## Findings

### 1. minor — the revision header's evidence line cites `handover.py:238-241` for the backup display, but the wording "the existing C3 backup prefix" is only fully pinned by two locations the header does not both name in one place
- **Location:** revision header (line 3), evidence list.
- **Evidence:** the prefix text `(as backup for pm) ` is produced at `handover.py:275` (the `f"(as backup for pm) {_display(offer)} "` string is on line 275; the guard is line 272) and pinned by `tests/test_handover.py:181-190`; `_display` returning `pm` is `handover.py:238-241`. All three are cited in the header collectively (`206-213,238-241,272-275` plus `tests/test_handover.py:181-190`), so the implementer has everything; this is a completeness note only, derived from the author's own `source-check.txt`, which shows the same lines. No developer-facing ambiguity remains (Step 3 now names the literal strings).
- **Fix:** none required; optionally cite `handover.py:275` (the prefix assignment line) explicitly alongside `272-275`.

No blocking findings. No major findings.

## Dry-run record (Task 1, literal, on scratch tree of `aca645b`)

Scratch tree `.devrun/pi3/dry/tree/` created with `git archive aca645b | tar -x -C` (exit 0; plan file SHA-256 in the tree re-hashed `e2f375cf…`), made history-capable by a plain copy of the review root's `.git` (no git command, no git writes anywhere; final `git status --short` in the tree: exactly ` M anjirlib/core/handover.py` + `?? tests/test_pi3_dryreview.py`). Facts runner copied to the tree's `.devrun/pi3/facts/plan-1/run_module.py`. All commands from the tree with `< /dev/null`; `P` = `~/.anjir/venv/bin/python -B`; `C(FILE,KEY)` = `P .devrun/pi3/facts/plan-1/run_module.py FILE.py KEY`; full suite through the containment runner `.devrun/pi3/dry/tree/.devrun/pi3/dry_runner_full.py` (mirrors the facts runner's accommodations; `TMPDIR` → tree `.devrun/pi3/tmp`, `mkdtemp(dir='/tmp')` → short relative `.devrun/pi3/s`, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CEILING_DIRECTORIES` = tree root). Logs under `.devrun/pi3/dry/tree/.devrun/pi3/logs/`. Nothing reused from rounds 1–2.

My dry-run Task 1 implementation lives in `tests/test_pi3_dryreview.py` (separate module rather than inside `tests/test_handover.py`; see deviations). It implements the fixture `_pi_backup` and both tests exactly as Steps 1–3 word them, including the Step 3 byte-identity assertions as the changed line words them: Claude-sender sub-case asserts the bare body byte-identical (`assertEqual(line, "body:alive" + TAIL)`), Codex-backup sub-case asserts `assertEqual(line, "(as backup for pm) body:terra" + TAIL)`, and both assert `assertNotIn("[anjir", line)`.

### Baseline (unchanged `aca645b` production)

| Command | Exit | Output |
| --- | ---: | --- |
| `C(test_handover)` | 0 | **Ran 65 tests in 16.064s — OK** (matches the plan's pre-task baseline) |

### Task 1 red (Steps 2–3 tests against unchanged production)

| Command | Exit | Output |
| --- | ---: | --- |
| `C(test_pi3_dryreview, test_pi3_handover_to_pi_backup)` | 1 | **Ran 1 test in 0.215s — FAILED (failures=1)**; `AssertionError: 0 != 1 : []` at the one-wire-line assertion (no line, no sent row) — the original envelope refusal, as Step 2 declares |
| red investigation (throwaway probe, removed after) | — | recorded event exactly `{"condition": "sender_dead", "error": "pi deliver needs an anjir envelope head", "ok": false, "recipient": "pib"}` — the original refusal, as Step 2 requires; not asserted in the final test |
| `C(test_pi3_dryreview, test_pi3_handover_conditions)` | 1 | **Ran 1 test in 0.216s — FAILED (failures=1)**; `AssertionError: False is not true : condition accepted should deliver once` — existing Pi attempts return False, not a timeout/endpoint setup error, exactly as Step 3 declares |

### Task 1 Step 4 edit (literal)

`anjirlib/core/handover.py`, inside `_handover_notice`'s existing delivery try:

```python
delivery_text = text
if rcpt["harness"] == "pi":
    delivery_text = f'[anjir notice msg_id=m-{uuid.uuid4().hex[:12]} to={rcpt["handle"]}]\n' + text
adapters[rcpt["harness"]].deliver(rcpt, delivery_text)
```

(`git diff` in the tree shows exactly this hunk; nothing else in production touched.)

### Task 1 green

| Command | Exit | Output |
| --- | ---: | --- |
| `C(test_pi3_dryreview, test_pi3_handover_to_pi_backup)` | 0 | **Ran 1 test in 0.230s — OK** (handover_checks called twice per Step 2; one wire line, id `m-[0-9a-f]{12}`, header `[anjir notice msg_id={id} to=pib] `, body = the backup sender_dead body from `test_dead_sender_notice_goes_to_the_live_backup` with `self.file`, notices row `('sender_dead','pib','sent')`, one event ok=True, no messages rows, no conversation created, offer still open) |
| `C(test_pi3_dryreview, test_pi3_handover_conditions)` | 0 | **Ran 1 test in 0.618s — OK** (all five conditions once/True then repeat/False, exactly five lines with five distinct `m-` ids and exact `(as backup for pm) body:{condition}`+TAIL bodies, no messages rows; second offer after literal `core_handover.handover_cancel(self.conn,'pm',env=self.env('aaaa1111-pm'))`; no-ack injector: False, claim row absent, one ok=False event; fresh acking injector on the same endpoint: retry True, row sent, repeat adds no line; alive-Claude sub-case bare body byte-identical; dead-sender/`terra` sub-case `(as backup for pm) `+body byte-identical; neither with `[anjir`) |
| whole new module (both tests) | 0 | **Ran 2 tests in 0.870s — OK** |
| `C(test_handover)` (plan's own module, unchanged) | 0 | **Ran 65 tests in 17.157s — OK** (Step 5's 67 expectation counts the plan's two tests added to `test_handover.py`; my equivalent two tests live in my module, so 65 + 2 = the same ledger) |
| `C(test_pi_adapter)` | 0 | **Ran 12 tests in 53.483s — OK** (unchanged, as Step 5 expects) |
| full suite (containment runner), after Task 1 | 0 | **Ran 813 tests in 184.050s — OK** (Step 5's pm gate 813, delta +2 from 811, reproduced by execution) |

### Honest dry-run deviations (all consistent with the step text)

- My two Task 1 tests live in `tests/test_pi3_dryreview.py` instead of the planned new class inside `tests/test_handover.py`, so the focused commands name `test_pi3_dryreview` where the plan names `test_handover`. The class, fixture, test names, assertions and counts are otherwise literal (two tests, so every `Ran 2`/`Ran 1` and the 813 gate correspond one-to-one).
- First red run of the backup test recorded 0 received lines because I initially read the wrong injector handle (`Pi` adapter instead of the `_PiInjector` fixture returns); fixed in the test harness, not production. Also fixed: re-binding the same socket path needed the previous injector closed first; `fake.dead` had to be cleared before the alive-sender sub-test (it was still set from the five-conditions half); each sub-case needs its own offer, so the previous offer was closed with the Step-3-specified cancel before `self.offer()` again (the one-open-offer refusal at `handover.py:122` is real, observed as a live Row when I skipped the cancel).
- The full-suite runner had a NameError bug on its first invocation (missing `original = tempfile.mkdtemp`); two full-suite runs failed at runner level (exit 1, `Ran 813 FAILED (failures=5, errors=781)` then `FAILED (failures=2)` — the second failure pair was my module missing the suite's `from support import *` import rule, fixed in the test file). No production or plan issue; final full-suite run is the clean one above.

## Facts not verified by this seat

- Tasks 2–3, mutations H1–H4/A1–A8/P1–P5 and the 815/818 gates were not dry-run: the brief's targeted dry run covers Task 1 (the task holding the changed step); the changed lines do not touch Tasks 2–3, and round 2 verified them on revision 2, whose Task 2/3 text is byte-identical in revision 3 (byte-check: only lines 3 and 97 changed).
- The round-2 finding 1 and pm answer chain (pr-2-glmf → pr-2-pm-answers → revision 3) was taken as given from the supplied evidence files; I did not re-audit round 2's own dry-run evidence.
- No live Pi session, no TypeScript/extension runtime, no VPS, no network, no installs (brief-forbidden); extension behavior stays source-backed.
- Pm gates (`scripts/gate.sh … 818`), first pass, code review, QA, release tool runs are pm scope (Tasks 4–5), not executed.
- `scripts/traceability.py PLAN PLAN` → exit 0, `OK: 4 requirements, 4 criteria, 5 tasks` (re-run by this seat); `scripts/verify_frozen_items.py` was not re-run (frozen items are not touched by the changed lines).

## Containment notes (this run)

- All commands run with `< /dev/null`; no network, no installs; no git writes in the review root (scratch tree via `git archive` + plain `.git` copy only). Every log, probe file, temp root and the scratch tree itself are under `.devrun/pi3/dry/` (`tree/`, `tree/.devrun/pi3/{s,tmp,logs,facts,mutations}`, `dry/tmp/`); `TMPDIR` was set to a directory under `.devrun/pi3/dry/` for every ad-hoc command, and the runners set it for every test execution. All sockets were bound by the tests themselves inside the tree's `.devrun/pi3/s` (46 short `h-*`/`probe*` roots, 176K total; the runner redirects `mkdtemp(dir='/tmp')` into the tree, so no `anjir-pi-*` directory was created under `/tmp` by this run).
- Files written by this seat: `REVIEW.md` (this file, in the review root as the brief directs), `.devrun/pi3/dry/run_all.py`, `.devrun/pi3/dry/tmp/`, and inside the scratch tree `.devrun/pi3/dry/tree/`: `tests/test_pi3_dryreview.py`, `.devrun/pi3/dry_runner_full.py`, `anjirlib/core/handover.py` (the literal Step 4 edit), tree logs and test-created roots — all inside `.devrun/pi3/dry/` except `REVIEW.md`. No git writes; no `__pycache__` in the review root (checked with `find`).
- Review root after the run: `git status --short --untracked-files=normal` shows only `?? BRIEF.md`; `find . -newer BRIEF.md` (excluding `.git`, `.devrun`, `.claude`) is empty. All temporary probe files created during red investigation were deleted inside the scratch tree.

## Verdict

OK
