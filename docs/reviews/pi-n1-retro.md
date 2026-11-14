# PI-N1 retro (pm report, 2026-11-03)

Rules: docs/process.md §2.18.

Written by a documentation run under Task 13 from the progress record, the decision rows and the PM facts named in
each section. Nothing here is a new measurement. Items that belong to the PM (release, final gate, PR, cost
comparison table) are listed under "Outcome" as open.

## Outcome

PI-N1 sets the Pi-native boundary and builds its first vertical slice (spec `docs/specs/2026-10-26-anjir-pi-n1-design.md`
revision 23, plan `docs/plans/2026-10-27-anjir-pi-n1.md` revision 18). The extension `pi-extension/anjir.ts` owns the Pi
runtime and its UX; the Python core stays the single authority. Delivered by code:

- `anjir operation --request -`, the one-request JSON edge with the closed codes `INVALID_REQUEST`/2, `DOMAIN_REFUSED`/3
  and `CORE_UNAVAILABLE`/4 and a ten-operation allow-list (R2, R3; Tasks 1-2).
- The fail-closed terminal-result rule for a managed Pi `--mode json` run, the optional `--pi-json`, `--result-root`,
  `--result-file` flags of `anjir seat-run` and the separate `<log-path>.stderr` artifact (R5; Tasks 3-4).
- Facts schema 2 and `anjir context` for Pi (R6; Task 5).
- The accepted-notice body for a backup recipient, backlog row 28 (R9; Task 6).
- The call-time tmux resolver, the Pi PM per-session carrier `ANJIR_PI_REFRESH_COMMAND`, `anjir pi-refresh`,
  `anjir pi-refresh-relay` and the `/anjir-refresh` command (R7; Tasks 7-9, 10).
- Deferred `anjir_<operation>` tools generated from `anjir serve --schema`, with `.pi/settings.json`
  `defaultTools: ["+tool_search"]` and the single `anjir tools unavailable: <reason>` notice (R4; Task 10).
- The isolated PTY acceptance driver `scripts/pi_n1_live_driver.py` (Task 11).
- One pid-namespace rule for the facts validator, `Pi.is_alive` and the refresh idle gate (R7, AC12; Task 12).
- The PI4 disposition matrix with generator, validator and byte-equal inputs in `docs/evidence/pi-n1/` (R9, AC8).

Live evidence, from the retained untracked archives and the PM facts:

- VPS as `dev` through PX8 (host `free-vps`, revision `5adfffd`, Pi 1.4.0): `tools` 20 assertions OK, `context` 5 OK,
  `verdict` 5 OK, `seat-result` 6 OK (`.devrun/pi-n1/facts/task-11/live-round-6.tgz`, `live-round-7.tgz`; the decision row of
  2026-10-31 "PI-N1 live smoke results and consequences" records the earlier round with `tools` 19 assertions PASS and one
  judge problem open).
- VPS `--case refresh`, 2026-11-02/03: 18 assertions OK.
- Mac `--cost` runs `pi-first`, `pi-workflow`, `claude-first`, `claude-workflow`: OK (raw evidence in
  `.devrun/pi-n1/facts/acceptance/cost/`, untracked). The PM wrote `cost-comparison.md` there on 2026-11-03 (every pair
  non-comparable: different models, providers and loadouts). The cost evidence records raw usage; it is not a savings claim and no number is quoted here.
- The cost-case blocker was `cost_run` not passing `PI_N1_PROBE_EVENTS` (fixed `e7bdebd`).
- AC12 Mac clause: both retained `pi-first` facts files print `pid_ns` `None` (PM, 2026-11-03).
- `claude-workflow` had been a wrong PASS: `claude -p` refused the Bash call, and after that the installed anjir lacked
  `operation`; fixed `a305e57`.

Open, PM-owned, not closed by this retro: the release (`scripts/release.sh`), the final green gate on both hosts, the PR, and the PM decision rows. Spec §8
item 2 (later PI4 scope and authority decisions) stays open: the matrix marks those items `needs a decision`. This slice does not move
the PM seat to Pi and claims no cutover and no saving.

