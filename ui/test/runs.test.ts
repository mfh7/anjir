// R3.1 Task 10 (spec R10, R12, R13, R15; AC11, AC13, RF5): Recent seat runs.
//
// Plan finding 6: the browser rows of Task 10 belong to the pm and the behavior verifier, so every
// property a node test can reach is pinned here as data: the actor identity (configured name with its
// id, the bare id for an unconfigured actor or a failed competence read, "no actor recorded" for a
// null actor, never a name inferred from the seat), the result/refusal precedence, the reason source,
// the retained per-row metadata, the row's own slice, the measured timing, the shared project label,
// and the markup/CSS the narrow labelled records need. Spec m10 puts the derivation in a `.ts` file so
// node can run it; the component markup is pinned as source text (node refuses a `.tsx` import).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import type { RunsOutput } from "../src/api-types.ts";
import {
  buildProjects, type ActorLike, type InboxData, type RunsData, type SessionLike, type StatusData,
} from "../src/readability.ts";
import { expandableIds } from "../src/expandable.ts";
import { RUNS_LIMIT, containmentLine, durationText, resultTone, runIdText, runRecords, runsActor, runsMeta, stackLine, tierLine } from "../src/runs-view.ts";

const NOW = 1_700_000_000;
const SHA = "0123456789abcdef0123456789abcdef01234567"; // lowercase 40-hex

type Row = RunsOutput["runs"][number];

function run(p: Partial<Row> = {}): Row {
  return {
    id: "run-1", slice: "r3-1", phase: "develop", seat: "code-writer", model: "kenari/deepseek-v4-1-flash",
    actor: "code-writer-budget", project_id: SHA, kind: "seat", stack: "typescript", tier: "mid",
    started_at: NOW - 630, ended_at: NOW, exit_code: 0, verdict: "ok", verdict_line: "verdict: ok",
    override_reason: null, containment: "sandbox", ...p,
  };
}

function runsData(rows: Row[]): RunsOutput {
  return { runs: rows };
}

function statusData(p: Partial<StatusData> = {}): StatusData {
  return {
    now: NOW, projects: [{ project_id: SHA, label: "anjir" }], sessions: [], hidden_dead_auto: 0,
    hidden_dead_old: [], ...p,
  };
}

function session(p: Partial<SessionLike> & { name: string }): SessionLike {
  return {
    seat: null, actor: null, actor_id: null, model: "m", alive: "dead", last_seen: null, project_id: null, ...p,
  };
}

function inboxData(items: InboxData["open_verdicts"]["items"] = []): InboxData {
  return { open_verdicts: { items } };
}

function projectRunsData(rows: RunsData["runs"] = []): RunsData {
  return { runs: rows };
}

const ACTORS: ActorLike[] = [
  { id: "code-writer-budget", name: "Code Writer (budget)" },
  { id: "project-manager", name: "project-manager" },
];

// ---- R13: the actor identity ----

test("a run's actor is the configured name with its id, the bare id when unconfigured, and no actor recorded when null", () => {
  // R13: the configured name, with the id Competence prints, so the run's actor can be found there
  assert.deepEqual(runsActor("code-writer-budget", ACTORS),
    { kind: "named", id: "code-writer-budget", name: "Code Writer (budget)" });
  // an actor the configuration does not hold shows its id alone, never a guessed name
  assert.deepEqual(runsActor("unknown-actor", ACTORS), { kind: "id", id: "unknown-actor" });
  // a failed (or unread) competence read names nobody: every actor is its bare id
  assert.deepEqual(runsActor("code-writer-budget", null), { kind: "id", id: "code-writer-budget" });
  // a null actor is said in words, never a dash and never filled from the seat (R13)
  assert.deepEqual(runsActor(null, ACTORS), { kind: "none-recorded" });
  assert.deepEqual(runsActor(null, null), { kind: "none-recorded" });
  assert.deepEqual(runsActor("", ACTORS), { kind: "none-recorded" });

  // the row derivation applies exactly that rule, and a null actor stays null even when the seat is a
  // known seat name: the seat never stands in for the actor (mutant: infer the actor from the seat)
  const seatOnly = runRecords(runsData([run({ actor: null, seat: "code-writer" })]), statusData(), ACTORS)[0];
  assert.deepEqual(seatOnly.actor, { kind: "none-recorded" });
  assert.equal(seatOnly.seat, "code-writer");
  // not even a seat the configuration would name as an actor id: the two id spaces are kept apart here
  const seatIsActorId = runRecords(runsData([run({ actor: null, seat: "code-writer-budget" })]), statusData(), ACTORS)[0];
  assert.deepEqual(seatIsActorId.actor, { kind: "none-recorded" });
  // and a configured actor is never rendered as a bare id even while another actor is unconfigured
  const mixed = runRecords(runsData([
    run({ id: "run-a", actor: "code-writer-budget" }),
    run({ id: "run-b", actor: "unknown-actor" }),
  ]), statusData(), ACTORS);
  assert.deepEqual(mixed.map((r) => r.actor.kind), ["named", "id"]);
});

