# quota claude-plan-live release gate (pm, 2026-10-25)

Head `007301f` (release 0.24.5 on `76a0368`). Patch: tooling only (`scripts/quota`, `scripts/quota_lib.py`, `tests/`, docs), no `anjir` CLI, API or schema change; precedent 0.15.1, 0.16.1, 0.24.3.

## Reviews (component `quota-plan-live`, ledger `.devrun/pm/review-rounds.tsv`)

- Sol code review rounds 1-4 blocking (`r-377c0e79c323`, `r-a9be0d2f3bfc`, `r-a679f4361dea`, `r-6e74709f230e`); pm §2.2 design reviews 1 (D1-D5) and 2 (D6-D8), `docs/decisions.md`.
- Two Opus reviews in the executor session -> D9, D10 accepted by pm; D11 (cap the 429 due at 3600 s) rejected by pm (B2: Retry-After must be honoured), reverted in `76a0368`.
- Sol round 5 at `76a0368` (`r-c1b38f259e18`): `OK`, review-1..4 closed or out of scope by D5, no new finding; 7200 s Retry-After -> due now + 7200.

## Suites (fresh clones)

- **Mac** `76a0368`, venv Python 3.12: `Ran 1173 tests in 197.017s`, `OK`. (A first run under `env -i PATH=/usr/bin:/bin:...` without `/opt/homebrew/bin` failed in `test_release`/`test_packaging` with `anjir needs Python 3.12+ (this is 3.9.6)`: pm environment, rerun with the full PATH.)
- **Mac** `007301f`, Python 3.12.14: `Ran 1173 tests in 201.842s`, `OK`; Python 3.15.1 (Homebrew, the `scripts/gate.sh` interpreter): `Ran 1173 tests in 206.093s`, `OK`; `git status` clean after.
- **VPS** (`ssh vps-dev`, `/usr/bin/python3` 3.12.3, bundle clone `~/tmp/qrel-gate/repo` at `007301f`, external `HOME`/`TMPDIR`): `Ran 1173 tests in 222.203s`, `OK (skipped=1)`; `git status` clean after. (A first run with PATH `/usr/local/bin:/usr/bin:/bin` failed 10 `test_release` tests with `uv: not found`: pm environment, rerun with `/home/dev/.local/bin` first.)