## Seat-run data

`anjir metrics pi-n1`, taken 2026-11-03 at HEAD, header and the two summary tables verbatim. The 158-row "Runs" table is left out
of this file; the same command prints it.

```
# Seat runs: pi-n1

Runs: 158 (open: 0). Projects: 1. First start: 2026-10-26 22:00. Last end: 2026-11-01 22:31. Wall: 8671.7 min. Times: WIB.

## Per phase

| Phase | Runs | Active min | Wall min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | 31 | 117.9 | 7788.0 | 0 | 0 | 0 | 31 | 0 | 0 |
| plan | 26 | 290.7 | 6930.6 | 0 | 0 | 0 | 26 | 0 | 0 |
| develop | 81 | 1822.0 | 5347.7 | 0 | 0 | 0 | 80 | 1 | 0 |
| first-pass | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |
| code-review | 20 | 100.4 | 3652.7 | 0 | 1 | 0 | 19 | 0 | 0 |
| qa | 0 | 0.0 | — | 0 | 0 | 0 | 0 | 0 | 0 |
| total | 158 | 2329.7 | 8671.7 | 0 | 1 | 0 | 156 | 1 | 0 |

## Per seat and model

| Phase | Seat | Model | Runs | Min | ok | blocking | blocked | none | error | open |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| spec | fabian | kenari/gpt-6-1-sol | 4 | 4.5 | 0 | 0 | 0 | 4 | 0 | 0 |
| spec | helper | openai/gpt-6.1-sol | 3 | 10.7 | 0 | 0 | 0 | 3 | 0 | 0 |
| spec | spec-author | openai/gpt-5.6-terra | 20 | 91.1 | 0 | 0 | 0 | 20 | 0 | 0 |
| spec | spec-author | zai/glm-5.3 | 4 | 11.6 | 0 | 0 | 0 | 4 | 0 | 0 |
| plan | developer-standard | kenari/deepseek-v4-1-flash | 4 | 144.2 | 0 | 0 | 0 | 4 | 0 | 0 |
| plan | plan-author | openai/gpt-6.1-sol | 11 | 84.7 | 0 | 0 | 0 | 11 | 0 | 0 |
| plan | plan-author | zai/glm-5.3 | 2 | 30.1 | 0 | 0 | 0 | 2 | 0 | 0 |
| plan | plan-review | kenari/gpt-6-1-sol | 2 | 3.6 | 0 | 0 | 0 | 2 | 0 | 0 |
| plan | plan-review | openai/gpt-5.6-terra | 3 | 5.8 | 0 | 0 | 0 | 3 | 0 | 0 |
| plan | plan-review | openai/gpt-6.1-sol | 4 | 22.4 | 0 | 0 | 0 | 4 | 0 | 0 |
| develop | developer-standard | kenari/deepseek-v4-1-flash | 52 | 1385.7 | 0 | 0 | 0 | 51 | 1 | 0 |
| develop | developer-standard | openai/gpt-5.6-terra | 24 | 236.5 | 0 | 0 | 0 | 24 | 0 | 0 |
| develop | developer-standard | openai/gpt-6.1-sol | 5 | 199.8 | 0 | 0 | 0 | 5 | 0 | 0 |
| code-review | code-review | claude-opus-5-5 | 1 | 10.8 | 0 | 1 | 0 | 0 | 0 | 0 |
| code-review | code-review | openai/gpt-6.1-sol | 19 | 89.5 | 0 | 0 | 0 | 19 | 0 | 0 |
```

The ledger ends at 2026-11-01 22:31 WIB. The live acceptance runs and cost runs of 2026-11-02/03 and the Claude cloud reviews are
not in it (next section).

## Unrecorded runs

Sources: the decision rows of `docs/decisions.md` that cite each session, and the PM facts of 2026-11-02/03. The ledger holds one
`claude-opus-5-5` run; every other Claude review below ran as a Claude cloud session and has no `seat_runs` row.

