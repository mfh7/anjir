# Responsibility audit before the pm handover (pm, 2026-09-27)

Order of reasoning: responsibility → required capability and independence → model and runtime. No roster change and no new benchmark. Diagram: `anjir_roster_pm.svg` / `.png` (same shape as `anjir_roster_new.png`).

## Evidence used
- Authorship: since 2026-09-20, 78 of 82 commits touching `docs/specs` or `docs/plans` carry an Opus co-author line (73 Opus 5.5, 5 Opus 5) and 4 carry Sonnet 5. Accepted artifacts still needed many rounds even with Opus as author: C3 spec rev 9, Rooms spec rev 4.1, Rooms plan rev 2.4, FU plan rev 4, FV plan rev 4.
- Review quality: calibration `2026-09-27-qa-judgment-calibration.md` (plan review only; spec authoring, BA review of intent and post-implementation QA were not measured).
- Capacity: Claude `seven_day` 0.52 on Max 20x (2026-09-27 14:54; must fit Pro, about 1/20). ChatGPT is on the **Plus** plan (`plan_type: plus` in the Codex rollout). Its weekly limit reached 69% on 2026-09-24 and 83% on 2026-09-25, while Terra was mainly the QA seat doing dry runs; the current window reads 2%.
- Runtime facts: `2026-09-27-cost-plan.md`, the continuity test in the handoff, and the Opus co-PM design.

## Audit

| # | Responsibility | Who does it today | Independent or mixed | Seat or per call | Capability and independence needed | Model and runtime (decision) |
|---|---|---|---|---|---|---|
| 1 | **PM**: coordination, project state, routing, follow-up, closure, release steps (version, changelog, tag, roadmap), making sure artifacts get written and reviewed | Opus pm | **Mixed**: also 2, 4, 9, 11 and parts of 5 and 8 | Seat (`pm`, resident) | Reliable process discipline, honest status (the continuity test caught Terra claiming a seat it did not hold), tool use in Codex. It does not need to be the strongest reasoner once authoring moves out. | **Terra (Codex)**, one session per slice, `-m` pinned |
| 2 | **Spec author**: raw intent, conversation, decisions, evidence → normative spec, with acceptance criteria | Opus pm (implicit) | Mixed into the pm | Per call; talks to the user through the intent record, not live | Highest intent fidelity and stability, because errors propagate downstream. It needs the user's own words, not a pm paraphrase. | **Opus**, per call (headless or a short session), reading `docs/intent/<slice>.md` directly |
| 3 | **Intent capture**: the user's words, examples, decisions and authority, kept verbatim | Nowhere persistent: Claude transcripts and memory only (implicit Opus pm) | Mixed; lost when the pm session ends | Artifact, written by the pm | Verbatim recording; no interpretation | pm appends the user's own words to `docs/intent/<slice>.md`; decisions go to `docs/decisions.md` |
| 4 | **BA / functional analyst**: independent review of the spec against the original intent (alignment, completeness, contradictions, assumptions, edge cases, acceptance behavior) | Fabian (Fable), but usually briefed by the pm and reviewing the pm's spec | Independent model; **not independent input** (reads the pm's framing) | Seat (`fabian`) | Strong requirement reasoning, a model different from the spec author, direct reading of `docs/intent/` and the evidence | **Terra (Codex)** in the `fabian` seat (renamed role, not a new seat). Different family from the Opus author; Terra found 2/2 spec-level defects. |
| 5 | **Plan author**: approved spec + actual code → implementation plan | Opus pm (implicit) | Mixed into the pm | Per call | Codebase accuracy (plan rev 1 still had 4 defects), tool use; reads spec and code directly | **Terra (Codex)**, per call, in its own session (not the pm session) |
| 6 | **Plan / technical review**: feasibility, scope and intent preservation, invariants, dry-run evidence | Luna Maya (Terra) dry run + Fabian (Fable) | Independent, but it used up the QA role before implementation | Per call | A model different from the plan author; literal dry run for execution defects | **Opus** read-only per call (4/4 in the calibration) + **DeepSeek V4.1 Flash** headless dry run |
| 7 | **Developer pool** | Sonnet or Haiku subagents, DeepSeek pilot, Arya (Atria) seat mostly idle | Pool not defined | Per call (headless workers in their own worktrees); Arya seat kept for long background work | Tiered by task complexity; an author never verifies its own work | Tier routine: **DeepSeek V4.1 Flash** (kenari, proven literal executor). Tier standard: **DeepSeek V4 Flash** (AgentRouter), same results, different provider for parallel work. Tier complex: **Atria** (free, 12/12 on the heavy coding benchmark, slow, so background only) in the `arya` seat, with Terra as fallback |
| 8 | **Code review**: diff quality, correctness against the plan | Opus pm or post-execution review by Opus or Fable (implicit) | Mixed into the pm | Per call | A model different from the developer; risk-based, not every task | **Terra** read-only on the diff for complex-tier or risky tasks; routine tasks rely on tests plus QA |
| 9 | **Merge / acceptance decision support**: judging reviewer findings, resolving disputes | Opus pm (implicit) | Mixed | pm plus co-PM | Senior judgment; disputes with evidence | The pm decides; the co-PM covers disputes on triggers (E2), and unresolved disputes go to the user |
| 10 | **QA (post-implementation)**: delivered behavior against the spec and its acceptance criteria, regressions, sufficiency of evidence | **Almost none**: the pm ran the suite and Task 9 hands-on with the user | **Missing** | Seat (`luna-maya`, it has to exercise the running tool and talk to the pm) | Independent from the developer model and from the plan author; literal, evidence-first; needs acceptance criteria in the spec | **Undetermined** (no evidence yet): pilot on F3, see decisions |
| 11 | **co-PM**: architecture, assumptions, intent consistency, cross-slice reasoning, difficult judgment | Opus pm (implicit, the same session as everything else) | Mixed | **Seat (`co-pm`)**, addressable by the user; no routing authority; also called per trigger | Strongest judgment; independence from Terra | **Opus**. The user can talk to it directly; triggers E1-E4 and P1-P2 still apply. When Opus is the spec author, E1 is covered by the BA (Terra), so Opus does not review its own spec. |
| 12 | Rules and memory curation (user rules, feedback) | Opus pm, in Claude-only memory files | Mixed, and not portable | Artifact | Harness-neutral | Handoff "PM working rules" now; move them into the repo (`docs/`) when the pm changes |
| 13 | Cost and model decisions | Opus pm | Mixed | pm plus co-PM | Evidence-based and measured | The pm measures (Claude and ChatGPT pings daily); the co-PM checks at P2 milestones |

