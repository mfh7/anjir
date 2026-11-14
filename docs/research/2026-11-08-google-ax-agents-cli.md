# google/ax and google/agents-cli versus anjir (2026-11-08)

User question 2026-11-08 10:21 WIB: are either of these relevant to anjir, or could either replace it?
Sources read: both READMEs, AX `docs/concepts.md`, `docs/roadmap.md`, `docs/runner.md` (GitHub, 2026-11-08).

## Verdict

Neither replaces anjir, and neither is installed. Both work at a different layer. One idea from AX goes to the backlog.

## google/ax

- Go, Apache-2.0, created 2026-03-30, about 14.5k stars. The README warns of heavy development and major breaking
  changes before a stable release.
- What it is: a declarative, `kubectl`-shaped orchestrator that runs very large numbers of sandboxed agent tasks in a
  Kubernetes cluster, on top of Agent Substrate (gVisor WorkerPool, PostgreSQL, container images per task). Three
  manifest kinds: `Task`, `Workspace`, `Model`.
- Why it does not replace anjir: anjir coordinates a few subscription CLI sessions (Claude, Codex, Pi) on one Mac:
  seats and occupancy, verdict requests, messages between sessions, handover, quota-aware routing, and the
  gate/review process. AX has none of those; it schedules isolated tasks in a cluster. Using it would need a
  Kubernetes cluster, Substrate and a registry, for a problem anjir does not have.
- Ideas worth keeping:
  - `Workspace`: repos, MCP servers and skills are wired before the agent starts. The pm prepares QA and review clones
    by hand today (clone, copy `ui/node_modules`, copy briefs and `.devrun` notes); a declarative workspace spec for
    seat runs would remove that step. Backlog idea.
  - `ax suspend` / `ax resume` with checkpointed state, and `ax ssh` into a running task.
  - Roadmap: `Task` gains "token/timeout budgets, and approval policies", close to anjir's PF estimate and verdicts;
    worth comparing once it is specified.
  - `cmd/runners/claude-code-runner`: a runner contract example for Claude Code.

## google/agents-cli

- Python, Apache-2.0, created 2026-04-08, about 6.3k stars.
- What it is: a CLI plus skills that teach a coding agent to scaffold, evaluate, deploy and publish ADK agents on
  Google Cloud. Its FAQ: "a tool for coding agents, not a coding agent itself". It is not an orchestrator.
- Overlap with anjir: only evaluation. `eval analyze` clusters failure modes, `eval compare` compares two result
  files, `eval optimize` tunes prompts from eval data. This is near anjir's R3 calibration and model-fit map, but it
  is bound to ADK traces.
- Telemetry is on by default: a log entry in the user's own Google Cloud project, plus usage metadata in the
  `User-Agent` and `X-Goog-Api-Client` headers that Google receives. Opt out with `AGENTS_CLI_TELEMETRY=0` or
  `DO_NOT_TRACK=1`.
