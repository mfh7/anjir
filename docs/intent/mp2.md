# MP2 — parallel PM finished

## User's words

2026-11-01 08:45 WIB, verbatim: "menunggu apa? kesiapan anjir parallel project gimana?"

2026-11-01 08:48 WIB, verbatim: "kan saya minta prioritas untuk parallel dulu, setelah ini selesaikan PM parallel dulu! anjir-pi jangan menghambat, boleh dikerjakan asal tidak jadi stopper"

2026-11-01 09:41 WIB, verbatim, the answer to the pm's proposal below: "ya, mulai MP2"

## The proposal the user approved

The pm's words, 2026-11-01 ~09:35 WIB: "apakah slice MP2 saya mulai? Isinya memperbaiki F-V2-3 dan F-V2-6, ditambah uji seat-run dua proyek bersamaan, lalu rilis 0.27.3 bersama laporan V2."

The same message named the cost: PI-N1 queues behind it for Mac seats, and PI-N1's live refresh on the VPS continues because it does not use the Mac runner.

## In plain words

The two-PM check of 2026-11-01 passed 9 of 10 checks (`docs/evidence/v2-multipm/REPORT.md`). Three things stand between that and calling parallel projects finished:

1. F-V2-3, backlog row 35: `anjir status` in one project lists undelivered events of another project, message text included.
2. F-V2-6, backlog row 36: an install leaves the running runner on the old code, and a new PM then gets the old sandbox profile with no warning.
3. Load is unproven: no seat run of one project overlapped a seat run of another on the shared runner.

## Order

MP2 goes first. PI-N1 work continues only where it does not hold MP2 up.

## Open for the spec

How F-V2-6 is fixed is not decided by the user: refusing, warning or replacing a runner are design choices for the spec. A replacement must not end a running seat run.

The choices below settle this, so the spec author takes them as decided.

## Components

1. `anjirlib/core/views.py` `status_data`: the undelivered-events query. Its `e.conv_id IS NULL OR c.id IS NULL` branch passes every row with no conversation, whatever the project.
2. `anjirlib/core/db.py` `event` and the `events` table: a row holds no project of its own.
3. `anjirlib/core/outbox.py:214` and `:237`: the two writers that produced the rows of no conversation on the live ledger. The spec audits every writer of a kind in `UNDELIVERED_EVENTS`.
4. `anjirlib/core/seat_runner.py`: `serve` (the record in `runner.json`), `validate_payload` and `_serve_request` (admission of a run), the end of a run, `main`.
5. `anjirlib/core/seat_recorder.py` and `anjirlib/core/pm_launcher.py`: the two clients add their code identity to a run request.
6. `scripts/anjir-wrapper.sh`: exports its `REPO`, so a client knows that the installed wrapper started it.
7. `scripts/install.sh`: stages each rendered wrapper in a private temporary file (finding D6).
8. Docs: `docs/reference.md`, and the PX8 and SO spec lines this slice overrides, named by the new spec.

Not touched: `ensure_runner` keeps its checks, and the installer still kills nothing.

## Data flow

Events: a writer with no conversation states the project when it knows one. `status` in a project shows rows of its conversations plus rows stamped with its project. `--all-projects` shows every row.

Runner: the daemon records the digest of the code it loaded in `runner.json`. A client started by the installed wrapper sends the digest of its own code and its source root with each run request. A digest that differs from the daemon's moves the daemon to draining: running seat runs go on, new requests are refused. When no seat run is left, the daemon hands the endpoint to a replacement started from the source root and interpreter that the request named, and exits. A client with no wrapper behind it sends neither value and changes nothing.

## Error handling

- A refusal while draining exits 2, as every other runner refusal does, and names the reason and the run ids still running. It names no message text and no project detail of those runs.
- Replacement fails closed. The daemon first proves that the selected code imports. If that fails, or the replacement does not publish readiness within the existing bound, the daemon keeps the endpoint in draining, logs the error and keeps refusing. It tries again on the next event. A broken install is loud, and the old sandbox is not served.
- The first request that finds an idle stale daemon is refused like any other; both clients may retry within the existing readiness bound, so an idle replacement costs the PM no manual retry.
- The import proof shows only that the code imports. It does not prove that an install finished: an install interrupted before `uv sync` or the backend steps can still import. A missing or incompatible artifact then takes the normal backend refusal path, as it does for a client on that checkout today.

## Decided choices

