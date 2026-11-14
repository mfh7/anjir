# Orchestrator design note — process as code, not as an LLM PM

Status: draft, not approved. Written 2026-11-08 by pm (Opus) on the user's request "catat desain keputusan terakhir".

## In plain words

On 2026-11-08 12:16 WIB the user stopped work and named what anjir fails at today:

1. It cannot run in another project: there is no mechanism and it was never tested.
2. It kills tokens and time: a simple task is faster and cheaper without anjir (LANE-PRUNE part A: about 6 hours for
   a 30-minute change; R3.1: 16 fixes and 8 review rounds).
3. It depends on one harness: nothing works without Claude Code and Opus.
4. The user still has to babysit it (chain stalls of 2 h 21 min on 2026-11-07 and 5 h 26 min on a `git-confirm-guard`
   prompt).

The cause, checked against the code with a second model (Antigravity, Gemini 3.8 Flash): most of anjir's way of
working lives in `docs/process.md` (536 lines) and is executed by an LLM PM that reads and obeys it. Every step is a
model turn (problem 2), only a strong model obeys it reliably (problem 3), and when the model forgets, stalls or hits a
permission prompt the chain stops (problem 4). The code is responsible for problem 1 and part of problem 3.

The direction: move the rules of `docs/process.md` into a deterministic orchestrator (a state machine in anjir's own
code). LLMs become workers called for bounded jobs (spec, plan, code, review, QA, bounded judgments). The rules are kept
as code, not dropped: they came from real failures.

## Code facts found (verified 2026-11-08)

| Location | Fact | Problem |
|---|---|---|
| `anjirlib/core/pm_start.py:35-37`, `:225-226` | worktrees root fixed at `~/work/worktrees/<repo>`, a personal convention, not configurable | 1 |
| `anjirlib/core/pm_launcher.py:48` | `_anjir_home()` uses raw `~/.anjir`, ignores `ANJIR_HOME` that `paths.home()` honours | 1 |
| `anjirlib/core/pm_launcher.py:161` | `ensure_runner` is called only by `pm-launch`; `seat-run` never starts the runner | 1 |
| `anjirlib/cli/main.py:482`, `anjirlib/core/seat_runs.py:12` | `seat-run` requires `--slice` and `--phase`; phases fixed to six labels | 1 |
| `scripts/gate.sh:21`, `:150`, `:162` | gate requires `.devrun/<slice>`, runs anjir's `unittest` suite and `verify_frozen_items.py` | 1 |
| `anjirlib/core/pm_start.py:25-26`, `anjirlib/core/refresh.py:223`, `:370` | default harness `claude`, model `claude-opus-5-5`; refresh accepts only harness `claude` | 3 |
| `docs/roadmap.md:93` | SUP (PM supervisor, approved 2026-11-04) is not started: no watchdog exists | 4 |

Not a cause: `PHASES` only labels seat runs for metrics and competence; no code forces a task through all six phases.
The `Errno 1 Operation not permitted` errors in the first outside analysis came from that analyser's sandbox, not from
anjir.

## Orchestrator shape (diagram v3, Antigravity, with pm review)

- `0. PRECHECK`: project root by `git rev-parse --show-toplevel`; `.anjir/project.toml` gives `test_cmd`, optional
  `release_cmd`, `worktrees_dir` (default outside the repo, for example `~/.anjir/worktrees/<repo>`), and
  `fast_path_max_diff_lines`.
- `1. TRIAGE_ROUTER`: bounded LLM judgment with structured output `{tier: small|slice, needs_spec: bool}`, per
  `docs/process.md` §2.23.
- Fast path: `ASSIGN_CODER` -> `RUN_PROJECT_TEST` -> `TARGETED_REVIEW` (model differs from the coder) ->
  `JUDGE_FINDINGS` (author, not typist). Promotion to the full pipeline when the diff passes the threshold, the
  reviewer says a spec is needed, or the test fails twice.
- Full pipeline: `DRAFT_SPEC` and `SPEC_REVIEW` when `needs_spec`; `DRAFT_PLAN`, `PLAN_REQ_GATE`, `EXECUTE_CODE`,
  `RUN_PROJECT_TEST`, `CODE_REVIEW`, `JUDGE_FINDINGS`, `QA_VERIFY`.
- Fix loop capped at 2 rounds; `COMMIT & MERGE`; `RELEASE` runs `release_cmd` when configured; user accept or demo.
- Seats, never model names, in the machine; models come from the roster or model-fit map; reviewer independence is
  checked by model.
- Watchdog: stall = log stopped growing for 20 minutes; recovery is resume once (`-c`), then another model from the
  roster, then escalate to the user; checkpoint every 30 minutes.

Antigravity agreed with the pm's first 9 review points with code and document evidence (some line citations were off:
`process.md:205` is the run area, `:201` the phase choice, `:7` the component definition).

## Open points (pm review of diagram v3, not yet answered)

Sent to Antigravity at 14:16 WIB; not answered: its quota ran out (reset in about 164 hours).

1. The change-model arrow returns to `PRECHECK`, which reruns triage; it must re-enter the same state with the new model.
2. The quota fit check runs only at the start; it must run before every seat run.
3. The fix loop has no arrow back to `RUN_PROJECT_TEST` and review.
4. The caps conflict: the fast path says 2 failures promote, the loop says more than 2 escalate. Proposed: fast path 2
   failures promote; full pipeline 2 blocking rounds go to `DESIGN_REVIEW`.
5. `docs/process.md` §2.2: two blocking rounds need a design review before another patch, not the user. A
   `DESIGN_REVIEW` state (bounded LLM, another model) is needed; the user only when it is stuck.
6. `SPEC_REVIEW` and `PLAN_REQ_GATE` blocking have no revision loop.
7. On promotion, the fast-path diff is either dropped or becomes input to the spec or plan: not decided.
8. A 30-minute checkpoint can lose up to 30 minutes: write every state transition to the SQLite ledger.
9. The full gate on the release head (`docs/process.md` §2.16 point 4) and target-branch conflict handling are missing
   before merge.
10. A user rejecting the demo after release needs a revert or new-task path.

## Decisions

- User 2026-11-08 12:16 WIB: stop the current work. LANE-PRUNE part B stays not started.
- User 2026-11-08 14:16 WIB: superpowers contributes to the nested spec-plan-execute process. The user will review
  superpowers again and build an own, simpler and better mechanism. Superpowers is off: user scope
  `superpowers@claude-plugins-official: false`, the chezmoi template the same (hub `a06207e`); the anjir repo was
  already off.
- User 2026-11-08 14:20 WIB: global CLAUDE.md rule replaced for now ("design note wajib (sementara)": short design note,
  wait for the user's OK; chezmoi hub `6693a5f`).

## Open questions for the user

- Spec approval in the full pipeline: the user approves every spec (as so far), `SPEC_REVIEW` alone, or only for
  slices the router marks risky (pm recommendation). Not answered.
- Whether to build this orchestrator at all, and in which order against the superpowers review. Not decided.
