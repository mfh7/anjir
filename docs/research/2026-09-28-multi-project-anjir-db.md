# Running two projects in parallel today: one anjir home per project (pm findings, 2026-09-28)

Status: workaround, verified. Not the Seat/Occupancy design (see `docs/intent/seat-occupancy.md`, parked until F11).

## Question (user, 2026-09-28 15:46 WIB)

> kalau dengan kondisi sekarang, ada ngga cara pakai anjir untuk menjalankan 2 project parallel?

## Why it works (code at master `ceb4b44`)

All anjir state is derived from the directory of `ANJIR_DB` (default `~/.anjir/state.db`):

- the DB: `anjirlib/core/db.py:54`
- `roster.toml`, the sibling of the DB: `anjirlib/core/roster.py:21`
- the watcher lock and log: `anjir.py:767-771,785`
- the API token and `serve.lock`: `anjirlib/api/http.py:17-26`
- the wrapper's `venv_was_broken` marker: `scripts/anjir-wrapper.sh:12`

So a second `ANJIR_DB` gives a second, fully separate namespace: sessions, seats, conversations, verdicts/blocks, handovers, handoffs and notices. Seat names such as `pm` are free in each.

## How to set up project B

1. `mkdir -p ~/.anjir-b && ln -s ~/.anjir/roster.toml ~/.anjir-b/roster.toml` (the symlink keeps one source of brief).
2. Start every project B session with the variable set, for example `alias claude-b='ANJIR_DB=~/.anjir-b/state.db claude'` and `alias codex-b='ANJIR_DB=~/.anjir-b/state.db codex'`.
3. Project B's pm attaches seat profiles from the same `roster.toml` to its headless runs, as today.

## Test (2026-09-28 15:48-16:00 WIB)

Setup: a scratch git repo with one empty commit and `ANJIR_DB=<scratchpad>/anjir-b/state.db`, with `roster.toml` symlinked beside it. `~/.anjir/state.db` was only read (read-only URI).

| Harness | Command | Hook | Row in scratch DB | Row in `~/.anjir/state.db` |
| --- | --- | --- | --- | --- |
| Claude | `ANJIR_DB=... claude -p --model claude-haiku-4-5-20251001 "reply with the single word ok"` | `session-start` (`register_claude`, `anjir.py:1989`) | `claude-73dea62e`, cwd = scratch repo | none |
| Codex | `ANJIR_DB=... codex exec --skip-git-repo-check -s read-only "reply with the single word ok"` | `codex-stop` (`upsert_session`, `anjir.py:1416`) | `codex-e5a68397db41`, cwd = scratch repo | none |

Result: both harnesses pass `ANJIR_DB` from the session process to their hooks.

Not tested: the git `gate` hook, which runs from the shell that commits. It is expected to inherit the variable the same way.

## Limits

- A session started without `ANJIR_DB` lands in the default DB. The `project_id` send guard (`anjirlib/core/protocol.py:206-210`) still applies there.
- The two DBs cannot message each other, so `--cross-project` between them is impossible.
- `status`, `standup`, `anjir serve` and the future office view each see one DB only; there is no combined view.
- This is per-DB isolation, not per-project seats. Seat/Occupancy acceptance AC1-AC6 still has to be met by that slice.
