# ANJIR F3: extract `roster` and `envelope`

Status: normative design for F3, revision 2, 2026-09-28

Scope source: `docs/intent/f3.md`, the 2026-09-27 decision log, and foundation
design AD1--AD3 and sections 4--6. The intent record and decision log govern
over conflicting earlier PM review responses.

## 1. Purpose and boundary

F3 is the second extraction position: move the existing roster and envelope
responsibility groups from `anjir.py` while preserving installed/script CLI
behaviour. It is modularization, not feature redesign.

Product scope is exactly roster configuration loading/validation, team and seat
data, and data support for public `roster` and `whoami`; plus pure message
envelope construction/parsing, reply-header parsing, verdict parsing, and pure
helpers.

`roster_text`, `_seat_state`, and text-form `whoami` stay in the
`anjir.py` compatibility facade: they depend on adapters/sessions or are
CLI/render work. F3 may add SQL-backed roster data helpers for operations, but
they must not import later `sessions` or `adapters` modules. Live
presentation belongs after F4, in F12/F13 views/render.

F3 does not change roster format, delivery protocol, DB schema, CLI wording,
hooks, API authorization, or command meaning. It does not extract adjacent
protocol, adapters, sessions, send, views/render, or CLI work. Foundation
design is authoritative over historical code/tests, which are characterization
evidence only.

## 2. Operation classification

AD3's closed public-use-case list controls operations.

| Responsibility | Classification | F3 consequence |
| --- | --- | --- |
| `roster` | Public read operation | Register exactly one read operation after pure move. |
| `whoami` | Public read operation | Register exactly one read operation after pure move. |
| Parser/path/config/validation/team/seat/SQL data helpers | Internal helpers | No registry entry. |
| `envelope` and its pure helpers | Internal-helper module | No operation, route, or schema entry. |
| `claim_replies` | Protocol/ledger work | Remains in `anjir.py` for F5, not F3 envelope. |

Operations take caller-resolved identity and explicit input. They never read
environment, cwd, TTY, or `argparse`.

## 3. Layout and dependency direction

F3 creates `anjirlib/core/roster.py` and `anjirlib/core/envelope.py`.
`anjir.py` remains executable facade/symlink target and retains imports of
moved names and `RosterError` until F13.

Roster pure move: `RosterError`, `ROSTER_REQUIRED`, `ROSTER_OPTIONAL`,
`SEAT_NAME_RE`, `roster_path`, `_read_roster_file`, `team_name`,
`load_roster`, `_roster_or_warn`, and operation data helpers. The facade
retains `roster_text`, `_seat_state`, and text `whoami`.

Envelope pure move: `REPLY_RE`, `new_msg_id`, `build_envelope`,
`parse_reply_header`, verdict regexes and `parse_verdict`, and
`envelope_header`. It excludes `claim_replies` (F5) and delivery-state
helpers (F4).

Core never imports `anjir.py`. Patchable names are resolved through their
defining module at call time, not captured by `from ... import NAME`.
Affected test patch targets move in the same pure-move commit. The facade is
import compatibility, not a promise that a facade patch changes an
already-resolved core name.

## 4. Invariants

### 4.1 Compatibility

- `anjir roster` and `anjir whoami` retain names, arguments, stdout/stderr,
  exit statuses, fresh-machine/read-only-DB handling, and failure modes.
- Symlink and direct `anjir.py` invocation work from another cwd.
- Existing direct `anjir` imports retain values and `AnjirError`/
  `RosterError` conditions until F13. Hooks/CLI do not depend on HTTP.

### 4.2 Roster and envelope

- Roster remains user-owned TOML beside the state DB; ANJIR never writes it;
  missing file means empty roster.
- Seat names, required `nickname`/ `position`, optional `character`,
  `duties`, `profile`, type and unknown-key validation, `RosterError`,
  and team-name behavior remain unchanged. Absent optional fields are null in
  loaded seat data.
- Invalid roster fails `roster`/ `whoami`; deliberate degraded consumers
  (`status`, `standup`, registration profile handling) keep fallbacks.
  Profile delivery and handover inheritance remain later consumers.
- Envelope output remains byte-for-byte identical; reply-header and verdict
  parsing retain their current syntax and semantics. F3 envelope helpers are
  pure: no persistence, transport, delivery, authorization, or reply claims.

### 4.3 Recorded-state read API

