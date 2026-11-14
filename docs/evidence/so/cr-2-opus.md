# SO code review (Opus) round 2

Scope: `cb66035..142108d` (23 files), checked against spec rev 2.1, plan rev 4, `cr-1-pm-answers.md` and `devrun-facts/fix-1/`. The developer is gpt-6.1-sol, not this seat's model. I ran no tests and wrote no probes or scratch files: plan mode was active, and the test fixtures write to `/tmp`, which is outside this copy. Test results below come from the pm gate (`gate-142108dc7358-2.txt`: Ran 789, frozen pass) and the fix run's revert/restore traces (`fix-1-mutation.txt`). I also did not write the plan file, because `~/.claude` is outside the writable root.

## Round 1 findings

- **B1: resolved.** `anjirlib/core/outbox.py:218` re-reads the party key after the handle bind. That key is then used by `_drain_outbox`, `_group_replies`, `send.send`, `notify_codex_seen`, `open_messages` and `start_watcher`. Pinned by `tests/test_occupancy.py:1054` (`test_t09_every_bind_caller`), with header and outbox subtests: `answered_by` is set, the sender/status is `ba@p`/`sent`, and there is no `reply_failed` or `outbox_failed` event. With the fix reverted, t09 fails twice (`fix-1-mutant-B1.txt`).
- **M1: resolved.** `sessions.validate_new_handle` (`anjirlib/core/sessions.py:432`) is called at `sessions.py:457` (register) and `anjirlib/cli/main.py:720` (the `name` arm). It checks only new names; existing rows are not re-checked. Pinned by `test_t15_party_grammar` (`test_occupancy.py:475`): `register --name bad@x` and `name … bad@x` both exit 2 and store nothing. With the fix reverted it fails (0 != 2).
- **M2: resolved.** `anjirlib/core/occupancy.py:845` reuses `config._project_selection` as a read-only check. A valid pointer always returns a non-empty dict (it has `schema` and `id`), so there are no false positives. Pinned by `test_t32_doctor_findings` (`test_occupancy.py:2184`) for malformed TOML, a wrong id and a bad schema. With the fix reverted it fails (0 != 1).
- **Minor 1: resolved, but see new minors 2 and 3.**
  - `display` is now applied in these places:
    - `anjirlib/core/views.py:122` (`_display_parties`)
    - `views.py:206` (handover)
    - `views.py:360` (status)
    - log and inbox (`views.py` around 407 and 433)
  - The foreign form `<seat>@<project_key>` (`occupancy.py:369`) matches spec §3.5.
  - Pinned by `test_t31_views_api` (subtests minor1, minor1-log, minor1-attention) and by the updated `test_handover` assertions.
- **Minor 2: resolved.**
  - Doctor: `anjir.py:242`. Watch: `cli/main.py:536`.
  - Pinned by t15 (the watch lock gets `pm@pp`) and t32 (`test_occupancy.py:2252`, with the tokens `dev`, `dev@qq` and the handle).
