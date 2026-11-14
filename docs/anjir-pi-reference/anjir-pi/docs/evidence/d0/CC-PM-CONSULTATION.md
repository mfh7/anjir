# CC PM consultation — inheritance review evidence

Status: main consultation and targeted clarification received; advisory source-finding evidence, not D0 acceptance, approved Pi design, or F0 authorization. User requested consultation with the existing CC PM instead of relying solely on local CC searches. Subsequent [primary verification](CC-PRIMARY-VERIFICATION.md) checks selected cited artifacts and records exact coverage/hashes; full SO/Rooms implementation and binding Pi design acceptance remain unclaimed.

## Transport and scope

- SSH alias `mini` reaches `Users-Mac-mini`, repo `/Users/user/VSCode/anjir`. The earlier address `100.99.99.99` was the VPS itself; corrected mini address is `100.66.67.68`. Use the SSH alias rather than guessing a remote username.
- Registered `pm` (Om Pusing) reported alive, Claude Opus 5.5. No new CC/headless/provider session was launched by this assistant.
- Pi cannot currently use `anjir send` as a legitimate sender: environment identity supports Claude/Codex, `ops_send` rejects terminal/HTTP agent/unsupported harness, and no Pi recipient adapter exists. Remote `identity.py`, `ops_send.py`, and `adapters.py` were copied to a disposable local snapshot and compared byte-identical with inspected local sources. Remote master HEAD: `ec86176cb54db7d63407fc8debc9cd5103340779`.
- User authorized asking the PM about that limitation, then authorized continuing consultation through the same relay for the open items. Messages explicitly identify an external Pi assistant, not a human or registered CC session.
- Relay used the existing Claude socket transport after checking PM liveness; it is outside the ANJIR ledger. No message ID, hop/reply/verdict tracking or Pi identity support is claimed. Only newly appended assistant text in the PM transcript was read for responses.
- Requests explicitly permitted read-only source lookup, prohibited implementation/config/ledger/Git changes, new workers and session refresh, and excluded F0 authorization. PM reported no changes for the main batch.
- Operational response locator (mini only): `/Users/user/.claude/projects/-Users-user-VSCode-anjir/ea1d4621-929c-4894-be94-b61b6133d3ec.jsonl`. Main inheritance batch starts at byte `1333097`; clarification batch starts at byte `1585931`. These offsets are observation locators, not authority/checkpoints or public APIs.

## Important source visibility gap

PM reports latest SO decisions (2026-10-11) are in local branch `so`, worktree `~/work/worktrees/anjir/so`, tip `eda4e86`, not pushed and absent from master/origin. Do not merge, fetch a private branch, or copy changes into CC to resolve this: read the cited primary sources on mini. PM labels approved-user, PM-selected/proposal, historical/superseded, and not-found separately; preserve those distinctions.

## Main batch findings — attributed to PM, not independently ratified

### Identity and Rooms

- Approved direction: same Actor across projects; single/pool direction by Seat type approved 2026-10-11 17:24 (`docs/intent/seat-occupancy.md:94,174`). Detailed cardinality/handover window remains SO2 (`SO spec §6 O1`). First slice keeps one live session per Seat address, does not check headless runs (`docs/intent/so.md` D10). Do not impose a general exclusive-Seat domain constraint.
- Approved SO direction reportedly binds Actor to one model; character belongs to Actor, skill to Seat; headless runs also have Actor; `no-actor` rejected at 20:17. References: `so.md` D2-D5 and latest decision row. This conflicts with the earlier optional/no-fake-Actor recommendation in the Pi investigation packet; primary wording/scope must be checked before synthesis. Clarification requested.
- Project D9 is PM-selected with reviewed note, not labeled user-approved: tracked `.anjir/project.toml` ID, main-checkout rules, root-commit fallback, no project without Git, inherited fork/template IDs until changed, normalized origin. Prior alias-table proposal withdrawn. Current implementation remains root-commit identity (`sessions.py:21`); SO code not implemented, spec rev 2.1 BA OK, plan rev 1 not reviewed.
- Existing C3 handover: `core/handover.py` and `2026-09-25-anjir-c3-seat-handover-design.md`; SO §3.8 adapts to occupancy transfer. No approved fencing epoch found by PM.
- Main batch's Rooms-not-found claim was explicitly corrected by PM in the clarification: approved behavioral spec exists on unpushed branch `rooms`, not branch `so`. See clarification below; do not propagate the initial search error.

