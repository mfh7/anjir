# SO code review (Opus) round 1

Scope: `211febf..cb66035` (Tasks 1–13, 47 files), checked against spec rev 2.1, plan rev 4, the SO rows in decisions and the facts in `devrun-facts/`. I reproduced B1 with a probe at `devrun-review/test_probe_b1.py`, which extends `ActorBase`. The 35 inherited `test_occupancy` cases plus the probe pass. Everything else below comes from reading the code. Developers are gpt-6.1-sol, MiMo and DeepSeek, so none share this seat's model.

## First-pass findings

- **B1: confirmed, blocking.** `outbox.py:216` sets `name = existing["handle"]`. That handle is then used for `_group_replies` (`outbox.py:195`), `send.send` → `protocol.claim_replies` (`protocol.py:169`, `recipient=?`), `_drain_outbox` and the notice calls. Once a session is seated, its inbox rows are keyed by the address: they are moved by `occupancy._move_party_rows` (`occupancy.py:566`), and new sends resolve to `ba@p`.
  - My probe: `dev@p` sends to `ba@p`, then the seated Codex Stop sends `[reply_to=<mid>] OK fine`. The result is the event `reply_failed: "reply_to not pending for codex-t9: m-…"`, and the message stays `sent` with `answered_by=None`.
  - Outbox sends from a seated Codex session are also recorded under the handle instead of the party key, which breaks §3.5 invariant 6.
  - Claude sessions are not affected: `caller_session` returns the party view, so its `name` is the address.
  - Fix: keep `upsert_session` on the handle. After the bind, re-read `session_by_native(...)["name"]` and pass that party key to `_drain_outbox`, `_group_replies`, `send.send`, `notify_codex_seen`, `open_messages` and `start_watcher`.
  - Pin it with a t09-style case where a seated Codex Stop reply is stored, `answered_by` is set and no `reply_failed` event appears.
- **M1: confirmed, major.** `occupancy.validate_handle` (`occupancy.py:285`) has no production caller.
  - Both places that create a new handle skip it: `sessions.register_claude` (`stored = name`, `sessions.py:453`) and the CLI `name` arm (`cli/main.py:715`).
  - A handle containing `@` is particularly harmful. `resolve` and `_row_for_key` treat any token with `@` as an address, so that session can never be reached by name.
  - The seat-id branch can't fire in practice, because seat names go through the take path, and `anjir` is already refused in `upsert_session`. The grammar check is the part that is missing.
  - AC26 ("new handles reject @/seat/anjir") is pinned only on the function itself, not on any bind path.
  - Fix: call it on the non-seat branch of both sites, and add a `register --name bad@x` → exit 2 case.
- **M2: confirmed, major.** `_pointer_findings` (`occupancy.py:836`) only reports a missing file, even though its docstring says "gone or unreadable".
  - Spec §3.2 (lines 210–211) requires a doctor finding for stale, gone or invalid pointers.
  - `config._project_selection` (`config.py:24–38`) silently returns `{}` when the TOML doesn't parse, the id doesn't match, or the schema is wrong.
  - The effect is real: the project quietly loses its seat/actor narrowing and falls back to the full installation roster, and the operator gets no signal.
  - Fix: reuse the `_project_selection` validation as a predicate in `_pointer_findings`, and extend t32.
- **Minor 1: confirmed, minor.** `occupancy.display` has no production caller, so the §3.5 display rule is never applied in rendering. For example, handover status shows the raw `pm@p`.
- **Minor 2: confirmed, minor.**
  - `doctor --session` (`anjir.py:243`) compares the token with `sessions.name`, which is always a handle now. `doctor --session pm` matched in the baseline and now matches nothing. That is a small CLI regression.
  - `watch --session` (`cli/main.py:531`) does not go through `resolve` as §3.5 line 338 lists it. Its internal callers already pass the party key, so the impact is low.