// ---- R13: the result, the refusal and its reason ----

test("a refusal comes first, then a running row, then the verdict or the exit code", () => {
  const outcome = (p: Partial<Row>) => runRecords(runsData([run(p)]), statusData(), ACTORS)[0].result;
  // a refusal is a refusal whatever else the row holds, and it keeps its own reason
  assert.deepEqual(outcome({ kind: "refusal", verdict_line: "no capacity", exit_code: 2 }), {
    kind: "refused", text: "refused", tone: "bad", exit: null, reason: "no capacity",
  });
  // an unfinished row reads running, not its (absent) verdict
  assert.deepEqual(outcome({ ended_at: null, verdict: null, exit_code: null }),
    { kind: "running", text: "running", tone: "plain", exit: null, reason: null });
  // R10's refusal precedence holds even for a refusal row the ledger has not ended yet: the run never
  // started, so it is refused, never "running"
  assert.deepEqual(outcome({ kind: "refusal", ended_at: null, verdict_line: "no actor for model" }), {
    kind: "refused", text: "refused", tone: "bad", exit: null, reason: "no actor for model",
  });
  // a finished row reads the existing verdict, then the exit code, then "no result recorded"
  assert.deepEqual(outcome({ verdict: "blocking", exit_code: 3, verdict_line: null }),
    { kind: "result", text: "blocking", tone: "bad", exit: "exit 3", reason: null });
  assert.deepEqual(outcome({ verdict: null, exit_code: 0, verdict_line: null }),
    { kind: "result", text: "exit 0", tone: "ok", exit: null, reason: null });
  assert.deepEqual(outcome({ verdict: null, exit_code: 7, verdict_line: null }),
    { kind: "result", text: "exit 7", tone: "bad", exit: null, reason: null });
  assert.deepEqual(outcome({ verdict: null, exit_code: null, verdict_line: null }),
    { kind: "result", text: "no result recorded", tone: "plain", exit: null, reason: null });
});

test("a `none` verdict is no verdict, and a verdict chip keeps the exit code on the page (review 1 m2)", () => {
  const outcome = (p: Partial<Row>) => runRecords(runsData([run(p)]), statusData(), ACTORS)[0].result;
  // `seat_runs._VERDICTS` includes `none`, but it is the ledger's "no verdict" word, not a result: as in
  // `resultTone`, the chip reads the exit code, so a clean run without a verdict line never says "none"
  assert.deepEqual(outcome({ verdict: "none", exit_code: 0, verdict_line: null }),
    { kind: "result", text: "exit 0", tone: "ok", exit: null, reason: null });
  assert.equal(outcome({ verdict: "none", exit_code: 2, verdict_line: null }).text, "exit 2");
  // with a real verdict the chip shows the verdict and the exit code stays visible as its own small line,
  // so both values the ledger recorded survive (the Task 7 body and `anjir seat-runs show` print both)
  assert.deepEqual(outcome({ verdict: "blocking", exit_code: 3, verdict_line: null }),
    { kind: "result", text: "blocking", tone: "bad", exit: "exit 3", reason: null });
  // no exit code: no second line, never a made-up zero
  assert.equal(outcome({ verdict: "blocking", exit_code: null, verdict_line: null }).exit, null);
  // a refusal never ran, so it shows no exit code even though the ledger wrote one on the row
  assert.equal(outcome({ kind: "refusal", exit_code: 2 }).exit, null);
  assert.equal(outcome({ ended_at: null }).exit, null);
  // and the markup draws that second line under the chip, inside the Result cell
  const markup = stripComments(RUNS_SOURCE);
  const result = /<td data-label="Result">([\s\S]*?)<\/td>/.exec(markup);
  assert.ok(result !== null, "the Result cell exists");
  assert.match(result[1], /<span className=\{`chip chip--\$\{r\.result\.tone\}`\}>\{r\.result\.text\}<\/span>/);
  assert.match(result[1], /\{r\.result\.exit === null \? null : <span className="sub">\{r\.result\.exit\}<\/span>\}/);
});