1. **`events` gets a nullable `project_id`,** added through the existing additive column path. A row with a conversation keeps its scope through the conversation. A row with no conversation shows in default `status` only when its `project_id` is the current project. A row with no conversation and no stamp, which covers every such existing row, shows only with `--all-projects`. Basis: a filter alone would hide a project's own failure from its own status.
2. **Writers stamp the project from the cwd the payload gives.** A payload with no cwd stays unstamped, because the hook's own cwd is not evidence of the payload's project. `stop_payload_invalid` with empty keys, as on the live ledger, is this case. `outbox.py` falls back to `os.getcwd()` for its work, so the stamp keeps apart a cwd from the payload and that fallback.
3. **The runner identity is a digest of the deployed files, not the version.** A hotfix or a worktree install without a version bump changes the code too. The digest covers the Python package and the data the sandbox compiler reads, such as the write list. The startup digest must describe the code the daemon loaded, also when an install runs during its start; the spec defines how.
4. **The installed client is the signal; the runner looks up nothing.** Replaces the selection file of revision 2 and the wrapper reading of revision 3. `scripts/install.sh:24` selects the checkout it runs from, and every installed command resolves to that checkout, on default and relocated homes alike. So the client already is the install's answer, and a daemon that searched for that answer needed a location it cannot know (finding D5). The wrapper exports `REPO`. A client whose own package root equals that value is an installed client and sends its digest and root. A worktree process that inherits the variable has a different root, so it sends nothing, and neither does a QA copy with no wrapper. Roots compare in canonical form. The runner follows the identities that arrive, not the install order. A delayed request from an older installed client can cause one more drain and more refusals, but a current client's request still differs from that daemon and drains it again, so no current client gets the older sandbox in silence. While a daemon drains, the last identity to arrive is the replacement's source. A client retries only a refusal that came before admission, never an accepted run.
5. **The check runs at admission of a run request.** No timer. An idle runner with no request serves nobody, so its staleness harms nobody until the next request, which detects it. A seat run on a stale runner is covered too, because `seat-run` sends the same values.
6. **F-V2-6 behaves as drain, then replace.** Warn alone leaves the silent old sandbox. Refuse alone needs a person to stop the runner each release, and an old runner under steady load never gets idle. Kill is forbidden by the user's rule that a replacement never ends a running seat run; a seat run's end is recorded inside the runner (`_finish_run`), so killing the runner would orphan the run with no end row.
7. **The runner replaces itself; no client does.** Only `pm-launch` calls `ensure_runner` (`pm_launcher.py:159`). `seat-run` only connects (`seat_recorder.py:411`), and a contained PM cannot start a host runner, because the runner must start before any sandbox is applied (PX8 spec §13). If a client had to replace it, contained PMs of the other project would lose the runner until someone ran `pm-launch`. The endpoint hands over under the startup lock, because `_claim_endpoint` refuses a live listener. The spec defines the order, the readiness bound and the failure path. The Mac recorder stays as it is.
8. **"No seat run left" comes from an in-memory count taken under the admission lock, not the ledger.** The live ledger holds 16 rows with `ended_at IS NULL` that never close (legacy and test ids), so a ledger check would never see idle. It also closes the race between the last run's end and a new admission.
9. **PM lifetimes do not hold the drain.** They last for hours, and `recover_pm_sessions` re-attaches them at daemon start (tests at `tests/test_pm_launcher.py:825-877`). QA proves this with a live contained PM.
10. **A live PM keeps its sandbox profile until its next launch.** The finding is about a new PM getting the old profile. Ending or re-profiling a live PM is out of scope. `docs/reference.md` states this limit.
11. **Refusal, not queueing, while draining.** A queue needs a client that waits with no deadline. The PM retries the run; the install is the PM's own act, so it can pick a quiet moment.
12. **The first upgrade is manual.** A 0.27.2 runner has none of this, and `validate_payload` refuses unknown fields, so it refuses the new clients loudly. The release step stops the Mac and VPS runner once, after an identity check and an idle check, then installs.
13. **Load is proved by a live check after the install, not by new test code.** Two projects, each with real seat runs, overlapping on the shared runner. Pass: each run ends normally, each row and run area stays in its project, no `database is locked`. The same QA series installs a changed build from a second checkout while a seat run is running, with a contained PM alive: the run ends with its normal end row, a request in between is refused, the replacement follows from the second checkout, and the PM's next seat run works. A client from a third checkout changes nothing. An install to a relocated home takes the same path.
14. **Release 0.27.3 carries the V2 report,** as the proposal said.
15. **The installer stages each rendered wrapper in a private temporary file.** `scripts/install.sh:56-59` and `:64-67` share one `.new` name, so a second installer can hold a write descriptor to the published file (finding D6, reproduced by the reviewer on the file operations). The design no longer depends on this, but the defect is small and it damages the installed command.