## Functions Opus did only because it was the pm
Spec authoring (2), intent capture (3), plan authoring (5), code review (8), dispute judgment (9), what little post-implementation verification existed (10), senior reasoning (11), memory curation (12) and cost decisions (13). None of them moves to Terra by default. 2 and 11 stay with Opus. 5 and 8 go to Terra with an Opus reviewer. 3 and 12 become artifacts. 10 becomes a real function.

## Load check
- **Claude (Pro):** spec author about $5-10 per slice, plan review $2-3, co-PM triggers about $4, so about $11-17 per slice. At 3-4 slices a week that is $35-70, about 35-65% of an estimated Pro week (±50%). It is tight but viable. Measure every call.
- **ChatGPT (Plus):** reached 83% in one week with Terra mainly doing QA dry runs. Those dry runs now move to DeepSeek, but Terra takes on pm, BA, plan author and code review. Measure the weekly `secondary.used_percent` from Codex rollouts daily. If it passes 70% before the week's midpoint, move code review (8) to Opus and plan authoring (5) to DeepSeek plus Opus review, in that order.

## Decisions that evidence cannot settle (for the user)
1. **The post-implementation QA model: DECIDED by the user 2026-09-27 (pilot approved).** Pilot in F3 with **GLM 5.3**, preferably the official Z.ai endpoint through `codex -p zai-codex` (profile file `~/.codex/zai-codex.config.toml`, GLM Coding Plan subscription instead of kenari per-token money); kenari GLM 5.3 via Codex (about Rp17K per run) is the fallback, and **GPT-6 Luna** (Codex, ChatGPT quota) is the comparison. GLM is a different family from the DeepSeek developer and the Terra plan author. Keep whichever finds real acceptance gaps in F3.
2. **ChatGPT capacity.** If the 70% trigger above fires, the choice is to upgrade ChatGPT or accept more Claude use. Both are subscription costs; this is the user's call when it happens.

## Seats, per-call roles and fallback chains (pm decision, 2026-09-27 19:40)

**Seat vs role.** A seat exists only where someone must be addressable in a live session: the user talking to it, or anjir messages and verdicts reaching it. Roles that only produce an artifact from primary inputs run per call as headless workers. They are identified by the role name in their report file (`docs/reviews/<slice>-<role>.md`) and their run log, not by a seat. Seats: `pm`, `co-pm` (new), `fabian` (BA), `luna-maya` (post-implementation QA), `arya` (complex developer). Per-call roles: spec author, plan author, plan review, code review, routine and standard developers, dry-run executor, mechanical helpers.

**Where free models fit.** Free models go where output is checked objectively: tests, literal dry runs, command execution, mechanical lookups. They stay out of judgment roles. In the calibration, free models scored 0-1/4 on plan review, and Nemotron 3 Super `:free` returned a false `OK`. Every fallback keeps the independence rule: a fallback reviewer never uses the same model as the artifact's author.

