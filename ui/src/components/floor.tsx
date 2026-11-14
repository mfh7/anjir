// The Projects strip and the Floor rooms (spec R10, R11, R12, R13, R15; AC11, AC12, AC13; R3.1 Task 12
// fix 3, diff rows D2, D4 and D9; fix 4, diff row D3).
//
// Both regions are drawn from the pure view models in `../readability.ts` and `../strip-view.ts`, so the
// label map, the room existence rule, the counters, the actor states, the strip's one-row fit and its
// aggregate cell are node-tested data (spec m10, plan finding 6) and these components only render them.
// The rules the markup itself owns:
//  - the strip lives inside the Projects `nav`, which is the region's focus target, and every cell and
//    the aggregate are `button`s (R15: `scripts/ui_checks.py` bans `href`, and a jump is never a link);
//  - the strip is one row of seam-cut cells with no border and no radius (docs/design/r3-1-final.html
//    lines 456-486), the waiting cell tinted `cell--wait`, and the last cell the aggregate for the
//    projects the row has no space for;
//  - a room is a native `details` with its summary as the focus target, open by default, and its body is
//    the desks (R12, DESIGN.md Components "Rooms | Collapsible (native `details` acceptable)").
import type { ReactNode } from "react";
import {
  FLOOR_AGGREGATE_ID, floorAggregateLabel, floorRooms, seenText, type Floor, type FloorAggregate,
  type LatestRun, type ProjectCell, type Room as RoomModel,
} from "../readability.ts";
import { floorAutoCopy, floorHiddenCopy, type RegionKind } from "../region-state.ts";
import type { StripAggregate, StripLayout } from "../strip-view.ts";
import { LabelText } from "./label.tsx";

// The strip shows the rows of a full or cached read, and no cell at all while the strip's own source is
// loading, empty or failed: the Region wrapper already says what belongs there (R9). The nav itself is
// always rendered, because it is the region's focus target in every state (Task 7, plan finding 10).
function cellsVisible(kind: RegionKind): boolean {
  return kind === "full" || kind === "cached";
}

function figure(value: number | null): string {
  // R9: an unavailable figure is "…", never a made-up zero.
  return value === null ? "…" : String(value);
}

// The cell's latest-run line (R10, R13): "no run in the latest 200" for a project that read does not
// cover, never "no runs ever"; a refused run keeps its real id and its reason from verdict_line or
// override_reason alone.
function Latest(props: { latest: LatestRun; latestAt?: number | null }) {
  const l = props.latest;
  switch (l.kind) {
    case "not-read":
      return <span className="latest">Latest run: not read</span>;
    case "absent":
      return <span className="latest">No run in the latest 200</span>;
    case "running":
      return (
        <span className="latest">
          {"Running run "}<span className="mono run-id">{l.runId}</span>{` (${l.phase})`}
        </span>
      );
    case "refused":
      return (
        <span className="latest">
          <span className="chip chip--bad">refused</span>{" run "}
          <span className="mono run-id">{l.runId}</span>{` (${l.phase})`}
          {l.reason === "" ? null : <span className="reason">{` ${l.reason}`}</span>}
        </span>
      );
    case "result":
      return (
        <span className="latest">
          {"Last run "}<span className="mono run-id">{l.runId}</span>{` (${l.phase}): `}
          <span className="res">{l.text}</span>
        </span>
      );
  }
}

// The four independent figures, as the mockup's 2x2 `dl` (lines 461-466): the figure is the mono value,
// the word its muted label, and an unread source is "…" rather than a zero (R9).
function Figures(props: { live: number | null; seated: number | null; blocks: number | null; pending: number | null }) {
  const rows: Array<[string, number | null]> = [
    ["live", props.live], ["seated", props.seated], ["blocks", props.blocks], ["pending", props.pending],
  ];
  return (
    <dl className="figures">
      {rows.map(([word, value]) => (
        <div key={word}>
          <dt>{word}</dt>
          <dd className="num mono">{figure(value)}</dd>
        </div>
      ))}
    </dl>
  );
}

function CellBody(props: { name: string; hash?: string; names?: string; figures: ReactNode; latest: ReactNode }) {
  return (
    <>
      <span className="cell-head">
        <span className="name"><LabelText text={props.name} /></span>
        {props.hash === undefined ? null : <><br /><span className="hash mono">{props.hash}</span></>}
        {props.names === undefined ? null : (
          <>
            <br />
            {/* R3.1 Task 12 fix 8: the names line breaks between names and after a ".", "-", "_" or
                "/", never inside a word piece; `LabelText` draws the `<wbr>` break opportunities and
                adds no character to the label's text. */}
            <span className="names"><LabelText text={props.names} /></span>
          </>
        )}
      </span>
      {props.figures}
      {props.latest}
    </>
  );
}

