# ROSTER implementation plan

Revision: 2; source HEAD: `726682d`; release: 0.28.0 (minor).
Spec: `docs/specs/2026-11-02-anjir-roster-design.md`, SHA-256 `af97e45fb110be1b91437cf949ac16c589aed1b9e16101d828df1b9246ebb9eb`.
Execution: developer seat, one task per run; PM owns commits and gates. §2.23 prevails.
Superpowers: 6.4.2; pinned reference `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`; expected in-tree copy `.devrun/roster/facts/superpowers-6.4.2/` absent. No external skill path read.

## Revision log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1 | Initial plan; settle pre-upgrade collisions and body-based edit detection | Task 1 | Spec R4/AC2; `config_store.py:710–748` rewrites provenance for replace; `config.py:47–133` currently overlays literal ids |
| 2 | close-now: Task 1 changes `config.effective["seats"]` keys before readers learn canonical names, so Tasks 1–4 cannot pass their gates (and `context.py:161` fails open) | Task 1 (files, contract, tests), Tasks 3, 5 (contract), Mutations | `occupancy.py:348,357,422`; `seat_runner.py:1097`; `context.py:161`; `refresh.py:322`; fixtures seed old names via `tests/support.py:450` |
| 2 | close-now: baseline storage must not bump `user_version` (`config_store.py:254` fails reads above 1, breaking long-lived old runners) | Task 1 (contract) | `config_store.py:254` |

## Baseline and gates

Author facts: `.devrun/roster/facts/plan-1-source-lines.txt` (commands and exit 0). No suite or live-project command run by this author. PM supplies baseline gate, expected discovered count and missing review/skill evidence before implementation; do not invent a count or a historical replay result.

Focused test shorthand below: `U FILE...` means run, for each file, `python3 -m unittest discover -s tests -t tests -p FILE`. All listed tests must pass, including added acceptance cases. Use isolated file-backed stores, project files and fake model children; never production data in tests. Full unmutated suite: `python3 -m unittest discover -s tests -t tests`. PM runs `sh scripts/gate.sh roster SCRATCH REF EXPECTED_TESTS` with actual existing scratch, reviewed ref and measured count at §2.16 boundaries, plus the §2.4 precommit host gate. Apply §2.6 containment between runs, progress/context checkpoints and §2.22 error review. Document/config-only commits use their declared checks rather than an invented behavioral suite requirement; final release gate still applies.

Tier rule (note §“Tier and stack mechanism”): first yes wins—dangerous/hidden failure high; reasoning beyond a repository pattern high; existing pattern mid; mechanically checkable without reasoning low. Labels route tasks only; no COMPETENCE admission/schema. PM announces actor/model before dispatch, retains author/reviewer independence, uses standing permitted substitutes, and keeps runner/tmux work local.

## Global Constraints

- No bulk rename migration, no rewriting seat-run rows, occupancy ids, messages, offers, handoffs, actor ids, logs, session directories or provenance hashes.
- No competence scoring, stack/tier admission, calibration, quota-selection UI, event hub, SSH sync, organization UI, approval-queue service or new sandbox grants are introduced.
- Release 0.28.0 through the release tool, not handwritten version blocks.

## Task 1 — First usable canonical configuration and team

Requirements: R1, R2, R4, R5, R6, R8, R9

**Goal:** ship the canonical defaults and a read-only, deterministic installation projection before touching historical runtime rows.
**Files:** new `anjirlib/core/seat_names.py`; `anjirlib/defaults/{seats,manifest}.toml`, new actor files under `anjirlib/defaults/actors/`; `anjirlib/core/{config_codec,config_store,config,roster}.py`; compatibility-seam call sites `anjirlib/core/{occupancy,seat_runner,context,refresh}.py` (lookups only: `occupancy.py:348,357,422` and `seat_entry`, `seat_runner.py:1097` `_resolve_run_actor`, `context.py:161`, `refresh.py:322`); `anjirlib/cli/config.py`; `anjirlib/api/{ops_config,ops_roster}.py`; `tests/{test_config_so2a,test_config_cli_so2a,test_roster,test_seat_actor,test_api,test_context,test_refresh,test_handover,test_occupancy,test_seat_runner,test_gate}.py`, new in-process `tests/test_roster_projection.py`.
**Stack:** Python/SQLite/TOML. **Tier:** high (silent data/policy loss).

