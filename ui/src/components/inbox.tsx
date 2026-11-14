// Needs you and Unanswered (spec R9, R10, R11, R12, R13, R15; AC10-AC13; R3.1 Task 12 fix 3, diff rows
// D5 and D6).
//
// Both regions read the one inbox source and the one project-label map from `../inbox-view.ts`, which is
// node-tested (spec m10, plan finding 6), so these components only render the derived data:
//  - Needs you is the mockup's block (docs/design/r3-1-final.html lines 414-426): the head row's pending
//    chip, "Waiting for your verdict" above the large figure, the asked line, the open-blocks note with
//    the read-only sentence, and the "Show <project> on the floor" button. Every returned pending verdict
//    and every returned open block is listed under it. A block shows its sender only: the server sends no
//    requester kind, and an untyped "requester" would read as a seat (R3, R13). A verdict queue the ledger
//    could not read says so instead of claiming an empty one (Task 9 review 1 B1).
//  - Unanswered lists every returned message in the mockup's row form (lines 434-452): "Seat A to seat B",
//    a muted "project, age, state" line, the one-line body disclosure, and a `stale` chip where the
//    ledger's own reply state says so. Its age toggle lives in the top panel (App.tsx) now, so a
//    hidden-only Unanswered keeps the count and a usable toggle while its body is empty.
// Every name carries the word the server labelled it with, every age comes from the payload's own `now`,
// and every body is the shared escaped one-line disclosure (`expandable-text.tsx`): no HTML parsing, no
// guessed kind, no invented age or row.
import type { InboxOutput } from "../api-types.ts";
import type { PanelState } from "../api.ts";
import type { RegionKind } from "../region-state.ts";
import type { Floor, StatusData } from "../readability.ts";
import { floorJump } from "../readability.ts";
import { expandableIds } from "../expandable.ts";
import type { MessageRow, Party, UnansweredFigures, VerdictRow, WaitingFigure } from "../inbox-view.ts";
import { messageGroups, oldestPending, openBlocksCopy, unansweredMeta, verdictRows } from "../inbox-view.ts";
import { ExpandableText } from "./expandable-text.tsx";
import { LabelText } from "./label.tsx";

// Only a full or cached read draws rows: the Region wrapper already says what belongs here while the
// source is loading, empty, failed or halted (R9).
function rows(kind: RegionKind): boolean {
  return kind === "full" || kind === "cached";
}

// A figure is drawn for a successful read: a current full or cached one, and the successful empty one,
// which is exactly the state a hidden-only region is in. A loading, failed or halted region has no figure
// and says "…" instead, never a zero (R9).
function figures(kind: RegionKind): boolean {
  return rows(kind) || kind === "empty";
}

// One look per kind (DESIGN.md Names): a session id is mono in `--info` because the ledger measured it,
// a seat name is Sans in ink. The word tells them apart, never the colour alone; a party the server could
// not classify renders its name with no word at all.
function PartyName(props: { party: Party }) {
  const p = props.party;
  const name = <span className={p.kind === "session" ? "mono sid" : "nm"}>{p.name}</span>;
  if (p.word === null) return <span className="named">{name}</span>;
  return (
    <span className="named">
      <span className="lbl">{p.word}</span> {name}
    </span>
  );
}

// The reading: the wait on your verdict at display size, amber only while something waits (DESIGN.md
// Signature and Colour use). An unread figure is "…" and never amber. R3.1 Task 12 fix 3 (D5): the visible
// "Waiting for your verdict" line above it is its label, read in order, so the figure needs no visually
// hidden duplicate (and no `aria-label` on a role-less span, which ARIA 1.2 forbids naming).
function Reading(props: { figure: WaitingFigure }) {
  const f = props.figure;
  return (
    <p className="reading-line" data-waiting={f.waiting ? "true" : "false"} data-known={f.known ? "true" : "false"}>
      <span className="reading mono">{f.value}</span>
      {f.unit === "" ? null : <span className="unit">{` ${f.unit}`}</span>}
    </p>
  );
}

function Verdict(props: { row: VerdictRow; ids: ReturnType<typeof expandableIds> }) {
  const r = props.row;
  return (
    <li>
      <p className="who">
        <PartyName party={r.sender} />
        {r.recipient === null ? null : (
          <>
            {" asked "}
            <PartyName party={r.recipient} />
          </>
        )}
        <span className="when">{" in "}<LabelText text={r.project} />{"."}</span>
      </p>
      <p className="when">{r.age}</p>
      {r.body === null ? null : <ExpandableText ids={props.ids} text={r.body} />}
    </li>
  );
}

export type NeedsYouPanelProps = {
  state: PanelState<InboxOutput>;
  status: StatusData | null;
  kind: RegionKind;
  // The wait figure, derived in `App` from the region's own state so the reading and the region can
  // never disagree about whether the read is current (R9, R11).
  figure: WaitingFigure;
  // R3.1 Task 12 fix 3 (D5): the open-blocks note, derived the same way.
  blocks: string;
  // The Floor's rooms and whether it is showing them, so the jump control is disabled with its reason
  // when the project has no room the page can show (`floorJump`, `../readability.ts`).
  floor: Floor;
  floorCurrent: boolean;
  onOpen: (projectId: string) => void;
};