## Check results (§2.12)

1. PM self-check: each choice read against the user's words above and against `docs/process.md`. Choice 6 keeps "a replacement never ends a running seat run". Choices 1 and 2 stay within F-V2-3. Choices 3 to 12 stay within F-V2-6. Choice 13 is the load item. Nothing goes beyond the approved proposal. Repeated after each review: choices 4 and 15 stay within F-V2-6, and the installer still kills nothing.
2. Replay on the live ledger, 2026-11-01, script and output `.devrun/mp2/facts/design/`:
   - Events: 29 rows of undelivered kinds. 26 have a conversation and keep their scope. 3 have none (ids 1316, 1622, 1766) and leave default status under choice 1. Row 1316 is the message text of finding F-V2-3. No row has a conversation id without a conversation.
   - Drain: 1039 seat runs since 2026-09-21; median 7.5 min, p95 74.4 min, max 541.3 min. 1019 belong to one project, 19 have no project and 1 belongs to the V2 project B. 357 started while another ran; 0 started while a run of another project ran, which confirms that load is unproven. The replay stops admission at each of the 20 tag times in that period. A runner was busy at 3. Drain lengths: 4.5, 72.1 and 146.0 min. Runs refused: 2 of 1039, `r-2f3779f09e36` (pi3 plan author) and `r-f19e64e10d7e` (so2 first-pass review), both in the 72.1 min drain of v0.24.1. The process requires neither to run on old code. Their cost is the wait and a retry.
   - Weakness: a tag time stands in for the install time, which the ledger does not record. Nearly all recorded runs are one project, so two projects raise the busy share and the refusals. The 19 rows with no project count as a separate project in these overlap numbers.
3. Headless review: `r-5a49129aaeb1`, `openai/gpt-6.1-sol`, `blocking`. D1 major: an install from another checkout never reaches a runner that checks only its own files; the pm confirmed `scripts/install.sh:24` and took it into choices 3, 4 and 13, Components and Data flow. D2 minor: the first replay let refused runs extend the drain, and it had a 40-run overlap window; the replay above is rebuilt, and the earlier figures 175.4 min and 6 refused are withdrawn. D3 minor: the handoff and the digest contract; taken into choices 3 and 7 and Error handling. Round 2 `r-be9711478a5a`, same reviewer, `blocking`: D1 to D3 resolved. D4 major: a separate selection file can disagree with the wrapper after two overlapping installs. Accepted. §2.2 design review in `docs/decisions.md`: the selection file is dropped and the rendered wrapper is the one pointer. Round 3 `r-7936f0a407b2`, same reviewer, `blocking`: D4 resolved. D5 major: a running daemon cannot locate the wrapper across a relocated home. D6 major: overlapping installers break the atomic rename the design relied on. D7 minor: an import proof does not prove a finished install. All accepted. Each round moved the lookup and found a new way for it to fail, so the second row in `docs/decisions.md` removes the lookup: the installed client carries the answer (choice 4). D6 goes into choice 15, D7 into Error handling. Round 4 `r-6829bb0c5df1`, same reviewer, `OK`: D5 to D7 resolved. D8 minor: arrival order is not install order, so a delayed older client can cause churn. Accepted into choice 4. Delta review of that change: pending.

## Open unknowns needing a spike

None. Replacement of a daemon while a contained PM lives has unit tests for the recovery half only, not for the handoff. The spec adds handoff tests, and QA proves it live under choice 13.

## Seats for this slice

Z.ai has 524 credits left in its 5h window, and the last author run cost 921. It resets at 12:23 WIB, and MP2 is the priority, so spec and plan go to ChatGPT.

| seat | model | basis |
| --- | --- | --- |
| design-note review | `openai/gpt-6.1-sol` | §2.12 check 3: not the note's author (Opus), not Terra; ChatGPT 5h 30% |
| spec author, plan author | `openai/gpt-6.1-sol` | plan author rule of 2026-10-16; Z.ai window above |
| BA, plan review, final code review | Opus | §2.17 |
| first-pass code review | decided at the plan | not the developer's model |
| dry run, developer | `kenari/deepseek-v4-1-flash` | user 2026-10-31 20:03 WIB: kenari first for developer work |
| QA | decided at the plan | |

## User approval

Start signal: the user's words above. Merge needs the user's OK as usual.

Rules: docs/process.md §2.12, §2.17.

User 2026-11-01 22:04 WIB: "ngga penting banget, emang seberapa sering upgrade anjir? claude-code aja cuma kasih notif update availabe, restart diserahkan ke user mau kapan. emang ngga bisa dengan mekanisme sama atau lebih sederhana?"