| Work | Where | Source |
| --- | --- | --- |
| Spec BA rounds (cloud Opus, sessions named per round) | Claude cloud lane | decision rows 2026-10-27 "PI-N1 spec revision N pm answers to BA round M" and 2026-10-31 rounds 17-19 |
| Plan review deltas rounds 2-5 and 10-15 (cloud Opus and Sonnet, sessions named per round) | Claude cloud lane | decision rows 2026-10-27 "plan review round N pm answers" and 2026-10-29 |
| Task 11 code review round 1 (`session_01LQikEDhHa5Y8Jfnv3xV71E`, blocking B1-B9) | Claude cloud lane | decision row 2026-10-31 "PI-N1 Task 11 code review round 1 answers" |
| Cloud Opus code review round 3: `OK`, findings 1, 3, 4 fixed in `e559fe6` | Claude cloud lane | PM fact 2026-11-02/03 |
| Live acceptance: VPS `--case refresh`, Mac `--cost` (4 cases), VPS cases `tools`, `context`, `verdict`, `seat-result` | PTY driver, not seat runs | PM facts; `.devrun/pi-n1/facts/acceptance/`, `.devrun/pi-n1/facts/task-11/live-round-*.tgz` |
| Task 1-11 VPS gate seats | VPS in-seat Terra runs named per task in the progress record | `.devrun/pi-n1/progress.md` |

The exact phase and times of the cloud sessions are not restated here; the cited decision rows carry their ids and dates.

## Commits

Base: master `4895213` (0.24.5); master merged three times: `d88c9bd` (`acac6b8`, PX8 0.25.0 + PF 0.26.0 + SO2a 0.27.0), `40ae1d4`
(0.32.1) and `00a549a` (0.32.2). `git log --no-merges master..HEAD` lists 161 commits at HEAD `00a549a`: 110 `docs`, 30 `fix`, 12
`test`, 9 `feat`. The 51 non-docs commits, oldest first, verbatim subjects:

