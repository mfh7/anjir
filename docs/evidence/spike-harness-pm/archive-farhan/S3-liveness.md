# S3 Liveness — Pi 1.1.0

## Method comparison (from evidence, not docs alone)
- Session JSONL mtime: PROVEN. S0 files carry mtimes 23:23:03/13/39 (per-run
  distinct, second resolution); S1 runs created NEW files `01-58-45` and
  `01-59-07` (mtime-sorted listing shows newest first). A live session's file
  mtime advances as entries append. Command: `stat -c "%y %n" <session-dir>/*.jsonl | sort`.
- `/resume` listing: NOT TESTED headless (interactive picker; `--print` has no
  equivalent flag observed in `--help`). Rejected as primary: not scriptable
  in the measurement loop.
- RPC `get_state`: NOT TESTED (requires RPC server up; no evidence either way —
  recorded as untested, not as unavailable).

## Picked method
Session JSONL mtime + filename listing in `--session-dir`, newest-first.
Works headless, no extra process, per-session granularity (UUID in filename
matches `session.id` inside + `PI_SESSION_ID` reported by the model — triple
agreement proven in S1).
Limitation: mtime = last-write, not proof-of-progress (a stuck session also
has an mtime). For the spike's purpose (is the session alive / which file is
current) it suffices; stall detection would need entry-count polling
(`wc -l` per file) — noted, not implemented (no T-task needs it).

## Liveness triple-agreement (S1 run, recorded here for C2 mapping use)
- `PI_SESSION_ID` reported by model: `01a12389-0fc4-715a-a7d6-09beb59aaeca`
- `session.id` inside JSONL: same (verified via transcript entry `type: session`)
- Filename UUID: `..._01a12389-0fc4-715a-a7d6-09beb59aaeca.jsonl` — same.
