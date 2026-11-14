# SO code review round 1 — pm answers (2026-10-16 00:20 WIB)

Inputs: first pass `fp-1-glm-flash.md` (kenari GLM 5.3 Flash, `r-a930a0f98915`, 61.7 min, `blocking`) and code review `cr-1-opus.md` (Opus, `r-3a665f84a35c`, 3.8 min, `blocking`), both on `cb66035`. The pm checked B1 (`outbox.py:216`, `_group_replies` `recipient=?` with the handle, `occupancy._move_party_rows` moving `recipient` to the address) and M1 (`rg validate_handle`: only the definition) in the code.

All fixes go to one fix run (FIX-1). The suite stays exactly 789 methods (AC68): every new case is a subtest or assertion inside an existing method.

| Finding | Decision | Fix instruction |
| --- | --- | --- |
| B1 (blocking) | accepted | `codex_stop`: keep `upsert_session` on the handle; after the bind re-read `sessions.session_by_native(conn, "codex", thread)["name"]` and pass that party key to `_drain_outbox`, `_group_replies`, `send.send`, `notify_codex_seen`, `open_messages`, `start_watcher`. Pin in `test_t09_every_bind_caller`: a seated Codex Stop reply is stored, the request's `answered_by` is set, no `reply_failed` event; the outbox `--reply-to` drain path likewise. |
| M1 (major) | accepted | Call `occupancy.validate_handle` where a new handle is created: `sessions.register_claude` non-seat branch (`stored = name`) and the CLI `name` arm non-seat branch; never for existing rows. Pin in `test_t15`: `register --name bad@x` (and the CLI name arm) exit 2, nothing stored. |
| M2 (major) | accepted | `_pointer_findings` reports `stale-pointer` also for a pointer file that does not parse, has the wrong id, or fails the schema, reusing the `config._project_selection` validation as a read-only predicate (no second parser). Extend `test_t32`. |
| Minor 1 | accepted | Apply `occupancy.display` (§3.5) where party keys are rendered (handover status/attention, status/log/needs-attention), viewer project = the offer's/conversation's project. Update the affected baseline assertions under the plan's baseline rule (record in `baseline-updates-fix-1.md`). |
| Minor 2 | accepted | `doctor --session` and `watch --session` resolve the token through `occupancy.resolve` before use. |
| Minor 3 | accepted, pm reading of spec §3.12 line 574 | Status shows the same actor display as whoami/roster/doctor, including `actor=none`. |
| Minor 4 | accepted | Closed by the B1 fix (sender-side notice paths use the party key); pin with one assertion in the B1 case. |
| Minor 5 | rejected | Pre-existing at `211febf` (`seat_recorder.py:86-93`), not an SO change. |
| Minor 6 | accepted | Remove the test-only copies in `views.py` (`stale_open_run_findings`, `seat_run_counts`, `context_pointers`, `origin_pairs`) and point their tests at `occupancy.doctor_findings`, or have one call the other; one implementation only. Test methods stay (identifiers kept). |
| Minor 7 | process note | Recorded in the decision row of the AC68 gate. |
| N1 | accepted as a record | Code stays (`codex-<last 12>` for new handles; migration `<harness>-<first 8>` per §3.13); the pm records a decisions row. No code change. |
| N2 | accepted | Remove the unused `project_id` parameter of `roster._occupancy_actor` and its callers' argument; rerun the roster mutmut stanza; the two survivors disappear. |
| N3 | accepted | `sessions._bare_seat_holder` is scoped to the row's/conversation's project when known; with no project the bare key reads as vacant. Pin in `test_t16` or `test_t17`. |

Mutation after the fix (§2.15 item 6): roster mutmut rerun (`roster.py` changes); config mutmut rerun only if `config.py` changes; manual mutation rows for B1, M1, M2, N3 in `.devrun/so/facts/fix-1-mutation.txt`.
