# anjir

> **Autonomous Nerd Justifying Independent Reasoning** — local coordination for
> conversations between Claude Code and Codex.

`anjir` gives agent sessions a shared ledger: named participants, bounded conversations,
delivery outcomes, explicit review verdicts, and compact handoffs. It is local-first:
Python 3.12+ and the standard library are enough.

```
Claude Code ── send ──> shared conversation ledger ──> Codex outbox
     ^                                                        │
     └────────────────── reply / verdict / delivery report ──┘
```

## What it solves

- Coordinate Claude Code and Codex without mistaking a chat reply for delivery.
- Track participants, hop budget, reply state, and attention items per project.
- Ask for an explicit `OK` or `blocking: ...` verdict; an open block prevents the
  **requester's** commits and pushes through installed Git hooks.
- Preserve State / Next / Context for the session that follows.

It is not a hosted messaging service or a security boundary. The local HTTP API currently
offers reads and events; writes intentionally return `403` until paired principals exist.

## Install once

`anjir` identifies a project from the Git root commit of the **current working directory**.
Install the executable on `PATH`, then invoke it from the project being coordinated—not from
this repository unless this is the project itself.

```bash
brew install uv
sh scripts/install.sh
export PATH="$HOME/.local/bin:$PATH"
anjir --help
```

The install script needs a **system `python3` 3.11+** on `PATH` (it asks it for the
configured locations through a small stdlib-only bridge, and stops before writing anything
without `tomllib`); the product itself runs on Python 3.12+. It runs a uv-managed Python 3.12
venv at `~/.anjir/venv`, renders the wrapper at `~/.anjir/bin/anjir`, and points
`~/.local/bin/anjir` at it, so a Homebrew Python upgrade cannot break the command. `sh scripts/install.sh` must run from this repository's root. Add the
`PATH` export to your shell profile if needed. A broken venv never blocks a session—hook
commands (`gate`, `session-start`, `codex-stop`) still exit 0—and is never silent: `anjir doctor`
shows `fail  venv` until you run `uv sync` (see `docs/reference.md`).

## Configure the team

Nothing is copied or edited by hand: anjir ships 21 default seats, each with a ready actor,
and keeps your changes in `config.db`, beside `state.db`. The seats are `project-manager`,
`senior-advisor`, `process-auditor`, `external-researcher`, `spike-investigator`,
`design-writer`, `ui-designer`, `spec-writer`, `spec-reviewer`, `plan-writer`, `plan-reviewer`,
`plan-dry-runner`, `code-writer`, `code-reviewer`, `behavior-verifier`, `test-suite-runner`,
`test-quality-auditor`, `security-reviewer`, `system-operator`, `document-writer` and
`mechanical-worker`. A seat is a kind of work; an actor is one worker with one model. A project
selects the seats and actors it uses in its project file; leaving a list out keeps the
installation default. The defaults have no team name. An actor's persona is opaque text.

The old names still work as input for now, with a one-line notice on stderr that names the new
one (`pm` is `project-manager`, `dev` is `code-writer`, and so on; the full table is in
`docs/reference.md`). They stop working as input when the PI-N1 compatibility window is closed
by a source release; stored data under an old name stays readable afterwards. The seat
`reviewer` is retired and has no replacement of its own: choose `spec-reviewer`,
`plan-reviewer` or `code-reviewer`.

```bash
anjir config show [--json]          # effective seats, actors, team; source of each; hash
anjir config export DIR             # your rows as text (DIR must be new or empty)
anjir config import DIR [--replace] # terminal only
anjir config rm seat|actor|setting ID
anjir config diff seat|actor|setting ID
anjir config reset seat|actor|setting ID
anjir config acknowledge seat|actor|setting ID
anjir config import-roster [PATH] [--force]
```

`import`, `rm`, `reset`, `acknowledge` and `import-roster` write, so they run only from your
own terminal; `show`, `export` and `diff` are reads. To edit the team: `anjir config export DIR`, edit the
files, `anjir config import DIR`. The same two steps move the configuration to a second
host; the export holds no paths.

- **Locations.** Everything lives under `~/.anjir` unless `ANJIR_HOME`, `ANJIR_DB` or the
  optional `~/.config/anjir/bootstrap.toml` (`schema = 1`, optional `home`, `[stores]`,
  `[integrations]`) says otherwise. Precedence is per location: the state file is `ANJIR_DB`,
  then bootstrap `stores.state`, then the home; the home is `ANJIR_HOME`, then bootstrap
  `home`, then `~/.anjir` (so a bootstrap `[stores]` key outranks `ANJIR_HOME` for that store;
  the full table is in `docs/reference.md`). Paths must be absolute;
  `stores.config` is rejected, because `config.db` always sits beside the served `state.db`
  (that sibling, not the environment, decides which configuration a ledger uses).
- **An existing `roster.toml`** beside `state.db` is imported once, at the first writable
  open, and then retired: later edits do nothing, and anjir never rewrites or deletes it. Its
  seats without an `actors` list become actors with the seat's own ID and no model. If the
  file is invalid the import is skipped with a one-line notice and the defaults apply; fix it,
  then run `anjir config import-roster` (add `--force` to import again after a success).
- **Pi** keeps its facts under the process `HOME/.anjir/pi` unless `ANJIR_PI_HOME` is set,
  whatever `ANJIR_HOME` or the bootstrap file say.
- `config.db` and `state.db` have separate recovery goals; no old state, config or external
  file is moved for you.

