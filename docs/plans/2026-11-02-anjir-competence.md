# COMPETENCE implementation plan

Revision: 2; source HEAD: `ed2804f` (master 0.28.0 `c3b0c9b` plus spec); release: 0.29.0 (minor).
Spec: `docs/specs/2026-11-02-anjir-competence-design.md` rev 3, SHA-256 `bbc895e2fd9a9698a2d4a9b9f412b2b939aa0121dbf266274e1e051b45e23218`.
Execution: developer seat, one task per run; PM owns commits and gates. §2.23 prevails over the template and older rules.
Superpowers: 6.4.2 pinned; no skill file was read in this run.

## Revision log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1 | Initial plan | all | spec rev 2 above |
| 2 | PM decisions 2026-11-02 after Tasks 5-8: `probation_min` (3) in `THRESHOLDS`; competence admission for phase `develop` only | Task 5 and Task 8 contracts, spec rev 3 hash | spec rev 3 change log, D12 and D13 |

## Baseline and gates

No suite or live-project command was run by this author. The PM supplies the baseline gate and the expected discovered count. Shorthand: `U FILE...` runs, for each file, `python3 -m unittest discover -s tests -t tests -p FILE`; all listed tests must pass, including the added acceptance cases. Full suite: `python3 -m unittest discover -s tests -t tests`. PM runs `sh scripts/gate.sh competence SCRATCH REF EXPECTED_TESTS` at the §2.16 points and the §2.4 host gate before each task commit, with §2.6 containment after every seat run.

Gate rule for every task: the full suite is green at the end of the task, not only the task's files. A task that changes a reader (schema probe, payload validator, `_admit`, `_close_run`, table-shape assertions) updates every existing test it turns red in that same task; it never leaves a red test for a later task.

## Global Constraints

- No `user_version` bump, no change to `config.db`, `config_codec.py`, `config.py`, `config_store.py`, `anjirlib/defaults/`, `PROTOCOL_VERSION` or any seat profile.
- Tests use isolated file-backed ledgers and fake model children. No test opens a live ledger or `~/.anjir`; a seat never reads one. The replay reads a copy the PM makes.
- Tests create every untracked path they name (§2.22 rule 19). Tests never pin a shipped version string (no `0.29.0`, no `0.28.0`); a version test reads `pyproject.toml` or the manifest, as `7d11ff6` did.
- Unlabelled non-`develop` runs stay byte-identical on the wire and in behaviour until the host change in Task 8.
- Each task ends with: stop; the pm commits.

## Task 1 — Replay script for thresholds

Requirements: R9

**Goal:** a read-only replay of old runs that gives the evidence for `THRESHOLDS`.
**Files:** new `scripts/competence_replay.py`; new `tests/test_competence_replay.py` (imports `from scripts import competence_replay`; `scripts/__init__.py` exists).
**Stack:** Python/SQLite. **Tier:** mid (new logic, no safety effect).
**Contract:** `python3 scripts/competence_replay.py LEDGER_COPY [--out FILE]`. Opens the copy through a `sqlite3` read-only URI, never through `db.connect` (which migrates). A missing or unreadable copy exits 2 with one stderr line; no file is created or touched. It pairs each executed (`kind` null or `seat`) `develop` run with the later `first-pass`, `code-review` and `qa` runs of the same project and slice and derives a synthetic review result from the later run's verdict (`ok` or `blocking`). It prints, per model: pair count, ok and fail counts, fail fraction, and event spacing in days (min, median, max). It prints, per model and phase, the run count and the fraction of verdict `none`. It tolerates a ledger without the new columns and without `competence_events`. Output is plain text, deterministic for one input; `--out` writes the same text.
**Tests to pass:** `U test_competence_replay.py` (AC10): a fixture copy with known pairs gives the exact table; the fixture file's bytes and mtime are unchanged after the run; missing path and a non-SQLite file exit 2; a pre-slice-shaped ledger works; the `none` fraction per model and phase is exact.
**Early real use:** PM copies the live ledger to a scratch path outside the repo, runs the script, saves the output as `.devrun/competence/replay.txt`, and reads it. Task 5 takes its numbers from that file.
**Last step:** stop; the pm commits.

## Task 2 — Additive ledger schema

Requirements: R2

