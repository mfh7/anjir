// Recent seat runs (spec R10, R12, R13, R15; AC11, AC13, RF5).
//
// The panel is drawn from the pure derivation in `../runs-view.ts`, which is node-tested (spec m10, plan
// finding 6), so this component only renders the records it is handed:
//  - a table while the panel is wide, and the same cells restacked into labelled two-column records when
//    the panel's own container is under 40rem (R12, DESIGN.md Layout). The restack is a container query,
//    not a media query, so enlarged text restacks it too instead of pushing the table out of the surface;
//  - every cell carries its `data-label`, so the record form hides no field: the identity cell spans both
//    columns and keeps its own Seat/Actor/Model words, and the three metadata fields share one labelled
//    cell so a run's stack, tier and containment stay on the page (R13, RF5);
//  - the run id and the measured time are mono in `--info`, the result is a chip in green, red or ink, and
//    the actor says "no actor recorded" in words rather than a dash (DESIGN.md Names, Colour use); when a
//    verdict fills the chip the exit code it would hide sits under it as a small line (review 1 m2);
//  - a refusal's reason, and an executed run's own verdict line, is the shared one-line disclosure
//    (`ExpandableText`) in the Result cell under the chip, which expands to the fully wrapped escaped text
//    with a working `aria-controls` (R13, Task 9's component, not a second one; review 1 m3, m4).
// Nothing here parses HTML: every id, reason and field is a React text node, which React escapes.
import type { RunsOutput } from "../api-types.ts";
import type { PanelState } from "../api.ts";
import type { ActorLike, StatusData } from "../readability.ts";
import type { RegionKind } from "../region-state.ts";
import { expandableIds } from "../expandable.ts";
import {
  containmentLine, runIdText, runRecords, stackLine, tierLine, type RunRecord,
} from "../runs-view.ts";
import { ExpandableText } from "./expandable-text.tsx";
import { LabelText } from "./label.tsx";

// Only a full or cached read draws rows: the Region wrapper already says what belongs there while the
// source is loading, empty, failed or halted (R9).
function rows(kind: RegionKind): boolean {
  return kind === "full" || kind === "cached";
}

// R13/DESIGN.md Names: the actor after its own `dt` word, with its id beside it when the configuration names
// it, and "no actor recorded" in words when the ledger holds none. Never a dash, never the seat.
function ActorValue(props: { record: RunRecord }) {
  const a = props.record.actor;
  // The name's look is the `nm` class on the four `dd`s (`.runs-table .nm` is Sans 500, `.nm.mono` stays 400,
  // and the small muted `.actor-id` carries the configured id): one rule per kind, as `.named` does for a
  // desk, so a seat, an actor name, an actor id and a model never share a look (DESIGN.md Names).
  if (a.kind === "named") {
    return (
      <dd>
        <span className="nm">{a.name}</span>{" "}
        <span className="actor-id mono">{`actor id ${a.id}`}</span>
      </dd>
    );
  }
  // An unconfigured actor, or a failed competence read: the id alone, in the mono look an id takes.
  if (a.kind === "id") return <dd><span className="nm mono">{a.id}</span></dd>;
  return <dd className="ink-2 no-actor">no actor recorded</dd>;
}

// The identity cell: Seat, Actor and Model as their own labelled rows, so the three names that look
// alike can never be confused (DESIGN.md Names). It spans both columns of a restacked record, and it holds
// the three names and nothing else: a reason belongs to the result it explains, not to the identity.
function Identity(props: { record: RunRecord }) {
  const r = props.record;
  return (
    <td data-label="Seat, actor, model" data-span="full">
      <dl className="kv">
        <div><dt>Seat</dt><dd className="nm">{r.seat}</dd></div>
        <div><dt>Actor</dt><ActorValue record={r} /></div>
        <div><dt>Model</dt><dd className="mono">{r.model}</dd></div>
      </dl>
    </td>
  );
}

function RecordRow(props: { record: RunRecord; ids: ReturnType<typeof expandableIds> }) {
  const r = props.record;
  const id = runIdText(r.id);
  const containment = containmentLine(r.containment);
  // DESIGN.md Colour use names one tinted row: "the refused run row tint". A blocking result keeps its
  // red chip and a plain row keeps its ink, so the tint reads as "this run never started" alone.
  // R3.1 Task 12 fix 4 (D7): the mockup's five columns (docs/design/r3-1-final.html lines 556-576): the
  // project is a muted line under the slice and phase, and the stack, tier and containment are muted lines
  // under the right-aligned time.
  return (
    <tr className={`run run--${r.result.kind}${r.result.kind === "refused" ? " run--refused" : ""}`}>
      <td data-label="Run">
        {id.muted
          ? <span className="ink-2">{id.text}</span>
          : <span className="mono run-id">{id.text}</span>}
      </td>
      <td data-label="Slice, phase">
        {r.slice}
        <span className="sub">{r.phase}</span>
        <span className="sub"><LabelText text={r.project} /></span>
      </td>
      <Identity record={r} />
      <td data-label="Result">
        <span className={`chip chip--${r.result.tone}`}>{r.result.text}</span>
        {/* Review 1 m2: a verdict chip hides the exit code the ledger also recorded, so it stays here. */}
        {r.result.exit === null ? null : <span className="sub">{r.result.exit}</span>}
        {/* Review 1 m3/m4: the run's own verdict line, or a refusal's reason, sits under its chip as one
            muted line, with the full text on the shared disclosure (D7). */}
        {r.result.reason === null ? null : <ExpandableText ids={props.ids} text={r.result.reason} />}
      </td>
      <td data-label="Time" className="r">
        <span className="mono num">{r.time}</span>
        <span className="sub">{stackLine(r.stack)}</span>
        <span className="sub">{tierLine(r.tier)}</span>
        {containment === null ? null : <span className="sub">{containment}</span>}
      </td>
    </tr>
  );
}

export type RunsPanelProps = {
  state: PanelState<RunsOutput>;
  kind: RegionKind;
  // R10: the one project-label map, and R13's configured actor names; a failed status or competence read
  // leaves the display key and the bare actor id in place, never a name the page invented.
  status: StatusData | null;
  actors: ActorLike[] | null;
};

// R12: the panel is its own size container, so the records restack by the width the table actually has.
// The records are the same cells either way: no field is hidden in the narrow form (RF5).
export function RunsPanel(props: RunsPanelProps) {
  if (!rows(props.kind)) return null;
  const records = runRecords(props.state.data, props.status, props.actors);
  return (
    <div className="runs">
      <table className="runs-table">
        <caption>Newest first</caption>
        <thead>
          <tr>
            <th scope="col">Run</th>
            <th scope="col">Slice, phase</th>
            <th scope="col">Seat, actor, model</th>
            <th scope="col">Result</th>
            <th scope="col" className="r">Time</th>
          </tr>
        </thead>
        <tbody>
          {records.map((r, i) => (
            <RecordRow key={r.id} record={r} ids={expandableIds("runs-reason", i)} />
          ))}
        </tbody>
      </table>
    </div>
  );
}
