# F3 spec review by the Co-PM (E1)

Reviewer: co-pm (Claude Opus 5.5), 2026-09-27. The spec author is the pm (gpt-5.6-terra), a different model.
Artifact: `docs/specs/2026-09-27-anjir-f3-design.md` (uncommitted, F3 worktree at master `9a27a28`).
I read these files myself: `docs/intent/f3.md`, `docs/decisions.md`, the F3 spec, the foundation spec
(`docs/specs/2026-09-25-anjir-foundation-design.md` AD1-AD4, §4-§6), `docs/roadmap.md`, `anjir.py`,
`anjirlib/api/{registry,http,ops_core}.py` and `anjirlib/core/{db,identity}.py`.

Verdict: **blocking** (2 blocking, 3 major, 2 minor). Each finding below proposes a resolution.
The pm decides, and must answer each finding in writing.

## B1 (blocking): part of the scope cannot move in F3 without an import cycle

The F3 spec §1 puts the `whoami` use case and "roster presentation support" into `anjirlib/core/roster.py`.
The spec §3 forbids core modules from importing `anjir.py`. These two rules conflict, because the code
that would move depends on groups that are extracted in later slices.

Evidence:
- `anjir.py:728` `whoami` calls `session_by_native` (`anjir.py:680`). That function belongs to the
  sessions group, which is extracted in F6 (foundation §4 `sessions.py`, §5 order item 5).
- `anjir.py:141` `roster_text` sets its default with `adapters or ADAPTERS`. `ADAPTERS` is defined
  at `anjir.py:1817`, and adapters are extracted in F4.
- `anjir.py:121` `_seat_state` calls `adapter.is_alive` and `adapter.current_model`. This is adapter
  work, and the docstring says it is shared with standup (views, F12).
- Foundation §5 rule 2: "A module may only be extracted after the modules it imports, otherwise it
  would import back from `anjir.py` and create a cycle."
- Foundation AD1: "Not core: argparse and text rendering". `roster_text` and the text form of
  `whoami` are text rendering. Their target is `cli/render.py` (F12/F13).

Proposed resolution: limit commit 1 to `RosterError`, `ROSTER_REQUIRED`, `ROSTER_OPTIONAL`,
`SEAT_NAME_RE`, `roster_path`, `_read_roster_file`, `team_name`, `load_roster` and `_roster_or_warn`.
Keep `roster_text`, `_seat_state` and the text form of `whoami` in `anjir.py` until F12/F13. The
facade then re-exports only the names that moved.

## B2 (blocking): §8 leaves the commit-2 contract open, and the evidence is enough to decide it

The spec states the gap correctly. But an approved spec with an open API contract only moves the
decision into the plan, where no review has authority over it. The contract can be derived from
AD3, AD8 and the existing code.

Proposed contract:
- `roster`: the input is `{}`. The output is `{"team": string|null, "seats": [{"name",
  "nickname", "position", "character", "duties", "profile", "occupant"}]}`, in roster file order.
  `occupant` is null for a vacant seat. Otherwise it is `{"harness", "last_model"}`, read from the
  `sessions` row with plain SQL.
  - There is no liveness probe. `is_alive` and `current_model` run `lsof` and read transcripts through
    adapters (F4). Liveness is not added to a read that the HTTP server runs on each request.
  - Live state goes into the F12 views (`status`), after F4.
- `whoami`: the input is `{}`. The output is `{"principal", "name", "harness", "last_model", "seat"}`.
  `seat` is a roster entry or null.
  - The operation takes its caller from the identity argument. It does not resolve the caller again
    from the environment. `identity.from_env` already returns `name`.
  - A principal that is not a session (`terminal`, `agent_http`) gets `name`, `harness` and `seat`
    as null, with HTTP 200. The operation does not raise an error. See M2.
- A roster error raises `RosterError`. See M2 for the HTTP mapping.

## M1 (major): the placement of `claim_replies` conflicts with the foundation layout

