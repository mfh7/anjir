# Orchestrator benchmark design note — anjir vs rig vs herdr plain vs Orca

Status: prepared, runs not started. Written 2026-11-08 by pm (Opus); decisions below are the user's unless marked
pm.

## Why

User 2026-11-08 19:03 WIB: dollars are the wrong measure (free models win any price comparison, and free models
cannot be used for production code in real projects). Measure tokens burned and time used, on one real, longer
build task, across anjir, rig (fork `mfh7/herdr-rig`), herdr plain, and Orca (`stablyai/orca`).

The 2026-11-08 small trial (`worktree.dir` in herdr-rig) is not reused: rig ran on free models and anjir stopped on
its seat policy before writing code.

## Task

Build `tally`, a time tracker, from the base repo `~/work/bench/tally-base` (commit `5072b56`, branch `main`). The
full, identical spec is `TASK.md` in that repo:

- backend: Python 3 standard library only, package `tally/`: SQLite storage (`$TALLY_DB`), CLI
  (`start`, `stop`, `ls`, `edit`, `rm`, `report --week|--month [--csv]`, `serve`), HTTP JSON API under `/api`;
- frontend (user 20:28 WIB: option B): Vite + TypeScript in `frontend/`; the base commit already holds the scaffold
  with `pnpm-lock.yaml` (TypeScript 7.0.2, Vite 8.3.6) and a `/api` dev proxy, and the pnpm store is warm, so every
  run starts from the same dependencies;
- `unittest` tests and a README.

Stack: Python, SQL, TypeScript, HTML/CSS.

## Models (user 20:31 and 20:47 WIB)

| Role | Model | Harness |
|---|---|---|
| Manager / PM, and the herdr plain baseline | `claude-sonnet-5-5` | Claude Code |
| Worker | `kenari/qwen3-5-397b-a17b:free` | pi |
| Reviewer | `kenari/nemotron-3-ultra-550b-a55b:free` (another family) | pi |

Free models are acceptable here because the test repo holds no production code; Claude is the only paid model
because only Claude runs in Claude Code. Worker and reviewer were picked by the benchmark in
`docs/research/2026-11-08-kenari-free-models-benchmark.md` (both 12/12). pi is the worker harness because it takes
`--model` in rig's pane mode; opencode's TUI does not (`rig.ts:39`).

kenari free-model limit on the Studio plan: 25 rpm, no daily limit (`/api/public/pricing` `free_tier.plan`).

## Claude without anjir noise (verified 2026-11-08 21:01 WIB)

Every Claude session in every run uses a clean config directory:

```
CLAUDE_CONFIG_DIR=$HOME/.claude-bench ENABLE_CLAUDEAI_MCP_SERVERS=false
```

with `USER` set (the macOS keychain lookup of the login uses it). `--bare` is not usable: it reads only
`ANTHROPIC_API_KEY`, never the OAuth subscription login.

Checked with stream-json on a logged-in Sonnet session: 0 hooks run (6 with the normal `~/.claude`), 0 MCP servers,
only the 4 builtin plugins, default output style, and the model reports no CLAUDE.md, memory or hook context.
Account-synced plugins (`productivity`, `engineering`, `cowork-plugin-management`, 14 MCP servers) are disabled in
`~/.claude-bench/settings.json`; the claude.ai connector by the env variable. Left in, the same for every run:
account-synced `anthropic-skills:*` skill descriptions and Claude Code's built-in reminders.

Per tool:
- herdr: the server is restarted with the env (panes inherit the server's env);
- rig: `rig install` writes to `~/.claude/skills` regardless of `CLAUDE_CONFIG_DIR` (`rig.ts:773`), so its three
  skills are copied into `~/.claude-bench/skills` by hand;
- Orca 1.4.253 (installed 2026-11-08 from the GitHub release, notarized, signed by Lovecast LLC, the LICENSE
  holder): started from `/Applications/Orca.app/Contents/MacOS/Orca` with the env;
- anjir: the same directory plus only anjir's own hook `anjir session-start claude`, added for the anjir run and
  removed after it. anjir's seat policy rejects the free models and Sonnet as PM, so the user imports a test config
  in their own terminal before the anjir run (`anjir config import`, guard AD8) and restores the backup after it.

## Measures

- Tokens: input, output, cache read and cache write, summed over every session of the run. Sources: Claude Code
  transcripts under `~/.claude-bench/projects/`, pi session files, kenari usage.
- Wall time: request sent to the hidden acceptance suite passing (or the stop rule).
- Interventions: every time a person acts (dialog, approval, unblock), with the reason.
- Quality: the hidden acceptance suite, `~/work/bench/acceptance/` (outside the test repos):
  `run_acceptance.sh <repo>` runs on a `git archive HEAD` copy: the repo's own tests, `pnpm install
  --frozen-lockfile`, `tsc --noEmit`, `pnpm build`, 29 hidden CLI and HTTP tests, 5 UI smoke checks on Edge
  headless. Validated: the reference implementation (`~/work/bench/reference/`) passes 29/29 and 5/5; the empty base
  passes 0/29 and 0/5.

## Rules

- One fresh clone of `tally-base` per run, the same start commit.
- Order (user 20:40 WIB: not in parallel): 1 rig, 2 anjir, 3 Orca, 4 herdr plain (last: all its tokens are Claude).
- At most 2 workers at a time in every tool (pm), to stay under 25 rpm; a `429 free_quota_rpm` is recorded as
  noise with its wait.
- Each tool is used as its README says. No tuning per tool.
- Stop rule: 3 hours wall time, or a blocker that needs a config change; recorded as not finished.
- Watchers (pm, after the 2026-11-08 rig trial, where the watcher waited for the text `done` that `rig ls` never
  prints for a finished ticket and missed the end by 37 minutes): every watcher ends on evidence (the task commit
  on the target branch, or `rig ls --all` status `done`), also ends and reports after 20 minutes without screen or
  log change, and its end condition is tested on the tool's real output before it is armed.

## Quota at preparation (`scripts/capacity.sh --machine`, 20:14 WIB)

Claude week 68% used (resets 2026-11-11); ChatGPT week 1%; kenari week 94.1% (free models are billed Rp0); Z.ai 0%.
