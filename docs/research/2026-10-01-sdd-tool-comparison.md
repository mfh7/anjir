# SDD tool comparison: OpenSpec, spec-kit, flow-next vs anjir's current method

Date: 2026-10-01
Sources: GitHub READMEs, docs, schemas, skill files (via GitHub MCP + WebFetch; no clone). All three tools researched by parallel subagents; anjir baseline read directly from `docs/process.md` and `docs/templates/`.

## Baseline: what anjir does now

From `docs/process.md` §2.12–2.18:

- Spec and plan seats follow superpowers v6.4.2 `brainstorming` + `writing-plans`, pinned at `~/.codex/plugins/cache/openai-curated-remote/superpowers/6.4.2/skills/`, copied to `.devrun/<slice>/facts/superpowers-6.4.2/` per slice.
- Paths: `docs/specs/`, `docs/plans/`, design note `docs/intent/<slice>.md` (template `docs/templates/design-note.md`).
- Format: `- **R<n>**`, `- **AC<n>** (R<n>)`, `## Task <n>` with `Requirements:` — validated by `scripts/traceability.py` before handoff.
- Gate substitution: design-note approval + BA `OK` replace the superpowers user-review gate; the spec-document-reviewer subagent is NOT dispatched.
- Seat routing: spec author Opus, BA Fable, plan author Sonnet, plan review Opus, dry run DeepSeek, developer DeepSeek, code review Opus, QA GLM, PM. Writer and reviewer models are never the same.
- Hard process anjir has that superpowers does not: review-round cap (§2.2: two blocking rounds on the same component → PM design review), mutation evidence (§2.3: mutmut for in-process modules, manual mutation table otherwise), containment block (§2.6), PM commits per task (§2.4), `anjir seat-run` recording and retro metrics (§2.18), `anjir gate` git hook, PM context refresh at 30% (§2.11).

Weak spots in the baseline, relevant below: no constitution or principle layer; no delta-spec semantics (specs are rewritten whole, evolution traced only via git history); spec drift against implementation is detected only when the code-review seat compares against the spec (§2.15); verdicts and review records live in transcript plus docs, not as machine-readable per-step proof files.

## 1. OpenSpec (Fission-AI/OpenSpec, 70.8k stars)

### Comparison with the current method

OpenSpec replaces the superpowers skill-text layer with its own 13 commands (`/opsx:explore|propose|apply|update|sync|archive|new|continue|ff|verify|bulk-archive|onboard`). Where it is richer than the baseline:

- **Delta-spec semantics.** A change declares `## ADDED Requirements`, `## MODIFIED Requirements` (full updated content), `## REMOVED Requirements` (with Reason + Migration), `## RENAMED Requirements` (FROM:/TO:). Merged into main specs at archive or early via `/opsx:sync`. The baseline has no delta mechanism — `docs/specs/*.md` is rewritten and evolution is only git history.
- **Deterministic validation.** `openspec validate` exits 1 on structural failure: scenarios must use exactly 4 hashtags, every requirement needs ≥1 scenario, a zero-delta change fails unless `skip_specs: true`, MODIFIED requirements are checked against the specs they would replace. Comparable in role to `scripts/traceability.py`, broader in coverage.
- **Requirement language.** RFC 2119 MUST/SHALL/SHOULD/MAY, scenarios in GIVEN/WHEN/THEN. Roughly equal in expressiveness to the baseline's R/AC pairs.

### Features and gaps

Has: delta specs + archive audit trail (`openspec/changes/archive/YYYY-MM-DD-<name>/`), structural CLI validation, Stores (beta) for cross-repo spec sharing, 30+ harness integrations (Claude Code gets command files; Codex gets skills-only `.agents/skills`).