- **Minor 3: resolved.** The status actor is shown with `actor=none` (`views.py:361`, `anjirlib/cli/render.py:80`). Pinned by the t31 subtest minor3 and by snapshots S1–S4.
- **Minor 4: resolved by the B1 fix.** Pinned by the t09 assertions on `seen`, `opened` and `watcher`, which all receive `ba@p`.
- **Minor 6: resolved.** There is now one implementation in `occupancy.py` (around lines 860–927). The `views.py:191` names are aliases of it, and `doctor_findings` uses the same functions. Pinned by the `assertIs` checks in `test_t10_context_pointers` (`test_occupancy.py:1507`).
- **N2: resolved.** The unused parameter is removed (`anjirlib/core/roster.py:155`) along with both callers' argument. Pinned by `tests/test_config.py:256` (`test_c05_display_expertise`, exact signature). The two survivors it explained are gone (611 mutants → 607).
- **N3: resolved at the core, but see new minor 4.** `sessions._bare_seat_holder` (`sessions.py:260`) is now scoped by project, and with no project a bare key reads as vacant. Pinned by `test_t16_handle_normalization` (`test_occupancy.py:499`). With the fix reverted it returns the foreign `pm@qq`.
- **Roster mutmut: all 18 survivors justified; no new test required.**
  - The run killed 589 of 607 mutants.
  - The survivors are the same set I accepted in round 1, minus the two `project_id` mutants that N2 removed.
  - The three survivors in the changed `_occupancy_actor` (`_8`, `_9`, `_15`) are SQL keyword case and case-insensitive `sqlite3.Row` key access, so they are equivalent.
  - `_load_configuration_127`–`136` change only the error wording. The spec does not fix that wording (§3.2 lines 166–171), so this matches the round 1 acceptance.
  - `whoami_data_24` (`harness or True`) is equivalent, because `harness` is stored NOT NULL.

## New findings

- **Minor 1: `watch` now refuses its own internal party keys when the roster changes.**
  - Location: `anjirlib/cli/main.py:536`.
  - Callers (`send`, `codex_stop`) already pass an address such as `ba@p`. `resolve` rule 1 checks that address against the current effective roster and raises `AnjirError` on a `roster_error` (`occupancy.py:340`) or on a seat that was deselected or removed.
  - The `watch` arm sits before the generic `try` (main.py:559). The detached watcher therefore exits with a traceback into `watch-*.log`, and that sender's notices are no longer served.
  - Before the fix, the token was used as given.
  - Fix: pass a token through unchanged when it already contains `@` and its project part is an exact known `project_id`, or fall back to `a.session` on `AnjirError`. Pin it in t15 with a broken roster.
- **Minor 2: the "viewer project" used for display is the row's own project, not the viewer's.**
  - Locations: `views.py:206` (the offer's seat project), `views.py:360` (`s["project_id"]`), and `_display_parties` (the conversation's project).
  - Spec §3.5 line 356 says the seat renders bare when `p` is the *viewer's* project. The pm instruction said "the offer's/conversation's project", and the developer followed it.
  - Effects:
    - Offers for `pm@p` and `pm@q` both render as `pm` in the HANDOVER section, which has no project column.
    - In the rich fixture, a session with a null project renders `cc@p` regardless of the viewer (S1–S4).
  - Fix: use the caller's `proj`, which `status_data` and `needs_attention_data` already receive, or have the pm record this reading as a spec erratum.
- **Minor 3: status no longer shows the handle of a seated session.**
  - Location: `views.py:360`. The row label is now the party display (`dev`) instead of `sessions.name`, and the t31 baseline was changed to match.
  - `handover --to/--backup` accept only a handle and refuse seat ids (§3.5 line 340). Status was the operator's list of live handles, and for seated sessions it no longer shows them.
  - Fix: keep the handle as the label and append the display address (for example `claude-s1 seat=dev (Dev Nick, Developer) actor=…`), or have the pm confirm the intended reading of §3.12.
- **Minor 4: N3 scoping is only partly applied.**
  - Scoped now: `send.py`, `protocol.adopt`/`gate`, `handoffs`.
  - Still unscoped, although the message row's conversation project is known:
    - `views.reply_state` (`views.py:111`), right after the scoped `delivery_state`
    - `notices.py:86`, `165`, `230`, `293`
    - `outbox.py:147`
  - Effect: a legacy bare seat key in a project conversation resolves to its holder for send/delivery/adopt but reads as vacant in reply_state and notices.
    - For example, `waive` skips the reviewer's notice (`notices.py:165`).
    - reply_state reports `stale` instead of probing whether the holder is mid-turn.
  - Fix: pass `get_conv(conn, m["conv_id"])["project_id"]` at these call sites, as `send.delivery_state` does. Add one assertion to t16 or t17.

OK
