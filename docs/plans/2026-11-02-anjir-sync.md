# SYNC implementation plan

Revision: 1; source HEAD: `f886da8` (branch `sync-spec`: COMPETENCE Tasks 1-4 at `9215435` plus the SYNC spec); release: minor, 0.30.0 if COMPETENCE shipped 0.29.0 (the pm confirms against `git tag` before Task 12).
Spec: `docs/specs/2026-11-02-anjir-sync-design.md` rev 2, SHA-256 `ac5e876a76f982cf1f0f3065af18d4508f8e9d6ddbaccb36903b7cd62d26fb1f`.
Execution: developer seat, one task per run; PM owns commits and gates. §2.23 prevails over the template and older rules.
Superpowers: 6.4.2 pinned; no skill file was read in this run.

## Revision log

| Revision | Finding | Section changed | Evidence |
| --- | --- | --- | --- |
| 1 | Initial plan | all | spec rev 2 above |

## Baseline and gates

No suite or live-project command was run by this author. The PM supplies the baseline gate and the expected discovered count. Shorthand: `U FILE...` runs, for each file, `python3 -m unittest discover -s tests -t tests -p FILE`; all listed tests must pass, including the added acceptance cases. Full suite: `python3 -m unittest discover -s tests -t tests`. PM runs `sh scripts/gate.sh sync SCRATCH REF EXPECTED_TESTS` at the §2.16 points and the §2.4 host gate before each task commit, with §2.6 containment after every seat run.

Order: Tasks 1-8 need only COMPETENCE Tasks 1-4 (the `competence_events` table, `competence.insert_event`, `machine_id`, `read_events`). Tasks 9 and 10 touch R7 (age line in `fit`/`show`, admission notice) and need COMPETENCE Tasks 5-10 merged to master first: the pm rebases the SYNC branch onto master before starting Task 9, then reruns the full suite. Tasks 11-12 follow.

Gate rule for every task: the full suite is green at the end of the task, not only the task's files.

## Global Constraints

- No `SCHEMA`, `MIGRATIONS`, `user_version`, `PROTOCOL_VERSION` or runner-payload change; `git diff` of `anjirlib/core/db.py`, `config.py`, `config_codec.py`, `config_store.py` and `anjirlib/defaults/` stays empty for the whole slice.
- Sync never writes `config.db`; admission, `fit` and seat-run never touch the network.
- Tests use a fake hub behind the transport seam, temp file-backed ledgers and temp config stores. No test opens a live ledger, `~/.anjir`, a live configuration or a real ssh connection. The developer reads no `~/.anjir`.
- Tests create every untracked path they name (§2.22 rule 19). Tests never pin a shipped version string; a version test reads `pyproject.toml` or the manifest, as `7d11ff6` did.
- Files beside the ledger (`sync-hub`, `sync-state`) are located with the directory of `competence.machine_path(conn)`; no second path rule.
- Each task ends with: stop; the pm commits.

## Task 1 — Seat snapshot and codec round-trip proof

Requirements: R9