Gaps vs anjir: **no TDD** (tasks.md is a bare checkbox skeleton, verification-annotated at most), **no code review** (explicitly "supports human review, but doesn't perform it"), **no orchestration** (grep for orchestration/multi-agent/subagent returned 0 hits), **no model separation**, **no mutation evidence**, **no per-task commit policy**, **no containment**, **no retro metrics**, **no CI integration** (only hook-friendly primitive is `openspec validate --archived`).

Approval: OpenSpec has **no approval primitive at all** — no sign-off command, no approval state, no approval record. Approval is literally the human deciding to type the next command. `/opsx:verify` is advisory, does not block archive, and does not run tests (it searches for tests, not executes).

### Estimated benefit

1. **Spec evolution becomes an auditable delta trail.** Today a reviewer compares spec revisions by diffing whole files. ADDED/MODIFIED/REMOVED/RENAMED makes the intent of each change explicit, which is what the §2.13 revision table tries to capture per-finding but not per-requirement.
2. **`openspec validate --archived` as a pre-commit hook** — fails if any archived change has an unchecked task. Adds a deterministic check the baseline lacks for the "tasks complete" question.
3. **Stores for cross-repo specs** — anjir currently scatters `docs/specs/` per project; a store gives one planning repo readable read-only by several code repos.

Friction: `openspec/` root vs anjir's `docs/specs/` (§2.12 path override needed); archive is interactive by design and needs `-y`/`--yes` for non-interactive use; skills self-select and stop to ask unless triggered as explicit requests; README assumes a single cleared context, so a multi-seat coordinator must route the change name per session.

## 2. spec-kit (github/spec-kit, 139.6k stars, v1.0.13)

### Comparison with the current method

spec-kit replaces the superpowers skill layer with its own command chain:

```
/speckit.constitution -> /speckit.specify -> /speckit.clarify /speckit.plan -> /speckit.checklist -> /speckit.tasks -> /speckit.analyze -> /speckit.implement -> /speckit.converge
```

Artifacts: `specs/NNN-name/` (spec.md, plan.md, research.md, data-model.md, contracts/, quickstart.md, tasks.md, checklists/) plus `.specify/memory/constitution.md`. The constitution is evaluated at Constitution Check gates inside `/speckit.plan` (ERROR if violations unjustified, escape via a Complexity Tracking table), at `/speckit.analyze`, and at `/speckit.converge`.

TDD is **optional, not default** — tasks are generated with tests only if the spec or user asks. Note: the root-level `spec-driven.md` article describes a stricter "Test-First Imperative, NON-NEGOTIABLE" regime; that is illustrative narrative, not shipped behavior. The baseline's mutation-evidence requirement is stricter.

### Features and gaps

Has: constitution layer, `/speckit.analyze` (read-only, six detection passes including requirement↔task coverage with a Coverage % table and unmapped-task detection), `/speckit.converge` (two outcomes: `Converged` leaves tasks.md byte-for-byte unchanged, or `tasks_appended` adds a convergence phase — repeat until Converged), workflow engine with `type: gate` steps that pause runs and resume via `specify workflow resume <run_id> --input spec_verdict=approve`, 40+ integrations.

**Direct conflict with anjir:** the workflow engine's gate steps and `verdict_input` duplicate anjir's verdict-based gates — running both double-prompts. Resolution: let anjir own verdicts and use a workflow overlay to remove the `review-spec`/`review-plan` gate steps, or feed coordinator verdicts in through the resume input.

Other gaps: no code review (converge checks spec conformance, not code quality), no PR machinery (branch + optional auto-commit only), memory is only the constitution file, no cross-session handover, `tasks.md` has no locking.

Additional friction: `tasks.md` ownership — converge is append-only and must never renumber, `/speckit.implement` treats `[X]` as ground truth, so anjir's PM-commit policy and spec-kit's task mutation need an explicit owner decision; `.specify/feature.json` is rewritten on every feature switch, so concurrent agents need `SPECIFY_FEATURE_DIRECTORY` + `SPECIFY_FEATURE_NO_PERSIST=1` or they clobber each other's active-feature pointer; git-extension auto-commits are off by default but enabling them would double-commit.

