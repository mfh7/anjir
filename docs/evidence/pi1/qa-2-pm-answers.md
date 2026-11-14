# PI1 QA round 2: pm answers (2026-10-16)

Input: `qa-2-terra.md` (`r-039de0eda362`, `blocking`: AC15, AC16, AC24 lack raw hands-on evidence). All findings accepted: the round-1 hands-on claims rested on command output the pm saw but did not store. Fix: the hands-on runs repeated with a timestamped capture (`## <time> $ <command>`, full output, `[exit=N]`) for every observation. Re-review: QA round 3, same seat and model (Terra).

| Finding | pm decision | Evidence after the rerun |
| --- | --- | --- |
| AC15 blocking (`busy` not observed; duplicate-id request/ack not stored) | accepted | `.devrun/pi1/facts/qa-ac15-mac/rerun/capture.md`: `m-68407f8ce436` read `queued` 13:47:54.456, `busy` 13:48:15.944, `seen` 13:48:18.798, with the event tail at each state; duplicate-id request and ack printed, record count 18 before and after, id count 3 before and after, the duplicate text 0 times in `pi-session.jsonl` |
| AC16 blocking (`/new` and resume not proven by snapshots) | accepted | `.devrun/pi1/facts/qa-ac16-vps/rerun3/capture.md` 13:56-13:57: fresh session `01a1437f`, two-way exchange (`m-c429ee9e1a71` / `m-94f56509f9ef`), `kill -9` 1060559 -> `dead`, `pi --session <id>` -> same handle `alive`, pid 1061027, socket recreated, 2 records kept; `/new` -> old socket gone, 2 records kept, `01a14380` published and `alive` |
| AC24 blocking (no raw proof) | accepted | `rerun3/capture.md` 13:58: `anjir seat-run ... -- pi -p --mode json -e ...` (`r-6a0a4689c58b`, exit 0, session `01a14381-39cf...` in `ac24-seat-run-2.log`); before/after: Pi rows 7/7, facts dirs 7/7, session rows 8/8; `seat_runs.txt` row |
| minor: VPS observation 2 unsupported | accepted; observation withdrawn (no stored capture of the claimed state) | n/a |
| minor: Mac observation 1 unsupported | accepted; reproducer stored | `qa-ac15-mac/rerun/capture.md` 13:48:22-24: a Node socket listening on a 161-byte path; `Pi().is_alive` -> `PiUnknownLiveness pi endpoint not checkable: AF_UNIX path too long` |

Corrections to the round-1 pm summaries:
- `qa-ac16-vps-pm.md` said the VPS Pi has no kenari provider. Wrong: the user showed (13:48 WIB) that the kenari provider is loaded by the `kenari.ts` extension at run time (`pi --list-models` does not list it); the reruns use `kenari/deepseek-v4-1-flash`. An ssh shell without the tmux environment lacks `KENARI_PI_KEY` (`rerun3/ac24-seat-run.log`: `No API key found for kenari.`), so the AC24 probe ran inside the `pi1qa` tmux session.
- Aborted pm runs, kept for the record, not as evidence: `qa-ac16-vps/rerun-aborted/rerun` (`pi -c` resumed the newest session file in the cwd, a headless probe session, instead of the intended one; a fresh session without a message has no Pi session file to resume) and `rerun-aborted/rerun2` (empty handle, no message sent; `seat-run` rejected phase `qa-probe`).