**Goal:** the ledger carries the new columns and the event table without breaking any older reader.
**Files:** `anjirlib/core/db.py` (`SCHEMA`, `MIGRATIONS`); `tests/{test_db,test_migration_so,test_competence,test_snapshot_so}.py` plus any existing test that pins an exact column or table list; frozen pre-slice schema text under `tests/fixtures/` supplied by the PM in the brief (taken from `c3b0c9b`).
**Stack:** Python/SQLite. **Tier:** high (a live ledger shared with long-lived older runners; silent breakage).
**Contract:** `MIGRATIONS` adds nullable `seat_runs.stack` and `seat_runs.tier`. `SCHEMA` adds table `competence_events` with the R3 fields (`id` primary key), its indexes, unique index `competence_events_auto` on (`kind`, `seat_run`, `COALESCE(subject_run,'')`) restricted to rows with `seat_run` not null, and two `IF NOT EXISTS` triggers that abort UPDATE and DELETE. All objects use `CREATE ... IF NOT EXISTS` so `_SCHEMA_OBJECT` and `_schema_complete` see them. `user_version` stays 2. No row is rewritten. A small reader helper tolerates a ledger without the columns or table (guard on `PRAGMA table_info` / `sqlite_master`, pattern `seat_runs.py:36-39`) and returns no events.
**Tests to pass:** `U test_db.py test_migration_so.py test_competence.py test_snapshot_so.py`, then the full suite (AC3): fresh ledger and a copy built from the frozen pre-slice schema both end with columns, table, indexes, triggers; `user_version` is 2 before and after; existing rows byte-equal; UPDATE and DELETE on the table abort; `INSERT OR IGNORE` of a duplicate id and of a duplicate (`kind`, `seat_run`, `subject_run`) under a new id add nothing; read-only connect to an unmigrated ledger yields no events and no error; the frozen pre-slice completeness probe passes on the migrated ledger; `config.db` bytes and `user_version` unchanged.
**Dry run (§2.23):** only the migration step, in a detached copy of a pre-slice-shaped ledger: migrate, then open the copy with the frozen pre-slice reader and confirm it still works. Nothing else.
**Last step:** stop; the pm commits.

## Task 3 — Labels from the CLI to the executed row

Requirements: R1

**Goal:** the first working path: `anjir seat-run --stack S --tier T` reaches the runner and is stored.
**Files:** `anjirlib/cli/main.py` (seat-run parser and handler); `anjirlib/core/seat_recorder.py` (`run_seat`, `payload_for`); `anjirlib/core/seat_runner.py` (`SEAT_KEYS`/`validate_payload`, the executed-row insert); `tests/{test_competence,test_seat_runner,test_seat_actor,test_pf_cli,test_pf_recorder}.py`.
**Stack:** Python/CLI. **Tier:** mid (follows the `pf_inputs` optional-key pattern).
**Contract:** `--stack` matches `[a-z][a-z0-9-]{0,19}`, `--tier` is `low|mid|high`; both or neither, one alone, a repeat, a bad value exit 2 before any runner contact. Both given: the payload gains one optional key `competence` with exactly `stack` and `tier`; neither: the payload key set is unchanged. `validate_payload` accepts `competence` only when present and refuses any other shape. The executed row stores `stack` and `tier`; refusal rows do not. Do not add a develop-label refusal here (Task 8). Do not change `PROTOCOL_VERSION`.
**Tests to pass:** `U test_competence.py test_seat_runner.py test_seat_actor.py test_pf_cli.py test_pf_recorder.py` (AC1, AC2): labelled and unlabelled payload key sets; the five exit-2 cases with no runner contact; a frozen copy of the pre-slice key check refuses the labelled payload with `unknown run payload fields: competence` and accepts the unlabelled one; a malformed `competence` is refused; a runner fixture stores the pair on the executed row.
**Early real use:** PM restarts the idle runner on the new build, sends one labelled real run, and reads `seat_runs.stack` and `tier` for it.
**Last step:** stop; the pm commits.

## Task 4 — Events written at run close

Requirements: R3

