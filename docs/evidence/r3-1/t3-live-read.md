Task 3 PM live read (2026-11-05 ~00:10 WIB), read-only on a fresh `.backup` copy of ~/.anjir/state.db + config.db, worktree code, `ops_views.inbox(conn, None, ...)` directly.
- default: open_verdicts 1 item; unanswered 20 items, more 118, hidden_old 0.
- older_than_days=7: open_verdicts 1 item (verdicts never age-filtered); unanswered 0 items, more 0, hidden_old 138 (= 20 + 118: every unanswered item is older than 7 days, counted before the cap).
- kinds (default): (sender, recipient) seat/session 17, seat/seat 2, seat/null 1, session/seat 1; values only seat, session, null.
Containment t3 r-9c0009b07950: /private/tmp entries newer than 22:40 are mtime-touched old dirs (px8-*, pin1-gate-*, ...), none named in t3.log; seat temp under its run TMPDIR. No write outside the worktree.