```
7423bfa feat(pi): open the five identity-bound core writes
9a05893 feat(pi): add the one-request JSON CLI and boundary checks
db40878 fix(pi): strict UTF-8 request and JSON-only constants on the operation edge
94d433c test(pi): cover the operation edge response-encoding guard
d13c0d7 feat(pi): classify terminal JSONL without fallback
58a150d fix(pi): refuse malformed message_end, rank error stop first, reject JSON constants
29e7d32 feat(pi): record fresh run-bound results and separate stderr
e31d25e fix(pi): supplied result-file pair is the only evidence; anchor relative root to run cwd
f15b648 feat(pi): publish and read live model and context facts
c58577a fix(pi): publish the schema-2 model object; reject unrepresentable pids
09cb690 fix(handover): tell backup recipients whether they hold the seat
0627382 fix(handover): compare the accepted receiver by harness and native id
3de3fe0 feat(refresh): resolve tmux at call time for the refresh path
36e954b feat(pi): preserve PM executable in refresh carrier
d565d90 feat(pi): Pi refresh prechecks, offer and detached relay (Task 9)
92b40dc fix(pi): schema-2 quit gate and offer re-reads in the Pi relay
fda89ea feat(pi): expose deferred registry tools and refresh command
cb84c1c fix(pi): reject unsupported schemas before registering tools
af4d5ef fix(pi): guard tool registration and withdraw attempted tools on failure
19811eb test(pi): add isolated PTY and managed-result acceptance driver
8ce632a test(pi): fix driver per Task 11 review round 1, still blocked
32aa1f6 fix(pi): make the driver preflight per live case
98cb8a4 fix(pi): make the driver survive its first live Pi runs
8605797 fix(pi): load the compiler Pi provides; keep a rotated test credential
1eb7469 fix(pi): compare the schema notice from its marker to the line end
5adfffd fix(pi): treat a truncated notice repaint as the same notice
a713a6d test(pi): split refresh live and unit acceptance proofs
a5b9c1e fix(pi): validate live branch evidence by holder and retained fields
4807137 test(pi): keep driver fixtures off the autofs /home path
bfb307a test(pi): plain-data vectors for the driver judges
96c959d test(pi-n1): kill the safety and batch 1 driver mutants
a8476f9 test(pi-n1): K3 driver mutant vectors and the error review rows
6c68d7c test(pi-n1): K4 driver mutant vectors and the error review rows
9fe2964 test(pi-n1): K5 driver mutant vectors
cb29d27 test(pi-n1): K6 driver mutant vectors, K closed
ca53034 test(pi-n1): K7 vectors for run_pty and live_case, J record
519ed43 fix(pi-n1): Task 11 code review round 2 findings in the live driver
93a4302 fix(pi-n1): sender identity, seat step, retention, Claude cost counts
18b18b7 fix(pi): one pid-namespace rule for the three pid readers
c01fd9a fix(pi-n1): the live driver records a JSON view of the liveness sampler
2426354 fix(pi-n1): the live driver proves model access and seats its non-PM sender
372dcb8 fix(pi-n1): the live driver keeps the panes at a relay timeout
1f45cb3 fix(pi-n1): the live driver answers Pi's trust dialog for a successor
9b45dec fix(pi-n1): the live driver reads the relay, receiver and recovery facts correctly
eb8efd4 fix(pi-n1): the foreign-cancel receiver holds a seat, recovery's does not
d7ebbfc fix(pi-n1): pty cleanup survives a group that already ended on macOS
be9d147 fix(pi-n1): the driver child PATH finds the operator's node
e7bdebd fix(pi-n1): cost runs pass PI_N1_PROBE_EVENTS so the agent_end marker is seen
e559fe6 fix(pi-n1): CR3 findings 1, 3, 4 (cost tests, fresh session files, summed usage)
a305e57 fix(pi-n1): claude cost runs allow the one anjir operation call and use the branch anjir
fe10299 fix(pi-n1): align PI-N1 tests and code with ROSTER/COMPETENCE after the master merge
```

The merge of master 0.32.1 (`40ae1d4`) needed canonical seat names in `refresh.py` and the tests (`fe10299`). The 110 docs commits
are the design note, spec revisions 1-23, plan revisions 1-18, the review-answer and process rows; `git log --oneline
master..HEAD --no-merges` lists them. The task-to-commit map is in `.devrun/pi-n1/progress.md` (untracked).

## Review trail

Spec: 23 revisions by the spec author seat (Terra, then Z.ai GLM for the last ones); BA rounds in cloud Opus until round 19
(`OK`, approved at revision 19, `d3e11ab`), then revisions 20-23 for the pid namespace defect with BA rounds on Sol through kenari;
revision 23 `f9196d3` approved by BA `r-a8544fcc6329` `OK` (decision rows 2026-10-27, 2026-10-31, 2026-11-01).

Plan: revision 1 `4497a57` to revision 18 `23a15b8`, approved at revision 18 (sha 6ccc1c685e6d) after plan review `r-e452408aff7f`
`blocking` on revision 17 (finding 1) and delta `r-4a53cf8f78d2` `OK`. The §2.3(d) dry run (Tasks 1, 3, 4, 7) applied every task as
written and produced the plan revisions 10-15 (decision rows 2026-10-29).

Code review per task, from `.devrun/pi-n1/progress.md` (reviewer Sol unless noted):