**Goal:** real runs leave `run` and `review` events with no way to double-count or to break the close.
**Files:** new `anjirlib/core/competence.py` (event append, window, machine id; no standing yet); `anjirlib/core/seat_runner.py` (`_close_run`); `tests/{test_competence,test_seat_runner}.py`.
**Stack:** Python/SQLite. **Tier:** high (transaction and rollback behaviour on the close path; failure is silent).
**Contract:** follow R3 exactly. `_close_run` appends inside the existing close transaction under `SAVEPOINT competence_append`; on any append error it issues `ROLLBACK TO` and `RELEASE`, the run-close UPDATE still commits with the same exit code and verdict, one diagnostic line is printed, and no exception passes through `db.tx`. Automatic events use `INSERT OR IGNORE`. `run` events: phase `develop` only, needs actor, stack, tier; verdict map `ok`→ok, `blocked`/`blocking`→fail, `error`/`none`→neutral. `review` events: canonical seat `code-reviewer` or `behavior-verifier`, phase `first-pass`/`code-review`/`qa`, verdict `ok` or `blocking`, labelled; window and one-event-per-(actor, tier) rule as R3. Machine id: read before the transaction from `machine-id` beside the served state file, created once, mode 0600; unreadable means no event and the diagnostic. Resolve canonical seat names through the existing `seat_names` helpers, not literals. No admission logic, no standing.
**Tests to pass:** `U test_competence.py test_seat_runner.py`, then the full suite (AC4): every field of a `run` event; the verdict-to-result map; no event for other phases, refusal rows or unlabelled runs; review events per distinct (actor, tier) with the right `subject_run`; none for unlabelled, empty window, other stack, verdict outside `ok`/`blocking`, a `code-writer` fix run, `senior-advisor`; window starts after the previous review of the same stack; a two-stack slice with one review covers one stack; a repeated `_close_run` and a direct duplicate under a new id write nothing; a forced append error leaves the row closed with the same exit code and verdict, no event, one diagnostic line; machine id stable with mode 0600.
**Dry run (§2.23):** only the savepoint-inside-`db.tx` assumption: a forced error inside the savepoint in a throwaway ledger must leave the close committed. Nothing else.
**Early real use:** PM runs a labelled real `develop` and a labelled review, then reads the ledger with plain `sqlite3` (the CLI comes in Task 7) and records the events seen.
**Last step:** stop; the pm commits.

## Task 5 — Ceilings, standing and thresholds

Requirements: R4, R5, R8

**Goal:** pure functions that compute ceiling and status from the event set.
**Files:** `anjirlib/core/competence.py`; `tests/test_competence.py`.
**Stack:** Python (pure). **Tier:** high (new reasoning: status precedence, probation exit, merge-safe ordering).
**Contract:** `THRESHOLDS` is one constant holding the four source weights (strictly increasing: `calibration`, `review`, `real-task`, `production-defect`), `half_life_days`, `proven_n`, `proven_fail`, `window`, `probation_fail`, `probation_min`, `defect_days`, `unused_days`, `retest_n`, and `basis = ".devrun/competence/replay.txt"`. The PM puts the numbers it chose from the replay output into the brief; a thin replay ships conservative values and says so in `basis` text. A shipped baseline constant holds the ten wildcard rows, none above `mid`. `ceiling(events, actor, stack)` follows R4 (latest stack declare, else latest wildcard, else baseline; wildcard declare capped at `mid`; `high` only by stack declare `high` or by `proven` with no stack declare; a stack lowering withdraws it). `standing(events, actor, current_model, stack, tier, now, thresholds)` follows R5: first match of `retired`, `probation`, `stale`, `proven`, `unproven`; returns score and status per cell; input order and duplicate ids do not matter; ordering uses (`at`, `id`). Event merge helper uses `INSERT OR IGNORE`. Nothing computed is stored. No admission, no CLI.
**Tests to pass:** `U test_competence.py` (AC5 ceiling part, AC6, AC9): ten baseline rows; stack declare overrides and may lower; latest wins by (`at`, `id`); `declare --stack '*' --tier high` is refused by the pure check; table-driven statuses with precedence; calibration alone stays `unproven`; model change goes `stale`, `retest_n` current-model `ok` events clear it, `neutral`/`fail`/old-model events do not; age past `unused_days` goes `stale`; failures and `defect` reach `probation`; exit by `retest_n` current-model `ok` newer than the latest `fail`/`defect`; a model change on a cell in probation stays in probation; permuted and duplicated lists give one result; weights strictly increasing; `THRESHOLDS.basis` equals the replay path string (the test does not require that file to exist); editing a seat's `allowed_models` and writing events change no status and no `config.effective` hash; two ledgers holding disjoint halves, merged both ways, give the single-ledger standing; a repeated merge changes nothing.
**Last step:** stop; the pm commits.

