# PI3 first-pass review (GLM 5.3 Flash) round 1

Reviewed: commits `472831a`, `5ec9169`, `f7847b8` (diff `1427a88..f7847b8 -- anjirlib tests scripts anjir.py`) against `docs/intent/pi3.md`, plan `docs/plans/2026-10-17-anjir-pi3.md` rev 3, PI1 contract `docs/specs/2026-10-15-anjir-pi1-design.md` §§3.2–3.3, PI1/PI2/PI3 decision rows, plan reviews `pr-1`–`pr-3` with pm answers, and `devrun-facts/`. Review boundary (§2.1): side-text production, Pi head recognition, and handover notice delivery at the existing claim boundary.

Own dry runs (contained runner copy `devrun-review/run_module.py`, `~/.anjir/venv/bin/python -B`, `< /dev/null`): `test_pi_adapter` 14 OK, `test_handover` 67 OK, `test_notices` 37 OK, `test_occupancy` 36 OK, `test_handoffs` 54 OK; focused keys `test_pi3_head_grammar_boundaries`, `test_pi3_side_head_builder`, `test_pi3_` (2), and the three Task-3 producer tests each Ran 1 OK. Mutation re-runs: A1 (`_HEAD_TOKEN`→`[^ ]+`) red exit 1 failures=42, restored byte-identical (cmp) green; A7 (old loose `_PI_HEAD_RE` tokens) red exit 1 failures=10, restored green; P1 (literal head in `flush_notices`) red exit 1 "Called 0 times", restored green; P5 (Task-1 literal prefix) red exit 1 "Called 0 times" with delivery still succeeding, restored green. Direct probes: derived pattern is exactly the plan's observed shape; `]`+space/tab tail after a head is refused; CRLF head tail refused; None/"" refused before endpoint access; internal-`]` rows refused; builder emits legacy tokens verbatim and `Pi._side_head` returns None for them; 500-char token accepted (no length bound, see finding 4); normal conv head delivery and ack-id comparison unchanged.

No blocking findings, no major findings.

## Findings

### 1. minor — the Pi-only handover head is built *before* the delivery try; the plan pins it "inside delivery try"
- **File:line:** `anjirlib/core/handover.py:290-297` (construction) vs `:298` (`try:`).
- **Evidence:** Plan Task 1 Step 4: "Inside `_handover_notice`'s existing delivery try, construct local `delivery_text = text`…"; Task 3 Step 5: "for the Pi-only handover it remains inside delivery try". The implemented code assigns `delivery_text = text` and builds the Pi head (including the fresh `uuid4` id and the `_side_head_text` call) *above* the try; only `adapters[...].deliver(rcpt, delivery_text)` is inside it. Same position in the Task-1 commit's fix (`devrun-facts/dev-1/fix-1/diff-after-fix.txt`).
- **Impact:** with the construction inside the try, a builder failure would be a failed delivery (claim deleted, `handover_notice` ok=False event, retried); as implemented it propagates to the caller (`handover_checks`, `handover_accept`, refusal paths). Practically unreachable today — `_side_head_text` raises only on argument-shape mistakes and both arguments are locally constructed/DB strings — so no wrong behavior is produced; this is a literal plan-contract deviation only.
- **Fix:** move lines 290-297 inside the `try` (or the pm records the accepted deviation with a reason, since the mutation rows and gates do not distinguish the two positions).

### 2. minor — supplied execution evidence is incomplete for Task 2's mutation rows and Task 1's developer report
- **File:line:** `devrun-facts/mutations/` (only `H1-H4a/H4b` and `P1-P5` red/restored artifacts present) and `devrun-facts/dev-1/` (no `DONE.md`).
- **Evidence:** `devrun-facts/dev-2/dev-2-mutation.txt` cites `.devrun/pi3/facts/mutations/A1-red.txt` … `A8-red.txt`/`restored` as row artifacts; none of the A-row files are in the supplied `devrun-facts/mutations/` copy, so A2–A6 and A8 rest on the summary text alone (I independently re-ran A1 and A7 — both red as named, restored byte-identical — which covers the two highest-risk rows but not the others). `devrun-facts/dev-2/DONE.md` and `devrun-facts/dev-3/DONE.md` exist; `devrun-facts/dev-1/` has gate/patch/fix artifacts but no Task 1 done report.
- **Fix:** pm supplies the A-row artifacts and the Task 1 done report with the review bundle, or the code-review seat re-runs the remaining A rows (A2, A3, A6, A8 are the ones I would repeat).

### 3. minor — the retry-success leg leaves the retried line's id and head unpinned
- **File:line:** `tests/test_handover.py:369-377`.
- **Evidence:** after the no-ack failure, the successful retry asserts only `self.assertIn(text, lines2[0]['text'])`; the retried line's `m-[0-9a-f]{12}` id (fresh per attempt, distinct from the failed attempt's id — the plan's stated semantics, Task 1 Step 4 "Fresh id is per delivery attempt, not persisted") and its exact `[anjir notice msg_id={id} to=pib] ` header are not asserted, unlike the five first-attempt lines (`:351-356`).
- **Fix:** capture the failed line from `dead.wait_for(1)`, then assert the retried line's id matches `^m-[0-9a-f]{12}$`, differs from the failed id, and that `lines2[0]['header']` equals `[anjir notice msg_id={id} to=pib] `.

### 4. minor — no upper bound on head-token length (residual, unchanged exposure)
- **File:line:** `anjirlib/core/adapters.py:129` (`_HEAD_TOKEN = r"[^\s\]]+"`).
- **Evidence:** probe `devrun-review/probe_len.py`: a 500-character target is built by `_side_head_text` and accepted by `Pi._SIDE_HEAD_RE`; nothing bounds token size, and the id is mirrored into the ack comparison and the extension's `header` field verbatim. The old `[^ ]+` normal-head token had the same exposure, so this is not a regression, and no approved scope row (intent, backlog row 26, plan R2) names a length bound — noted because the brief lists "oversized head tokens" as a trust-boundary concern.
- **Fix:** none required for PI3; a later slice could bound the token (e.g. `{1,256}`) with a boundary test if the pm takes it to the backlog.

OK