### Estimated benefit

1. **Constitution = a principle layer anjir does not have.** The closest existing artifact is `docs/decisions.md`, but that is reactive — a decision is recorded when a dispute arises. A constitution is evaluated proactively at plan and convergence time, and `/speckit.analyze` reports conflicts with it at CRITICAL severity automatically.
2. **`/speckit.converge` closes the drift gap.** The baseline detects spec-vs-code drift only when the code-review seat compares implementation against the spec near the end of the slice. Converge runs the comparison as a loop that terminates only when the task list is unchanged, catching drift earlier and cheaper.
3. **Coverage gate.** `/speckit.analyze` produces a requirement↔task coverage table. `scripts/traceability.py` verifies that R/AC formats link; it does not report requirements with zero tasks or tasks with no requirement.

## 3. flow-next (gmickel/flow-next, 704 stars)

### Comparison with the current method

flow-next is the thickest layer of the three and the closest to being a peer of anjir rather than a component. 26 commands plus a `flowctl` CLI; `/flow-next:flow` is a conductor running a five-hop loop (read starting point → route → run stage → re-evaluate → stop and report), with every stage printing `ran`, `skipped(<reason>)`, or `failed(<reason>)`.

Artifacts live in `.flow/` as paired `.md` + `.json`: specs, tasks, charts (decision records), memory, review-receipts, receipts. Task state is stored outside the working tree at `.git/flow-state/` so `git add -A` and branch switches cannot destroy it.

R-ID traceability: specs carry numbered acceptance criteria `**R1:**`, tasks declare `satisfies: [R1, R3]` in frontmatter, commits reference R-IDs, and `/flow-next:make-pr` renders a requirement-coverage table. Explicitly NOT ATDD — "it is never required to pre-exist as an executable test."

Cross-model review: backend registry `rp | codex | copilot | cursor | claude | host | none` with precedence from per-task `review:` pins down to config. The family rule ("the model that writes is never the model that reviews") is documented advice, not enforced — "a model's family cannot be verified from a name you invented" — though `host` review fails closed on single-family hosts. Three separate review skills: `plan-review` (design), `impl-review` (code quality), `spec-completion-review` (spec compliance). The baseline combines the last two in the code-review seat.

Verification: gates are authored in the spec's Quick commands block; `flowctl done` records evidence JSON and "no route closes a task on narration alone"; `gate check` honors a green receipt for the same commit and same command string so an unchanged HEAD skips the re-run. Stated limit: "Selection here is authored, never computed... it does not find the right tests for you."

`--auto` drives one spec through the stage set `{plan, plan-review, work, qa, make-pr, land}` and ends with one machine-parseable `PILOT_VERDICT` line. `--until=merge` also watches CI and review threads and merges. Guards: dirty guard (changes outside `.flow/` → `NEEDS_HUMAN`), pilot strikes ledger, never force-push, consent is current host context only — "never recovered from an environment variable, old transcript or receipt."

Memory: `.flow/memory/` with bug/knowledge/declined tracks, lifecycle `active | stale | hardened` where hardened graduates into enforced gates, searched by `flowctl memory search`.

### Features and gaps

Has: receipt files as immutable per-step proof with a `.history/` evidence chain; a review-backend abstraction; the plan-review / impl-review / spec-completion-review split; green-receipt gate dedup; parallel worker fan-out with isolated workspaces; on-disk state resumable between runs ("nothing is resumed from transcript"); zero registered hooks on any host.

Gaps vs anjir: **no multi-session coordination** — orchestration is within-session only; teams.md is about sharing one repo via committed artifacts, not a runtime session coordinator. So anjir's seat roster, handover, and verdict transport are still needed.

