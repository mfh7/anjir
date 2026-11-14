# PI3 plan review (targeted, revision 2) — round 2

Reviewed artifact: `docs/plans/2026-10-17-anjir-pi3.md` revision 2, author `openai/gpt-6.1-sol`, SHA-256 `c0123297566cc6f2e42ace60993928f3d1727722d09d58bc7e1a67cbd8f4c818` (recomputed at review start, matches the brief). Scope of this seat: targeted review of the changed lines `git diff 232d5ac 66a9092 -- docs/plans/2026-10-17-anjir-pi3.md` (five hunks: revision header, Task 1 Step 3, Task 2 Step 1, Task 2 Step 3, mutation row A2), each against `docs/evidence/pi3/pr-1-pm-answers.md` including its "Correction to answer 1", against the actual code, and by a literal dry run of Tasks 1–2 plus mutation A2 on a fresh scratch tree of `66a9092`. Author seat (`openai/gpt-6.1-sol`) and this seat (`kenari/glm-5-3-flash`) are different models; review admissible. Unchanged lines are out of scope except where a change makes them wrong (none found). Review boundary (§2.1) as in round 1.

## Changed-line review (each change vs. the pm answer and the code)

| Change | Resolves the finding as the pm answer words it? | True against the code? |
| --- | --- | --- |
| Revision header: five clarifications, corrected answer 1, "no scope/tasks/files/test names/counts change (final 818)" | yes — matches the five answers and the correction | yes — the diff touches only those five locations; count ledger unchanged (811+2+2+3=818); no task/file/test-name edits in the diff |
| Task 1 Step 3: close via `core_handover.handover_cancel(self.conn,'pm',env=self.env('aaaa1111-pm'))` before the second offer; "one seat holds only one open offer" | yes — answer 5 / finding 2 last clause | yes — `handover_cancel(conn, seat, by_user=False, env=None)` at `handover.py:186`; `_cancel_run` closes the open offer (`handover.py:166-181`); the one-open-offer refusal is `handover.py:122`; executed literally in the dry run (second `self.offer` succeeded only after the cancel) |
| Task 1 Step 3: "keep the sender alive for byte-identical delivery to it" / "mark the sender dead while keeping its backup alive" for Codex backup `terra` | yes — answer 2 | yes — `terra` = codex `t1` in HBase (`tests/support.py:501`); `_handover_recipient` picks sender while alive, else backup (`handover.py:207-214`); the backup prefix `(as backup for pm) ` is added at `handover.py:270-275` when recipient ≠ sender; both sub-cases executed green in the dry run |
| Task 2 Step 1: explicit bad normal-head rows (conv/msg_id × tab, LF, CR, U+00A0, internal-`]`-plus-token-text), plain space excluded with the field-separator explanation, post-msg_id validation out of scope | yes — the corrected answer 1 exactly (no plain-space normal row) | yes — with `_HEAD_TOKEN = [^\s\]]+` every listed token is refused and a plain-space row is still accepted (`[anjir conv=c1 msg_id=a b …]` parses with `msg_id='a'`; executed check); all ten bad normal rows ran green as refusals in the dry run |
| Task 2 Step 3: displayed pattern declared "a factored equivalent … not the literal template-derived pattern"; the per-alternative-bracket derived shape shown | yes — answer 4 | yes — the compiled object my literal derivation produced is byte-identical to the displayed derived shape, and the factored form is equivalent to it on a 14-sample battery including all boundary rows (executed check, see dry-run record) |
| A2: edit target = derived `_ANJIR_SIDE_HEAD_RE` notice alternative incl. its preceding literal space, templates untouched; both focused commands named | yes — answer 3 | yes — executed: mutant applied to the derived pattern only, both focused commands red, restore green (record below) |

No changed line makes an unchanged line wrong. In particular Task 2 Step 3's remaining sentences (named captures, header, `_PI_HEAD_RE` tightening, byte-identical transport) are consistent with the new factored/derived wording, and Task 1 Step 5 / Task 2 Step 4 counts (813/815) reproduced by execution.

