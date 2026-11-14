# PI1 plan review (Sol) round 4

Round-3 finding 1: **resolved** — `docs/plans/2026-10-15-anjir-pi1.md:217` requires fresh messages to remain `unacked`, including with unreadable facts, and exception-to-`stale` only past `STALE_AFTER`; `views.reply_state` remains unchanged.

No new findings in the diff's contract prose.

## Facts I could not verify

- Fixture assumptions under the SO-result tree and both runners; these remain implementation/QA checks.
- Runtime behaviour was not independently rechecked: no commands or dry run were executed in this read-only, prose-only round.

OK