| Task | Rounds |
| --- | --- |
| 1 | CR Sol `OK`, N1 closed |
| 2 | round 1 blocking (F1 UTF-8/surrogate wire, F2 NaN/Infinity); round 2 `OK` (R2-1 minor), closure check `OK` |
| 3 | round 1 blocking (F1-F3); round 2 `OK` |
| 4 | round 1 blocking (R1/R2, minor R3); round 2 `OK` |
| 5 | round 1 blocking (CR5-1 string model under schema 2, CR5-2 `OverflowError` pid); round 2 `OK`, F1 minor to roadmap row 33 |
| 6 | round 1 blocking (R1 receiver compared by native id only, R2, R3); round 2 `OK` |
| 7 | `OK`, N1 minor plan wording only |
| 8 | `OK`, C1/C2 minor closed by `facts/task-8/mutation-addendum-C1.md` |
| 9 | round 1 blocking (R1/R2 major); round 2 `OK` |
| 10 | round 1 blocking (R1/R2); round 2 blocking (R1), §2.2 design review row `pi-n1-task10` choice B; round 3 `OK` |
| 11 | cloud Opus round 1 blocking (B1-B9, M1, M2, m1-m4); Opus `r-0e5ba6da52ee` round 2 findings 1-8 (9-12 major, 13-18 minor), Task 10 reopened; cloud Opus round 3 `OK`, findings 1, 3, 4 fixed in `e559fe6` |
| 12 | no code review round is recorded in the progress record, which ends at Task 11 round 1; see the commit `18b18b7` and the decision rows of 2026-11-01 |

Cloud Opus review of the whole branch before merge is a PM item (not run by this documentation run).

## Baseline comparison

Mac full-suite gate counts recorded per task in `.devrun/pi-n1/progress.md` (all `OK`, 0 skips): Task 1 `Ran 1311`; Task 2 `Ran
1318`; Task 3 `Ran 1319`; Task 4 `Ran 1322`; Task 5 `Ran 1326`; Task 6 `Ran 1327`; Task 7 `Ran 1328`; Task 8 `Ran 1329`; Task 9
`Ran 1333`; Task 10 `Ran 1334`; Task 11 `Ran 1338` (in the pm copy). VPS in-seat gates ran the same counts with the six named VPS
skips (`skipped=6`) for Tasks 1-11. After the merge of master 0.32.1 the full suite was `Ran 1953` OK (PM fact 2026-11-02/03). The plan's
expected counts (B+2 = 1466 for Task 13) were written for the pre-merge base and are superseded by the merged tree; this documentation
run adds no test and ran only `test_packaging`.

## Process lessons

Rows added to `docs/process.md` §2.22 during PI-N1 (full text there). Rows that name PI-N1: 146 (a measurement runs in the context its
decision row names), 147 (an execution dry run uses the developer seat profile), 150 (a tool version a prerequisite observed is pinned
in every plan command), 151 (a plan review or dry run executes every distinct command spelling once), 152 (a design row lists every
finding of every input report), 154 (a pattern named in a pm row is read for its arguments), 156 (a commit or gate result is not a
stopping point), 157 (the `--estimate` unit follows the lane), 160 (a watch names the marker the launcher writes), 161, 162 (a
manual grep rule written into prose did not hold across a handover; the preflight runs the recorder's own brief lint), 171 (a K3
report claimed kills that mutmut did not show), 172 (after a Pi run the pm checks that the report file exists), 174 (a K4 report
counted kills with a private harness; the pm's mutmut run is the only count), 178 (a test-tool branch counts only after a live run on its host), 179 (a
justification citing a live row names the run), 182 (a brief that removes a call first lists what depends on it), 183 (cleanup in a test
tool never replaces the primary error), 184 (a design row that names code sites comes from a search of all readers; four BA rounds
for one reader). Rows 142-145, 148-149, 153, 155, 158-159, 163-170, 173, 175-177, 180-181 and 185-198 were written during the same
period and also cover other slices (MP1, MP2) or the lanes; they are not repeated here.

## Plan ambiguities

Copied verbatim from `.devrun/pi-n1/plan-ambiguities.md`. The file holds entries for Tasks 1-10 only; no entry exists for Task 11 or 12.