## Findings

### 1. minor — Task 1 Step 3's byte-identity assertion for the Codex-backup sub-case still requires the developer to derive the existing backup prefix
- **Location:** Task 1, Step 3 ("assert delivered text is byte-identical original body, with backup prefix only when appropriate, no `[anjir` prefix").
- **Evidence:** for the `terra` sub-case the delivered text is `(as backup for pm) body:codex…` (`handover.py:270-275` prefixes when the recipient is not the sender), not the bare body; my first literal implementation asserted the bare body and failed (`'(as backup for pm) body:codex …' != 'body:codex …'`, `.devrun/pi3/dry/logs/t1-green7.txt`), passing only after asserting the prefix for the backup case and the bare body for the alive-Claude case. "Only when appropriate" is decidable from the code and the pinned prefix text in `test_dead_sender_notice_goes_to_the_live_backup` (`tests/test_handover.py:181-190`), so this is not blocking, but it is the one remaining place where a literal implementer can write a failing assertion.
- **Fix:** one clause naming the expected strings: the Claude-sender sub-case delivers the bare body; the Codex-backup sub-case delivers `(as backup for pm) ` + body (the existing C3 backup prefix).

No blocking findings.

## Dry-run record

Scratch tree `.devrun/pi3/dry/tree2` from `git archive 66a9092 | tar -x` (exit 0), made history-capable by a plain copy of the review root's `.git` (no git command, no git writes anywhere; final `git status --short` in the tree: exactly the four declared files modified — `anjirlib/core/adapters.py`, `anjirlib/core/handover.py`, `tests/test_handover.py`, `tests/test_pi_adapter.py`). Facts runner copied to `.devrun/pi3/dry/tree2/.devrun/pi3/facts/plan-1/run_module.py` (symlink to the supplied facts copy). All commands from the tree with `< /dev/null`; `P` = `~/.anjir/venv/bin/python -B`; `C(FILE,KEY)` = `P .devrun/pi3/facts/plan-1/run_module.py FILE.py KEY`. Full suite through a containment runner mirroring the facts-runner accommodations (TMPDIR → tree `.devrun/pi3/tmp`, mkdtemp `dir='/tmp'` redirected to short relative `.devrun/pi3/s`, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CEILING_DIRECTORIES` = tree root). Logs under `.devrun/pi3/dry/logs/`. Nothing reused from round 1.

### Baseline (unchanged `66a9092`)

| Command | Exit | Output |
| --- | ---: | --- |
| `C(test_pi_adapter)` / `C(test_handover)` / `C(test_notices)` / `C(test_occupancy)` / `C(test_handoffs)` | 0 each | Ran 12 / 65 / 36 / 35 / 53, OK each — matches every author baseline fact |
| full suite (containment runner) | 0 | **Ran 811 tests in 186.495s — OK** |

Environment fact recorded: on the first baseline attempt the tree had no `.git`; `test_release.TestFirstRealRelease.test_first_real_release_full_tree` then errored (its `git rev-parse` probe resolved the enclosing review-root repository, `git archive HEAD` produced only ignored paths, the fixture commit staged nothing → `CalledProcessError`), giving Ran 811 FAILED (errors=1). After the plain `.git` copy the same command gave Ran 811 OK. Same accommodation as round 1; not a tree or plan defect.

### Task 1 (Step 1–3 tests, reds, Step 4 edit, greens)

