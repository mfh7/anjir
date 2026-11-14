// Competence: the ledger's status per actor and stack, and no score (spec R4, R12, R13, R14; AC14).
//
// The panel is drawn from the pure derivation in `../competence-view.ts`, which is node-tested (spec m10,
// plan finding 6), so this component only renders what it is handed:
//  - R3.1 Task 12 fix 4 (D8): the mockup's table (docs/design/r3-1-final.html lines 581-620): one row per
//    actor (model) with the actor id under the name, one column per stack, one status per actor and stack,
//    and the notes under the table. There is no weighting segment and no score: the ledger holds neither, so
//    a cell prints the real status the derivation gives it (for example "proven high", or "no evidence");
//  - a cell reads `proven` as the one green chip and every other status as neutral ink, and "no evidence" as
//    its own muted look, so an absence never reads as a status the ledger gave;
//  - a closed ledger-row disclosure for the actors the table shows, the installed
//    `@radix-ui/react-collapsible` (spec m4, R14 "closed ledger-row disclosure"). It holds the actor id,
//    the stack, the task tier and the declared tier, with the status in its caption. It is not the
//    one-line body disclosure: `ExpandableText` stays Task 9's, and this is the only new disclosure;
//  - the table restacks into labelled two-column records under its own 40rem container (R12), so enlarged
//    text and a narrow panel hide no field.
// Nothing here parses HTML: every id, name, word and figure is a React text node, which React escapes.
import * as Collapsible from "@radix-ui/react-collapsible";
import type { CompetenceOutput } from "../api-types.ts";
import type { PanelState } from "../api.ts";
import type { RegionKind } from "../region-state.ts";
import {
  buildCompetence, type CompetenceView, type MatrixActor, type StatusCell,
} from "../competence-view.ts";

// Only a full or cached read draws the panel: the Region wrapper already says what belongs there while the
// source is loading, empty, failed or halted (R9). An empty read has no column, so nothing is drawn.
function rows(kind: RegionKind): boolean {
  return kind === "full" || kind === "cached";
}

// R14/DESIGN.md Colour use: `proven` is the green chip; `unproven`, `probation`, `retired` and "stale
// evidence" are neutral words in ink, so competence never takes a colour of its own; an absent row is its
// own look, so "no evidence" never reads as a status the ledger gave.
function Cell(props: { cell: StatusCell }) {
  if (props.cell.tone === "proven") return <span className="chip chip--ok">{props.cell.text}</span>;
  if (props.cell.tone === "absent") return <span className="cell-absent">{props.cell.text}</span>;
  return <span className="cell-neutral">{props.cell.text}</span>;
}

// R14/B1: the disclosure's caption names the status in a chip, as the mockup draws it: the one green chip
// for `proven`, a neutral chip for every other status word.
function StatusChip(props: { status: StatusCell }) {
  return (
    <span className={props.status.tone === "proven" ? "chip chip--ok" : "chip"}>{props.status.text}</span>
  );
}

// The row head (DESIGN.md Names): the configured name in the Sans 500 actor look with the model beside it
// and its small actor id beneath it, or the id alone for an actor the configuration does not hold. The id
// line is the one shared `.actor-id mono` a desk and a run draw (Task 11 review 1 B1), and it is printed
// once: an actor the configuration does not hold already shows its id in the name position, exactly as the
// runs panel does (review 1 m1).
function ActorHead(props: { actor: MatrixActor }) {
  const a = props.actor;
  return (
    <th scope="row" className="actor-head">
      <span className="who">
        {a.name === null ? <span className="nm mono">{a.id}</span> : <span className="nm">{a.name}</span>}{" "}
        <span className="mono">({a.model === null ? "no model" : a.model})</span>
      </span>
      {a.name === null ? null : <span className="actor-id mono">{`actor id ${a.id}`}</span>}
    </th>
  );
}

// R14: the disclosure's table, from the derivation's ledger view. The tier cells print the ledger's own
// value as the mockup's rows do (`mid`, `high`, `low`; `no tier` when null), never the matrix's word. The
// actor id cell takes the mockup's `.nm` look (docs/design/r3-1-final.html:615-624): here the id is the
// row's name, so it reads Sans 500 rather than the mono an id carries elsewhere (Task 13 fix 11, G5).
// Exported so a node test can render the body: Radix unmounts a closed disclosure's content, so the
// panel's own static markup never holds these rows.
export function LedgerTable(props: { ledger: CompetenceView["ledger"] }) {
  const ledger = props.ledger;
  return (
    <table className="ledger-table">
      <caption>
        {ledger.caption.rows === 0 ? "Status: no rows" : ledger.caption.all ? (
          <>
            {`Status: all ${ledger.caption.rows} ${ledger.caption.rows === 1 ? "row" : "rows"} `}
            <StatusChip status={ledger.caption.counts[0].status} />
          </>
        ) : (
          <>
            {"Status: "}
            {ledger.caption.counts.map((c, i) => (
              <span key={c.status.text}>
                {i > 0 ? ", " : ""}{c.count} <StatusChip status={c.status} />
              </span>
            ))}
          </>
        )}
        {ledger.sync === null ? null : `. ${ledger.sync}`}
      </caption>
      <thead>
        <tr>
          <th scope="col">Actor id</th>
          <th scope="col">Stack</th>
          <th scope="col">Task tier</th>
          <th scope="col">Declared tier</th>
        </tr>
      </thead>
      <tbody>
        {ledger.rows.map((row, i) => (
          // the key is the row's position: a ledger id is opaque and no DOM id is built from it
          <tr key={i}>
            <td data-label="Actor id" className="nm">{row.actorId}</td>
            <td data-label="Stack">{row.skill}</td>
            <td data-label="Task tier">{row.tier ?? "no tier"}</td>
            <td data-label="Declared tier">{row.declared ?? "no tier"}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export type CompetencePanelProps = {
  state: PanelState<CompetenceOutput>;
  kind: RegionKind;
};

export function CompetencePanel(props: CompetencePanelProps) {
  if (!rows(props.kind)) return null;
  const view = buildCompetence(props.state.data);
  if (view.columns.length === 0) return null;
  return (
    <div className="competence">
      <table className="competence-table comp-tbl">
        <thead>
          <tr>
            <th scope="col">Actor (model)</th>
            {view.columns.map((column) => (
              <th key={column.key} scope="col" className="r">{column.label}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {view.actors.map((a) => (
            <tr key={a.id}>
              <ActorHead actor={a} />
              {a.cells.map((cell, i) => (
                <td key={view.columns[i].key} data-label={view.columns[i].label} className="r">
                  <Cell cell={cell} />
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
      <div className="comp-notes">
        {view.notes.map((note) => <p key={note}>{note}</p>)}
      </div>
      <Collapsible.Root className="ledger">
        <Collapsible.Trigger className="ledger-trigger">
          <span className="caret" aria-hidden="true" />
          {view.ledger.summary}
        </Collapsible.Trigger>
        <Collapsible.Content className="ledger-body">
          <LedgerTable ledger={view.ledger} />
        </Collapsible.Content>
      </Collapsible.Root>
    </div>
  );
}