- Task 1: plan line 29 full-gate spelling with inline `PYTHONPATH` fails `test_foundation.TestFoundationNet.test_hooks_survive_missing_anjirlib` (developer Finding 1, pm reproduced); answered in decisions.md line 525, plan revision 14.
- Task 1: developer choices (DONE-t1.md "Developer choices": `_claude_session` name kept; empty-string `to` treated as null) go to code review.
- Task 3: "Open classification stores none, but caller does not finish an open run" vs spec §4 "in every such case `verdict_line` stores the named class" (the list includes `open`). Chose `("open","none","open")` (spec §4 + Task 4's "store spec class names only in `verdict_line`"); Task 4 always calls `terminal_result(raw, status, ended=True)`, so `open` is unreachable there and no later task depends on the alternative. Recorded in DONE-t3.md "Developer choices".
- Task 3: `tests/test_pi_result_rules.py` imports `anjirlib`, so the whole-suite rule `tests/test_support.py:224-238` (`test_whole_test_import_rule_has_only_named_exemptions`) requires a module-level `import support`; the plan's "pure in-process" wording does not mention it. Harmless (support's import is the suite's normal path/environment setup), but the mutmut scratch must then contain the full `tests/` tree, because mutmut copies `tests/` wholesale into `mutants/tests` and `import support` fails there otherwise. Applied; see DONE-t3.md plan finding F2.
- Task 3: the printed `[tool.mutmut]` block has no `also_copy`, while MUTPAT-3 (plan line ~303) says every block in §2.3 additionally carries `also_copy = ["anjir.py", "anjirlib"]`. Applied MUTPAT-3. No `pytest_add_cli_args` deselect applies: the Task 3 `tests_dir` is one pure test module with no structural import-direction test.
- Task 5 (blocking for a green gate, applied): `tests/test_config_cli_so2a.py:1215-1219` (SO2a q30) byte-pins
  `pi-extension/anjir.ts` to the merged-baseline sha256 `71f69bc6…9e695`, but Task 5's Files authorize changing
  exactly that file, and the pin is not in Task 5's Files or steps. The authorized edit necessarily fails q30
  (`FAIL: test_q30_surface_isolation`, 8aa8f395… != 71f69bc6…). Applied the minimal, strength-preserving fix:
  the hash literal now pins the Task-5 bytes `8aa8f395…aeee` and the comment names the new revision; nothing else
  in q30 changed. Task 10 changes the extension again and will need the same treatment (or the plan should drop
  the whole-file pin in favour of the invariant assertions q30 already makes below it). Recorded as DONE-t5.md
  plan finding F1.
- Task 5 (minor, applied): the plan's `test_context_lines` example `used=25/window=200 → 12%` cannot distinguish
  the M5b wrong-percentage mutant `100 * used // window → 101 * used // window` (both floor to 12), so M5b's own
  expected failure was unreachable with only that fixture. Added a second measurement inside the same method
  (`used=50/window=101 → 49%`; 101*50//101 = 50 ≠ 49) which kills the mutant. No new method, no count change.
  Recorded as DONE-t5.md plan finding F2.
- Task 5 (minor, applied): mutmut 3.8.0 generates zero mutants for the newly added module-level helper
  `adapters._field` (try/`return row[name]`/except has no mutable operator/literal), so it cannot have a
  pattern; MUTPAT-3's "newly extracted validation helper" branch is covered by the developer-added manual rows
  M5x-1/M5x-2. The M5m staticmethod fallback does NOT apply: `xǁPiǁcurrent_model__mutmut_*` (6) and
  `xǁPiǁcontext_facts__mutmut_*` (147) are generated. Recorded in `$TMPDIR/task5/mutmut/adapters/scope.txt`.
- Task 5 (scratch-only, applied): the (a) scratch copies also need `pi-extension` in `also_copy`, because
  `test_lifecycle_source` reads `pi-extension/anjir.ts` from the mutants tree (mutmut copies only the mutated
  module, `anjir.py`, `anjirlib` and the automatic `tests/`/`pyproject.toml`). Repo tree and product unaffected;
  recorded in each `scope.txt` and the scratch `pyproject.toml`.
- Task 5 (observation, no change): `adapters.Pi._facts` itself indexes `s["native_id"]`, so a session binding
  without `native_id` raises KeyError before `context_facts` validation can report a reason. Pre-existing
  behaviour, not changed; `_field` therefore only normalizes a missing `cwd` (or a Row without the column).
- Task 6 (deviation, applied): the plan names `_accepted_notice_body(offer, recipient, seat, receiver_native_id)`
  and "retain original handling for other conditions", but `_handover_notice` had no way to compute a body from
  the recipient it selects internally. The accepted path therefore passes an optional keyword
  `body_for(recipient)` through `_handover_notice`; every other condition still passes its fixed text and is
  unchanged. `_accepted_notice_body` is the only new helper and is enumerated in the mutmut scope.txt.
- Task 6 (applied): the plan's existing-test step names `test_handover` as the regression, and
  `tests/test_handover.py:606-611` (`test_sender_gone_before_accept_the_notice_goes_to_the_backup`) pinned the old
  backup wording, which AC9 explicitly replaces. Only that one assertion's expected body changed (prefix and tail
  kept); the method, its count and its strength are unchanged.
- Task 6 (note): `_accepted_notice_body` compares the recipient's `handle` to `offer["backup"]` and its
  `native_id` to the committed `accepted_by`, because the receiver's seat name moved to `<seat>@<project>` on
  accept; the sender check is implicit in routing precedence (the sender's handle is never the backup's).
  pm correction (2026-10-30, commit 09cb690): the committed code does not compare `handle` to `offer["backup"]`;
  it checks the sender explicitly by `(harness, native_id)` against `from_harness`/`from_native`, then the
  receiver by `native_id` against `accepted_by` (DONE-t6.md developer choice 2). The note above is stale.
- Task 7 (applied, note): clause (2)'s "patch `refresh.os.path.isfile` and `refresh.os.access`" patches the real
  `os.path`/`os` module attributes process-wide (there is no private probe seam, and adding one would put an
  unlisted helper inside the Task 7 mutmut scope). The test therefore gives each patch a `side_effect` that
  answers only for the resolver's candidate paths and calls the real function saved before patching for every
  other path, which is exactly what the plan's revision-15 wording asks for; the patch windows stay inside one
  subtest each.
- Task 7 (applied, choice): `resolve_tmux` calls `shutil.which("tmux")` once, eagerly, before testing the C4
  literal, and then tries the candidates in the spec's order (literal, absolute `which` result, `/usr/local/bin`,
  `/usr/bin`). The eager call does not change the returned path but makes the bare-name assertion
  (`which.call_args_list == [mock.call("tmux")]`) exact for every subtest.