- **Minor 3: partly confirmed, minor.** Status derives the nickname through the actor (`views.py:406`, `display_nickname(..., _party_actor_id)`), but it never shows `actor=none` the way whoami, roster and doctor do. Spec line 574 is ambiguous here; say which reading is intended.
- **Minor 4: confirmed, minor.** It has the same root cause as B1. Sender rows sent before the seat take are moved to the address, while Codex's `open_messages` and `start_watcher` still use the handle (`outbox.py:244`). The B1 fix closes it too.
- **Minor 5: rejected as an SO finding.** The connection is already left open on that `except (OSError, sqlite3.Error)` path at baseline (`git show 211febf:anjirlib/core/seat_recorder.py:86–93`). This is pre-existing, not a regression. It's fine to raise separately.
- **Minor 6: confirmed, minor.** `views.stale_open_run_findings`, `seat_run_counts`, `context_pointers` and `origin_pairs` are only called from tests. The doctor duplicates them in `occupancy.py:860–891`. Either delete them or make one call the other.
- **Minor 7: confirmed as a process note.** The pm already recorded it in `override-task13-containment.txt`. There is no effect on the code.

## New findings

- **N1, minor: unrecorded spec deviation in the Codex handle.**
  - Spec §3.6 (line 416) says `codex-<thread8>`. `sessions.handle_for` (`sessions.py:367`) creates `codex-<native_id[-12:]>`, following the baseline `_auto_name`.
  - The 1→2 migration (`occupancy.py:113`, per spec §3.13 line 628) uses `<harness>-<native_id[:8]>`.
  - So the same thread gets a different handle depending on the path. The last-12 choice is the better one, because the first 8 hex digits of a UUIDv7 are a timestamp.
  - Fix: record a spec erratum or a decisions row. Code may stay as it is, but the two rules should be documented.
- **N2, minor: dead parameters behind two mutmut survivors.** `roster._occupancy_actor(conn, project_id, occupancy_id, actors)` never uses `project_id` (`roster.py:155`). That is the only reason the survivors `_seat_occupant_24` and `_whoami_seat_33` count as "equivalent". Remove the parameter rather than justify the mutants.
- **N3, minor: bare seat lookup can pick the wrong project.** `sessions._bare_seat_holder` (`sessions.py:260`) resolves a bare seat id to the newest active occupancy in any project.
  - CLI input goes through `resolve`, so this only affects legacy bare keys. Those are migration conflicts left bare and projectless conversations.
  - In those cases `_session_dead`, `adopt` and `delivery_state` can consult another project's holder.
  - Fix: scope it to the row's or conversation's project where one is known, or treat it as vacant. At minimum, add a test that pins the current choice.

## Mutation evidence

- **`config.py` (Task 3):** the fresh run (`mutmut-config-fresh-results.txt`) killed 212 of 216 mutants. The 4 survivors are SQL case, `ensure_ascii=None`/`False` and `UTF-8` case, and all are genuinely equivalent. `config.py` was not changed after Task 3. `mutmut-config-final-results.txt` matches the stale earlier run and should not be cited.
- **`roster.py` (Task 12 rerun):** 591 of 611 mutants killed, 20 survivors. The justifications for wording, SQL/Row case, falsy `include_team`, `harness or True` and the tomllib dict guard hold up. The two `project_id` survivors are equivalent only because of N2.
- **Manual mutation rows:** present for tasks 1–13. I accept them as recorded.

## Migration, restore and trust boundaries

These hold up on reading:
- The 0→1 stage runs under `BEGIN IMMEDIATE` and re-reads the version. Its snapshot uses a separate read-only connection with an O_EXCL output file, a deadline-bounded backup and an integrity check.
- `migrate_seats` re-reads the version under the lock, normalizes earlier v1 copies and commits steps 1–6 atomically; an invalid roster defers it.
- `restore` refuses a source that is the served database or its WAL/SHM, takes a replacement copy before writing, never unlinks anything and reports a pending checkpoint.
- Liveness probes that raise fail closed in `occupy` (via `_holder_dead` → `_session_dead`, where an exception counts as unknown) and in `upsert_session`.
- The read-only three-state guard closes its connection when it refuses.

Behavior change to note: `protocol._check_scope` now refuses sends between projectless sessions, which the baseline allowed. Spec D12 intends this.

## Test strength

- B1's path is unpinned: no test sends a reply through `codex_stop` from a seated Codex session.
- M1 is pinned only at the function level.
- M2 is pinned only for a missing file.

I could not write the plan file because `~/.claude` is outside the allowed scope, so this report is the deliverable. Nothing outside `devrun-review/` was written.

blocking: B1 — a seated Codex session's Stop-hook replies are matched by its handle while its inbox is keyed by the seat address, so every reply is recorded `unmatched`/`reply_failed` (reproduced). This regresses baseline reply behavior and no test covers it.