**Goal:** prove the codec carries a seats-and-actors-only snapshot out and back in, before anything else depends on it.
**Files:** new `anjirlib/core/sync.py` (snapshot part only); new `tests/test_sync.py`.
**Stack:** Python. **Tier:** mid (existing codec; the task is evidence).
**Contract:** `build_snapshot(entities, machine, at)` takes the records of `config.export_records` and returns the R9 object: keys exactly `v` (1), `at`, `machine`, `seats`, `actors`; only `seat` and `actor` kinds (settings dropped); serialised sorted-key and compact, at most 256 KiB. `check_snapshot(name, raw)` returns `valid`, `invalid` or `newer` with a reason, by the R9 rules (file name `<32 hex>.json`; `machine` equals the name; `v` = 1; exactly five keys; records pass the config codec's own record check for the user layer). The developer finds the codec's public check; no copy of the field whitelist, no change to `config_codec.py`. `snapshot_equal(a, b)` compares ignoring `at`. No transport, no hub, no CLI here.
**Tests to pass:** `U test_sync.py` (AC10 snapshot part): `config_codec.write_dir` then `config_codec.load_dir` on a snapshot's records gives equal records, for a seats-and-actors-only snapshot, a seat that references a shipped actor, a seat-only snapshot and an actor-only snapshot; shipped defaults, retained rows and `team.name` are absent from a snapshot built from a store holding them; bytes are stable for equal content apart from `at`; bad file name, mismatched `machine`, unknown seat field are `invalid`; a sixth top-level key and `v` = 2 are `newer`; 256 KiB + 1 bytes is refused. If the codec refuses a legitimate snapshot, stop and write QUESTIONS.md; do not patch the codec.
**Last step:** stop; the pm commits.

## Task 2 — Hub spec, ssh vector and remote commands

Requirements: R1

**Goal:** the only network surface is built and validated in one place, with the transport as an injectable seam.
**Files:** `anjirlib/core/sync.py`; `tests/test_sync.py`.
**Stack:** Python/shell text. **Tier:** high (user text reaches a remote shell; a validation gap is a command injection).
**Contract:** `parse_spec(text)` accepts `TARGET:PATH` by R1 (TARGET `[A-Za-z0-9._@-]+` not starting with `-`; PATH `[A-Za-z0-9._/-]+`, not starting with `-` or `/`, no `..` segment) and raises on anything else, including space, quote, `;`, `$`, backtick, newline, empty side, missing `:`. Hub spec file `sync-hub` and `sync-state` live beside the ledger: `read_spec`, `write_spec` (mode 0600, atomic replace; a different spec removes `sync-state`), `clear_spec` (removes both). `ssh_argv(target, command)` returns exactly `ssh -o BatchMode=yes -o ConnectTimeout=10 -- TARGET COMMAND`. `read_command(path)` and `push_command(path, ...)` return fixed command texts into which the validated path is placed single-quoted, never unquoted. Read command: prints `anjir-hub-clock <epoch>`, then `events.jsonl` and each `seats/*.json` introduced by `anjir-hub-file NAME BYTES`, an absent `events.jsonl` may be omitted. Push command: R4 and R9 steps (`umask 077`, mkdir, `flock` on a lock beside the hub file, newline first when the file is non-empty and lacks one, append, snapshot written to a temporary name in `seats/` and renamed, lock released). Payload travels on stdin; the developer designs the framing, uses POSIX `sh` plus `flock`, `tail`, `head` or `dd`, `mv`, and records it in a comment at the function. `Hub.call(command, stdin)` runs `ssh_argv` through an injected `run(argv, stdin, timeout)` with a 30 s limit; a missing `ssh` binary, non-zero exit and timeout raise one transport error carrying the cause. No sync logic here.
**Tests to pass:** `U test_sync.py` (AC1): valid specs stored byte-exact; every invalid class above raises and writes no file; `--clear` equivalent removes both files; a changed spec removes `sync-state`; the argument vector through the seam is exactly the stated options, `--`, TARGET and one command string; the command text contains the path only in single quotes and no `;`/backtick from the spec ever appears outside them (table of hostile paths already rejected, plus an assertion that accepted paths survive quoting unchanged); transport error mapping (missing binary, non-zero, timeout).
**Last step:** stop; the pm commits.

## Task 3 — Wire record, pull parser and merge

Requirements: R2, R3

**Goal:** a pulled hub file becomes ledger rows safely, or nothing changes.
**Files:** `anjirlib/core/sync.py`; `tests/test_sync.py`.
**Stack:** Python/SQLite. **Tier:** high (trust boundary and one transaction).
**Contract:** `to_wire(event)` gives the 18 `competence.EVENT_FIELDS` plus integer `v` = 1, sorted compact keys, newline-terminated, under 8 KiB. `parse_pull(stdout_bytes)` reads the clock line and the `anjir-hub-file NAME BYTES` frames; it refuses the whole pull (transport-class error, nothing merged) for `events.jsonl` over 32 MiB, more than 64 snapshot files or any over 256 KiB, or a malformed frame. `classify(line)` returns `valid`, `invalid` or `newer` by the R3 rule exactly as written in the spec (hex ids, finite `at`, `kind` set, non-empty `actor`/`model`, `tier`, `stack`, `result`, string-or-null others, `detail` a JSON object string or null; integer `v` above 1 or a key outside the 18 plus `v` is `newer`; line over 8 KiB, binary or non-object is `invalid`). A final line with no trailing newline is `partial` and ignored. `merge(conn, lines)` inserts valid events with `competence.insert_event(..., ignore=True)` inside one `db.tx`; a row ignored by the id key or by `competence_events_auto` counts `known`; any error rolls everything back. It returns counts (`valid` added, `known`, `invalid`, `newer`, `partial`), the first three line numbers of `invalid` and `newer`, and the set of ids the pull held (valid and known lines). Foreign-actor events are inserted. Authority is not checked at merge (D10).
**Tests to pass:** `U test_sync.py` (AC2, AC3): wire round-trip with exactly 19 keys; a 19th key, `v` = 2 and a missing `v` are not `valid`; table of one valid line added, the same line again `known`, a second line with another `id` but the same (`kind`, `seat_run`, `subject_run`) `known`; each field failure of the rule is `invalid` (bad hex, `at` NaN or string, unknown `kind`, bad `tier`, bad `stack`, bad `result`, `detail` not an object, empty `actor`); over-8 KiB and binary lines `invalid`; counts and line numbers match; a forged `retire` with valid fields merges; absent `events.jsonl` is an empty pull; 32 MiB + 1, 65th snapshot file, 256 KiB + 1 snapshot, malformed frame each refuse with no row added; a forced error mid-merge leaves the ledger unchanged; `invalid`/`newer`/`partial` lines never change the ledger.
**Last step:** stop; the pm commits.

## Task 4 — Sync run: push, skew, state and age line builder

Requirements: R4, R6, R7

**Goal:** the first working path in code: pull, merge, push, record success, through the seam.
**Files:** `anjirlib/core/sync.py`; `tests/test_sync.py`.
**Stack:** Python/SQLite. **Tier:** high (ordering and failure handling decide whether anything is lost or duplicated).
**Contract:** `sync_once(conn, hub, now)` runs, in order, a pull (recording local `t0`/`t1`), Task 3 merge, push selection and push, then the success write. Push selection: every local event whose `id` is not in the pull's id set, in (`at`, `id`) order, as wire lines; nothing is sent when there is nothing to send; the push call accepts an optional snapshot argument, unused here (Task 6). Failure before the merge commits leaves the ledger unchanged and `sync-state` untouched; a push failure keeps the merge, raises the transport error and leaves `sync-state` untouched. Skew = hub clock minus (`t0` + `t1`) / 2, stored with the success; over 60 s in absolute value yields a warning string, never an error, and no `at` is rewritten. `write_state` stores JSON (hub spec, epoch, skew) by atomic replace, mode 0600, only after the whole sync succeeded; `read_state` reads a corrupt or missing file as "never synced". Pure `age_line(spec, state, now)` returns one of `events: local only (no hub)`, `events: never synced with <hub>`, `events: synced <age> ago with <hub>` plus the skew when over 60 s. `status_data(conn)` reads spec, state, event and machine counts and per-machine event counts, read-only.
**Tests to pass:** `U test_sync.py` (AC4, AC6, AC7 state part): a fresh hub receives every event in (`at`, `id`) order; a second sync pushes nothing; a later event is the only one pushed; pulled events from other machines are not re-sent when the hub holds them and are sent when the hub lost them; a hub file lacking a trailing newline gets one before the first appended line (fake hub models the rule); push failure keeps the merge and exits through the error, the retry adds no hub duplicate when nothing reached the hub and only ignorable duplicates when some did; pull failure, non-zero exit and timeout leave ledger and `sync-state` byte-equal; skew from injected clocks: 59 s no warning, 61 s one warning and the stored value, the sync completes and no `at` changes, and two `declare` events keep (`at`, `id`) order at 61 s; `sync-state` written 0600 by atomic replace and a corrupt file reads as never synced; the three `age_line` forms and the skew suffix; `status_data` runs on a read-only ledger and opens no transport.
**Last step:** stop; the pm commits.

## Task 5 — The `anjir sync` commands

Requirements: R1, R5

**Goal:** the pm can set a hub, sync and read status from the CLI.
**Files:** new `anjirlib/cli/sync.py` (shaped like `anjirlib/cli/config.py`); `anjirlib/cli/main.py` (parser and handler next to `config`); `tests/test_sync.py`.
**Stack:** Python/CLI. **Tier:** mid (pattern: `cli/config.py`; authority helpers exist).
**Contract:** `anjir sync hub [SPEC | --clear]`: print, set or clear; set and clear need the user's terminal (`protocol.by_user_allowed`); an invalid or refused call exits 2 and writes nothing. `anjir sync` with no hub exits 2 with the line that no hub is set and nothing else is affected, no network call. `anjir sync` needs the user's terminal or a caller occupying `project-manager` (identified the way `whoami` does, through the same session and roster calls and `seat_names.canonical`); any other caller exits 2 before any read or write. The one-line report holds hub, lines read, `valid` added and `known`, `invalid`, `newer`, `partial`, events pushed and skew (with the warning when over 60 s). Exit 0 on success even with skipped lines, 1 on transport failure with the cause, 2 on refusal or usage. `anjir sync status` is read-only, works on a read-only ledger, makes no network call and writes nothing. The report function takes an optional list of extra lines so Task 6 can append the seat differences.
**Tests to pass:** `U test_sync.py test_cli.py` (AC1 CLI part, AC5): hub set/print/clear with refused callers writing nothing; no-hub exit 2 and no transport call; caller table for `sync` (terminal and `project-manager` occupant allowed; others exit 2 with no network call); report fields and exit codes for success, skipped lines, transport failure, refusal; `status` on a read-only ledger with the stated fields and no write; `anjir config` and every other command unchanged.
**Early real use (PM, first working path):** set the hub to a scratch path on `vps-dev` (`.anjir-hub-test/`), run `anjir sync` twice and read the hub file with plain `ssh`. This is the first execution of the real read and push command text; a framing or quoting fault found here reopens Task 2.
**Last step:** stop; the pm commits.

## Task 6 — Seat differences and `seats-export`

Requirements: R9

**Goal:** each machine publishes its own seat and actor definitions and sees how the others differ; nothing is applied.
**Files:** `anjirlib/core/sync.py`; `anjirlib/cli/sync.py`; `tests/test_sync.py`.
**Stack:** Python/CLI. **Tier:** high (a trust boundary and an atomic remote replace).
**Contract:** push attaches the machine's snapshot (Task 1, built from `config.export_records` over a read-only config path) only when it differs, ignoring `at`, from this machine's own file as just pulled, or that file is absent; a machine with no seat or actor record sends none; it never writes another machine's file. Pulled snapshots are classified with `check_snapshot`; `invalid` and `newer` are reported like event lines and used for nothing. For every valid snapshot of another machine, `anjir sync` appends lines `seat|actor ID FIELD: machine <first 8 hex>` for each differing field and each id present on one side only, values shortened to 60 characters, at most 40 lines then `+N more`; nothing is written, not even a cache. `anjir sync seats-export MACHINE DIR` (full id or unique prefix of at least 8 hex) reads that machine's snapshot from the hub, validates it, writes it with `config_codec.write_dir` only when DIR does not exist or is an empty directory, prints `anjir config import DIR`, and calls no import function; same caller rule as `anjir sync`. No `config.db` or ledger-directory write from either command.
**Tests to pass:** `U test_sync.py` (AC10): first sync writes the snapshot, a second with no config change writes nothing, a config change replaces it (the fake hub models rename so a concurrent read sees old or new, never torn); no snapshot for a machine with no record; valid foreign snapshot compared; bad file name, mismatched `machine`, unknown seat field `invalid`; sixth key and `v` = 2 `newer`; the report lists one line per differing field and per one-sided id, shortens at 60 characters, stops at 40 with `+N more`; `config.db` bytes, `user_version` and every config table row unchanged by `sync` and `seats-export` (hash before and after); no file written under the ledger directory by the comparison; `seats-export` output loads with `config_codec.load_dir` and equals the snapshot records, refuses a non-empty existing DIR, prints the import command, never calls an import function; refused caller exits 2 with no network call.
**Last step:** stop; the pm commits.

## Task 7 — Separation and recovery tests

Requirements: R8

**Goal:** the slice's central promise holds over whole sync runs, not only parts.
**Files:** `tests/test_sync.py`; production files only if a test exposes a real defect (the developer reports it).
**Stack:** Python tests. **Tier:** mid (scenarios are specified; no new design).
**Contract:** no new behaviour. Tests build two temp ledgers from disjoint halves of one event set and sync them through one fake hub.
**Tests to pass:** `U test_sync.py` then the full suite (AC8): both ledgers end with identical event sets and identical `competence.standing` results, whichever syncs first and when each syncs twice; an emptied hub is refilled by one machine; a wiped ledger regains all its events; `config.db` bytes, `config.effective` hash and every non-event ledger row are unchanged by any sync; two temp homes, one with a hub and one without, behave independently, have different machine ids, and the home without a hub never calls the transport. The pm checks `git diff` of `db.py`, `config.py`, `config_codec.py` and `anjirlib/defaults/` is empty at the gate. If the COMPETENCE standing function is not yet on this base (Task 5 of COMPETENCE), the developer compares event sets and defers the standing assertion to Task 9, recording that in progress.md.
**Last step:** stop; the pm commits.

## Task 8 — Concurrent push at the real hub (PM hands-on)

Requirements: R4, R8

**Goal:** the only check of `flock` behaviour, done at the real hub.
**Files:** none changed; evidence note under `.devrun/sync/`.
**Stack:** shell/ssh. **Tier:** low (mechanical; the developer seat does not run this task).
**Contract:** AC9 as written in the spec: scratch path `.anjir-hub-test/` on `vps-dev`; two pushes of 200 distinct lines started at the same moment from two local shells (two scratch homes); the hub ends with exactly 400 complete, valid, newline-terminated lines, mode 0600, no interleaving; a pull of that file reports 400 `valid` or `known`. Not run on a machine without `flock`. The scratch path is never removed on the VPS: afterwards it is moved to `~/.anjir-cleanup-<date>/` (open question 2).
**Tests to pass:** the evidence note records the commands, the 400-line count, the mode and the pull report; any fault reopens Task 2 or 4 as `close-now`.
**Last step:** stop; the pm commits.

## Task 9 — Age line in `fit` and `show`

Requirements: R7

**Prerequisite:** COMPETENCE Tasks 5-10 are merged to master and the pm has rebased the SYNC branch onto master (`anjir competence fit` and `show` exist from COMPETENCE Task 7). If they are absent, stop; do not stub them.
**Goal:** a stale event copy is visible wherever standing is read.
**Files:** `anjirlib/cli/competence.py`; `tests/test_sync.py`, `tests/test_competence.py` only where an existing output assertion is turned red.
**Stack:** Python/CLI. **Tier:** mid (one line from the Task 4 builder).
**Contract:** `competence fit` and `competence show` end with `sync.age_line(...)` read through `read_spec`/`read_state`; no network, no write; a ledger without the hub files prints `events: local only (no hub)`; nothing else in their output changes. Any existing exact-output test that this turns red is updated in this task.
**Tests to pass:** `U test_sync.py test_competence.py test_cli.py`, then the full suite (AC7 line part): each of the three line forms and the skew suffix appears at the end of `fit` and `show`; both still run on a read-only ledger; no transport call; the rest of the output is byte-equal to the pre-task output. Also the standing comparison deferred from Task 7, if any.
**Last step:** stop; the pm commits.

## Task 10 — Admission notice

Requirements: R7

**Prerequisite:** as Task 9; COMPETENCE Task 8 (the admission notice site in `anjirlib/core/seat_runner.py`) is on the base.
**Goal:** a run on stale events says so once, and its outcome is unchanged.
**Files:** `anjirlib/core/seat_runner.py` (the place COMPETENCE Task 8 prints admission notices); `tests/test_sync.py`, `tests/test_competence.py`.
**Stack:** Python/runner. **Tier:** high (the admission path; the notice must never change an admit or refuse).
**Contract:** where notices are collected, add one `age_line` notice when a hub is set and the last success is missing or older than 24 h, and the run is labelled or phase `develop`; none with no hub, none for an unlabelled non-`develop` run, none at 23 h. It reads only `sync-hub` and `sync-state` from disk, makes no network call and no ledger write, and a failure to read them prints nothing. It never alters the decision, the exit code or the refusal text.
**Tests to pass:** `U test_sync.py test_competence.py test_seat_runner.py`, then the full suite (AC7 notice part): notice appears once for a labelled run and for a `develop` run with no state and with a 25 h state; absent for an unlabelled non-`develop` run, with no hub, at 23 h; a corrupt `sync-state` counts as never synced; admit/refuse outcome and exit code identical with and without the notice, over the COMPETENCE decision matrix cases already in the tests; no transport call from the seat-run path.
**Last step:** stop; the pm commits.

## Task 11 — Docs and process

Requirements: R10

**Goal:** the rules and reference match what shipped.
**Files:** `docs/process.md` (new §2.25); `docs/reference.md`; `docs/roadmap.md`.
**Stack:** docs. **Tier:** mid (rule wording must be exact).
**Contract:** §2.25 holds: where to set the hub (`anjir sync hub`, per home); the PM runs `anjir sync` at the start of each slice and after each task close when a hub is set; a failed or skew-warned sync is reported in the task record and does not block the work (`follow-when-used`, unless a standing was read from data older than the hub's latest events and the choice changed); `process-auditor` reads `anjir sync status` with `competence show`; seat differences are read from `anjir sync` output and adopted only by the user through `anjir config import` (or `seats-export` then import). `docs/reference.md` documents `anjir sync`, `hub`, `status`, `seats-export`, the age line and the admission notice. The roadmap row for SYNC is added.
**Tests to pass:** declared documentation comparison (AC11): each rule above is present; `python3 scripts/traceability.py docs/specs/2026-11-02-anjir-sync-design.md docs/plans/2026-11-02-anjir-sync.md` exits 0; `git diff --stat -- anjirlib/defaults/` is empty; the full suite is unchanged.
**Last step:** stop; the pm commits.

## Task 12 — Release (PM only)

Requirements: R10

**Goal:** tag-ready release through the release tool.
**Files:** `CHANGELOG.md` (PM writes the body under `## [Unreleased]` first); the five records `scripts/release.sh` writes.
**Stack:** release tooling. **Tier:** low (mechanical; the tool validates).
**Contract:** the PM writes the `[Unreleased]` entry first (Added: `anjir sync` hub, status, seats-export; the sync age line; the stale-events admission notice. Upgrade: set the hub with `anjir sync hub` on every machine; machines on a build before this one keep working and are not synced; no runner restart is required). Then `sh scripts/release.sh VERSION SYNC` with VERSION one minor above the highest local tag (0.30.0 if COMPETENCE shipped 0.29.0). The developer seat does not run this task.
**Tests to pass:** `U test_release.py test_packaging.py` and the full suite green after the release records change; `rg -n` over `tests/` finds no shipped-version literal added by this slice; CHANGELOG holds the Upgrade line. The PM runs the Mac install after the gates pass and no `close-now` finding is open (§2.23).
**Last step:** stop; the pm commits.

## Mutations

Per §2.3. (a) in-process modules, mutmut by the developer in a scratch copy with `paths_to_mutate` and in-process `tests_dir`: `anjirlib/core/sync.py` and `anjirlib/cli/sync.py`, both against `tests/test_sync.py`. (b) manual table; each row is one edit in a scratch copy, rerun the focused command, expect the failure, revert, rerun to PASS.

| Task/target | Smallest removed/reversed property | Focused command | Expected failure |
| --- | --- | --- | --- |
| 2 `parse_spec` | allow a `..` segment or a leading `-` | U test_sync.py | hostile-spec table |
| 2 `read_command`/`push_command` | place the path unquoted | U test_sync.py | quoting assertion |
| 3 `classify` | accept `v` = 2 as `valid` | U test_sync.py | `newer` case |
| 3 `merge` | insert outside one transaction | U test_sync.py | forced-error rollback case |
| 3 `parse_pull` | drop the 32 MiB cap | U test_sync.py | oversize refusal |
| 4 push selection | send only the machine's own events | U test_sync.py | hub-lost-events case |
| 4 `sync_once` | write `sync-state` before the push | U test_sync.py | push-failure state case |
| 4 skew | warn at 60 s instead of over 60 s | U test_sync.py | 59/61 s case |
| 6 snapshot push | send a snapshot on every sync | U test_sync.py | second-sync writes nothing |
| 6 report | write a cache file under the ledger directory | U test_sync.py | no-file-written case |
| 10 notice | let the notice return a refusal | U test_sync.py test_competence.py | outcome-identical case |

## Final cross-check and Open questions

Coverage: R1→2/5; R2→3; R3→3; R4→4/8; R5→5; R6→4; R7→4/9/10; R8→7/8; R9→1/6; R10→11/12. AC1→2/5; AC2→3; AC3→3; AC4→4; AC5→5; AC6→4; AC7→4/9/10; AC8→7; AC9→8; AC10→1/6; AC11→11/12.

Tier counts: high 5 (Tasks 2, 3, 4, 6, 10), mid 5 (Tasks 1, 5, 7, 9, 11), low 2 (Tasks 8, 12; PM only).

Open questions (all `follow-when-used`; the reopening event is named):

1. Tasks 9 and 10 depend on COMPETENCE Tasks 5-10 on master (spec open question 7). Reopens if the rebased base lacks `fit`, `show` or the notice site, or COMPETENCE changed their shape.
2. Task 8 leaves a scratch path on the production VPS. Leftovers on the VPS are moved to `~/.anjir-cleanup-<date>/`, never removed. Reopens if the path is still at `.anjir-hub-test/` at release.
3. The push stdin framing and shell text are left to the Task 2 developer; they are first executed on a real host at Task 5 early real use. Reopens Task 2 on any fault there or at Task 8.
4. The `project-manager` occupant check in Task 5 repeats COMPETENCE Task 7's check (written later on master). Reopens when the two diverge in a test; then one helper serves both.
5. The version number follows the highest tag at release time, not this plan. Reopens if COMPETENCE ships as something other than 0.29.0.
6. Spec open questions 1-10 carry over unchanged; none is `close-now`.
