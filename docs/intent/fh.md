# FH intent record (anjir health and maintenance; config centralization)

Recorded by the pm (session claude-63f60c4f) on 2026-09-30. User words are verbatim, WIB times. Context: the pm
reported a read-only inventory of where anjir stores configuration and data (config files, `~/.anjir/state.db`,
spool files under `<project>/.anjir/`, sockets, hooks, docs) with five findings: 1 handoffs in both the DB and
`docs/handoffs/`, 2 roster path derived from the `ANJIR_DB` directory, 3 state split per project, 4 stale leftovers
(435 session rows, 14 sockets in `/tmp/cc-socks`, dead Codex trust entries, stale roster backup), 5 backup copies of
`state.db` taken without the WAL.

## User words

> lanjut ke temuan inventory storage anjir:
> 1-3 sudah terplanning
> 4-5 anjir sudah saatnya punya utility untuk mengukur kesehatan dirinya sendiri (backup, garbage collector, clean up, indexing, dll)
> pertimbangkan juga sentralize configuration yang terpecah2, entah tetap di file atau di db. kalau saya cenderung ke db, tapi kalau ada pertimbangan lain silahkan kita diskusi.

(07:33)

> setuju hybrid dan urutan FH, catat dulu aja, walaupun masih ada yang mau saya bahas lebih panjang

(07:40; approves the pm proposal below; the user wants a longer discussion before the FH spec)

## pm proposal the user approved (07:34)

- **FH — health and maintenance**, one slice: `anjir doctor` extended to a health report (`PRAGMA integrity_check`,
  DB/WAL size, dead sessions, stale sockets, watcher locks without a process, delivery `.read` leftovers, Codex trust
  entries pointing at missing paths reported only, DB handoffs vs `docs/handoffs`); `anjir backup` (consistent
  snapshot via `VACUUM INTO` or the SQLite backup API plus the roster, rotated); `anjir gc` (dry run by default,
  `--apply` only with an automatic backup first); indexing (`ANALYZE`, index check for frequent queries, growing
  PX3 metric tables).
- **Config centralization, hybrid**: declarative configuration (seats, personas, profiles, paths, overrides now
  spread over env vars, `roster.toml` and hard-coded defaults) lives in one file, `~/.anjir/config.toml`, synced by
  chezmoi and changed through review; anjir validates and imports it into DB tables with a version hash, so every
  runtime read (API, Lobby UI, routing) goes through the DB and every change is an event. Runtime-only state
  (occupancy, sessions, seat runs/metrics, handoffs) stays in the DB; Markdown handoffs are imported or referenced.
  Reasons against DB-only: dual-Mac sync (a live SQLite file with WAL cannot be synced safely by chezmoi/git),
  review and history of seat profiles through PRs, recovery (a damaged DB must not take the configuration with it).
  A later `anjir config export` is possible if the Lobby needs UI edits.
- **Order**: PX1 -> PX2 -> PX3 -> F12 -> F13 -> FH -> Seat/Occupancy. Config centralization belongs in the
  Seat/Occupancy spec (roster domain Actor -> Occupancy -> Seat), not a separate slice. F12/F13 stay clean proof
  slices; Seat/Occupancy starts with backup and gc in place.

## Open (user wants to discuss further before the FH spec)

- Details the user still wants to discuss (not yet stated).
- Overlap with the existing roadmap row F14 (`anjir doctor --inventory`): merge into FH or keep separate; pm to
  propose at FH start.
