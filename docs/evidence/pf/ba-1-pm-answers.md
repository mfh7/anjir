# pm answers to PF spec BA review round 1 (Kimi K3, `r-6740d374d08e`)

Report: `docs/evidence/pf/ba-1-kimi.md` (verdict `blocking`, findings 1-4 blocking, 5-8 minor). All eight findings
are accepted. Spec revision 2 (author Sol) applies the decisions below; BA round 2 (Kimi K3) reviews the delta.
pm verified the cited evidence before answering: `anjirlib/core/db.py:123` (`ANJIR_DB`, default
`~/.anjir/state.db`), `anjirlib/core/sessions.py:164-176` (project id from the root commit), `docs/decisions.md`
PF rows (revision 6: P4 active only after PX8), and the current seat launchers (Pi runs carry `--session-dir`;
`-c` resume after `400 upstream_rejected` is the 2026-10-15 kenari rule).

## Finding 1 (blocking) — pre-PX8 containment: accepted

Decision (pm, inside the PF scope of the 16:05 WIB user OK): the pre-PX8 interval is an **accepted product gap**,
stated in the spec, not hidden. The spec must say:
- P4 is `inactive` until PX8 merges (decision row revision 6 unchanged); until then every launch is decided by
  P1-P3 alone, and P4 contributes nothing (a fresh ledger has no post-cutoff rows).
- The interim obligation is the manual rule 53 procedure, named exactly: after each run ends, the pm lists files
  newer than the run's start mark outside the run's own copy/scratch (temporary roots and `$HOME` top level), gives
  each hit an owner (helper lookup allowed), and records the result (hits, owners, action) in the run's evidence or
  log. This is process, not product evidence: P4 never reads it, and it is not a containment pass in PF's sense.
- AC15 stays the activation condition.

## Finding 2 (blocking) — Pi continuation and session-dir forms: accepted, option (b)

Decision: PF v1 **admits** the forms the review process needs; refusing them would make delta review rounds and
the `upstream_rejected` recovery unlaunchable. The spec adds the minimal grammar:
- `--session-dir DIR` allowed for Pi; `DIR` must resolve outside every git worktree (same rule as the temporary
  root).
- `-c`/`--continue` allowed only together with `--session-dir`, and only when that directory belongs to an earlier
  ended run of the same slice, seat and model in the ledger. The continued run's new prompt/brief is checked by P1
  and P3 exactly like a fresh launch.
- `--session`, `--resume` with a selector, and every other session-selection mode stay refused.
- AC11's argv matrix covers: fresh with `--session-dir`, valid continue, continue without `--session-dir`,
  continue on a directory of another seat/model, and a refused selection mode.
The spec author chooses how the directory is linked to the earlier run (for example the recorded argv of that run).

## Finding 3 (blocking) — "served ledger": accepted, defined plus accepted gap

Decision: the authoritative ledger is the database the launching `anjir` resolves (`ANJIR_DB`, else
`~/.anjir/state.db`). This is the existing one-database-per-project mechanism. The spec must:
- name it as the served ledger and say P2 basis and P4 history read only that database;
- state the accepted gap (pm authority): a launch served by another database (for example an isolated QA
  database) sees only that database's history, so `first-of-kind` can pass there and P4 sees no runs of the main
  ledger. Isolated databases are for testing anjir itself, not for project seat runs.
- add an acceptance case: same slice, two databases; a basis row present only in database A refuses `--basis` when
  served by B, and the result is documented as the accepted gap, not a defect.

## Finding 4 (blocking) — AC10 fixtures and injection seam: accepted

Decision: AC10 is rewritten as the BA asks:
- fixtures: project X with two worktrees/copies sharing its root commit, and an unrelated project Y (different
  root commit);
- R7 states error precedence: project mismatch is reported before log-root mismatch; the log-root case uses a log
  under a second worktree of the same project;
- HEAD: the only comparison is `git -C <cwd> rev-parse HEAD` against `--head`; the test name says so;
- the changed-before-spawn case moves to a recorder-level test with a named seam (a callable the recorder runs
  between the last re-read and spawn, replaceable in tests). The spec author names it.

## Finding 5 (minor) — input vs P1/P3 boundary: accepted

R2 enumerates every input refusal (brief path missing, not a regular file, unreadable; repeated or malformed flag
values; malformed head/estimate/basis). Invalid UTF-8 and forbidden content belong to P1; an empty but readable
brief is evaluated by P1/P3, not refused as input. AC1/AC5 divide the cases the same way.

## Finding 6 (minor) — Z.ai `used`/`limit` fields: accepted

R5 marks the Z.ai `used`/`limit` integer fields as a contract assumption pending AC16 (as for the `codex`/`chatgpt`
alias), and defines refusal (`P2: unreadable capacity`, exit like `unknown`) when the real reader differs. Note: the
quota-lib plan under review has Z.ai rows `{window, used, limit, resets_epoch}`, which supports the assumption but
is not yet merged.

## Finding 7 (minor) — capacity reader environment: accepted

Decision: the reader receives the same scrubbed environment the child receives (the recorder's endpoint-variable
scrub applied), with `HOME` kept, then `CLAUDE_CONFIG_DIR` removed (account `a`) or set (account `b`) and
`CAPACITY_SECTIONS` set by PF. AC8 asserts `HOME`, one scrubbed endpoint variable absent, plus the existing items.

## Finding 8 (minor) — token spelling in the P1 message: accepted

`<token>` is the canonical listed spelling (lower case as listed), not the matched text. AC5 asserts it with an
upper-case brief.