export type ProjectStripProps = {
  id: string;
  kind: RegionKind;
  // R3.1 Task 12 fix 3 (D2): the fitted row: the ordered cells that fit the strip's own width, then the
  // aggregate for the rest (`../strip-view.ts`, node-tested).
  layout: StripLayout;
  // R15: a cell opens its room, or moves focus to the Floor head when the Floor cannot show it.
  onOpen: (projectId: string) => void;
  // D3: the aggregate opens and focuses the Floor's aggregate room, or the Floor head when the Floor is
  // not showing its rooms.
  onOpenAggregate: () => void;
  // D2: the strip's own element (its width decides the fit) and a probe sized in rem, so a text-size
  // change re-measures even though the strip's own width has not moved. They are callback refs, so the
  // page measures the element when it arrives (the Projects region loads after the first render) and again
  // whenever it is replaced (R3.1 Task 12 fix 4).
  stripRef?: (el: HTMLUListElement | null) => void;
  probeRef?: (el: HTMLDivElement | null) => void;
};

export function ProjectStrip(props: ProjectStripProps) {
  const show = cellsVisible(props.kind);
  const { visible, aggregate } = props.layout;
  return (
    <nav id={props.id} className="projects-nav" tabIndex={-1} aria-label="Projects">
      {show ? (
        // The row is drawn even while it holds no cell, so its own element exists to be measured: an
        // unmeasured strip draws nothing rather than every cell (R3.1 Task 12 fix 4).
        <ul className="strip" ref={props.stripRef}>
          {visible.map((c) => (
            // D2: the pending-verdict (or open-block) cell takes the mockup's `cell--wait` tint.
            <li key={c.projectId}>
              <button
                type="button"
                className={`cell${(c.pending ?? 0) > 0 || (c.blocks ?? 0) > 0 ? " cell--wait" : ""}`}
                onClick={() => props.onOpen(c.projectId)}
              >
                <CellBody
                  name={c.label}
                  hash={c.key}
                  figures={<Figures live={c.live} seated={c.seated} blocks={c.blocks} pending={c.pending} />}
                  latest={
                    <>
                      <Latest latest={c.latest} />
                      {c.seatedNotLive === null || c.seatedNotLive === 0 ? null : (
                        <span className="note">{`${c.seatedNotLive} of those seats are not live sessions`}</span>
                      )}
                    </>
                  }
                />
              </button>
            </li>
          ))}
          {aggregate === null ? null : (
            <li>
              <button type="button" className="cell cell--more" onClick={() => props.onOpenAggregate()}>
                <CellBody
                  name={aggregate.label}
                  names={aggregate.names}
                  figures={
                    <Figures
                      live={aggregate.live}
                      seated={aggregate.seated}
                      blocks={aggregate.blocks}
                      pending={aggregate.pending}
                    />
                  }
                  latest={<AggregateLatest aggregate={aggregate} />}
                />
              </button>
            </li>
          )}
        </ul>
      ) : null}
      <div className="rem-probe" ref={props.probeRef} aria-hidden="true" />
    </nav>
  );
}

// The aggregate cell's last line: the newest run among the hidden projects, or a plain word when that
// read covered none of them. It never names a project the page cannot name.
function AggregateLatest(props: { aggregate: StripAggregate }) {
  const a = props.aggregate;
  if (a.latest.kind === "not-read") return <span className="latest">Latest runs: not read</span>;
  if (a.latestAt === null) return <span className="latest">No run in the latest 200</span>;
  return <Latest latest={a.latest} />;
}

// A name with its kind word, wrapped as one unit so a line never ends on the word alone (DESIGN.md
// Names). The word is muted; the name takes its own look (mono for what the ledger measured).
function Named(props: { label: string; children: ReactNode; look?: string }) {
  return (
    <span className="named">
      <span className="lbl">{props.label}</span>{" "}
      <span className={props.look}>{props.children}</span>
    </span>
  );
}

// One desk (R13, DESIGN.md "Desks | none (styled article)"): Seat (or "none"), Session, Model, Seen, plus
// an actor line only when the session records one. The actor line distinguishes a configured name with
// its id, a bare unconfigured id, and the literal "no actor recorded"; nothing is guessed from the seat.
function Desk(props: { desk: Floor["rooms"][number]["desks"][number]; now: number }) {
  const d = props.desk;
  return (
    <article className={`desk${d.seat === null ? "" : " desk--seated"}`}>
      <p><Named label="Seat">{d.seat === null ? <span className="ink-2">none</span> : d.seat}</Named></p>
      <p><Named label="Session" look="mono sid">{d.session}</Named></p>
      <p>
        <Named label="Model" look="mono">
          {d.model === null ? <span className="ink-2">unknown</span> : d.model}
        </Named>
      </p>
      {d.actor.kind === "named" ? (
        <p>
          <Named label="Actor">{d.actor.name}</Named>{" "}
          <span className="actor-id mono">{`actor id ${d.actor.id}`}</span>
        </p>
      ) : d.actor.kind === "id" ? (
        <p><Named label="Actor" look="mono">{d.actor.id}</Named></p>
      ) : d.actor.kind === "none-recorded" ? (
        <p className="note">no actor recorded</p>
      ) : null}
      <p className="note">{seenText(props.now, d.seenAt)}</p>
    </article>
  );
}

