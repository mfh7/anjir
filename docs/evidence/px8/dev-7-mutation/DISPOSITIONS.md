# PX8 Task 7 mutation dispositions

Plan: `docs/plans/2026-10-18-anjir-px8.md` revision 5, Task 7 ("Build private framed transport and
connection-owned cancellation"), rows **M18**, **M19** and **M20**. Process §2.3. Developer seat, this copy,
branch `px8`.

## 1. Classification: class (b), no mutmut

`anjirlib/core/seat_runner.py` and `anjirlib/core/seat_recorder.py` are **class (b)** by the plan's own table
(plan line 342: "socket/peer/spawn/daemon boundary; M18–M21, M27–M28"), and `tests/test_seat_runner.py` is class
(b) too (plan line 349: "real transport/process assertion helper; M18–M21"). Task 7 changes **no class-(a)
module** — `git status --short -- anjirlib/core/db.py anjirlib/core/seat_runs.py anjirlib/core/context.py
anjirlib/core/refresh.py` prints nothing (`plan-anchors.txt`) — so the plan's mutmut rule does not apply and **no
mutmut run was made**. The manual table applies, in this copy, one edit at a time.

Consistent with `docs/evidence/px8/dev-3-mutation/plan-ambiguities.md` … `dev-6-mutation/plan-ambiguities.md`:
one method per counted name, every case matrix a `subTest`, a private seam instead of an invented production
parameter, class (b) means manual rows, and `.devrun/` fact paths named by the plan are clone-local, so the
plan's mechanism text is the authority. Task-7 choices are in `plan-ambiguities.md` beside this file.

## 2. The counted round

Driver `mutate.py` (committed beside this file), edit list `edits.json`, per-edit records
`$TMPDIR/mut7/round-1/SUMMARY.jsonl` (one JSON row per edit; later rows for an edit supersede earlier attempts,
because a carrier fixed after a `failed-no-named-assertion` result was re-run), per-edit mutated/rerun stderr in
the same directory. The driver is invoked through `.devrun/px8/dev/bounded.sh` with a wall-clock limit, and each
individual focused run inside it has its own 300-second bound.

Procedure per row: save original bytes → assert each anchor occurs exactly once → apply the edit → run
`U test_seat_runner.py` (`"$PY" -B -m unittest discover -s tests -t tests -p test_seat_runner.py`, TMPDIR outside
every git tree) → restore by file write (never `git checkout`) → rerun the identical command → record both hashes
and both exit codes. A kill must be a nonzero **assertion** naming the property; an import/environment failure or
a timeout is recorded separately and never counted as a kill.

**44 independent edits, 44 killed, 0 survived; 44/44 restores byte-identical; 44/44 post-restore reruns exit 0
(`Ran 6 tests`, `OK`).** Row coverage: M18 (27), M19 (9), M20 (8). Final targets after the round:
`sha256(seat_runner.py)` = `f9f4ffa2f896…`, `sha256(seat_recorder.py)` = `5b58ec3aa848…`, and the working tree
contains no mutation residue.

No survivor needed a disposition: every edit was killed by a named assertion, and the two edits that first
produced `failed-no-named-assertion` (`M19a`, `M19b`) and the two that first survived (`M19d`, `M20b`) were fixed
by **adding the missing named assertion or fixture fidelity**, never by justifying a survivor — see §4.

### Per-edit table

| Edit | Row | Property under test | mut rc | rerun rc | named assertions | result | restore equal |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `M18a-no-length-zero-check` | M18 | a zero frame length is refused before any body read | 1 | 0 | 2 | killed | yes |
| `M18b-no-oversize-check` | M18 | an over-8-MiB body is refused from the header alone | 1 | 0 | 1 | killed | yes |
| `M18c-no-send-size-check` | M18 | an over-budget frame is never sent | 1 | 0 | 1 | killed | yes |
| `M18d-no-duplicate-key-check` | M18 | duplicate JSON keys are refused | 1 | 0 | 2 | killed | yes |
| `M18e-no-version-check` | M18 | a foreign protocol version is refused | 1 | 0 | 1 | killed | yes |
| `M18f-no-unknown-field-check` | M18 | unknown payload fields are refused (a caller pid cannot ride the payload) | 1 | 0 | 1 | killed | yes |
| `M18g-no-nul-check` | M18 | NUL in a path, argv or env is refused | 1 | 0 | 1 | killed | yes |
| `M18h-no-uid-check` | M18 | a peer with another effective uid is refused | 1 | 0 | 1 | killed | yes |
| `M18i-no-group-check` | M18 | a peer inside an active seat process group is refused | 1 | 0 | 1 | killed | yes |
| `M18j-no-profile-member-check` | M18 | a discovered seat member/namespace pid is refused | 1 | 0 | 1 | killed | yes |
| `M18k-no-leader-check` | M18 | a peer that is an active seat leader is refused, with the pid-reuse guard | 1 | 0 | 2 | killed | yes |
| `M18l-peer-accepted-before-validation` | M18 | the peer is validated before any payload is read | 1 | 0 | 2 | killed | yes |
| `M18m-refused-peer-still-handled` | M18 | a refused peer never reaches the handler or payload-selected storage | 1 | 0 | 1 | killed | yes |
| `M18n-stale-socket-without-lock` | M18 | a stale socket is replaced only under the startup flock | 1 | 0 | 1 | killed | yes |
| `M18o-live-endpoint-replaced` | M18 | a live endpoint is refused, never replaced | 1 | 0 | 2 | killed | yes |
| `M18p-symlink-endpoint-removed` | M18 | a symlink endpoint is refused, not removed | 1 | 0 | 1 | killed | yes |
| `M18q-socket-mode-0644` | M18 | the socket is mode 0600 | 1 | 0 | 2 | killed | yes |
| `M18r-directory-mode-widened` | M18 | the socket directory is 0700 | 1 | 0 | 2 | killed | yes |
| `M18s-foreign-owner-accepted` | M18 | a foreign-owned socket directory is refused | 1 | 0 | 1 | killed | yes |
| `M18t-no-endpoint-budget` | M18 | an over-budget AF_UNIX path is refused before any bind | 1 | 0 | 1 | killed | yes |
| `M18u-no-readiness-record` | M18 | readiness publishes the daemon identity in runner.json | 1 | 0 | 26 | killed | yes |
| `M18v-record-not-protocol-checked` | M18 | a stored protocol mismatch refuses instead of replacing | 1 | 0 | 1 | killed | yes |
| `M18w-no-start-identity-reuse` | M18 | reuse requires the stored start identity, not pid existence alone | 1 | 0 | 1 | killed | yes |
| `M18x-no-startup-flock` | M18 | startup is serialized by the flock | 1 | 0 | 1 | killed | yes |
| `M18y-serialized-runs` | M18 | connections run concurrently, not one at a time | 1 | 0 | 1 | killed | yes |
| `M19a-wrong-descriptor-count` | M19 | the descriptor count is exactly three for execute and zero for refuse | 1 | 0 | 1 | killed | yes |
| `M19b-no-cloexec` | M19 | every received descriptor is close-on-exec immediately | 1 | 0 | 2 | killed | yes |
| `M19c-no-error-path-close` | M19 | descriptors are closed on every error path | 1 | 0 | 1 | killed | yes |
| `M19d-child-inherits-descriptors` | M19 | the handler receives descriptors that are not inherited by any child | 1 | 0 | 1 | killed | yes |
| `M19e-broken-stdout-raises` | M19 | a broken caller stdout is recorded and never raised into the run | 1 | 0 | 1 | killed | yes |
| `M19f-connection-lost-is-zero` | M19 | a lost runner connection exits 2, never a fake success | 1 | 0 | 1 | killed | yes |
| `M19g-unreachable-runs-locally` | M19 | an unreachable runner exits 2 and never spawns the command locally | 1 | 0 | 1 | killed | yes |
| `M19h-diagnostic-dropped` | M19 | runner diagnostics reach the caller stderr | 1 | 0 | 1 | killed | yes |
| `M20a-foreign-cancel-accepted` | M20 | a new connection cannot cancel somebody else's run | 1 | 0 | 1 | killed | yes |
| `M20c-last-signal-status` | M20 | the status is 128 + the first received signal | 1 | 0 | 1 | killed | yes |
| `M20d-ignored-signal-forwarded` | M20 | a signal the caller ignores is never installed or forwarded | 1 | 0 | 1 | killed | yes |
| `M20e-disconnect-not-cancelled` | M20 | connection loss after acceptance cancels the run | 1 | 0 | 1 | killed | yes |
| `M20f-signal-unrestricted` | M20 | cancel carries only SIGINT, SIGTERM or SIGHUP | 1 | 0 | 1 | killed | yes |
| `M20g-no-foreign-refusal-reply` | M20 | a foreign cancel is refused with a named reason, not silently ignored | 1 | 0 | 1 | killed | yes |
| `M20h-cancel-not-acknowledged` | M20 | an accepted cancel is acknowledged with a cancelled frame | 1 | 0 | 1 | killed | yes |
| `M20b-signal-sent-twice` | M20 | each received signal is forwarded exactly once | 1 | 0 | 2 | killed | yes |
| `M19i-env-value-logged` | M19 | env values are never logged or persisted | 1 | 0 | 1 | killed | yes |
| `M18z-no-directory-created` | M18 | the socket directory is created mode 0700 when absent | 1 | 0 | 23 | killed | yes |
| `M19j-no-finally-close` | M18 | the runner closes its received descriptors on every finish path | 1 | 0 | 1 | killed | yes |

## 3. Row → property coverage against the plan text

| Plan row | Independent properties removed, one at a time | Edits |
| --- | --- | --- |
| M18 framing/peer/endpoint | zero length, over-8-MiB body, over-budget send, duplicate JSON keys, version, unknown fields, NUL, uid, active group, discovered profile member/namespace pid, active leader + pid-reuse guard, peer-before-payload, refused-peer-isolation, stale-socket-under-lock, live-endpoint-replacement, symlink, socket mode 0600, directory mode 0700, foreign owner, AF_UNIX byte budget, readiness record, stored protocol mismatch, start-identity reuse, startup flock, per-connection concurrency, directory creation | 27 |
| M19 fd/client | descriptor count, close-on-exec, close on every error path, child inheritance, broken caller stdout, connection-loss status, unreachable-runner-never-spawns-locally, diagnostics, env values not logged, descriptors closed on every finish path | 9 |
| M20 cancel | foreign cancel, one forward per received signal, first-signal status, ignored signal, disconnect cancellation, restricted signal set, foreign refusal reply, cancel acknowledgement | 8 |

Every listed plan property has its own edit except two that the plan words as one behaviour and this task pins in
one edit each: "accept caller pid/db before peer validation" is covered by `M18l` (peer resolved before the
payload is read) plus the payload-schema rejection of `pid`/`peer_pid`/`uid` in the same carrier, and "serialize
run lifetime globally" is `M18y`. "Use daemon env", "strip identity vars" and "skip any of eleven removals" are
Task 8/9 properties: Task 7's client sends the payload's own `env` map and no `run_seat` env handling changed, so
there is no Task-7 edit for them; they stay open for Tasks 8/9 exactly as the plan's row lists them across
"7,8,9". "Guard outside insertion transaction", "override hard check" and "bypass brief/log/ledger/project/harness
check" are Task-8 properties (the plan's M20 row is shared across 7/8/9); Task 7 carries no guard, brief, ledger
or project validation, so mutating them here would be a mutation of code that does not exist yet.

## 4. Edits that first failed, and how each was fixed

| Edit | First result | Cause | Fix |
| --- | --- | --- | --- |
| `M18b-no-oversize-check` | hung the whole round (see the Task-7 report, mistake 1) | without the header size check the test waited for a body that never comes | the carrier now reads with a 5-second socket timeout and turns a blocked read into a named assertion |
| `M18c-no-send-size-check` | `killed-timeout` | the carrier blocked inside `sendall` of a >8 MiB frame | the sending socket now has a timeout and the missing check becomes a named assertion |
| `M18t-no-endpoint-budget` | `failed-no-named-assertion` | the mutation let `bind` raise a bare `OSError: AF_UNIX path too long` | the carrier asserts the exact exception type and message, and that no directory was created |
| `M19a-wrong-descriptor-count` | `failed-no-named-assertion` | the client saw a bare `EOFError` instead of a refusal reply | the carrier reads through `recv_or_fail`, which turns a silent peer into a named assertion |
| `M19b-no-cloexec` | `failed-no-named-assertion` | my edit left an empty `for` body (IndentationError) | the edit now substitutes a `pass` body, and the child is spawned with `close_fds=False` so the assertion measures the runner's marking, not the spawner's closing |
| `M19d-child-inherits-descriptors` | SURVIVED | the child was spawned with the default `close_fds=True`, which hid the runner's marking | same `close_fds=False` fixture fidelity fix |
| `M20b-signal-sent-twice` | SURVIVED | the handler could not observe how many cancel frames arrived | `Connection` now records `cancel_frames`, and the carriers assert exactly one frame per received signal |
| `M20h-cancel-not-acknowledged` | `failed-no-named-assertion` | bare `EOFError` | read through `recv_or_fail` |

## 5. Manual rows not mutated here (recorded, not claimed)

The plan's M19/M20 rows are shared by Tasks 7, 8 and 9. The following parts belong to code this task does not
write, so they are recorded as **not applicable at this boundary** rather than silently omitted: daemon-env use,
the eleven env removals, the guard/insertion transaction, override hard checks, and brief/log/ledger/project/
harness validation. Task 8 owns them, and its own mutation step must kill them there.

## 6. Restore and rerun evidence

Per edit, `<id>.saved` (original bytes), `<id>.mut.{out,err}` (mutated run) and `<id>.rerun.{out,err}` (identical
command after byte restore) are under `$TMPDIR/mut7/round-1/`, with `SUMMARY.jsonl` holding the two hashes, both
exit codes, the named-assertion count and the status per edit. The final working tree was verified to contain no
residue by re-running the focused suite and the full suite after the round: `U test_seat_runner.py` → `Ran 6
tests`, `OK`; `S` → `Ran 845 tests`, `OK`.