test("an executed row shows its verdict_line through the shared disclosure (review 1 m3, m4)", () => {
  // R13 keeps a refusal's reason to `verdict_line`/`override_reason`; it does not ask the page to hide a
  // run's own verdict line, which the Task 7 body printed for every run. An executed row therefore carries
  // its `verdict_line` as the same one-line disclosure, and a row without one renders none.
  const row = (p: Partial<Row>) => runRecords(runsData([run(p)]), statusData(), ACTORS)[0].result;
  assert.equal(row({ verdict: "blocking", exit_code: 3, verdict_line: "checker: 2 files over budget" }).reason,
    "checker: 2 files over budget");
  assert.equal(row({ verdict: "ok", exit_code: 0, verdict_line: null }).reason, null);
  assert.equal(row({ verdict: "none", exit_code: 0, verdict_line: "no verdict line" }).reason, "no verdict line");
  // the disclosure sits in the Result cell, under the chip (the mockup's own placement), and the identity
  // cell carries only the Seat/Actor/Model block: the reason no longer reads as part of the identity
  const markup = stripComments(RUNS_SOURCE);
  const result = /<td data-label="Result">([\s\S]*?)<\/td>/.exec(markup);
  assert.ok(result !== null, "the Result cell exists");
  assert.match(result[1], /<ExpandableText ids=\{props\.ids\} text=\{r\.result\.reason\} \/>/);
  // Task 10 review 2 n2: an executed row's reason is its own `verdict_line` alone. An executed row may
  // carry an `override_reason` (`seat_runs.start` takes one), and printing it there would show a sentence
  // about a run that did start as though it were the run's own line (mutant N-6:
  // `verdict_line ?? override_reason`, which this case kills).
  assert.equal(row({ verdict: "ok", exit_code: 0, verdict_line: null, override_reason: "two blocks" }).reason,
    null);
  assert.equal(row({ verdict: "blocking", exit_code: 3, verdict_line: null, override_reason: "overridden" }).reason,
    null);
  const identity = /data-label="Seat, actor, model"[^>]*>([\s\S]*?)<\/td>/.exec(markup);
  assert.ok(identity !== null, "the identity cell exists");
  assert.equal(/ExpandableText/.test(identity[1]), false, "no reason in the identity cell");
  // and there is still exactly one disclosure: no `<details>`/`<summary>` written beside it
  assert.equal(/<details|<summary/.test(markup), false, "no second disclosure here");
});

test("a refusal's reason comes only from verdict_line or override_reason", () => {
  const reason = (p: Partial<Row>) => runRecords(runsData([run({ kind: "refusal", ...p })]), statusData(), ACTORS)[0];
  // verdict_line wins when the ledger wrote one
  assert.equal(reason({ verdict_line: "seat-policy: no actor for model", override_reason: "override" }).result.reason,
    "seat-policy: no actor for model");
  // an empty verdict_line falls back to the override reason the row already carried
  assert.equal(reason({ verdict_line: null, override_reason: "operator override: model separation" }).result.reason,
    "operator override: model separation");
  assert.equal(reason({ verdict_line: "", override_reason: "kept" }).result.reason, "kept");
  // neither: no reason is rendered at all, and nothing is invented from the seat, the model or the exit
  const bare = reason({ verdict_line: null, override_reason: null, seat: "code-writer", exit_code: 2, model: "m" });
  assert.equal(bare.result.reason, null);
  assert.equal(bare.result.text, "refused");
});

test("the result tone is green for a pass, red for a failure, and neutral for a row with no result", () => {
  assert.equal(resultTone(run({ verdict: "ok", exit_code: 0 })), "ok");
  assert.equal(resultTone(run({ verdict: null, exit_code: 0 })), "ok");
  assert.equal(resultTone(run({ verdict: "blocking" })), "bad");
  assert.equal(resultTone(run({ verdict: "blocked" })), "bad");
  assert.equal(resultTone(run({ verdict: "error" })), "bad");
  assert.equal(resultTone(run({ verdict: null, exit_code: 1 })), "bad");
  assert.equal(resultTone(run({ kind: "refusal" })), "bad");
  assert.equal(resultTone(run({ ended_at: null })), "plain");
  assert.equal(resultTone(run({ verdict: null, exit_code: null })), "plain");
  // a `none` verdict is no verdict at all: the exit code still decides, so a clean exit stays green
  // (DESIGN.md Colour use names exit 0 as a green result) and no exit code at all is plain ink
  assert.equal(resultTone(run({ verdict: "none", exit_code: 0 })), "ok");
  assert.equal(resultTone(run({ verdict: "none", exit_code: 2 })), "bad");
  assert.equal(resultTone(run({ verdict: "none", exit_code: null })), "plain");
});

// ---- R12/R13: the timing and the retained fields ----