// Task 9 review 1 B1: a verdict queue the ledger could not read (an unmigrated ledger) returns
// `not_migrated: true` and no pending row it could read. The panel then says so in the region's body
// instead of the wrapper's "Nothing waits on your verdict.", because the page never read the queue. The
// region is `full` for such a read (`region-state.ts`), so this line is the reason the body is not the
// empty copy; any block the partial read did return is still listed below it.
export const NOT_MIGRATED_COPY = "Verdicts: not read (ledger not migrated)";

// R11/DESIGN.md Signature: the reading is the rail's signature element, so it is drawn for every
// successful read, the empty one included ("0 waiting", neutral, which is what the empty copy and the
// reading say together). The two lists are drawn only from a successful read's returned rows.
//
// D5: the mockup's block is the chip (in the head row, App.tsx), "Waiting for your verdict" above the
// figure, the asked line of the oldest returned pending verdict, the open-blocks note, and the
// "Show <project> on the floor" button. The remaining pending verdicts and every returned block stay
// listed under it, so the large reading never hides a returned row (R11).
export function NeedsYouPanel(props: NeedsYouPanelProps) {
  if (!figures(props.kind)) return null;
  const r = verdictRows(props.state.data, props.status);
  const notMigrated = props.state.data?.open_verdicts.not_migrated === true;
  // Fix 9 m7: the asked line names the oldest pending request by `updated_at`, the same request the
  // reading dates; the others follow in their returned order.
  const first = oldestPending(r.pending);
  const rest = first === null ? r.pending : r.pending.filter((row) => row !== first);
  const jump = floorJump(props.floorCurrent, props.floor.rooms, first === null ? null : first.projectId);
  return (
    <div className="needs">
      {/* D5: "Waiting for your verdict" above the large figure (mockup line 420). */}
      <p className="lede">Waiting for your verdict</p>
      <Reading figure={props.figure} />
      {first === null ? null : (
        <p className="asked">
          <PartyName party={first.sender} />
          {first.recipient === null ? null : (
            <>
              {" asked "}
              <PartyName party={first.recipient} />
            </>
          )}
          {` in `}<LabelText text={first.project} />{"."}
        </p>
      )}
      <p className="blocks">{props.blocks}</p>
      {first === null ? null : (
        <>
          <button
            type="button"
            className="btn go"
            disabled={!jump.enabled}
            title={jump.reason ?? undefined}
            onClick={() => props.onOpen(first.projectId ?? "")}
          >
            {"Show "}<LabelText text={first.project} />{" on the floor"}
          </button>
          {jump.reason === null ? null : <p className="go-reason">{jump.reason}</p>}
        </>
      )}
      {notMigrated ? <p className="annotation">{NOT_MIGRATED_COPY}</p> : null}
      {rows(props.kind) && rest.length > 0 ? (
        <>
          <h3>Waiting for your verdict</h3>
          <ul className="verdicts">
            {rest.map((row, i) => (
              <Verdict key={row.msgId} row={row} ids={expandableIds("needs-pending", i)} />
            ))}
          </ul>
        </>
      ) : null}
      {rows(props.kind) && r.blocks.length > 0 ? (
        <>
          <h3>Open blocks</h3>
          <ul className="verdicts">
            {r.blocks.map((row, i) => (
              <Verdict key={row.msgId} row={row} ids={expandableIds("needs-block", i)} />
            ))}
          </ul>
        </>
      ) : null}
    </div>
  );
}

function Message(props: { row: MessageRow; ids: ReturnType<typeof expandableIds> }) {
  const r = props.row;
  return (
    <li>
      <p className="who">
        <PartyName party={r.sender} />
        {" to "}
        <PartyName party={r.recipient} />
        {/* D6: a `stale` chip where the ledger's own reply state says so (mockup line 441). */}
        {r.stale ? <span className="chip chip--wait">stale</span> : null}
      </p>
      <p className="when"><LabelText text={r.project} />{`, ${r.age}, ${r.state}`}</p>
      <ExpandableText ids={props.ids} text={r.body} />
    </li>
  );
}

export type UnansweredPanelProps = {
  state: PanelState<InboxOutput>;
  status: StatusData | null;
  kind: RegionKind;
  figures: UnansweredFigures;
  // The unanswered age filter (R8): show-all asks the server for the older rows, so the meta line can say
  // what a remaining overflow actually is.
  showAll: boolean;
};

// R11: the rows stay readable whatever the age filter says about the older population, and the two
// figures beside them are never added. A hidden-only region is the Region wrapper's `empty` copy plus
// these figures: the rows are genuinely gone from this read, so no fixture row is drawn and the region's
// own empty sentence is the only one printed (the wrapper already says it, R9).
export function UnansweredPanel(props: UnansweredPanelProps) {
  if (!figures(props.kind)) return null;
  const list = rows(props.kind)
    ? messageGroups(props.state.data, props.status)
    : { recent: [], older: [] };
  return (
    <div className="unanswered">
      <p className="meta unanswered-meta" data-show-all={props.showAll ? "true" : "false"}>
        {unansweredMeta(props.figures, props.showAll)}
      </p>
      {list.recent.length === 0 ? null : (
        <ol className="trail">
          {list.recent.map((row, i) => <Message key={row.msgId} row={row} ids={expandableIds("inbox-msg", i)} />)}
        </ol>
      )}
      {list.older.length === 0 ? null : (
        <ol className="trail old-messages" id="old-messages">
          {list.older.map((row, i) => (
            <Message
              key={row.msgId}
              row={row}
              ids={expandableIds("inbox-msg", list.recent.length + i)}
            />
          ))}
        </ol>
      )}
    </div>
  );
}
