# PM-DONE implementation plan

Revision: 3 (spec rev 3: R7, R3 explicit key, R4 message); source HEAD: master `d5f877a` (0.31.0); release: minor, 0.32.0.
Spec: `docs/specs/2026-11-02-anjir-pm-done-design.md` rev 3.
Execution: developer seat, PM owns commits and gates. §2.23 applies (close-now vs follow-when-used, one revision round).

## Global constraints

- No change to `anjirlib/core/db.py` schema, `config.py`, `config_codec.py`, `config_store.py`, `anjirlib/defaults/`, or `anjirlib/core/pm_start.py` behaviour other than spec R7.
- Tests use temp ledgers and temp homes; no live `~/.anjir`. Close every sqlite connection a test opens.
- Full suite green at the end of every task.

## Task 1 — `pm done` core and CLI

Requirements: R1, R2, R3, R4, R5, R6, R7

**Files:** `anjirlib/core/pm_done.py` (new), `anjirlib/cli/main.py` (extend the `pm` parser: `action` choices `start`, `done`; `--title`), `tests/test_pm_done.py` (new).
**Stack:** Python/CLI. **Tier:** mid.
**Contract:** `pm_done.run(conn_factory?, title, body, cwd, env)` resolves the project like `pm start` (git root, `sessions.project_id`), identifies the caller like `wrap` (`_caller_ident` logic; move or reuse it without changing `wrap` behaviour), finds the caller's active occupancy with canonical seat `project-manager` and that project, refuses per R2 before any write, writes the handoff with `handoffs.write_handoff` (automatic key), then ends that occupancy `released` in its own transaction through a new public helper in the occupancy module that checks the UPDATE rowcount and emits `occupancy_ended` only on rowcount 1 (rowcount 0 is a failure). `pm_done.run` converts `sqlite3.Error`/`OSError` into `AnjirError(..., 1)` (naming the handoff id after the handoff commit) and closes its connection in `finally`. Output per R5. Parser: `--title` refused for `start`; `--harness`, `--model` and a non-empty `pm_extra` refused for `done` (exit 2).
**Tests to pass:** `tests/test_pm_done.py` covering AC1-AC6, plus `test_pm_start.py` and `test_cli.py` unchanged, then the full suite.

## Task 2 — Docs and release records

Requirements: R5

**Files:** `docs/reference.md` (`pm done` next to `pm start`), CHANGELOG `[Unreleased]`, `docs/roadmap.md` PM-DONE row.
**Tests to pass:** full suite; `python3 scripts/traceability.py` on the spec and this plan exits 0.