test("a refusal has no running time and a finished run reads its measured duration", () => {
  // DESIGN.md: the measured value is mono and keeps its unit together, so the number and the unit are
  // joined by a no-break space and never split across a line
  assert.equal(durationText(30), "30\u00a0s");
  assert.equal(durationText(59), "59\u00a0s");
  assert.equal(durationText(630), "10.5\u00a0m");
  assert.equal(durationText(4572), "1.3\u00a0h");
  assert.equal(durationText(-5), "0\u00a0s"); // a clock the row cannot have is not a negative age
  const time = (p: Partial<Row>) => runRecords(runsData([run(p)]), statusData(), ACTORS)[0].time;
  assert.equal(time({ kind: "refusal", verdict_line: "no capacity" }), "not run");
  assert.equal(time({ ended_at: null }), "not ended");
  assert.equal(time({ started_at: NOW - 630, ended_at: NOW }), "10.5\u00a0m");
});

test("a record keeps every field the ledger returned: no metadata is dropped (R13)", () => {
  const r = runRecords(runsData([run()]), statusData(), ACTORS)[0];
  assert.deepEqual(Object.keys(r).sort(), [
    "actor", "containment", "endedAt", "id", "model", "phase", "project", "result", "seat", "slice",
    "stack", "startedAt", "tier", "time",
  ]);
  assert.equal(r.id, "run-1");
  assert.equal(r.slice, "r3-1");
  assert.equal(r.phase, "develop");
  assert.equal(r.seat, "code-writer");
  assert.equal(r.model, "kenari/deepseek-v4-1-flash");
  assert.equal(r.stack, "typescript");
  assert.equal(r.tier, "mid");
  assert.equal(r.containment, "sandbox");
  assert.equal(r.startedAt, NOW - 630);
  assert.equal(r.endedAt, NOW);
  // a null metadata value stays null, so the panel can say it is absent rather than invent one
  const bare = runRecords(runsData([run({ stack: null, tier: null, containment: null })]), statusData(), ACTORS)[0];
  assert.deepEqual([bare.stack, bare.tier, bare.containment], [null, null, null]);
});

test("a refused row keeps its real id and every other field (R13)", () => {
  const refused = runRecords(runsData([run({
    id: "r-ref-2066fd9c", kind: "refusal", verdict_line: "no actor for model", exit_code: 2,
    verdict: "blocked", stack: null, tier: null, containment: null,
  })]), statusData(), ACTORS)[0];
  // the mockup's "no run id" refusal row is mockup-only: the ledger's refusal row has its id
  assert.equal(refused.id, "r-ref-2066fd9c");
  assert.equal(refused.seat, "code-writer");
  assert.equal(refused.model, "kenari/deepseek-v4-1-flash");
  assert.equal(refused.result.kind, "refused");
  assert.equal(refused.time, "not run");
});

// ---- R10: the one project label, and the row's own slice ----

test("the project column is the one shared label map, with the display-key fallback and No project", () => {
  const status = statusData({ projects: [{ project_id: SHA, label: "anjir" }] });
  const labelled = runRecords(runsData([run()]), status, ACTORS)[0];
  assert.equal(labelled.project, "anjir");
  // a project the map does not name falls back to the same display key the server uses, never a path
  const fallback = runRecords(runsData([run({ project_id: "agent-orchestrator" })]), status, ACTORS)[0];
  assert.equal(fallback.project, "agent-orchestrator");
  // a 40-hex id the map does not hold is its twelve-character key
  const other = "fedcba9876543210fedcba9876543210fedcba98";
  assert.equal(runRecords(runsData([run({ project_id: other })]), status, ACTORS)[0].project, other.slice(0, 12));
  // a failed or unread status has no map: the same display rule, and the region annotates the map
  assert.equal(runRecords(runsData([run()]), null, ACTORS)[0].project, SHA.slice(0, 12));
  // the null project is its own group, counted once (R10)
  assert.equal(runRecords(runsData([run({ project_id: null })]), status, ACTORS)[0].project, "No project");
});