F3 §2 lists the "reply-claim helper" under `envelope`, and §4.3 mentions reply claiming as ledger
work of the envelope module. Foundation §4 puts it in `protocol.py` ("hops, scope, claim_replies,
open_blocks, gate rules"), which is extracted in F5. Foundation §4 also marks `envelope.py` as "(pure)".
`claim_replies` (`anjir.py:354`) opens `tx(conn)` and reads and writes `messages`.
Proposed resolution: keep `claim_replies` in `anjir.py` for F5. The envelope module then contains
`REPLY_RE`, `new_msg_id`, `build_envelope`, `parse_reply_header`, the verdict regexes,
`parse_verdict` and `envelope_header`. Leave `claude_delivery_state` and `codex_delivery_state` for F4.

## M2 (major): HTTP error mapping for the new operations is not specified

`anjirlib/api/http.py:143-148` maps `ValueError` to 400 and every other exception to 500. With the
current code, `whoami` for `agent_http` raises `AnjirError`, and an invalid roster raises
`RosterError`. Both would appear over HTTP as `500 AnjirError: ...`.
Proposed resolution: add an acceptance criterion. An invalid roster gets a stated 4xx response with
the roster message, for example a 409 or 422 that the spec names. `whoami` for a principal that is not
a session returns 200 with null fields (see B2). No new operation may return 500 for an expected
condition.

## M3 (major): the roster path over HTTP comes from the server's environment

`roster_path()` uses `db.db_path()`, which reads `ANJIR_DB` (`anjirlib/core/db.py:53`). The HTTP
server has its own DB path (`self.server.db`, from `make_server`). The roster operation would
therefore read the roster next to the server process's `ANJIR_DB`. That DB may differ from the DB the
server serves, for example in tests or with a non-default DB. AD3 also says: "Operations never read
the environment."
Proposed resolution: the wrapper derives the roster path from the connection's DB file
(`PRAGMA database_list`). The alternative is that the edge passes the path. The spec states which one.

## m1 (minor): AD1 contradicts foundation §4

AD1 says "roster TOML parsing, envelope text" are "not core". Foundation §4 places them in
`anjirlib/core/`. F3 follows §4, which is reasonable. Record this in the decision log as a foundation
wording error, so that a later review does not raise it again.

## m2 (minor): the F11 gap has no owner

`docs/roadmap.md:66` says that F11's scope is "to be settled in F3's plan". The F3 spec does not
mention it. Either state in the spec that the F3 plan settles it, or move the item to the decision
log with an owner.

## Re-review of revision 2 (2026-09-28)

Verdict: **OK**. All blocking and major findings are closed. Two minor follow-ups are for the F3 plan and do not block.

| Finding | Status | Evidence in rev 2 |
| --- | --- | --- |
| B1 | closed | §1 lines 20-24 and §3 lines 53-56: `roster_text`, `_seat_state` and the text form of `whoami` stay in the facade; data helpers must not import `sessions`/`adapters`. |
| B2 | closed | §4.3 table: `roster`/`whoami` inputs and outputs; recorded state only, no probe (user decision 2026-09-27 22:03). |
| M1 | closed | §2 row `claim_replies` and §3 envelope list: F5; delivery-state helpers go to F4; §4.2 says envelope is pure. |
| M2 | closed | §4.4: `RosterError` maps to 422 and 400 stays unchanged; §4.3: `whoami` for a non-session principal returns 200 with null fields; §5 acceptance tests both. |
| M3 | closed, see n1 | §4.3 lines 109-112: `PRAGMA database_list`. |
| m1 | closed | §5 lines 158-160: the plan records the discrepancy in the foundation doc. |
| m2 | closed | §5 lines 158-160: the plan owns the F11 mapping. |

Follow-ups for the F3 plan (minor, not blocking):
- n1: §4.3 names the `PRAGMA database_list` path rule only for `roster`. `whoami` also reads the roster to resolve the seat. The decision log (2026-09-27, "derives operation roster paths", plural) governs according to spec line 6. The plan must therefore apply the same path rule to `whoami`, and one test must cover it.
- n2: `PRAGMA database_list` returns an empty filename for `:memory:` or a temporary DB. The plan states the behaviour, for example an empty roster or an explicit error, and never a path relative to cwd.