## Task 6 — Admission decision function

Requirements: R6

**Goal:** one pure function that both the refusal and `fit` will call.
**Files:** `anjirlib/core/competence.py`; `tests/test_competence.py`.
**Stack:** Python (pure). **Tier:** high (a wrong admit or refuse here is a policy hole).
**Contract:** `decide(events, candidates, model, stack, tier, now, thresholds)` over the seat's effective actors (passed in, in seat-list order). Candidates are those whose model equals the requested model exactly. Effective ceiling is the R4 ceiling lowered per stack below the lowest `probation` tier. If any candidate is `retired` or has a probation tier at or below the requested tier, every candidate is refused. Otherwise the first candidate the R6 table admits is chosen: refuse on no ceiling or tier above ceiling (R4 `high` rule included); refuse `stale` at `high`; admit with a notice on `stale` at `low`/`mid`; admit with a notice on `unproven`; admit on `proven`. Return chosen actor or refusal, one notice list, and per candidate the declared ceiling, effective ceiling, status, cause, and the actors that would be admitted. No I/O, no ledger or config read, no `--override` hint.
**Tests to pass:** `U test_competence.py` (AC7 decision part): every row of the table; probation at `mid` admits `low` and refuses `mid`/`high`; probation at `low` refuses the stack; another stack unaffected; two same-model actors, one `retired` or on probation refuses both; a healthy pair picks the first admitted; `unproven` at `high` refused without a stack declare; `proven` at `high` without a stack declare admitted; refusal text fields present.
**Last step:** stop; the pm commits.

## Task 7 — The `anjir competence` commands

Requirements: R7

**Goal:** the pm can read standing and `fit`, and record declare, calibration, defect, retire, reinstate.
**Files:** new `anjirlib/cli/competence.py` (shaped like `anjirlib/cli/config.py`); `anjirlib/cli/main.py` (subtree registration); `anjirlib/core/competence.py` (lane helper, event read for the cwd project); `tests/{test_competence,test_cli}.py`.
**Stack:** Python/CLI. **Tier:** mid (pattern: `cli/config.py`; authority checks are existing helpers).
**Contract:** reads work against a read-only ledger and call Task 5/6 functions, never their own copy: `fit --seat SEAT --stack S --tier T` lists, per effective actor of the seat: model, lane (first match in `preflight.LANE_PREFIXES`, `?` when none, no quota read), whether the model is in `allowed_models`, declared and effective ceiling, status, score, age of the latest event, and the `decide` outcome with reason; `show [ACTOR]` prints every cell with events and the `neutral` count. Writes: `declare ACTOR --stack S|* --tier T` (`*` only here; `*` with `high` exits 2), `calibration ACTOR --stack S --tier T --result ok|fail`, `defect ACTOR --stack S --tier T [--run RUN_ID]`, `retire ACTOR`, `reinstate ACTOR`. ACTOR must be an installation actor; `model` is read from the actor at write time; each write records `by`. Authority: `declare`/`calibration`/`defect` allow the user terminal (`protocol.by_user_allowed`) or a caller occupying `project-manager` (as `whoami` identifies it); `retire`/`reinstate` the terminal only; a refused write exits 2 with nothing written. A `--run` must exist with that actor.
**Tests to pass:** `U test_competence.py test_cli.py` (AC5 authority part, AC8): terminal and pm caller write; other callers exit 2 with no write; `retire`/`reinstate` terminal only; unknown actor and foreign `--run` exit 2; `*` high exits 2; `fit` and `show` run on a read-only ledger and on an unmigrated one; `fit` decisions equal `decide` for every actor of a seat; one lane fixture per prefix and `?`; event age, declared and effective ceiling shown; `neutral` count shown.
**Early real use:** PM runs `show` and `fit` on its real project, compares with the Task 4 events, and records one line on whether the output matches what it expects.
**Last step:** stop; the pm commits.

