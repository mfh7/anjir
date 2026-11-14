# SO code review round 2 — pm answers (2026-10-16 01:05 WIB)

Review: `cr-2-opus.md` (Opus, `r-369987163cdb`, 6.3 min, delta `cb66035..142108d`): `OK`; every accepted round 1 finding resolved and pinned; 18 roster survivors justified. Four new minor findings, all accepted; fixed before merge in one run FIX-2 (suite stays 789; pins are assertions/subtests in existing methods).

| Finding | Decision | Fix instruction |
| --- | --- | --- |
| New minor 1 (`watch` refuses internal party keys on a roster change) | accepted | `cli/main.py` `watch` arm: a token that is already an address whose project part is an exact known `project_id` passes unchanged; otherwise resolve; on `AnjirError` from resolve fall back to the given token (the watcher must keep serving notices). Pin in `test_t15_party_grammar` with a broken roster. |
| New minor 2 (display uses the row's project, not the viewer's) | accepted; the pm instruction of round 1 ("offer's/conversation's project") was wrong, spec §3.5 line 356 wins | Render with the caller's project (`proj` that `status_data`/`needs_attention_data`/log/inbox already receive): bare `<seat>` only when the seat's project equals the viewer's project, else `<seat>@<project_key>`; a viewer without a project sees the full address. Update S1-S4 and t31/handover baselines under the plan's rule (`baseline-updates-fix-2.md`). |
| New minor 3 (status no longer shows a seated session's handle) | accepted | Status row label stays the handle (`sessions.name`/handle); the seat display is appended (`<handle> seat=<display> (<nickname>, <position>) actor=<actor or none>`). The operator keeps the handle that `handover --to/--backup` need. Update snapshots/t31. |
| New minor 4 (N3 scoping only partly applied) | accepted | Pass the conversation's project at the remaining bare-seat lookups (`views.reply_state` `views.py:111`, `notices.py:86/165/230/293`, `outbox.py:147`), as `send.delivery_state` does. One assertion in `test_t16` or `test_t17`. |

After FIX-2: pm gate, then code review round 3 (delta) by Opus.