| Step | Command | Exit | Output |
| --- | --- | ---: | --- |
| red | `C(test_handover, test_pi3_handover_to_pi_backup)` | 1 | Ran 1; `AssertionError: 0 != 1` at the wire-line assertion (no line, no sent row) |
| red investigation | probe asserting the recorded event | 0 | event exactly `{"condition": "sender_dead", "error": "pi deliver needs an anjir envelope head", "ok": false, "recipient": "pib"}` — the original refusal, as Step 2 requires; probe removed afterwards |
| red | `C(test_handover, test_pi3_handover_conditions_retry_and_other_harnesses)` | 1 | Ran 1; 5× `AssertionError: False is not true` (Pi attempts return False, not a setup error) |
| green | `C(test_handover, test_pi3_)` | 0 | **Ran 2 tests, OK** |
| green | `C(test_handover)` | 0 | **Ran 67 tests, OK** (65+2) |
| green | `C(test_pi_adapter)` | 0 | Ran 12 tests, OK (unchanged) |
| gate | full suite (containment runner) | 0 | **Ran 813 tests in 187.236s — OK** |

Step 3 exercised literally as changed: `handover_cancel(self.conn,'pm',env=self.env('aaaa1111-pm'))` before the second offer; failed attempt with a `no_ack_close=True` injector returned False, claim deleted (row absent), one `ok=False` event (`error: "pi ack missing or mismatched"`); after pointing the facts endpoint at a fresh acking injector the retry returned True with row `sent`, and a further repeat added no line. Claude-sender sub-case delivered the bare body byte-identical; Codex-backup sub-case delivered `(as backup for pm) ` + body byte-identical (finding 1).

### Task 2 (Step 1–2 tests, reds, Step 3 edit, greens)

| Step | Command | Exit | Output |
| --- | --- | ---: | --- |
| red | `C(test_pi_adapter, test_pi3_head_grammar_boundaries)` | 1 | Ran 1; FAILED (failures=36, errors=1): 36 malformed inputs accepted (sentinel `endpoint accessed` raised from `Pi._facts`), valid-row index error (`valid header includes body`) — the step's declared mechanism |
| red | `C(test_pi_adapter, test_pi3_side_head_builder)` | 1 | Ran 1; `AttributeError: module 'anjirlib.core.adapters' has no attribute '_side_head_text'` (interface TDD red, as declared) |
| green | `C(test_pi_adapter, test_pi3_)` | 0 | **Ran 2 tests, OK** (the ten explicit bad normal rows, all side-head rows, and all valid rows pass) |
| green | `C(test_pi_adapter)` | 0 | **Ran 14 tests, OK** (12+2; p04/n01/n02 still present and green) |
| green | `C(test_handover)` | 0 | Ran 67 tests, OK |
| green | `C(test_adapters)` | 0 | Ran 31 tests, OK (count unchanged) |
| gate | full suite (containment runner) | 0 | **Ran 815 tests in 186.566s — OK** |

Compiled template-derived object observed in the tree after Step 3: `\A(?:\[anjir\ notice\ msg_id=(?P<notice_id>[^\s\]]+)\ to=(?P<target>[^\s\]]+)\]|\[anjir\ profile\ seat=(?P<profile_seat>[^\s\]]+)\]|\[anjir\ handoff\ seat=(?P<handoff_seat>[^\s\]]+)\])(?=\n|\Z)` — byte-identical to the derived shape the revision now displays; the displayed factored form was verified equivalent to it on 14 boundary samples (notice/profile/handoff valid rows, head-only rows, `m]bad`, `to=pi]body]`, `p]m]`, tab token, missing-to, unanchored prefix, trailing tail, tab conv token). `_PI_HEAD_RE` after the edit: `^\[anjir conv=(?P<conv>[^\s\]]+) msg_id=(?P<msg_id>[^\s\]]+) ` (token tightened, anchors/order/trailing space retained).

### Mutation A2 as now written (red → restore → green)