**Contract:**
- One shared resolver separates explicit input (notice while enabled, exit 2 after the source/release PI-N1 switch) from permanent stored-name resolution. Implement the exact R2 alias table; `reviewer` is retained inspection/history only, never mapped to a review job. Notices go to stderr, not JSON. Canonical+alias duplicate operands are diagnosed rather than generating duplicate logical records. Canonical output/new records; actor ids are never aliases.
- Ship precisely the spec's 21 contracts, 10 actors, exact model policies, five code-writer placements/order and per-seat substitute lists. Preserve omitted versus explicit project selections, including empty lists. Add/round-trip division, reports_to and allowed_models with R6 validation/inheritance; selected-out managers do not reappear. Include effective metadata/policy in the existing hash. Keep legacy actor ownership/null semantics for historical lookup, not default active selection. Keep the defaults manifest version unchanged until Task 9.
- Project-independent projection groups seat aliases **before** overlay/reference validation/selection. Preserve originals, base ids, ownership, bodies and provenance for inspection/export. Untouched imported mapped seats contribute none of their old persona/actor/policy fields: use the full shipped contract. One explicit override wins over untouched imports; identical explicit bodies coalesce after canonical normalization and missing-field inheritance. Canonical edits address that logical override, not a new duplicate. Normal export emits one logical canonical override; retained-original diagnostic/export data must be separately identifiable and lossless, never silently dropped or reimported as duplicate active seats. Removed reviewer stays in retained data only.
- **Edited means body change, not `updated_by=user`.** Track canonical pre-inheritance imported-body fingerprints separately from acknowledgment/base metadata, preserving missing-versus-explicit fields. Persist import baselines and actual body-change provenance transactionally for new imports/edits, **without a `user_version` bump** (`config_store.py:254` fails reads when `user_version` is above 1, which would break long-lived old runners): store them in config events or in an optional additive table that readers tolerate being absent (absent means `edit-status=unknown`, never a read failure), and keep `user_version` at 1; replace of an unchanged body and acknowledgment do not mark it edited. For old stores, use owning actor `legacy_seat`, migration/import evidence and a demonstrable original-body baseline (including frozen known legacy bodies from the repository fixture) to compare bodies. Do not read retired roster.toml as a runtime configuration source. A migration-owned original is imported; a user-marked body equal to its proven import baseline is also imported. A changed body is edited. If old evidence cannot prove the baseline, expose `edit-status=unknown`, not a fabricated “untouched” verdict; treat it conservatively as an override candidate. Preserve raw rows; additive baseline evidence does not rewrite their provenance.
- **Compatibility seam (Task 1 must leave Tasks 1–4 gate-green):** this task changes the keys of `config.effective["seats"]` to canonical names, while the later tasks own the full reader conversion. Therefore Task 1 adds the shared resolver as a thin compatibility seam at every lookup that tests membership in or reads `effective["seats"]` by a seat token, found by `rg`, not by this list. Known sites: `occupancy.seat_entry` and the `seats` membership checks (`occupancy.py:348,357,387,422,604,763`), `_resolve_run_actor` (`seat_runner.py:1097`), the context gate (`context.py:161`), `handover.py:90` and refresh (`refresh.py:320`). A token (old alias or canonical) resolves to its canonical key before the lookup; behavior for an already canonical or custom token is unchanged. Gate fixtures that seed old names through `tests/support.py:450` keep passing unmodified. No other reader change belongs here: comparisons of stored seat strings, guards, admission and generated prompts stay with Tasks 2–5, which replace the seam call with their full canonical comparison and do not remove it. The seam never turns a failed lookup into success: `context.py:161` must not return `0, []` silently for a PM whose seat is only reachable through the alias.
- **Two different edits already saved before upgrade:** `config.effective` never raises the alias-conflict refusal and never selects by timestamp, ordinal, spelling or last-wins. For a mapped shipped seat with differing edited/unknown candidates, expose the complete **shipped seat** as the runtime fallback, with a structured conflict diagnostic naming every source id/status and explicitly saying no user override was applied. Return that diagnostic through existing config show/doctor/roster diagnostic surfaces; do not hide it in discarded metadata. Preserve all candidate bodies for export/repair. Project filtering still applies afterward. This is an explicit safe default, not a silent user-record winner. Inspection/occupancy/context/runner reads remain available; R7 still controls launch permission.
- New edit/import candidates that leave differing explicit overrides for one seat refuse atomically with both ids and export/edit/import repair instructions. Reads never invoke that validator. Allow a terminal repair candidate that actually resolves the collision, with no intermediate partial write. Identical aliases coalesce; canonical writes update the logical override and retain the historical originals separately. No other project's selection file changes.