test("a row shows its own slice, and a slice change never touches the strip's derivation", () => {
  // R15: the slice is the server's exact-slice answer, so the page shows each row's own slice rather
  // than echoing the filter it is holding; a mixed answer could not be rewritten into one slice.
  const mixed = runRecords(runsData([run({ id: "a", slice: "r3-1" }), run({ id: "b", slice: "r3-2" })]),
    statusData(), ACTORS);
  assert.deepEqual(mixed.map((r) => r.slice), ["r3-1", "r3-2"]);
  // the derivation takes no slice argument: there is no second, client-side filter to disagree with
  // the server about what the current selection is
  assert.equal(runRecords(runsData([run({ slice: "r3-9" })]), statusData(), ACTORS).length, 1);

  // AC11: the strip counts status, inbox and the independent newest-200 read. The sliced runs answer is
  // a different source, so two different sliced answers leave the cells byte-identical.
  const status = statusData({
    projects: [{ project_id: SHA, label: "anjir" }],
    sessions: [session({ name: "claude-1", project_id: SHA, alive: "alive", seat: "code-writer" })],
  });
  const projectRuns = projectRunsData([{
    id: "run-latest", phase: "code", project_id: SHA, kind: null, ended_at: NOW, exit_code: 0,
    verdict: "ok", verdict_line: null, override_reason: null,
  }]);
  const before = buildProjects(status, inboxData(), projectRuns);
  // The strip's independence from the sliced runs answer is pinned at the request level by
  // `ui/test/filters.test.ts` "clearing the slice re-reads runs unfiltered and leaves projectRuns'
  // independent read alone (Task 10)": a second call here would compare the same arguments with
  // themselves and could never fail (review 1 m5).
  assert.deepEqual(before.map((c) => [c.projectId, c.live, c.seated, c.latest.kind]), [[SHA, 1, 1, "result"]]);
  // and the page wires the two reads separately: the strip gets projectRuns, the panel gets runs
  const app = readFileSync(new URL("../src/App.tsx", import.meta.url), "utf8");
  const strip = /buildProjects\(([^)]*)\)/.exec(app);
  assert.ok(strip !== null, "the page derives the strip");
  assert.match(strip[1], /panels\.projectRuns\.data/);
  assert.equal(/panels\.runs\.data/.test(strip[1]), false, "the strip never reads the sliced runs answer");
  assert.match(app, /<RunsPanel[^>]*state=\{panels\.runs\}/);
  assert.match(app, /<RunsPanel[^>]*status=\{panels\.status\.data\}/);
  assert.match(app, /<RunsPanel[^>]*actors=\{panels\.competence\.data\?\.actors \?\? null\}/);
});

// ---- the component markup and its restack, as far as a node test can read them ----
//
// Node refuses a `.tsx` import (`ERR_UNKNOWN_FILE_EXTENSION`, measured in Task 8), so the runs markup
// is pinned as source text. The rendered geometry (the 40rem restack in a real browser) is the Task 12
// row's, which the pm and the behavior verifier run.
const RUNS_SOURCE = readFileSync(new URL("../src/components/runs.tsx", import.meta.url), "utf8");
const CONTROLS_SOURCE = readFileSync(new URL("../src/components/controls.tsx", import.meta.url), "utf8");

function stripComments(source: string): string {
  return source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "").replace(/\s+/g, " ");
}

test("the seat name carries the actor look, so a seat never renders as the model's weight (review 2 n1)", () => {
  // DESIGN.md Names: a seat name is Sans 500 in ink, like an actor name, and the model is Plex Mono. The
  // `nm` class is what carries that weight inside a runs cell, so the seat's `dd` must keep it (mutant N-5
  // drops it, and the seat then inherits the `td`'s 400, i.e. the model's look).
  const markup = stripComments(RUNS_SOURCE);
  assert.match(markup, /<div><dt>Seat<\/dt><dd className="nm">\{r\.seat\}<\/dd><\/div>/);
  // and the actor's configured name keeps it too, so the two names cannot drift apart
  assert.match(markup, /<span className="nm">\{a\.name\}<\/span>/);
});

test("every record cell carries its label, so the narrow restack hides no field", () => {
  const markup = stripComments(RUNS_SOURCE);
  // R3.1 Task 12 fix 4 (D7): the mockup's five columns, each with its own label for the restacked record
  for (const label of ["Run", "Slice, phase", "Seat, actor, model", "Result", "Time"]) {
    assert.match(markup, new RegExp(`data-label="${label}"`), label);
  }
  // the project is a muted line under the slice and phase, and the stack, tier and containment are muted
  // lines under the time, so no field the derivation keeps is left undrawn
  const slice = /data-label="Slice, phase">([\s\S]*?)<\/td>/.exec(markup);
  assert.ok(slice !== null, "the slice cell exists");
  assert.match(slice[1], /<span className="sub"><LabelText text=\{r\.project\} \/><\/span>/);
  const time = /data-label="Time" className="r">([\s\S]*?)<\/td>/.exec(markup);
  assert.ok(time !== null, "the time cell exists");
  for (const field of ["stackLine(r.stack)", "tierLine(r.tier)"]) {
    assert.ok(time[1].includes(field), field);
  }
  // containment is drawn from its own helper, and only when the helper returns a line
  assert.ok(markup.includes("containmentLine(r.containment)"));
  assert.ok(time[1].includes("containment === null ? null"));
  // the identity cell spans both record columns and carries its own Seat/Actor/Model words instead
  assert.match(markup, /data-label="Seat, actor, model" data-span="full"/);
  // no field the derivation keeps is left undrawn
  for (const field of ["r.id", "r.slice", "r.phase", "r.seat", "r.model", "r.project", "r.time", "r.stack",
    "r.tier", "r.containment"]) {
    assert.ok(markup.includes(field), field);
  }
  // the caption names the ledger order, and a drawn read is the only one that renders rows (R9)
  assert.match(markup, /<caption>Newest first<\/caption>/);
  assert.match(markup, /kind === "full" \|\| kind === "cached"/);
});