- Task 7 (note): the Task 7 scope row's dry-run note ("seven pre-existing `_start_relay` survivors") is confirmed
  on this tree: the same seven mutants (25/26/27 on `CLAUDE_HOME`, 34/36/37 on the resolved-home append, 57 on
  `--launch-command`) survive, all on lines Task 7 does not change. One additional survivor,
  `x_resolve_tmux__mutmut_5` (`found = ""` for `None`), is an equivalent mutant on a changed line: the only use of
  `found` is the `not candidate or not isabs(candidate)` guard, where `""` and `None` behave identically.
- Task 8 (note): the Task 8 evidence command is spelled `python3 -B -m unittest tests.test_pm_launcher < /dev/null` without the
  root-cwd `PYTHONPATH="$PWD/tests:$PWD"` prefix that the plan's own "Inputs, evidence and execution conventions" require for
  every `tests.test_*` spelling (tests has no `__init__.py`). Run literally from the copy root with the system `python3` it fails
  `ModuleNotFoundError: No module named 'support'` (recorded `$TMPDIR/task8/logs/evidence-python3.out`); with the convention's
  `PYTHONPATH` both `python3` (3.15.2) and the venv `$PY` (3.12.14) run `Ran 14` OK. No code/plan change was made; the pm may
  want the Task 8 step to spell the prefix.
- Task 8 (choice): the plan requires updating the stale Pi subtest title but does not give its replacement text; the seat used
  `a Pi PM gets the VPS prefix and drops an inherited Claude command` (assertions untouched).
