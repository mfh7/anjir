# Seat vs occupancy: where "seat = named session" came from (pm findings, 2026-09-27)

Status: findings for discussion. No decisions on schema, CLI, cardinality or migration.

## The user's domain statement (2026-09-27)
Actor ≠ Seat ≠ Room ≠ Runtime ≠ Model. A seat is a stable logical responsibility with a behavioral contract (profile/brief, responsibility, authority boundary, inputs, outputs, independence constraints, addressability, routing authority, model policy). Occupancies or runs bind a model and a runtime to a seat. Headless does not mean seatless. Having a seat does not mean having routing authority.

## Origin of the requirement
- **User, 2026-09-24 17:52** (agent-orchestrator session): nicknames and positions per session (Arya / Full Stack Developer, Luna Maya / QA Engineer, Fabian / Senior BA, Om Pusing / Project Manager), each with a profile ("you are ...") "so it can do its job correctly, and the orchestrator knows whom to hand work to". The intent is a role with a stable profile that anyone filling it follows, plus routing by role. The wording ("masing2 sesi") attached it to the sessions of the day.
- **User, 2026-09-25 00:21:** names and positions are user-configurable team data (a public ANJIR lets people define their own team, members and positions).
- **Foundation spec AD5:** harness ≠ executor. Headless executors (`codex exec`, `claude -p`, the Atria runner) exist but are invisible to anjir until a later `runs` table and `anjir run` wrapper. They were never given seats.
- **Rooms spec §2** (final rev 4.1) already separates Actor, Role, Room and Runtime. It also names today's fusion as a defect (§7: "Actor is fused with runtime: a seat is whichever session currently holds that name"). Its Role row ("responsibility, authority, capability, working profile") is the user's Seat. It puts the model inside Runtime.

## Where it narrowed to seat = named session
- **C1 roster spec §3-4:** "A seat is a role. The seat key is an anjir session name, so a seat is held by whichever session currently holds that name." Binding means taking the name (`register --name`, `name`). The profile is delivered only when a live session binds. Taking a seat is a rename that carries the session's history. `whoami`, `status` and `standup` render seats as session lines.
- **C3 handover:** a seat has exactly one owner. Handover renames the receiver's session to the seat name. Accept needs a registered session, which is why a Codex receiver fails in its first turn.
- **C4 wrap:** the handoff key `seat:NAME` comes from the caller's session name.
- **Messaging and verdicts:** envelope `from=`, verdict tracking and blocks are keyed by the sender's session name, which is also the seat name. Provenance therefore cannot separate who acted from in which capacity and on which runtime and model.
- **Rooms plan rev 2.4:** P1 says every participation rides the actor's seat runtime. P2 says "an actor's referent is its roster seat key", which merges actor and seat.

## Consistency with the domain statement
- **Consistent with:** the 2026-09-24 intent, Rooms §2's separation of Actor, Role, Room and Runtime, and AD5.
- **Not yet reconciled:**
  - The Rooms term "Role" needs to become "Seat" (a naming alignment).
  - Model is a separate layer from Runtime.
  - Rooms defines an actor as carrying its role, while the statement lets an actor act in the capacity of a seat. This needs one sentence on whether an actor can hold several seats.
  - Whether a persona (Luna Maya) belongs to the actor or to the seat is open.

## Minimum change (domain level)
1. A seat is a definition that exists whether vacant or occupied, and is independent of session names. Its contract fields are the ones listed in the statement; routing authority is one of them.
2. An occupancy binds one runtime (a live session or a headless run) and one model to one seat for a span of work. The profile is delivered at the start of every occupancy, live or headless. Whether several occupancies may run in parallel is a property of the seat, left open for now.
3. Provenance of messages, verdicts, handoffs and artifacts records the seat and the occupancy (runtime and model), not only a session name.
4. Handover transfers an exclusive seat's occupancy and its open obligations. It is no longer defined as a rename.
5. Actor stays a separate referent. The Rooms P2 rule "actor referent = seat key" is revisited against this boundary before Rooms plan rev 3.

## Is it a prerequisite for the pm handover?
No.
- `pm` is a persistent, exclusive seat with one live occupant, and C1/C3 already serve that case. The continuity test passed.
- Per-run seats (spec-author, plan-author, plan-review, code-review, developer, helper) run today from their roster profiles (see the correction below), attached by the pm to each headless run, with provenance in the report file name and run log.
- The domain change belongs in its own slice after F3. F3 only extracts roster and envelope without behavior change, so it must not absorb this. The slice has to land before Rooms plan rev 3, because Rooms P1/P2 depend on the answer.

## Recovered requirement / domain correction (user, 2026-09-27 20:18) — BINDING
- **Actor = who.** A stable referent carrying identity, persona and persistent actor context. **Personas belong to the Actor, not to the Seat:** Luna Maya stays Luna Maya when her seat changes, and the QA seat stays QA when its occupant or model changes.
- **Seat = in what capacity.** It carries responsibility, authority boundaries, behavioral contract, inputs and outputs, independence constraints, the routing attribute and the model policy.
- **Occupancy = this appearance is acting in that capacity, through this runtime and model, for this work.** Direction: Actor → Occupancy → Seat. The occupancy records the runtime, the model and the work/time scope.
- **One actor may hold more than one seat.** Actor↔Seat 1:1 is not an invariant. Whether a combination is valid depends on the authority and independence constraints of that work. The author of an artifact does not automatically qualify for an independent-review seat on the same artifact or revision.
- **Headless or per-run work does not create a persistent Actor** just to fill a seat. The occupancy and its provenance still record the real source.
- **Sequencing:** not a prerequisite for the pm handover. Until the slice exists, headless seats are listed in `~/.anjir/roster.toml` with their profiles (user decision 2026-09-27 20:31: one source of briefs; `vacant` is C1 compatibility noise). The pm attaches the seat's profile to every headless run, with provenance in the report file name and the run log. No duplicate briefs in `docs/roles/`. The real change is its own slice **after F3 and before Rooms plan rev 3**.
- **Not decided yet (decided when that slice is planned):** the cardinality of parallel occupancies, the schema, the CLI, and migration.