## Task 8 — Admission at the host runner

Requirements: R1, R6

**Goal:** the refusal runs at the trusted boundary, after the PM has seen `fit` on real data.
**Files:** `anjirlib/core/seat_runner.py` (`_admit`, `_precheck_admission`, `_guard_and_insert`, call sites); `anjirlib/core/seat_runs.py` (`admit` kept pure); `anjirlib/core/seat_recorder.py` (refusal row text only); `tests/support.py` plus every existing test that sends phase `develop` through the host runner (`test_seat_runner`, `test_seat_actor`, `test_seat_runs_process`, `test_pf_recorder`, `test_pf_cli`, `test_pf_ledger`, `test_seat_reports`, `test_pf_containment`, `test_containment`; the developer finds the exact set by running the full suite); `tests/test_competence.py`.
**Stack:** Python/SQLite/runner. **Tier:** high (a bypass or a false refusal affects every run; fixtures widely touched).
**Contract:** `_admit` and `_precheck_admission` take the payload's `phase` and `competence`; competence runs after the existing seat-policy check passes, with that check's text unchanged and first. Competence admission is for phase `develop` only: `develop` without `competence` is refused naming the missing `--stack` and `--tier`; any other phase, labelled or not, skips everything, reads no event and is never refused by `decide`. For `develop` with `competence`, read events, call `decide` over the seat's effective actors, record chosen actor, stack and tier on the row, print notices. A refusal exits 2, spawns no model child, writes one ended `kind=refusal` row through the existing path, names seat, model, stack, tier, each candidate's ceilings, status and cause, then the fitting actors; it is not bypassable by `--override` and never suggests it (`_BYPASSABLE` unchanged). Unreadable events refuse. The same check runs at the precheck and again under the insertion lock. Existing tests that run `develop` get labels and a seeded stack `declare` (or a shared helper in `tests/support.py`) so no fixture actor is refused for lack of a ceiling; fixing them is part of this task.
**Tests to pass:** `U test_competence.py test_seat_runner.py test_seat_actor.py test_seat_runs_process.py test_pf_recorder.py test_pf_cli.py test_pf_ledger.py test_seat_reports.py`, then the full suite green (AC7, AC1 host part): a `develop` request without labels is refused with the flags named; a non-`develop` request without labels runs unchecked and reads no event; every refusal exits 2, spawns no child, leaves one ended refusal row, shows no `--override` hint, and `--override` does not bypass it; admit notices printed; seat-policy text unchanged and first; the whole R6 matrix at the precheck and with events changed between precheck and insertion; two same-model actors as in Task 6; unreadable events refuse; the row records actor, stack, tier; the refusal text and `fit` list the same fitting actors.
**Last step:** stop; the pm commits.

## Task 9 — Docs and process

Requirements: R10

**Goal:** the rules, template and reference match what shipped.
**Files:** `docs/templates/plan.md`; `docs/process.md` (new §2.24); `docs/reference.md`; `docs/roadmap.md`.
**Stack:** docs. **Tier:** mid (rule wording must be exact).
**Contract:** the template gains per-task `Stack:` and `Tier:` lines. §2.24 holds: the tier rule (first yes wins: dangerous or hidden failure `high`; reasoning beyond a repo pattern `high`; pattern to follow `mid`; no reasoning and mechanically checkable `low`); `plan-writer` labels and `plan-reviewer` checks each task; a task over two stacks is split where possible, else takes the harder requirement; every `develop` run carries both labels; every labelled run brief ends by telling the seat to print a final verdict line (`OK` or `blocked: <reason>` for `develop`; `OK` or `blocking: <reason>` for a review); `project-manager` announces the `fit` result before sending, passes the same labels to the review runs of that task, and sends one labelled review per stack of a multi-stack slice; `process-auditor` reads `show` periodically. `docs/reference.md` documents the flags and the `anjir competence` subtree. The roadmap gets the COMPETENCE row. No seat profile or duty text changes; `git diff` of `anjirlib/defaults/` stays empty.
**Tests to pass:** declared documentation comparison (AC11): each rule above is present; `git diff --stat -- anjirlib/defaults/` is empty; `python3 scripts/traceability.py docs/specs/2026-11-02-anjir-competence-design.md docs/plans/2026-11-02-anjir-competence.md` exits 0; the full suite is unchanged.
**Last step:** stop; the pm commits.

