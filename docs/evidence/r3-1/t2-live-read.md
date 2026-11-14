Task 2 PM live read (2026-11-04 ~22:45 WIB), read-only on a `.backup` copy of ~/.anjir/state.db + config.db (scratchpad), worktree code, `ops_views.status(conn, None, ...)` directly (the `anjir operation` CLI edge does not allow-list `status`: DOMAIN_REFUSED, by design).
- default: keys hidden_dead_auto, hidden_dead_old, now, projects, sessions; 22 rows; hidden_dead_old [].
- dead_older_than_days=7: 9 rows; hidden_dead_old = 4 projects in project-id order then {project_id: null, count: 3} last.
- actor_id non-null on 1 row (the one active occupancy); projects labels are names (e.g. sonny-b-l1, man.tna.proposal.request), no raw path.