The user decision is binding: F3 reads recorded state only and performs no live
runtime probe. `is_alive`, `current_model`, process/socket/transcript
inspection stay F4. Wrappers may read roster TOML and recorded `sessions`
rows, but do not call adapters or re-resolve identity from environment.

The following is the delegated team technical decision, bounded by recorded
state and not a user-decision gate:

| Operation | Input | Result |
| --- | --- | --- |
| `roster` | `{}` only; `additionalProperties: false` | `{"team": string|null, "seats": [...]}`. File order. Each seat is `{"name", "nickname", "position", "character", "duties", "profile", "occupant"}`; optional fields and occupant may be null. Non-null occupant is `{"harness", "last_model"}` from recorded `sessions`. |
| `whoami` | `{}` only; `additionalProperties: false` | `{"principal", "name", "harness", "last_model", "seat"}`. Principal is supplied identity; seat is the roster-seat object (including name, without occupant) or null. Non-session identity returns 200 with null name/harness/last_model/seat; an unnamed session has no resolved seat. |

The `roster` operation derives its roster path from its connection's
`PRAGMA database_list`, never `ANJIR_DB` or another environment value. Thus
HTTP reads the roster beside the DB it serves; CLI compatibility helpers keep
their existing edge behavior.

### 4.4 HTTP safety

- Registry contains `roster` and `whoami` exactly once as JSON-serializable
  reads with section 4.3 schemas; F2 read token reaches them through read-only
  connection and agent identity.
- Expected `RosterError` maps to HTTP 422 with its message, never 500.
  Existing invalid-input mapping remains 400.
- `envelope` is absent from registry, `anjir serve --schema`, and
  `/v1/envelope`.
- F3 adds no write; pre-FA write 403 remains unchanged.

## 5. Delivery, verification, and review

Two commits, in order:

1. **Pure move:** section 3 groups, consumer/import and test patch-target
   redirects, facade compatibility, no intentional semantic/schema/CLI/DB/
   protocol change.
2. **Operation wrappers:** only `roster` and `whoami`, required registry/HTTP
   handling and tests; never an envelope wrapper.

Acceptance:

- Before/after commit 1, full suite has identical count and passes on Python
  3.12 and repository `python3`; any count/behavior difference is regression
  unless authorized. Preserve F1 another-cwd executable and import-surface tests.
- Commit 1 pure roster tests cover parser/config/team/validation and relative
  DB path behavior. Adapter/session-dependent formatting, profile delivery,
  inheritance, text whoami, and degraded consumers remain characterized at
  facade/consumer boundaries, not core roster implementation claims.
- Envelope tests cover headers/instructions, reply parsing, FYI/harness
  variants, final-hop warning, verdict parsing/flags. The F3 plan must inventory
  and name relevant existing classes in `test_send.py`, `test_verdicts.py`,
  and `test_protocol.py` before moving pure-helper tests. Reply-claim tests
  stay F5.
- Commit 2 has in-process and authenticated HTTP input/output schema tests,
  recorded-state/no-probe, served-connection path, 422 roster error, and
  200/null non-session whoami tests. Schema lists both reads; envelope absent
  and `/v1/envelope` is 404. Full suite passes on both interpreters.
- No routine user checkpoint means no removal of review: `plan-review`
  reviews technical plan/literal dry run for both commits; BA reviews this spec
  and revisions; Co-PM is advisory for E1/P1 triggers. Test-count or behavioral
  difference, or work beyond recorded-state/API boundary, escalates.

The F3 implementation plan owns (without expanding scope) the F11
module/dependency mapping and must record the AD1/section-4 placement wording
discrepancy as a foundation-doc correction.

## 6. Compatibility, migration, and exclusions

No state migration: no SQLite schema/rows, ledger, roster ownership, outbox,
delivery projection, or permissions change. Persisted roster/envelope data
remain compatible. F3 may move modules/test patch targets only; it does not
rewrite roster, regenerate envelopes, or require server/token/pairing/new env/
user action for existing CLI paths.

Out of scope: project-state artifacts; F4 live probing/adapters; F5 protocol
and `claim_replies`; F6 sessions/send; notices/outbox/handoffs/handover;
views/render/CLI extraction; output redesign; new roster fields; UI/runs/memory;
FA pairing/principals; server lifecycle; `SIGALRM`, broad-exception, transport
retry, and other non-move cleanup.