See "Configuration" in the [operational reference](docs/reference.md) for the exact output,
precedence and errors.

## Connect the hooks

The Codex Stop hook drains a Codex outbox at the end of a turn. Without it, a successful
`anjir outbox-write` only leaves a local file and no message is delivered. Add these entries
to the existing JSON files, preserving any other hooks. In `~/.codex/hooks.json`:

```json
{
  "hooks": {
    "Stop": [{
      "hooks": [{"type": "command", "command": "anjir codex-stop"}]
    }],
    "SessionStart": [{
      "hooks": [{"type": "command", "command": "anjir session-start codex", "timeout": 10}]
    }]
  }
}
```

In `~/.claude/settings.json`:

```json
{
  "hooks": {
    "SessionStart": [{
      "hooks": [{
        "type": "command",
        "command": "anjir session-start claude 2>/dev/null || true",
        "timeout": 10
      }]
    }]
  }
}
```

Then run this from a project directory to check the database, hooks, host, and sessions:

```bash
anjir doctor
```

## A first conversation

Run these commands inside the relevant agent sessions and from the project directory.

```bash
# In a Claude Code session
anjir register --name project-manager

# Name a Codex session with its thread identifier
anjir name --codex-thread <thread-id> code-reviewer

# Claude opens a conversation
anjir send --new --conv onboarding --to code-reviewer "Please review the change."

# Codex queues its reply for the Stop hook to drain
anjir outbox-write --conv onboarding --to project-manager \
  --reply-to <message-id> "OK looks good"
```

For a review request, add `--verdict`. The reply must start exactly with `OK` or
`blocking: <reason>`.

```bash
anjir send --conv onboarding --to code-reviewer --verdict "Approve this change?"
```

## Everyday commands

| Need | Command |
| --- | --- |
| See sessions, conversations, and attention | `anjir status` |
| See messages awaiting your reply | `anjir status --inbox` |
| Read a conversation | `anjir log --conv <id>` |
| See the team roster | `anjir roster` |
| Identify the current session and seat | `anjir whoami` |
| Produce a project standup | `anjir standup` |
| Save a handoff (body on stdin) | `anjir wrap --title "<title>"` |
| Inspect the local API contract | `anjir serve --schema` |
| Start a PM for the repo you are in | `anjir pm start` |

Headless seats run in a write sandbox through `anjir seat-run ... --brief <brief> -- <command>`;
the PM checks them with `anjir containment` and starts its own harness with `anjir pm start`, which
calls `anjir pm-launch` for the repo you are in (see "Contained seat runs" in the reference and
`docs/process.md` §2.6).

`anjir pm start` defaults to Claude with `claude-opus-5-5` the first time. `--harness claude|pi` and
`--model MODEL` are remembered for the project and reused by the next bare `anjir pm start`; Pi has no
default model and needs `--model` once. Seat `project-manager` must allow the model; a refusal lists the
allowed ones.

Pi sessions use the extension `pi-extension/anjir.ts`: it registers deferred `anjir_*` tools over the
one-request command `anjir operation --request -` and offers `/anjir-refresh`, while the Python core stays the
only authority for seats, verdicts and handovers. For the CLI envelopes and exit codes, tool setup and trust,
`anjir context` for Pi, the seat-run result flags and the refresh recovery path, see "Pi-native boundary (PI-N1)"
in the [operational reference](docs/reference.md). The design is
`docs/specs/2026-10-26-anjir-pi-n1-design.md`; the evidence and the retro are `docs/evidence/pi-n1/` and
`docs/reviews/pi-n1-retro.md`.

See the [operational reference](docs/reference.md) for roster and seats, handover,
watchers and notices, verdict adoption, handoff selection, delivery-result meanings, and
all relevant command constraints.

## Delivery and review rules

A new conversation starts with a hop budget that defaults to six hops per counterpart,
grows as participants join, and never exceeds 30. Set a fixed budget at creation:

```bash
anjir send --new --conv focused-review --to qa --max-hops 8 "Review this."
```

Messages are never resent automatically. Use `anjir send --resend-of <message-id>` only
when deliberately retrying. Use `--fyi` only when no answer is expected.

A `blocking:` reply opens a block on the requester. The same reviewer clears it only by
replying `OK` to a later revision sent with `--verdict`; the user may waive it from their
own terminal. Install the Git gate in each project that should enforce this workflow:

```bash
anjir gate --install-hooks
```

## Local API

Start the server only for a local client:

```bash
anjir serve
```

It binds only to `127.0.0.1` or `localhost` (default port `7788`) and creates a local
read token. It currently exposes `health`, the read operations `roster`, `whoami` and `config_show`, and a
resumable `/v1/events` stream. They read recorded state only—the effective configuration of
the served database and recorded `sessions` rows, never a live probe. Requests need
that bearer token; writes return `403` by design.

## Development

| Path | Purpose |
| --- | --- |
| `anjir.py` | CLI and hook surface; core duties live under `anjirlib/core/`. |
| `anjirlib/` | Database, identity, API registry, and HTTP server. |
| `docs/reference.md` | Verified operational reference. |
| `docs/roadmap.md` | Ledger of every slice code: status, dates, branch, commits, PR, version. |
| `tests/` | `unittest` coverage. |
| `scripts/quota` | Live quota dashboard for Claude, Codex, kenari and GLM (`--self-test` checks it offline). |
| `anjirlib/defaults/` | Shipped seats and settings (read with `anjir config show`). |

Run the full suite before proposing a change:

```bash
python3 -m unittest discover -s tests -t tests
```