test("the panel emits its own size container, table and row classes (review 1 m1)", () => {
  // R12/plan M10: the restack hangs off `.runs` (the inline-size container) and `.runs-table` (the table
  // inside it), and the refused row tint off `run run--refused`. `styles.test.ts` pins the selectors, so
  // this pins the other end: a markup that stops emitting the classes would leave the rules matching nothing
  // while every CSS assertion stayed green (mutants M-c and M-d).
  const markup = stripComments(RUNS_SOURCE);
  assert.match(markup, /<div className="runs">/);
  assert.match(markup, /<table className="runs-table">/);
  // the row class names its result kind, and a refused row adds the tint class the CSS paints
  assert.match(markup, /<tr className=\{`run run--\$\{r\.result\.kind\}\$\{r\.result\.kind === "refused" \? " run--refused" : ""\}`\}>/);
});

test("each actor branch and the chip text are drawn from their own value (review 1 B2)", () => {
  // R13/AC13/Design.md Names: the configured actor shows the name Competence configures with its id, an
  // unconfigured actor (or a failed competence read) shows the bare id, and a null actor says the words.
  // The derivation tests above pin `RunRecord.actor`; these pin that the markup actually draws that value,
  // so rendering the id in the named branch (M-a), a dash in the id branch (M-e), or the result kind in
  // the chip (M-b) fails here.
  const markup = stripComments(RUNS_SOURCE);
  // the named branch: `{a.name}` in the name look, with the small `actor id ${a.id}` beside it
  assert.match(markup, /<span className="nm">\{a\.name\}<\/span>/);
  assert.match(markup, /<span className="actor-id mono">\{`actor id \$\{a\.id\}`\}<\/span>/);
  // the bare-id branch: the id itself in mono, never a dash and never a guessed name
  assert.match(markup, /a\.kind === "id"\) return <dd><span className="nm mono">\{a\.id\}<\/span><\/dd>/);
  // the none branch: the literal words, which no branch above may borrow
  assert.match(markup, /<dd className="ink-2 no-actor">no actor recorded<\/dd>/);
  // the result chip prints the result *text* (a verdict word or `exit N`), never the discriminant
  assert.match(markup, /<span className=\{`chip chip--\$\{r\.result\.tone\}`\}>\{r\.result\.text\}<\/span>/);
  assert.equal(/\{r\.result\.(kind|tone)\}<\/span>/.test(markup), false, "the chip prints no discriminant");
  // the model keeps its own look: mono and no `nm`, so the Sans 500 name rule never reaches it
  assert.match(markup, /<div><dt>Model<\/dt><dd className="mono">\{r\.model\}<\/dd><\/div>/);
});

test("the run id and the measured time are mono, and the reason is the shared escaped disclosure", () => {
  const markup = stripComments(RUNS_SOURCE);
  // DESIGN.md: run ids are measured ids (mono, --info) and sit in the Run column with no word; a run the
  // ledger returned without an id says "no run id" in muted ink instead (D7)
  assert.match(markup, /<span className="mono run-id">\{id\.text\}<\/span>/);
  assert.match(markup, /<span className="ink-2">\{id\.text\}<\/span>/);
  // the timing is a measured figure too (tabular, slashed zero through the shared .mono rule)
  assert.match(markup, /className="mono num">\{r\.time\}<\/span>/);
  // R13: a reason is a single-line ellipsis button that expands to fully wrapped escaped text, in the
  // Result cell under the chip (review 1 m4), not in the identity block
  assert.match(markup, /<ExpandableText ids=\{props\.ids\} text=\{r\.result\.reason\} \/>/);
  assert.match(markup, /expandableIds\("runs-reason", i\)/);
  // the actor says "no actor recorded" in words, never a dash, and the chip carries the result word
  assert.match(markup, /no actor recorded/);
  assert.match(markup, /<dt>Actor<\/dt>/);
  assert.match(markup, /chip chip--\$\{r\.result\.tone\}/);
  assert.match(markup, /\{r\.result\.text\}/);
  // the refused row is the one tinted record, and a blocking result is not tinted as if it never ran
  assert.match(markup, /r\.result\.kind === "refused" \? " run--refused" : ""/);
  // escaped text only: no HTML parsing anywhere in the panel
  assert.equal(/dangerouslySetInnerHTML|innerHTML|DOMParser/.test(markup), false);
});