| Step | Command | Exit | Output |
| --- | --- | ---: | --- |
| mutant | target clause ` to=(?P<target>…)` (incl. preceding literal space) removed from the derived notice alternative only; templates untouched; compiled mutant pattern `\A(?:\[anjir\ notice\ msg_id=(?P<notice_id>[^\s\]]+)\]|…)(?=\n|\Z)` | — | — |
| red | `C(test_pi_adapter, test_pi3_head_grammar_boundaries)` | 1 | Ran 1; FAILED (failures=1, errors=1): missing-to row `[anjir notice msg_id=m-1]` no longer refused (reached the endpoint) — "missing-to refusal fails", exactly the row's expectation; parser did not crash on the absent capture (named-group access) |
| red | `C(test_pi_adapter, test_pi3_side_head_builder)` | 1 | Ran 1; `TypeError: cannot unpack non-iterable NoneType object` — `Pi._side_head` returns None for the producer notice shape ("producer notice shape … fails") |
| restore | exact original bytes restored | 0 | `C(test_pi_adapter, test_pi3_)` → **Ran 2 tests, OK** |
| gate | full suite (containment runner), once, after Task 2 + A2 restore | 0 | **Ran 815 tests in 187.537s — OK** |

### Extra gates run in the tree (informational)

`P scripts/verify_frozen_items.py` → exit 0, `OK: 15 frozen items byte-identical to e0129c1`; `P scripts/traceability.py PLAN PLAN` → exit 0, `OK: 4 requirements, 4 criteria, 5 tasks`.

### Honest dry-run deviations

- The dry run is my own test implementation of the plan's steps, so my iteration bugs (a `assertTrue` where Step 3 says "repeat returns False", re-binding an occupied socket path, a facts file written under the wrong native-id directory, assertion of the bare body in the terra sub-case) were fixed in the tests; each fix is consistent with the step text as changed. They are recorded because the brief requires the literal dry-run evidence, and the terra-prefix failure is finding 1's evidence.
- Task 1 Step 1's fixture wording ("`_PiInjector` from `test_pi_adapter`") was followed literally (direct `_PiInjector` use with the PermissionError skip), which required a small second-injector helper for Step 3's fresh-acking-injector half; the plan does not name that helper but its half ("change facts endpoint to a fresh acking injector") requires a second bind.

## Facts not verified by this seat

- Task 3 (producer migration, P1–P5, final 818) was not dry-run in this round: the brief's targeted dry run covers Tasks 1–2 and A2; the changed lines do not touch Task 3, and round 1 verified it on revision 1.
- No live Pi session, no TypeScript/extension runtime, no VPS, no network, no installs (brief-forbidden); extension behavior stays source-backed.
- Pm gates (`scripts/gate.sh … 818`), first pass, code review, QA, release tool runs are pm scope (Tasks 4–5), not executed.
- The 811 base and 815/818 progression were observed through the containment runner in this tree only; the pm's host-gate observation remains pm-owned.

## Containment notes (this run)

- All commands run with `< /dev/null`; no network, no installs, no git writes in the review root (scratch tree via `git archive` + plain `.git` copy only); every log, probe and temp root under `.devrun/pi3/dry/` (`logs/`, `tmp/`, `tree2/.devrun/pi3/{s,tmp}`); the runners set `TMPDIR` to the tree's `.devrun/pi3/tmp` for every test execution and redirect `mkdtemp(dir='/tmp')` to the tree's `.devrun/pi3/s`, so no `anjir-pi-*` temp directory was created under `/tmp` by this run (the `/tmp/anjir-pi-*` entries present predate Oct 17). All sockets were bound by the tests themselves inside the tree's `.devrun/pi3/s`.
- One redirect path error early in the run made three full-suite invocations fail at shell level before Python started (log file not creatable); no suite ran outside the tree at any point.
- Review root after the run: `git status --short --untracked-files=normal` shows only `?? BRIEF.md`; `find -newer BRIEF.md` (excluding `.git`/`.devrun`) is empty — no file written by this seat remains outside `.devrun/pi3/dry/` and no `__pycache__` was created in the review root (all test runs were inside the scratch tree).
- Temporary red-investigation probe files (`tests/test_zprobe.py`) were created and removed inside the scratch tree only.

## Verdict

OK
