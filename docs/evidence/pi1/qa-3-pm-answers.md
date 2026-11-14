# PI1 QA round 3: pm answers (2026-10-16)

Input: `qa-3-terra.md` (`r-a224c134af32`): AC15 and AC24 pass, AC16 `blocking` (the `pi --session` resume and the `/new` commands were sent to the Pi pane outside the capture). Accepted. Fix: both operations repeated with the exact `tmux send-keys` command inside the capture, the pane text after it, and the socket, facts (id, pid), event log and status before and after each.

Evidence: `.devrun/pi1/facts/qa-ac16-vps/rerun4/capture.md` (2026-10-16 14:01-14:02 WIB), session `01a14380-7f41-728b-ba7e-34339b782622`:
- seed message `m-6564d2f243a4` (`injected`, `turn_done`; Pi reply `m-e517420dbde7`) so the session has a Pi session file;
- `kill -9` 1061027 -> `dead`, stale socket (13:57) kept, 2 records;
- captured `tmux send-keys ... pi --session 01a14380-... -e ... --model kenari/deepseek-v4-1-flash` -> same handle `alive`, pid 1062926, socket recreated (14:02), 2 records;
- captured `tmux send-keys -t pi1qa:0.0 -l /new` -> pane `✓ New session started`; old socket gone, old `events.jsonl` 2 records, new id `01a14385-1e58-7567-8243-8cc36cb8fb2a` facts and socket published, `pi-01a14380` `dead`, `pi-01a14385` `alive`.

Re-review: QA round 4, same seat and model.
