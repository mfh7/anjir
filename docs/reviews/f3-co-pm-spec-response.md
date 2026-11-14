# PM response: F3 Co-PM E1 review

Reviewer report: `docs/reviews/f3-co-pm-spec.md`  
Decision: all findings accepted, 2026-09-27.

| Finding | PM response | Required spec revision |
| --- | --- | --- |
| B1 | Accepted. `roster_text`, `_seat_state`, and the text-form `whoami` depend on later adapters/sessions or belong to render/CLI. Moving them in F3 would violate dependency order. | Limit the pure roster move to parser/config/team helpers named in the review. Keep adapter/session/render consumers in `anjir.py` until their designated slices. |
| B2 | Revised after the independent BA review. The proposed contract is evidence-bounded, but choosing the external JSON shape is a product API decision. The PM withdraws the earlier technical acceptance and escalates one concrete proposal to the user. | Commit 2 remains conditional on user approval of the proposed `roster` and `whoami` schemas; commit 1 may be specified independently. |
| M1 | Accepted. `claim_replies` is protocol and database work, not a pure envelope helper. | Leave `claim_replies` in `anjir.py` for F5. Limit `envelope.py` to the pure helpers listed in the review; leave delivery-state helpers for F4. |
| M2 | Accepted. Expected malformed roster input must not surface as HTTP 500. | Name HTTP `422` for `RosterError`; non-session `whoami` returns HTTP 200 and null fields. |
| M3 | Accepted. Operation code must not obtain the served DB location from `ANJIR_DB`. | Derive the roster path from the operation connection's `PRAGMA database_list` result. |
| m1 | Accepted. The AD1/§4 wording conflict is a foundation documentation issue, not a reason to alter F3 scope. | Record it in `docs/decisions.md` as a later foundation-doc correction. |
| m2 | Accepted. | State that the F3 implementation plan owns resolving the F11 mapping from the existing module/dependency evidence, without expanding F3 product scope. |

The spec-author must revise the normative F3 spec against this response. Co-PM re-review is required for its own block to clear.

## Re-review of revision 2 (co-pm `OK`, message `m-e9b9298b5e34`, 2026-09-28)

| Finding | PM response | Action |
| --- | --- | --- |
| n1 | Accepted. `whoami` also reads the roster, so the served-connection path rule of §4.3 applies to it too. | The F3 plan applies the `PRAGMA database_list` path rule to both operations and adds a `whoami` test for it. |
| n2 | Accepted. | The F3 plan defines the behaviour for an empty `database_list` filename (`:memory:` or temp DB); never a path relative to cwd. |

The co-pm session's block on F3 is closed by this `OK`; per the 2026-09-28 decision the co-pm seat now takes no new work while Opus holds pm.