## Task 10 — Release 0.29.0 (PM only)

Requirements: R10

**Goal:** tag-ready release through the release tool.
**Files:** `CHANGELOG.md` (PM writes the body under `## [Unreleased]` first); the five records `scripts/release.sh` writes.
**Stack:** release tooling. **Tier:** low (mechanical; the tool validates).
**Contract:** the PM writes the `[Unreleased]` entry (Added: stack/tier labels, `anjir competence`, host admission by competence; Changed: unlabelled `develop` is refused; Upgrade: restart idle runners before any `develop` run, because a runner built before 0.29.0 runs an unlabelled `develop` unchecked and refuses a labelled one with `unknown run payload fields: competence`; other phases run as before). Then `sh scripts/release.sh 0.29.0 COMPETENCE`. The developer seat does not run this task.
**Tests to pass:** `U test_release.py test_packaging.py` and the full suite green after the release records change; no test file contains a shipped version literal (`rg -n '0\.29\.0|0\.28\.0' tests/` returns no pin); CHANGELOG 0.29.0 holds the Upgrade line. PM runs the Mac install after the gates pass and no `close-now` finding is open (§2.23).
**Last step:** stop; the pm commits.

## Mutations

Per §2.3. (a) in-process modules, mutmut by the developer in a scratch copy with `paths_to_mutate` and in-process `tests_dir`: `anjirlib/core/competence.py` (`tests/test_competence.py`), `anjirlib/cli/competence.py` (`tests/test_competence.py`), `scripts/competence_replay.py` (`tests/test_competence_replay.py`). (b) manual table for runner and schema code; each row is one edit in a scratch copy, rerun the focused command, expect the failure, revert, rerun to PASS.

| Task/target | Smallest removed/reversed property | Focused command | Expected failure |
| --- | --- | --- | --- |
| 2 `db.py` | drop the UPDATE/DELETE triggers; separately drop `competence_events_auto` | U test_competence.py test_db.py | abort and duplicate-event assertions |
| 2 `db.py` | bump `user_version` | U test_db.py test_competence.py | `user_version` stays 2 assertion |
| 3 `seat_runner.py` | accept any shape of `competence` | U test_seat_runner.py | malformed-shape refusal |
| 3 `seat_recorder.py` | always send `competence` (null when unlabelled) | U test_competence.py test_pf_recorder.py | unlabelled key-set equality |
| 4 `_close_run` | no savepoint (let the error pass through `db.tx`) | U test_competence.py | closed-row-survives-append-error case |
| 4 `_close_run` | write `run` events for non-`develop` phases | U test_competence.py | other-phase no-event case |
| 8 `_admit` | skip the recheck under the insertion lock | U test_competence.py test_seat_runner.py | events-changed-between-precheck-and-insertion case |
| 8 `_admit` | let `--override` bypass the competence refusal | U test_competence.py test_seat_runner.py | no-bypass case |
| 8 `_admit` | treat a missing `competence` on `develop` as unchecked | U test_competence.py test_seat_runner.py | missing-label refusal |

## Final cross-check and Open questions

Coverage: R1→3/8; R2→2; R3→4; R4→5; R5→5; R6→6/8; R7→7; R8→5; R9→1; R10→9/10. AC1→3/8; AC2→3; AC3→2; AC4→4; AC5→5/7; AC6→5; AC7→6/8; AC8→7; AC9→5; AC10→1; AC11→9/10.

Tier counts: high 5 (Tasks 2, 4, 5, 6, 8), mid 4 (Tasks 1, 3, 7, 9), low 1 (Task 10).

Open questions (all `follow-when-used`; the reopening event is named):

1. Replay may be thin, so Task 5 thresholds may ship conservative. Reopens when any actor reaches `proven_n` real events.
2. Task 8 widens fixtures in many existing test modules; the exact set is found by the full suite, not predicted here. Reopens if the set is larger than the files listed.
3. The pm must restart idle runners on the new build before the first labelled run (Task 3 real use); a stale runner fails closed with `unknown run payload fields: competence`. Reopens on the first run refused for that reason after release.
4. Spec open questions 1-14 carry over unchanged; none is `close-now`.