**Tests to pass:** `U test_roster_projection.py test_config_so2a.py test_config_cli_so2a.py test_roster.py test_seat_actor.py test_api.py test_context.py test_refresh.py test_handover.py test_occupancy.py test_seat_runner.py test_gate.py` (AC1, AC2, AC7 metadata; the last six files prove the seam). Include actual legacy-import of `tests/fixtures/live-roster.toml`, unchanged replace changing updated_by on every row, a changed-body replace, acknowledgment without body change, two differing edits stored **before** upgrade, identical edited aliases, uncertain baseline, canonical repair, cross-project old/new selections, original-row snapshots and read callers. Add a test that the PM gate does not fail open: with a fixture that seeds old `pm` names (via `tests/support.py:450`) and one with canonical `project-manager`, an over-threshold PM occupancy still gets the gate refusal (non-zero) and never the silent `0, []` return, and a PM below threshold still passes. Re-run the Task 2–5 reader suites above to prove the seam keeps their existing fixtures passing. Fresh A/B and imported installations choose shipped code-writer-high, never null-model Arya; explicit actor filtering still warns. Test that a store with the optional baseline table or events absent reads cleanly and that `PRAGMA user_version` stays 1 after every write path. Compare export/reimport, hashes and disk snapshots. Exercise empty/duplicate/nonconcrete policies, invalid division, unknown installation reports_to, selected-out reports_to, legacy missing fields and custom-seat concrete-model derivation.
**Dry run (§2.23):** only the unproven legacy-body classification/collision step, in a detached copy with the fixture and a pre-upgrade conflicting store; prove fallback and no raw-row changes before relying on it. PM supplies any recorded source evidence; do not claim live-history replay.
**Early real use:** after this task's tests/gate, PM runs canonical config/roster/profile inspection in its actual selected project, records exact output/actor/policy and reviews what ran. Do not wait for the rest of the slice for this first useful path.
**Last step:** stop; the pm commits.

## Task 2 — Canonical occupied addresses and handoffs

Requirements: R1, R2, R3, R4, R6, R9

**Goal:** make a canonical seat usable against existing occupied addresses.
**Files:** `anjirlib/core/{occupancy,sessions,handoffs,handover,roster,views}.py`, `anjirlib/cli/main.py`, `anjirlib/api/{ops_core,ops_sessions,ops_handoffs,ops_handover,ops_roster}.py`; `tests/{test_occupancy,test_sessions,test_handoffs,test_handover,test_roster,test_views,test_api,test_cli}.py`.
**Stack:** Python/SQLite. **Tier:** high (duplicate holder/provenance loss).
**Contract:** route explicit operands and stored comparisons through Task 1's resolver (Task 1's compatibility seam at `occupancy.py:348,357,422` stays in place; this task adds the stored-address comparisons). Alias and canonical spelling denote one project-scoped live address; locking/live-holder checks cannot be bypassed. Old messages/offers/handoffs/occupancies and legacy actor ownership still work without updates to their ids, content or hashes; output/prompts are canonical. Keep single active seat per session, cross-project isolation and read-only removed-reviewer inspection. Views/whoami/profile expose new metadata appropriately.
**Tests to pass:** `U test_occupancy.py test_sessions.py test_handoffs.py test_handover.py test_roster.py test_views.py test_api.py test_cli.py` (AC2 runtime reader, AC3, AC5 alias window). Seed pm/arya/fabian/luna-maya, mixed-spelling concurrent acquisitions, retained reviewer, pending offers and delivery; assert exact before/after historical snapshots, notice/cutoff parity CLI/API, no cross-project holder leak. PM then exercises a permitted canonical address/handoff on real project use and records/reviews results.
**Last step:** stop; the pm commits.