test("the slice control clears the value before it returns focus to the input, and is disabled on both empty", () => {
  // R15: "Clear slice disables when empty and returns focus to input". The rule is the shell's shared
  // control (Task 7), which Task 10 reuses rather than writing a second one, so the order it applies is
  // pinned here as source text: the empty value is applied first (the caller's dated refetch is the
  // cleared selection, not the one the operator just left) and the focus step follows.
  const control = stripComments(CONTROLS_SOURCE);
  const clear = /onClick=\{\(\) => \{ (props\.onChange\(\"\"\); focusElement\(SLICE_INPUT_ID\);) \}\}/.exec(control);
  assert.ok(clear !== null, "Clear slice applies the empty value first, then focuses the input");
  assert.equal(clear[1], 'props.onChange(""); focusElement(SLICE_INPUT_ID);');
  // the input the focus lands on is the one the label points at, and the button is disabled while there
  // is nothing to clear, so pressing it can never be a no-op the operator reads as a failure
  assert.match(control, /const SLICE_INPUT_ID = "runs-slice-input"/);
  assert.match(control, /<label htmlFor=\{SLICE_INPUT_ID\}>Slice<\/label>/);
  assert.match(control, /<input id=\{SLICE_INPUT_ID\}/);
  assert.match(control, /className="clear" disabled=\{props\.value === ""\}/);
  // the run panel installs the same control and hands it the input's own text plus the inline note, so one
  // clear clears both and an invalid value is shown rather than sent (review 1 finding 4)
  const app = readFileSync(new URL("../src/App.tsx", import.meta.url), "utf8");
  assert.match(app, /<SliceControl value=\{sliceText\} note=\{sliceNoteText\} onChange=\{onSlice\} \/>/);
  assert.match(app, /const \[sliceText, setSliceText\] = useState<string>\(\(\) => rawSlice\(location\.search\)\);/);
  assert.match(app, /const sliceNoteText = sliceNote\(sliceText\);/);
  assert.match(app, /const onSlice = \(v: string\): void => \{\s*setSliceText\(v\);\s*applyDated\(setRunsSlice\(v\)\);\s*\};/);
  // the note is the file's own copy rule, not a second one written in the component
  assert.match(control, /\{props\.note === null \? null : <p id=\{SLICE_NOTE_ID\} className="slice-note">\{props\.note\}<\/p>\}/);
  assert.match(control, /aria-invalid=\{props\.note === null \? undefined : true\}/);
  assert.match(control, /aria-describedby=\{props\.note === null \? undefined : SLICE_NOTE_ID\}/);
  assert.match(control, /export const SLICE_NOTE_ID = "runs-slice-note"/);
});

test("a long reason is literal text with its own aria pair per row (RF5)", () => {
  // R13/RF5: the reason is the shared one-line disclosure, so a long or hostile reason ellipsizes,
  // expands to fully wrapped text, and its `aria-controls` points at that row's own content element.
  const hostile = `<img src=x onerror="alert(1)">`.repeat(40);
  const records = runRecords(runsData([
    run({ id: "run-a", kind: "refusal", verdict_line: hostile }),
    run({ id: "run-b", kind: "refusal", verdict_line: hostile }),
  ]), statusData(), ACTORS);
  // the derivation hands the reason through as one string: it is a React text node, never parsed, and it
  // is not truncated by the model (the disclosure clamps the *preview*, the full text stays reachable)
  assert.equal(records[0].result.reason, hostile);
  assert.equal(records[1].result.reason, hostile);
  // each row's id pair is its own, so two rows never share an id and one row's expanded body cannot be
  // found under another's control
  const pairs = records.map((_, i) => expandableIds("runs-reason", i));
  assert.notDeepEqual(pairs[0], pairs[1]);
  assert.deepEqual(pairs.map((p) => p.trigger), ["runs-reason-0-trigger", "runs-reason-1-trigger"]);
  assert.deepEqual(pairs.map((p) => p.content), ["runs-reason-0-content", "runs-reason-1-content"]);
  // the panel's reason is the shared disclosure, so the escaping and the ARIA linkage are Task 9's one
  // implementation and not a second one written here
  const markup = stripComments(RUNS_SOURCE);
  assert.match(markup, /<ExpandableText ids=\{props\.ids\} text=\{r\.result\.reason\} \/>/);
  assert.match(markup, /ids=\{expandableIds\("runs-reason", i\)\}/);
  assert.equal(/<details|<summary|dangerouslySetInnerHTML/.test(markup), false, "no second disclosure here");
});

// ---- R3.1 Task 12 fix 4 (D7): the mockup's five columns ----

test("a run without an id says `no run id` in muted ink, and a real id keeps its mono no-wrap look", () => {
  assert.deepEqual(runIdText("r-2066fd9c"), { text: "r-2066fd9c", muted: false });
  assert.deepEqual(runIdText(""), { text: "no run id", muted: true });
  assert.deepEqual(runIdText(null), { text: "no run id", muted: true });
  assert.deepEqual(runIdText(undefined), { text: "no run id", muted: true });
  // the markup draws both branches from the helper, never an empty cell
  const markup = stripComments(RUNS_SOURCE);
  assert.match(markup, /const id = runIdText\(r\.id\);/);
  assert.match(markup, /id\.muted/);
  assert.equal(/\{r\.id\}<\/span>/.test(markup), false, "the Run cell never prints the raw id alone");
});

test("the stack, tier and containment lines sit under the time, and containment only when recorded", () => {
  assert.equal(stackLine("typescript"), "stack typescript");
  assert.equal(stackLine(null), "stack -");
  assert.equal(stackLine(""), "stack -");
  assert.equal(tierLine("mid"), "tier mid");
  assert.equal(tierLine(undefined), "tier -");
  assert.equal(containmentLine("sandbox"), "containment sandbox");
  // a run the ledger recorded no containment for prints no line at all, never `containment -`
  assert.equal(containmentLine(null), null);
  assert.equal(containmentLine(""), null);
  assert.equal(containmentLine(undefined), null);
  // the five columns, and the project under the slice and phase rather than a column of its own
  const markup = stripComments(RUNS_SOURCE);
  const heads = [...markup.matchAll(/<th scope="col"(?: className="r")?>([^<]+)<\/th>/g)].map((m) => m[1]);
  assert.deepEqual(heads, ["Run", "Slice, phase", "Seat, actor, model", "Result", "Time"]);
  assert.equal(/data-label="Project"/.test(markup), false, "the project column is gone");
  assert.equal(/data-label="Stack, tier, containment"/.test(markup), false, "the metadata column is gone");
  // the time cell is right aligned and the reason is one muted line under the chip, no bordered box
  assert.match(markup, /<td data-label="Time" className="r">/);
  assert.match(markup, /<th scope="col" className="r">Time<\/th>/);
  const css = readFileSync(new URL("../src/app.css", import.meta.url), "utf8");
  const right = /\.runs-table \.r \{([^}]*)\}/.exec(css);
  assert.ok(right !== null, "the right-aligned cell rule exists");
  assert.match(right[1], /text-align: right/);
  const reason = /\.runs-table \.expand-trigger \{([^}]*)\}/.exec(css);
  assert.ok(reason !== null, "the reason line has its own rule");
  assert.match(reason[1], /border: 0/);
  assert.match(reason[1], /background: none/);
  assert.match(reason[1], /color: var\(--muted-foreground\)/);
  // the disclosure is still the shared one, so the full text stays reachable
  assert.match(markup, /<ExpandableText ids=\{props\.ids\} text=\{r\.result\.reason\} \/>/);
});

// ---- R3.1 Task 12 fix 3 (D4): the head row's real summary ----

test("the runs head summary counts the returned rows against the read's own 50", () => {
  assert.equal(RUNS_LIMIT, 50);
  // the copy and the request cannot drift: `api.ts` asks for the same 50
  const api = readFileSync(new URL("../src/api.ts", import.meta.url), "utf8");
  assert.match(api, /limit: 50/);
  assert.equal(runsMeta("full", { runs: [run({ id: "r-1" }), run({ id: "r-2" })] }), "2 of the 50 latest");
  assert.equal(runsMeta("empty", { runs: [] }), "0 of the 50 latest");
  // an unread read prints "…", never a zero (R9)
  assert.equal(runsMeta("loading", null), "… of the 50 latest");
  assert.equal(runsMeta("error", null), "… of the 50 latest");
});

// ---- R3.1 Task 12 fix 7: the Time column's one-line order ----

test("the time cell draws the duration, stack and tier lines in the order the CSS keeps whole (fix 7)", () => {
  // `ui/src/app.css` keeps the Time cell's first three spans on one line (`.runs-table
  // td[data-label="Time"] > span:nth-child(-n+3)`) and leaves the optional containment line wrappable, so
  // the cell's order is the rule's contract: duration, stack line, tier line, then containment. A reorder
  // would nowrap the wrong line, so this test pins it.
  const markup = stripComments(RUNS_SOURCE);
  const time = /data-label="Time" className="r">([\s\S]*?)<\/td>/.exec(markup);
  assert.ok(time !== null, "the time cell exists");
  const order = ["{r.time}", "stackLine(r.stack)", "tierLine(r.tier)", "containment === null"]
    .map((field) => time[1].indexOf(field));
  for (const at of order) assert.ok(at >= 0, "every time line is drawn");
  assert.deepEqual([...order].sort((a, b) => a - b), order,
    "the duration is the cell's first span, the stack line the second, the tier line the third, containment the fourth");
});