function Room(props: { room: RoomModel; now: number }) {
  const r = props.room;
  // R12: default open. `open` is a constant prop, so React never re-opens a room the operator closed.
  return (
    <details className={`room${r.desks.length >= 3 ? " room--wide" : ""}`} id={r.roomId} open>
      <summary>
        <span className="caret" aria-hidden="true" />
        <span className="rname"><LabelText text={r.label} /></span>
        <span className="hash mono">{r.key}</span>
        <span className={`chip${r.live > 0 ? " chip--ok" : ""}`}>{`${r.live} live`}</span>
        {r.hidden === 0 ? null : <span className="hidden-note">{`${r.hidden} dead hidden`}</span>}
        {r.seatedNotLive === 0 ? null : (
          <span className="note">{`${r.seatedNotLive} seat${r.seatedNotLive === 1 ? "" : "s"} not live`}</span>
        )}
      </summary>
      <div className="body-in">
        {/* R3.1 Task 12 fix 4 (D3): a project that waits on a person keeps its room even with no live
            session, and says where its request waits (docs/design/r3-1-final.html line 533). Fix 9 m2:
            the note belongs only to a room with no desk at all; a room whose returned desks are all dead
            draws those desks and does not claim nobody is at one. */}
        {r.pending > 0 && r.live === 0 && r.desks.length === 0 ? (
          <p className="note">Nobody at a desk. Its verdict request is the one in Needs you.</p>
        ) : null}
        {r.desks.length === 0 ? (
          // An all-hidden room keeps its label and its count, and says why it has no desk (R10/R11).
          r.pending > 0 ? null : <p className="note">Nobody at a desk. Every session here is hidden by the age filter.</p>
        ) : (
          <div className="desks">
            {r.desks.map((d) => <Desk key={d.session} desk={d} now={props.now} />)}
          </div>
        )}
      </div>
    </details>
  );
}

function roomKey(r: RoomModel): string {
  // fix 1 m5: the key namespaces the two id spaces, so the null room and an explicit project id
  // `(none)` can never be the same key
  return r.projectId === null ? "null:" : "id:" + r.projectId;
}

// R3.1 Task 12 fix 4 (D3): the collapsed aggregate room (docs/design/r3-1-final.html lines 536-540). It is
// closed by default and holds the other projects' rooms; its live count is the real sum of those rooms.
function AggregateRoom(props: { aggregate: FloorAggregate; now: number }) {
  const a = props.aggregate;
  return (
    <details className="room room--more" id={FLOOR_AGGREGATE_ID}>
      <summary>
        <span className="caret" aria-hidden="true" />
        <span className="rname">{floorAggregateLabel(a.count)}</span>
        <span className={`chip${a.live > 0 ? " chip--ok" : ""}`}>{`${a.live} live`}</span>
      </summary>
      <div className="body-in">
        <div className="rooms rooms--nested">
          {a.rooms.map((r) => <Room key={roomKey(r)} room={r} now={props.now} />)}
        </div>
      </div>
    </details>
  );
}

// The desks' actor states are already resolved by `buildFloor`, which takes the configured actor list (or
// null when the competence read failed) so a desk shows the bare actor id rather than a guessed name (R13).
export type FloorRoomsProps = {
  floor: Floor;
  kind: RegionKind;
};

export function FloorRooms(props: FloorRoomsProps) {
  const show = cellsVisible(props.kind);
  // Fix 9 B1: the two footer lines are the Floor's own hidden figures (R11), so they render for every
  // read that has data — full, cached and the successful empty one — even when there is no room to draw.
  // They never render for a failure or no-token state with no read to report (the Region wrapper already
  // says what belongs there), and the copy's "…" would be a figure the page never read. R3.1 Task 12
  // fix 10 (B3): a loading Floor that already has its status read (the inbox blocker holds the empty
  // claim back) keeps the footer too; `floor.now` is null only when there is no status read at all.
  const hasRead = props.floor.now !== null;
  if (!show && props.kind !== "empty" && !(props.kind === "loading" && hasRead)) return null;
  const now = props.floor.now ?? 0;
  // D3: the mockup's selection: live rooms and a pending-verdict room first, then one collapsed aggregate
  // room holding the others. The rooms grid is gated on having a room; the footer is not.
  const selection = floorRooms(props.floor);
  return (
    <div className="floor">
      {!show || props.floor.rooms.length === 0 ? null : (
        <div className="rooms">
          {selection.shown.map((r) => <Room key={roomKey(r)} room={r} now={now} />)}
          {selection.aggregate === null ? null : <AggregateRoom aggregate={selection.aggregate} now={now} />}
        </div>
      )}
      <div className="floor-foot">
        <p>{floorHiddenCopy(props.kind, props.floor.totalHidden)}</p>
        <p>{floorAutoCopy(props.kind, props.floor.hiddenAuto)}</p>
      </div>
    </div>
  );
}