- Task 9 (choice): the plan names neither the Pi relay window nor how the relay learns the receiver pane id. The seat
  used `-n pi-relay` (Claude's is `pm-relay`) and `new-window -P -F '#{pane_id}'`, reading the first stdout line as
  the `send-keys -t` target; `test_pi_offer_and_start`/`test_pi_relay_order` pin both. Task 11's live driver must
  allow `-P -F` if it asserts the relay argv (finding F1/F2 in DONE-t9.md).
- Task 9 (choice): `pi_refresh_main`'s starter-failure block is three lines — the reason, the launch line (its own
  line, starting with the quoted carrier for pm) and a cancel hint — so the printed launch line is byte-identical to
  what the relay types (one `_pi_launch_line` call for both).
- Task 9 (choice): `_pi_notice_outcome` returns `None` while the `handover_notices` accepted row is still `claimed`
  even if an event exists: a claim means the delivery is in flight, which the seat read as spec §5's "pending". The
  plan's "sent row **or** event" wording would also admit the event; the stricter reading is pinned by
  `test_pi_relay_order [a claimed accepted-notice row is pending, not an outcome]`.
- Task 9 (choice): a naive schema-2 `observed_at` is read as UTC and a lowercase `z` suffix as unparsable (not
  ISO-8601). Both are pinned; the alternative for the naive case only lengthens the idle wait.
- Task 9 (note): M9f's "bypass sender/by-user recovery ownership" targets `anjirlib/core/handover.py`, outside the
  task's Files line; applied as one temporary edit and restored (SHA-256 `a98a358f…` unchanged), as Task 7 did.
- Task 9 (note): `_start_relay`'s two new keyword-only defaults yield equivalent survivors (`x__start_relay__mutmut_1/2`)
  because the default is only compared against `PI_RELAY_COMMAND`; recorded as a justified class in
  `$TMPDIR/task9/mutmut/refresh/survivor-table.md`.
- Task 10 (finding, minor): Task 2's `PROHIBITED_STORES` "configuration truth" pattern `\broster\b` collides with the
  allow-listed registry operation name `roster`, which Task 10's exact allow-list must name in the extension. The
  scan now blanks only the two `const ALLOWED_(READS|WRITES) = [...]` lines (asserted equal to Python's lists first);
  every other line is still scanned for all five store classes.
- Task 10 (choice): the extension imports Pi's bundled TypeBox `Unsafe` **dynamically** inside `loadOperationTools`
  (`await import("typebox")`), so an unresolvable module degrades to the one `anjir tools unavailable` notice instead
  of failing extension load. The supplied reference verifies the wrapper's type shape but not jiti module resolution.
- Task 10 (choice): `/anjir-refresh` shows Python's own output verbatim through one `ui.notify` call (multi-line on
  failure), so the Task 9 recovery block's launch line is visible without TypeScript rebuilding it.
- Task 10 (choice): a tool call returns the success result as `structuredContent` (with the JSON text as `content`),
  and an exit-3 `DOMAIN_REFUSED` envelope as `structuredContent` + `isError: true` + a short `CODE: message` content.

## Corrected and unrecorded results (primary-source notes)

- Task 10's first seat line recorded a passing gate before the gate had finished; the seat corrected it itself (progress record
  2026-10-30 16:40) and the PM committed the final bytes (`fda89ea`).
- The Task 10g seat line recorded a gate on intermediate bytes; the final bytes ran a second full suite (`Ran 1334`, OK) and the
  seat recorded the extra run (progress record 2026-10-30 19:35).
- A first live `claude-workflow` cost run was a wrong PASS (see "Outcome"); the blocked and pre-fix cost directories are retained
  beside the passing ones in `.devrun/pi-n1/facts/acceptance/cost/` (`*.blocked-*`, `*.pre-*`).
- Task 11 went through two blocking code review rounds on `--case refresh` and `--cost` before a real host ran them (process row 178)
  and a retention failure replaced the primary error in the first live run (row 183).