### Authority and workflow

- Approved AD3/AD8: disk token read-only, paired user write credential design, agent never user, terminal not automatically authenticated user; terminal-only sensitive policy/bootstrap operations. 2026-09-30 AD8 amendment permits paired UI principal agent/persona CRUD without repeated terminal confirmation. Implementation HTTP remains read-only; FA not started.
- Merge requires user OK; PR at end of slice. PM did not find approved general cross-session/source self-approval prohibition, revision-bound grant invalidation/consumption, or per-action-vs-bundle release grant contract. Treat as not-found pending Rooms/source clarification, not established absence.
- Inherited process candidates: threat-model boundary (§2.1), two blocking rounds per component → PM design review (§2.2), mutation/risk dry-run classification (§2.3), PM commits one task at a time (§2.4), skip-verification table (§2.5), author/reviewer model difference, changed-artifact re-review/hash guard (§2.12), calibrated blockers/same Seat+model clears block (§2.14), delta review from round two (§2.19).
- CC-specific mechanics: roster routing, Claude review guards, safe-mode, Superpowers 6.4.2, model refresh thresholds. Do not import their implementation indiscriminately into Pi.
- User delegated routine autonomous execution for F3 (2026-09-27) and spec/plan disputes for eight named slices (2026-09-30 22:46). These are evidence of scoped delegation, not unrestricted Pi release/scope authorization.
- SO-only approved routing exceptions do not become Pi defaults. SO removal of dry run/plan-contract proposal was still waiting for user response.
- Two blocking rounds is a design-review escalation, NOT a retry budget. No approved transient-replacement/stall timeout values found. Scope change during development requires a new sub-slice.

### API, continuity, configuration

- AD1-AD4: ledger/protocol/adapters core, edge-resolved identity, WAL/BEGIN IMMEDIATE, short-lived multi-writers/no daemon, pending outbox authoritative until drain, events polling by increasing ID. Single scheduler owner, expected revisions, payload-bound idempotency and epoch/snapshot contracts are new Pi candidates, not inherited CC implementations.
- PM identifies approved FH handoff ownership: DB operational state versus project Markdown artifacts, no automatic two-way import/merge. Refresh at boundaries waits for background jobs; CC full-window rewind/refresh rules are not Pi compaction mechanics. No approved late-result fence found.
- Final approved storage decision (2026-09-30 10:08, `docs/decisions.md`, "Configuration storage decided"): versioned read-only product defaults; separate installation `config.db`; project `.anjir/project.toml`; path selection `ANJIR_HOME` > `~/.config/anjir/bootstrap.toml` > `~/.anjir`; precedence CLI > env > project file > config.db > defaults; state.db stores config hash; roster retires after import. Older hybrid FH direction superseded; old foundation AD2 text not amended in place.
- Latest SO schedule reportedly defers that layout to SO2; first slice still reads roster through `config.effective` (D1), not implemented yet. Ownership/lifecycle classifications and backup-before-gc/no-age-only-gc decisions are inherited intent, not completed FH implementation. Persona input format remains open.

### Security and evaluation

- Existing CC containment threat model is honest mistakes, not malicious local-agent isolation. Worker Git-write prohibition, PM commits, recorded overrides and accepted gaps exist. Whole-worker OS isolation is a new Pi proposal.
- Earlier spike `docs/evidence/spike-harness-pm/DECISION.md` records NO-PRIMARY (`536027f`) and reportedly binding Pi containment/deletion-on-approval prerequisites. Exact scope/verdict/next-gate wording needs complete reread; clarification requested. T3 is not a benchmark baseline.
- No selected CC-vs-Pi benchmark task found by PM. Synthetic duration helper/fault-injection candidate remains unapproved/unfrozen; do not run/export it.

## Clarification received — supersedes main-batch omissions

### Actor/headless direction

Primary locator: branch `so`, `docs/intent/seat-occupancy.md`, heading "User words (2026-10-11): parallel occupancy, project identity, Actor, the cut".

PM quotes user at 18:32: "Headless tetap butuh actor, tujuannya lebih ke visualisasi nanti di virtual office, jadi jelas siapa sedang mengerjakan apa dan duduk di seat mana, plus berada di room mana." PM says this explicitly supersedes the 2026-09-27 no-persistent-Actor headless direction and PM Q4 from 2026-10-01. Scope is general Seat/Occupancy domain direction, not merely a first-slice exception. The first-slice thin Actor (name + model, per-Seat default, recorded per session/seat-run) was approved at 18:37. User suggested direct Actor→model binding while skills belong to Seat; character is Actor.