| Role | Seat | Primary | Fallback 1 | Fallback 2 | Notes |
|---|---|---|---|---|---|
| PM | pm | Terra (Codex, ChatGPT Plus) | GLM 5.3 via `codex -p zai-codex` (GLM Coding Plan) | Opus, short sessions | Switch when ChatGPT weekly passes 70% or Codex is down. GLM as pm is unmeasured: check its first slice closely. |
| co-PM | co-pm | Opus | Fable (costlier, same Claude quota) | Defer non-urgent triggers to the Claude reset; urgent ones go to Terra, marked "reduced independence" | Judgment role: no free fallback. |
| Spec author | per call | Opus | Fable | Terra, with the BA then switched to Opus or Fable | Highest intent fidelity required. |
| BA | fabian | Terra | GLM 5.3 (zai-codex) | Opus or Fable (only if the spec author is not that model) | Must read `docs/intent/` directly. |
| Plan author | per call | Terra | GLM 5.3 (zai-codex) | Opus (then plan review moves to Terra or Fable) | Reads spec + code directly. |
| Plan review, judgment | per call | Opus read-only | Fable | Terra (only if the plan author is not Terra) | Free models excluded (0-1/4, false OK). |
| Plan review, dry run | per call | DeepSeek V4.1 Flash (kenari, about Rp9) | DeepSeek V4 Flash `:free` (kenari) | Big Pickle (Zen, free; reproduced defects in the calibration) | Objective output (tests), so free models are fine. |
| Developer, routine | per call | DeepSeek V4.1 Flash (kenari) | DeepSeek V4 Flash `:free` (kenari) | DeepSeek V4 Flash (AgentRouter) | Gate: the task's tests must pass. |
| Developer, standard / parallel | per call | Big Pickle (Zen, free; 12/12 heavy coding) | Muse Spark 1.3 contributor (Zen, free; 12/12) | DeepSeek V4 Flash (AgentRouter) | Free first: output is checked by tests and code review. |
| Developer, complex | arya | Atria (free; 12/12, slow, background) | Terra | GLM 5.3 (zai-codex) | Senior developer never reviews its own code. |
| Code review | per call | Terra read-only on the diff | GLM 5.3 (zai-codex) | Opus | Risk-based; model differs from the developer. |
| QA, post-implementation | luna-maya | F3 pilot: GLM 5.3 (zai-codex, Lite credits) vs GPT-6 Luna | kenari GLM 5.3 Flash | Terra (only if Terra wrote neither the plan nor the code under test) | Model differs from the developer and the plan author. |
| Mechanical helpers (lookups, summaries, file listings) | per call | Big Pickle / Ling 3.0 Flash (Zen, free) | DeepSeek V4.1 Flash | — | Never used for decisions. |

**Switch rules.**
1. A provider error, timeout or quota cap moves the task to the next model in the chain. Record which model ran it in the review file and the roadmap.
2. Claude `seven_day` pace above 80%, or `five_hour` above 60%: drop co-PM P1 retros first. Spec author and plan review then move to their Fable or Terra fallbacks, and an Opus author is never paired with an Opus reviewer.
3. ChatGPT weekly above 70% before midweek: pm and BA move to GLM 5.3 (zai-codex); code review moves to Opus.
4. GLM Coding Plan limits are unknown: measure them in the F3 QA pilot before relying on GLM as a fallback for more than one seat at a time.
5. Space Bunny (free until about 2026-09-30) and Nemotron `:free` are not used.

## Every lane has a limit (measured 2026-09-27 19:50 with `scripts/capacity.sh`)

| Lane | Plan and limit | Used now | Resets | Read with |
|---|---|---|---|---|
| Claude | Max 20x until 2026-10-01, then Pro (about 1/20) | seven_day 52%, five_hour 1% | 2026-10-01 06:00 WIB | Haiku ping (`rate_limit_event`) |
| ChatGPT (Codex) | Plus | week 2%, 5h 4% (the previous week reached 83%) | 2026-10-04 | newest OpenAI Codex rollout (`payload.rate_limits`); stale if no recent OpenAI session |
| kenari | Studio: Rp300K per week, Rp1.2M per month; free models share 15 rpm | week Rp159,619 used, Rp140,381 left (mostly today's calibration) | 2026-10-03 21:40 WIB | `GET /v1/account/quota` |
| Z.ai | GLM Coding Plan **Lite**: 2,000 credits per 5 h, 10,000 per week | 66 credits (3% and 1%) | 5 h / 2026-10-04 | `GET /api/monitor/usage/quota/limit` |
| AgentRouter | prepaid balance | not readable | — | dashboard only |
| Zen / Atria free | unknown rate limits | — | — | failures show up as errors |

Consequences for the fallback chains:
- **Where GLM is paid per token on kenari, use GLM 5.3 Flash, not GLM 5.3.** Flash costs Rp2K in / Rp6K out / Rp350 cached per 1M tokens, against Rp10K / Rp66K / Rp4K for GLM 5.3, so it is 5-11x cheaper. On the calibration both scored 1/4. GLM 5.3 (full) is used through Z.ai Lite credits only: the QA pilot and the pm/BA/plan-author fallback. The pilot measures credits per run before GLM backs up more than one seat.
- **kenari's weekly Rp300K is the budget for all per-token work** (DeepSeek, GLM Flash, and the other paid kenari models). DeepSeek V4.1 Flash runs cost Rp9-100, so the budget is safe unless paid calibration-style runs are repeated. Big experiments need a pm estimate against the remaining week first.
- **Free lanes are rate-limited:** kenari free models share 15 rpm per account. Parallel free workers use Zen (Big Pickle, Muse contributor) first and kenari `:free` second.
- The pm runs `sh scripts/capacity.sh` at the start of each work session and before any batch of runs, and records the readings in the cost plan until 2026-10-01.