**Conflicts:**
- `land` claims merge authority outright: "Land invokes no driver; its merge gates remain authoritative." This collides with §2.15's "merge by the user."
- Consent for `--until=merge` is current host context only and explicitly does not transfer from an external coordinator's prior approval.
- Nested drivers are forbidden — anjir must stay outside flow-next's driver and invoke per item, not embed as a stage.
- Review loops would double unless anjir delegates review via `review.backend` or suppresses it with `review.backend none`.

**Integration seams (all documented):** `land.mergeVerdictCommand` routes the final merge go/no-go through anjir's verdict system; `PILOT_VERDICT` / `LAND_VERDICT` lines are machine-parseable and kept stable across versions; all state is on disk and readable between runs (`flowctl show <id> --json`, `.flow/review-receipts/*.json`); `flowctl review-rounds record`, `set-plan-review-status`, `set-completion-review-status` are separate invocations "by design — the host agent sequences them," so an external coordinator can drive the review ledger; `flowctl spec ready <id>` is the explicit unblock an external approver would call.

### Estimated benefit

1. **Receipts fill the proof gap.** anjir verdicts and review records live in transcript plus docs; a receipt is a file that "proves a step happened and gates the next one," with an immutable history chain. This makes §2.5's verification-skip records and §2.18's retro metrics cheaper to produce and audit.
2. **Green-receipt gate dedup.** `gate check` honors a receipt for the same commit and exact command, so an unchanged HEAD skips re-running. §2.5 has a manual classification table for when re-review may be skipped; this automates the common case.
3. **Three-way review split.** plan-review (design), impl-review (code quality), spec-completion-review (spec compliance) are separate skills with separate receipts. The baseline's code-review seat carries spec-compliance and code-quality together; splitting them lets each be routed to a different model, which sharpens the writer≠reviewer rule.
4. **Memory graduation.** `active | stale | hardened` where hardened entries become enforced gate inputs. The baseline has `docs/decisions.md` but no mechanism where a proven learning starts blocking future work.

## Verdict

- **OpenSpec** — thinnest, most complementary. Adds delta-spec semantics and deterministic validation; has no approval primitive so it does not fight anjir's verdict layer; zero orchestration so no seat-roster collision. Covers only spec authoring/validation/archive; anjir keeps everything else.
- **spec-kit** — adds the constitution and converge loop, which address the two clearest baseline weak spots (no principle layer, late drift detection). But the workflow gate engine duplicates anjir verdicts and needs an overlay or verdict-feeding convention, and `tasks.md` ownership requires an explicit policy decision.
- **flow-next** — largest potential gain (receipts, gate dedup, review split, memory graduation) but also the largest conflict surface: it claims merge authority, refuses transferred consent, and forbids nested drivers. Usable only via its documented seams, with `land` authority and review-loop ownership settled first.

If only one is adopted: **OpenSpec**, because it strictly adds capability without contending for anything anjir already owns. If the constitution + converge benefits are wanted without the gate-engine conflict: spec-kit with verdicts delegated to anjir and gate steps removed by overlay. flow-next should not be adopted piecemeal without first deciding who owns the merge verdict.

## Not verified

- OpenSpec: `.agents/skills/` directory listing (blocked twice by permission classifier); `src/` TypeScript bodies read but not analyzed; `website/`, `docs-lab/`, `bin/`, `scripts/`, `test/` not explored.
- spec-kit: version 1.0.13 from CHANGELOG head, not the releases API (timed out); `templates/commands/{clarify,checklist,taskstoissues}.md` not read in full; bug/assess extension internals second-hand; `specify init` scaffold tree reconstructed from docs, not enumerated.
- flow-next: `route-matrix.md` rows (only via narrative), `docs/flowctl.md` full reference, `docs/judge.md`, flow-next.dev site, `scripts/` flowctl implementation, root dogfooded `SPEC.md`/`STRATEGY.md`/`AGENTS.md`/`CLAUDE.md` — all not read.
- All star counts and growth rates are point-in-time (2026-10-01); ★/month is a rough proxy inflated by launch spikes and is not bot-checked.