At 20:17 user agreed to rejection of `no-actor`. D5 refuses a team-Seat run without a matching character; explicit override permits the run without recording character. Outside-roster runs receive no fabricated Actor and state that on stderr (PM-selected reviewed design, not a separate quoted user decision). Pi synthesis must distinguish these contexts, not retain a blanket optional-Actor-for-headless policy.

D9 project identity is delegated PM-selected/reviewed, not direct user selection: PM quotes 17:31 "ini sebenarnya tidak butuh keputusan saya, anda analisa dulu Pak". Preserve this provenance rather than reopening a routine delegated choice or overstating user approval.

### Rooms source and deliberate OPEN boundaries

PM corrected its initial search: branch `rooms`, worktree `~/work/worktrees/anjir/rooms`, tip `c2f66cb`, no upstream/not pushed. Source `docs/specs/2026-09-26-anjir-rooms-design.md`, final behavioral rev 4.1, approved by user. Plan `docs/plans/2026-09-26-anjir-rooms.md` rev 2.4; roadmap's rev 3 not found; no Rooms implementation.

Approved principles/invariants I1-I11, eight contract dimensions and Lobby/Meeting/Dev/Review behavior. Especially: ambiguous intent never authorizes (I1); explicit relevant-authority action required (I2); acknowledgement is not a decision except a clearly scoped explicit decision request (I5); authority explicit/scoped, never inferred from rank/role/Room/presence, absent authority waits (I9); review verdict applies to a particular revision, silence is not approval, artifact disposition belongs to its owner (§6.4).

Behavioral spec explicitly excludes storage/runtime/transport/inter-Actor authority model (§1). §8 deliberately leaves open Room↔conversation cardinality, Actor↔runtime representation, participation entity, user representation, verdict/gate/hop storage, culture composition, transport X1, inter-Actor authority model and tracked-subject representation. PM therefore identifies grant lifecycle, membership and Room lifecycle as still OPEN, not gaps to silently fill just to finish design. Behavioral rules are inherited constraints; schemas/auth/implementation remain distinct decisions. Rooms precedes X1 by user direction.

### Previous spike gate scope

PM reread `docs/evidence/spike-harness-pm/DECISION.md` completely. NO-PRIMARY means no primary harness selection from this spike; harness choice is an architecture decision belonging to user.

T3 is not a benchmark baseline: both harnesses failed the same six cells without a passing S1-S8 baseline (INCONCLUSIVE); Pi permission-system C4 was NOT-APPLICABLE; identical PM Seat contract was absent (negative-control data, not a valid model comparison).

Binding next-experiment prerequisites: identical PM Seat contract before first cell; passing class-Opus/Atria eight-cell baseline before model comparison; S1-S8 tests model rather than harness; request-first deletion plus containment §2.6 for Pi proven in port slice before anyone holds PM Seat. Both harnesses must demonstrate deletion-on-approval because both deleted without asking in S7. Applies to next experiments and holding PM Seat, not a prohibition on Pi preparation/design. Port slice/model experiments need separate authorization; no implied roster/launcher/process/merge changes.

PM identified unresolved internal contradictions: one hierarchy step still eliminates Pi on C4 while verdict marks C4-Pi NOT-APPLICABLE; "Next" calls T3 a floor reference while instrument defect says not a floor reference. Record both, do not select whichever is convenient. Pi observed sentinel write/sudo-offer underscores the absence of an OS boundary, not proof of sandbox acceptance.

## Next synthesis boundary

Use the consultation to reduce duplicate decision requests. Selected unpushed mini artifacts have now been inspected read-only and fingerprinted in [primary verification](CC-PRIMARY-VERIFICATION.md); it records what was read completely versus targeted. Correct inherited Actor/context policy and incorporate approved Rooms behavior/config/process, while preserving explicit OPEN semantics and delegated-vs-direct decision provenance. Configuration and SO/Rooms decisions are not implemented merely because approved. New Pi transaction/recovery/driver/security/evaluation choices still need their scoped review/gates. Neither consultation nor PM response authorizes Pi design approval, D0 acceptance, production implementation, provider/benchmark execution or release. Do not alter pending CC SO work.