## Task 3 — Guard continuity, historical evidence and Pi resume

Requirements: R2, R3, R5, R9

**Goal:** a rename cannot reset review history or invalidate executed evidence.
**Files:** `anjirlib/core/{seat_runs,seat_runner,seat_recorder,seat_reports}.py`; `tests/{test_seat_runs,test_seat_runs_process,test_seat_runner,test_seat_reports,test_pf_ledger,test_pf_containment,test_containment}.py`.
**Stack:** Python/SQLite. **Tier:** high (guard bypass).
**Contract:** (Task 1's seam at `seat_runner.py:1097` stays) canonicalize both sides of seat comparisons, merging histories in existing `(started_at,id)` order within project/slice/literal phase, preserving executed null-kind/seat filters and last-OK semantics; senior-advisor replaces only the co-pm exemption. No phase, PM-row-kind or sandbox-policy rename. First-pass/develop/QA model separation and PF evidence rules remain model-based regardless of actor id. Historical reviewer rows still count as executed evidence, but gain no automatic resume target. Ended old-name Pi resumes use same project/slice/canonical seat and original session directory; reject active, foreign, non-Pi or missing-directory rows. New launch admission remains current policy.
**Tests to pass:** `U test_seat_runs.py test_seat_runs_process.py test_seat_runner.py test_seat_reports.py test_pf_ledger.py test_pf_containment.py test_containment.py` (AC4, AC5). Mixed fabian/ba/spec-reviewer OK and old/new plan blocks in both directions, tied timestamps, last OK, isolation, exemption, shared-model actors, historical reviewer metrics/PF/verdicts, refusal/PM exclusions and every resume rejection.
**Dry run (§2.23):** only unproven merged-history guard replay, on supplied recorded-run facts if available plus PI-N1-shaped isolated fixtures; report refused count and required refusals, or explicitly report that real-run facts remain unavailable. No live ledger read by a seat.
**Last step:** stop; the pm commits.

## Task 4 — Exact host policy admission

Requirements: R2, R5, R6, R7

**Goal:** enforce current seat/model/actor policy at the trusted boundary.
**Files:** `anjirlib/core/{seat_runner,seat_recorder,seat_runs}.py`, `anjirlib/cli/main.py`; `tests/{test_seat_runner,test_seat_runs_process,test_pf_recorder,test_pf_cli,test_seat_actor}.py`.
**Stack:** Python/SQLite. **Tier:** high (unauthorized model child).
**Contract:** resolve current project seat/policy before child launch **and** at insertion-time recheck. Require selected known seat, exact full model-id membership and an effective matching actor. Reject with exit 2 and seat/requested/permitted/available choices; no override bypass, override suggestion, prefix/provider normalization or silent substitution. Use existing routable refusal recording and area retention. Preserve unrelated guard overrides and all PF/containment/account restrictions; actor placement is not a grant. Explicit cloud/local Sonnet actors are same model for independence.
**Tests to pass:** `U test_seat_runner.py test_seat_runs_process.py test_pf_recorder.py test_pf_cli.py test_seat_actor.py` (AC7). Success for a permitted independent substitute; disallowed/provider-lookalike model, absent/excluded seat, filtered actor and null-only legacy actor refusals. Repeat through direct runner payload, --override and changed config between precheck/insertion; assert zero model-child calls, retained-area/refusal records and no override advice. Assert conflicting legacy projection still reads and admission evaluates its declared fallback policy.
**Last step:** stop; the pm commits.

## Task 5 — PM refresh and gate integration

Requirements: R2, R3, R9

**Goal:** existing PMs retain threshold, refresh and recovery behavior.
**Files:** `anjirlib/core/{refresh,context,handover,seat_runner}.py`, `anjirlib/cli/main.py`; `tests/{test_refresh,test_context,test_handover,test_gate,test_seat_runner}.py`.
**Stack:** Python/process integration. **Tier:** high (broken PM handover/authority).
**Contract:** (Task 1's seam at `context.py:161` and `refresh.py:322` stays; this task adds the PM-row, prompt and recovery behavior) canonical project-manager backed by old pm occupancy gates at unchanged model thresholds. Refresh/offer/cancel/accept and old issued --seat pm input work during the window; generated commands/prompts and new PM row seats are canonical. Recover old pm rows; keep kind=pm-session and existing wrapper/window names. Hooks already call gate: change its comparison, not a blanket reinstall.
**Tests to pass:** `U test_refresh.py test_context.py test_handover.py test_gate.py test_seat_runner.py` (AC6). Old occupancy at/below threshold, non-PM, old/new offers, pending acceptance, canonical emitted prompt, PM-row recovery, conflict-projection context read. Inventory every production old-seat literal as changed, compatible or non-seat; test selected exclusions (phase qa/code-review, sandbox pm, pm-session) remain unchanged.
**Last step:** stop; the pm commits.

## Task 6 — Acknowledge one current default version

Requirements: R2, R4, R6, R8

**Goal:** clear only the acknowledged base-changed warning without editing an override.
**Files:** `anjirlib/core/{config,config_store}.py`, `anjirlib/cli/config.py`, doctor presentation in `anjir.py` if needed; `tests/{test_config_so2a,test_config_cli_so2a,test_roster}.py`.
**Stack:** Python/SQLite. **Tier:** high (atomic provenance/authority handling).
**Contract:** terminal-only `config acknowledge KIND ID` uses existing served-sibling transaction/event machinery, canonical logical/base resolution and current shipped version. No override-body, actor or edited-status change. Idempotent, entity/version scoped; next shipped version warns again. Nonterminal/missing/non-override requests refuse before writes; diff/doctor are read-only and never acknowledgment. Existing empty/filtered-actor diagnostics remain useful. No global warning reset or retired-roster move.
**Tests to pass:** `U test_config_so2a.py test_config_cli_so2a.py test_roster.py` (AC8). Old base acknowledged via canonical id, second call, other entities, next version, diff unchanged, byte-equivalent body/provenance snapshots and all no-write refusals. Recheck Task 1 unchanged-replace/import classification and config hash round-trip.
**Last step:** stop; the pm commits.

## Task 7 — MP2 documentation-only correction

Requirements: R10

**Goal:** close MP2 QA finding 5 without behavioral resurrection.
**Files:** `docs/specs/2026-11-01-anjir-mp2-design.md`; module and `installed_identity` docstrings only in `anjirlib/core/runner_bootstrap.py`.
**Stack:** documentation/Python docstrings. **Tier:** low (specified mechanical correction).
**Contract:** opening revision-4 override additionally voids AC17/20/21; AC5 void in full. Qualify surviving AC4/6/7/16/18 with warning-only/no-frame/no-capture: digest tests survive, refusal/frame/drain/replacement/capture requirements do not. Docstrings describe optional identity triple/IdentityError and notice caller swallowing failure; no claim triple is sent or command fails locally. No statement or test changes.
**Tests/checks to pass:** targeted documentation comparison to MP2 revision 4 and `runner_bootstrap.py:114–136` / `seat_runner.py:153–164`; compare Python AST before/after ignoring docstrings, proving all executable statements unchanged. Review every named acceptance clause and opening void list; no behavioral mutation or full suite required for this cleanup (§2.5).
**Last step:** stop; the pm commits.

## Task 8 — Current docs, acceptance evidence and slice review

Requirements: R1, R2, R3, R4, R5, R6, R7, R8, R9, R10

**Goal:** reconcile current guidance with tested behavior and close all real acceptance failures.
**Files:** `README.md`, `docs/{reference,process,roadmap}.md`, current routing/example documents identified by inventory; `.devrun/roster/{progress.md,facts/,}` evidence. Historical evidence stays unchanged. Product/test fixes become separately numbered PM-approved tasks, not hidden in this documentation task.
**Stack:** documentation/test evidence. **Tier:** mid (existing documentation/evidence patterns).
**Contract:** canonical current commands, explicit alias window/source switch and removed reviewer choices; policy versus actor selection/ability; standing different-model substitutes and explicit Terra assignment; cloud $20 reserve/local runner-tmux constraints without promised Claude B availability or wider grants. Record early real path, actual elapsed slice time, findings as close-now or follow-when-used plus reopening event, source-backed error reviews and AC1–AC10 results. Current-behavior claims cite checked code lines per process rule 123. No COMPETENCE/SYNC implementation or fabricated calibration/replay.
**Tests/checks to pass:** requirements/AC matrix, production token-disposition inventory including facade/hook surfaces, current-doc command review against code, `python3 scripts/traceability.py docs/specs/2026-11-02-anjir-roster-design.md docs/plans/2026-11-02-anjir-roster.md`. PM assembles already-passing focused suites, mutations and full host gate; independent first-pass then code review then QA per §2.15, bounded by §2.23. Review after what ran; one document reviewer/revision round, second reviewer permitted only for this high-risk slice. All actual broken rename/admission/acceptance findings close now; fixes get their own gates/review as applicable.
**Last step:** stop; the pm commits.

## Task 9 — PM release 0.28.0 (last)

Requirements: R9

**Goal:** release reviewed, green ROSTER through the repository tool.
**Files:** release tool's five declared records, including `anjirlib/defaults/manifest.toml`, plus verified release notes; `.devrun/roster/` release evidence.
**Stack:** shell/release records. **Tier:** low (mechanically validated existing tool). **Owner:** PM only.
**Contract:** after acceptance/review/QA and no close-now findings, run `scripts/release.sh 0.28.0 ROSTER`; no handwritten version blocks. Review declared-file diff, changelog/roadmap and default-version acknowledgment behavior. Tool makes no commits/tags/pushes/network calls; PM alone handles subsequent authorized release operations after green gate and records actual time. No undeclared data deletion, restart or new cost.
**Tests/checks to pass:** `U test_release.py test_packaging.py`; release tool exits 0 and version records agree; full PM gate on release/docs commit before publication. No dry run unless an actual unproven release assumption appears; ordinary existing-tool execution is not marked irreversible.
**Last step:** stop; the pm commits.

## Mutations

Classification: pure new resolver/projection logic, codec and guard comparisons are (a) when exercised solely in-process; add `test_roster_projection.py` / a pure guard test file if existing integration tests cannot supply an in-process tests_dir. Run pinned mutmut 3.8.0 per §2.3 in PM-provided isolated scratch; kill or justify survivors before review. Store evidence in `.devrun/roster/facts/`. Other changed Python runtime/CLI/store modules tested through subprocesses are (b); documentation/docstrings/default data use explicit contract/diff checks. Do not run a subprocess-bearing file as mutmut tests_dir.

Manual (b) set below covers independent integration properties; mutate only in a scratch copy, one edit at a time. Each row's revert is restore exactly the pre-mutation target; rerun the same focused command and require PASS. `U` is defined above. Never mutate a live store/session. Extend the table before committing if implementation adds a distinct acceptance property.

| Task/target | Smallest removed/reversed property | Focused command | Expected failure |
| --- | --- | --- | --- |
| 1 store/projection | use updated_by alone; separately choose last conflicting alias | U test_config_so2a.py test_roster_projection.py | unchanged-replace status; pre-upgrade conflict/no-winner assertions |
| 1 codec/store | drop new metadata during export; separately bypass canonical logical write/reference check | U test_config_so2a.py test_config_cli_so2a.py | round-trip/hash; no-duplicate/atomic repair assertions |
| 1 defaults | remove a seat/brief/actor/policy id or change placement order (one at a time) | U test_roster_projection.py | exact contract/policy/actor order assertions |
| 1 seam | drop the resolver at one of `occupancy.py:348/357/422`, `seat_runner.py:1097`, `context.py:161`, `refresh.py:322` (individually) | U test_occupancy.py test_seat_runner.py test_context.py test_refresh.py test_gate.py | alias/canonical lookup, PM-gate-not-fail-open and refresh cases |
| 1 baseline storage | bump `user_version`; separately make absent baseline storage a read error | U test_config_so2a.py test_roster_projection.py | user_version-stays-1 and absent-storage-reads-cleanly assertions |
| 2 occupancy/API | bypass alias live-holder check; separately rewrite historical address/hash | U test_occupancy.py test_api.py test_handoffs.py | duplicate holder; immutable historical evidence assertions |
| 2 boundary | disable notice/cutoff; separately map reviewer to a review job | U test_api.py test_cli.py | window exit/stderr; removed-reviewer assertions |
| 3 runner/reports | literal resume seat; separately include refusal/PM rows as executed | U test_seat_runner.py test_seat_reports.py test_pf_ledger.py | legacy-directory resume; metrics/PF evidence exclusion |
| 3 guards | omit canonical history merge; separately remove phase/project isolation, last OK or advisor exemption | U test_seat_runs.py | mixed-history, isolation, ordering and exemption cases respectively |
| 3 separation | compare actor instead of model | U test_seat_runs_process.py | shared-model first-pass/QA refusal |
| 4 host | bypass seat/policy/actor check, use normalized model, allow override, or omit insertion recheck (individually) | U test_seat_runner.py test_seat_runs_process.py | zero-child/refusal, exact-id and concurrent-policy cases |
| 4 recorder | discard refusal/retained area | U test_pf_recorder.py test_pf_cli.py | recorded refusal/retention assertion |
| 5 PM integration | literal pm check; separately emit old prompt or ignore old PM-row recovery | U test_context.py test_refresh.py test_handover.py test_gate.py test_seat_runner.py | canonical threshold, prompt and recovery cases |
| 6 acknowledge | bypass authority, alter body/status, clear all entities or ignore version (individually) | U test_config_cli_so2a.py test_config_so2a.py | no-write/body/status/scoped-next-version assertions |
| 7–8 docs | omit each named correction/current example | declared documentation comparison | named clause/example fails review; executable AST stays equal |
| 9 release tool (unchanged) | no product mutation planned | U test_release.py test_packaging.py | unmutated release/packaging checks pass |

## Final cross-check and Open questions

Coverage: R1→1/2/8; R2→1–6/8; R3→2/3/5/8; R4→1/2/6/8; R5→1/3/4/8; R6→1/2/4/6/8; R7→4/8; R8→1/6/8; R9→1/2/3/5/8/9; R10→7/8. AC1/2→1; AC3→2; AC4/5→3 (window also 1/2); AC6→5; AC7→1/4; AC8→6; AC9→8/9; AC10→7.

- PM must supply pinned skill copy, note-review record, baseline gate/count and available recorded-run facts. Missing here is not represented as completed review or replay. Task 1/3 narrowly test their unproven assumptions before implementation reliance; no blanket dry run.
- PI-N1 has no closing record: ship switch enabled; closure event owns the future explicit-input refusal switch. Historical resolution remains permanent.
- Follow-when-used: first permitted Sonnet/Haiku launch verifies model spellings; first Claude B/account refusal reopens the owning route/containment decision, not a ROSTER grant. First OpenAI quota stop conflicting with Claude history guard requires a permitted independent route, not guard bypass. First custom null-model-only seat use reopens concrete assignment/policy choice.
- Old stores without recoverable body baseline remain visibly unknown under Task 1, with deterministic, nonthrowing collision fallback and lossless repair; no request to inspect live configuration is implied.
