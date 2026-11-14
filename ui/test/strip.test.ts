// R3.1 Task 12 fix 3 (diff row D2): the Projects strip's one row. The mockup
// (docs/design/r3-1-final.html lines 456-486) draws the cells that fit the strip's own width and closes
// the row with one aggregate cell naming the projects it could not show. These are the pure rules the
// component renders, so a node test pins them: the order, the fit, and the aggregate's names and sums.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import type { ProjectCell } from "../src/readability.ts";
import {
  STRIP_CELL_REM, aggregateNames, aggregateOf, fitStrip, stripCapacity, stripOrder,
} from "../src/strip-view.ts";
import { labelPieces } from "../src/label-breaks.ts";
import { rootFontPx, watchStripFit, type StripFitObserver } from "../src/strip-fit.ts";

function cell(p: Partial<ProjectCell> & { projectId: string }): ProjectCell {
  return {
    key: p.projectId,
    label: p.projectId,
    live: 0,
    seated: 0,
    seatedNotLive: 0,
    blocks: 0,
    pending: 0,
    latest: { kind: "absent" },
    latestAt: null,
    ...p,
  };
}

// ---- the order: pending verdict or open block first, then live desc, then newest run, then label ----

test("a project waiting on a person comes first, then the most live, then the newest run, then the label", () => {
  const cells = [
    cell({ projectId: "idle", live: 0, latestAt: 10 }),
    cell({ projectId: "busy", live: 4, latestAt: 5 }),
    cell({ projectId: "blocked", live: 0, blocks: 1, latestAt: 1 }),
    cell({ projectId: "pending", live: 0, pending: 2, latestAt: 1 }),
    cell({ projectId: "newer", live: 1, latestAt: 20 }),
    cell({ projectId: "older", live: 1, latestAt: 2 }),
  ];
  // both waiting cells tie on live and newest run, so the label decides between them
  assert.deepEqual(stripOrder(cells).map((c) => c.projectId),
    ["blocked", "pending", "busy", "newer", "older", "idle"]);
  // the label breaks a full tie, and the order is stable for two identical cells
  const tie = [cell({ projectId: "b", label: "same" }), cell({ projectId: "a", label: "same" })];
  assert.deepEqual(stripOrder(tie).map((c) => c.projectId), ["a", "b"]);
  // an unread figure never claims a wait and sorts after a known figure, never as a zero
  const unread = [cell({ projectId: "known", live: 0 }), cell({ projectId: "unread", live: null, pending: null, blocks: null })];
  assert.deepEqual(stripOrder(unread).map((c) => c.projectId), ["known", "unread"]);
  // the input is not mutated
  assert.deepEqual(cells.map((c) => c.projectId), ["idle", "busy", "blocked", "pending", "newer", "older"]);
});

// ---- the fit: how many cells one row holds, then one aggregate for the rest ----

test("the strip holds the cells its own width fits, then one aggregate for the rest", () => {
  // R3.1 Task 12 fix 5: the mockup's cell content needs 10rem (its 2x2 figures grid with whole label
  // words), so a 957px strip holds five cells of about 191px, as the mockup draws.
  assert.equal(STRIP_CELL_REM, 10);
  assert.equal(stripCapacity(10 * 16 * 5, 16), 5);
  assert.equal(stripCapacity(10 * 16 * 5 - 1, 16), 4);
  assert.equal(stripCapacity(10 * 16 * 5 + 1, 16), 5);
  // a text-size change moves the count with the rem-based cell width
  assert.equal(stripCapacity(10 * 16 * 5, 32), 2);
  // an unmeasured width is 0, which the fit reads as "not measured yet"
  assert.equal(stripCapacity(0, 16), 0);
  assert.equal(stripCapacity(Number.NaN, 16), 0);
  assert.equal(stripCapacity(100, 0), 0);

  // the live panel's 957px strip (1440 window, 40px gutters, 25rem rail): four project cells and the
  // aggregate, exactly the mockup's five cells of about 191px (lines 456-486)
  const many = ["a", "b", "c", "d", "e", "f"].map((id) => cell({ projectId: id, label: id }));
  const layout = fitStrip(many, stripCapacity(957, 16));
  assert.equal(layout.visible.length, 4);
  assert.equal(layout.aggregate?.count, 2);
  assert.equal(layout.visible.length + (layout.aggregate === null ? 0 : 1), 5);
});

test("the aggregate names the first two hidden projects and sums their figures", () => {
  const cells = [
    cell({ projectId: "a", label: "alpha", live: 4, seated: 1, blocks: 0, pending: 0 }),
    cell({ projectId: "b", label: "beta", live: 2, seated: 0, blocks: 1, pending: 0 }),
    cell({ projectId: "c", label: "gamma", live: 1, seated: 2, blocks: 0, pending: 1 }),
    cell({ projectId: "d", label: "delta", live: 0, seated: 0, blocks: 0, pending: 0 }),
    cell({ projectId: "e", label: "epsilon", live: 3, seated: 0, blocks: 0, pending: 0 }),
    cell({ projectId: "f", label: "zeta", live: 0, seated: 0, blocks: 0, pending: 0 }),
  ];
  // five cells fit: four projects and the aggregate, as in the mockup. The two waiting projects lead
  // (b then c), then the most live (a, e), and the aggregate holds the rest (d, f).
  const fit = fitStrip(cells, 5);
  assert.deepEqual(fit.visible.map((c) => c.projectId), ["b", "c", "a", "e"]);
  assert.ok(fit.aggregate !== null, "the rest is one aggregate cell");
  const agg = fit.aggregate!;
  assert.equal(agg.count, 2);
  assert.equal(agg.label, "2 more projects");
  assert.equal(agg.names, "delta and zeta");
  assert.deepEqual(
    { live: agg.live, seated: agg.seated, blocks: agg.blocks, pending: agg.pending },
    { live: 0, seated: 0, blocks: 0, pending: 0 },
  );
  // the newest run among the hidden projects is the aggregate's own latest line
  const withRuns = [
    cell({ projectId: "a", latest: { kind: "result", runId: "r-1", phase: "p", text: "exit 0" }, latestAt: 5 }),
    cell({ projectId: "b", latest: { kind: "result", runId: "r-2", phase: "p", text: "exit 0" }, latestAt: 9 }),
    cell({ projectId: "c", latest: { kind: "result", runId: "r-3", phase: "p", text: "exit 0" }, latestAt: 7 }),
  ];
  const two = fitStrip(withRuns, 2);
  assert.deepEqual(two.visible.map((c) => c.projectId), ["b"]);
  assert.equal(two.aggregate?.latest.kind, "result");
  assert.equal(two.aggregate?.latest.kind === "result" ? two.aggregate.latest.runId : "", "r-3");
});

test("an aggregate of one project says '1 more project' and names it", () => {
  const agg = aggregateOf([cell({ projectId: "solo", label: "solo", live: 2 })]);
  assert.equal(agg.label, "1 more project");
  assert.equal(agg.names, "solo");
  assert.equal(agg.live, 2);
  assert.equal(aggregateNames(["a"]), "a");
  assert.equal(aggregateNames(["a", "b"]), "a and b");
  assert.equal(aggregateNames(["a", "b", "c"]), "a, b and 1 other");
  assert.equal(aggregateNames(["a", "b", "c", "d", "e"]), "a, b and 3 others");
  assert.equal(aggregateNames([]), "");
});

test("a figure the page did not read makes the aggregate's sum unknown, never a partial total", () => {
  const agg = aggregateOf([
    cell({ projectId: "a", live: 2, seated: 1, blocks: 0, pending: 0 }),
    cell({ projectId: "b", live: null, seated: 1, blocks: null, pending: null }),
  ]);
  assert.equal(agg.live, null, "one unread live figure makes the live sum unknown");
  assert.equal(agg.seated, 2);
  assert.equal(agg.blocks, null);
  assert.equal(agg.pending, null);
});

test("the fit shows every cell when nothing is hidden, and the aggregate alone when one slot fits", () => {
  const cells = [cell({ projectId: "a" }), cell({ projectId: "b" })];
  const all = fitStrip(cells, 2);
  assert.deepEqual(all.visible.map((c) => c.projectId), ["a", "b"]);
  assert.equal(all.aggregate, null);
  // R3.1 Task 12 fix 4: an unmeasured strip (0) draws no cell at all, never every cell in one row and
  // never an aggregate for a fit it has not measured
  const unmeasured = fitStrip(cells, 0);
  assert.deepEqual(unmeasured.visible, []);
  assert.equal(unmeasured.aggregate, null);
  // one slot: the aggregate takes it and names both projects
  const one = fitStrip(cells, 1);
  assert.deepEqual(one.visible, []);
  assert.equal(one.aggregate?.label, "2 more projects");
  assert.equal(one.aggregate?.names, "a and b");
});

// ---- the measurement triggers: after render, on the strip's resize and on a text-size change ----

function fakeWindow() {
  const listeners = new Map<string, Set<() => void>>();
  return {
    addEventListener: (type: string, fn: () => void) => {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type)?.add(fn);
    },
    removeEventListener: (type: string, fn: () => void) => {
      listeners.get(type)?.delete(fn);
    },
    fire: (type: string) => {
      for (const fn of [...(listeners.get(type) ?? [])]) fn();
    },
    count: (type: string) => listeners.get(type)?.size ?? 0,
  };
}

function fakeObserver() {
  const observed: unknown[] = [];
  const live = new Set<() => void>();
  let disconnects = 0;
  class Observer implements StripFitObserver {
    private readonly cb: () => void;
    constructor(cb: () => void) {
      this.cb = cb;
      live.add(cb);
    }
    observe(el: unknown): void {
      observed.push(el);
    }
    disconnect(): void {
      disconnects += 1;
      live.delete(this.cb);
    }
  }
  return {
    ctor: Observer,
    observed,
    get disconnects() {
      return disconnects;
    },
    notice: () => [...live].forEach((cb) => cb()),
  };
}

test("the strip is measured at once, on its own resize, on the rem probe's resize and on a window resize", () => {
  const win = fakeWindow();
  const obs = fakeObserver();
  const strip = { width: 800 };
  const probe = { width: 16 };
  let measured = 0;
  const stop = watchStripFit([strip, probe], () => { measured += 1; }, win, obs.ctor);
  assert.equal(measured, 1, "measured after render");
  assert.deepEqual(obs.observed, [strip, probe]);
  obs.notice();
  assert.equal(measured, 2, "a strip or probe resize re-measures");
  win.fire("resize");
  assert.equal(measured, 3, "a window resize re-measures");
  stop();
  assert.equal(win.count("resize"), 0, "the resize listener is removed");
  assert.equal(obs.disconnects, 1, "the observer is disconnected");
  obs.notice();
  win.fire("resize");
  assert.equal(measured, 3, "nothing measures after cleanup");
});

// R3.1 Task 12 fix 4: the strip's element arrives after the first render (the Projects region loads), so
// the watcher must attach when it arrives, and a strip that has not been measured must draw no cell.
test("the watcher attaches when the strip element arrives after mount, and capacity 0 never yields every cell", () => {
  const win = fakeWindow();
  const obs = fakeObserver();
  let measured = 0;
  // the page's own measure returns early while the element is null, so nothing is measured on that render
  let el: unknown = null;
  const measure = (): void => { if (el !== null) measured += 1; };
  // the first render has no strip element: nothing is observed and nothing is measured
  const stopFirst = watchStripFit([el as Element | null, null], measure, win, obs.ctor);
  assert.equal(measured, 0, "no element, no measurement to take");
  assert.deepEqual(obs.observed, [], "no element, nothing observed");
  stopFirst();
  // the element arrives: the same watcher, called again with it, measures at once and observes it
  const strip = { width: 800 };
  el = strip;
  const stop = watchStripFit([el as Element, null], measure, win, obs.ctor);
  assert.equal(measured, 1, "the arriving element is measured at once");
  assert.deepEqual(obs.observed, [strip], "the observer watches the element that is actually mounted");
  obs.notice();
  assert.equal(measured, 2, "a resize of the arriving element re-measures");
  stop();
  // capacity 0 is "not measured yet": no cell at all, never every cell
  const cells = [cell({ projectId: "a" }), cell({ projectId: "b" }), cell({ projectId: "c" })];
  assert.deepEqual(fitStrip(cells, stripCapacity(0, 16)), { visible: [], aggregate: null });
});

test("a host without ResizeObserver still measures once and on resize, and an unreadable rem is 16px", () => {
  const win = fakeWindow();
  let measured = 0;
  const stop = watchStripFit([{}, null], () => { measured += 1; }, win, undefined);
  assert.equal(measured, 1);
  win.fire("resize");
  assert.equal(measured, 2);
  stop();
  assert.equal(win.count("resize"), 0);
  assert.equal(rootFontPx("16px"), 16);
  assert.equal(rootFontPx("24px"), 24);
  assert.equal(rootFontPx(""), 16);
  assert.equal(rootFontPx(null), 16);
  assert.equal(rootFontPx("not a size"), 16);
  assert.equal(rootFontPx("0px"), 16);
});

// ---- the component wiring, as far as a node test can read it ----

const FLOOR_SOURCE = readFileSync(new URL("../src/components/floor.tsx", import.meta.url), "utf8");
const APP_SOURCE = readFileSync(new URL("../src/App.tsx", import.meta.url), "utf8");
const CSS = readFileSync(new URL("../src/app.css", import.meta.url), "utf8");

test("the strip is one row of seam-cut cells and the aggregate is a cell of the same row", () => {
  // the mockup's row: no wrap, no gap, a seam line from each cell's shadow (lines 456-486)
  const strip = /\.strip \{([^}]*)\}/.exec(CSS);
  assert.ok(strip !== null, "the strip has its own rule");
  assert.match(strip[1], /flex-wrap: nowrap/);
  assert.match(strip[1], /list-style: none/);
  const item = /\.strip > li \{([^}]*)\}/.exec(CSS);
  assert.ok(item !== null, "each cell's wrapper has its own rule");
  assert.match(item[1], /flex: 1 1 9rem/);
  // R3.1 Task 12 fix 5: the mockup's cell content needs 10rem, so the row is five cells of about 191px
  // at a 957px strip instead of six or seven narrow cells.
  assert.match(item[1], /min-width: 10rem/);
  assert.match(item[1], /box-shadow: 1px 1px 0 var\(--border\)/);
  // the cell has no border and no radius, and the waiting cell takes the mockup's tint
  const cellRule = /\.cell \{([^}]*)\}/.exec(CSS);
  assert.ok(cellRule !== null);
  assert.match(cellRule[1], /border: 0/);
  assert.match(cellRule[1], /border-radius: 0/);
  // R3.1 Task 12 fix 5: the cell itself no longer wraps anywhere, so a label word cannot split; the
  // 2x2 figures keep the mockup's grid with whole words and whole figures.
  assert.equal(/overflow-wrap: anywhere/.test(cellRule[1]), false);
  const label = /\.cell \.figures dt \{([^}]*)\}/.exec(CSS);
  assert.ok(label !== null, "the figure label rule exists");
  assert.match(label[1], /white-space: nowrap/);
  const figure = /\.cell \.figures dd \{([^}]*)\}/.exec(CSS);
  assert.ok(figure !== null, "the figure value rule exists");
  assert.match(figure[1], /white-space: nowrap/);
  assert.match(CSS, /\.cell \.figures \{[^}]*grid-template-columns: repeat\(2, minmax\(0, 1fr\)\)/);
  assert.match(CSS, /\.cell--wait,[\s\S]*?background: var\(--warning-soft\)/);
  // the page fits the row from the strip's own measurement, never renders every cell
  assert.match(APP_SOURCE, /const capacity = stripCapacity\(stripWidth, remPx\);/);
  assert.match(APP_SOURCE, /const layout = fitStrip\(cells, capacity\);/);
  assert.match(APP_SOURCE, /watchStripFit\(/);
  // R3.1 Task 12 fix 4: the elements are callback refs held in state, and a layout effect keyed on them
  // measures the element when it arrives or is replaced (a mount-only effect measured `null`)
  assert.match(APP_SOURCE, /const \[stripEl, setStripEl\] = useState<HTMLUListElement \| null>\(null\);/);
  assert.match(APP_SOURCE, /const \[probeEl, setProbeEl\] = useState<HTMLDivElement \| null>\(null\);/);
  assert.match(APP_SOURCE, /useLayoutEffect\(\(\) => \{\s*return watchStripFit\(\s*\[stripEl, probeEl\],/);
  assert.match(APP_SOURCE, /\}, \[stripEl, probeEl, measureStrip\]\);/);
  assert.match(APP_SOURCE, /stripRef=\{setStripEl\}/);
  assert.match(APP_SOURCE, /probeRef=\{setProbeEl\}/);
  // the strip's row is drawn while it holds no cell, so there is an element to measure
  assert.match(FLOOR_SOURCE, /\{show \? \(/);
  assert.match(FLOOR_SOURCE, /<ul className="strip" ref=\{props\.stripRef\}>/);
  // D3: the aggregate opens and focuses the Floor's own aggregate room, and the Floor draws that room
  assert.match(APP_SOURCE, /const openAggregate = \(\): void => \{/);
  assert.match(APP_SOURCE, /floorRooms\(floor\)\.aggregate !== null/);
  assert.match(APP_SOURCE, /focusRoomOrFloor\("room", FLOOR_AGGREGATE_ID\)/);
  assert.match(FLOOR_SOURCE, /onOpenAggregate/);
  assert.match(FLOOR_SOURCE, /<AggregateRoom aggregate=\{selection\.aggregate\} now=\{now\} \/>/);
  assert.match(FLOOR_SOURCE, /<details className="room room--more" id=\{FLOOR_AGGREGATE_ID\}>/);
  assert.match(FLOOR_SOURCE, /floorAggregateLabel\(a\.count\)/);
});

// ---- R3.1 Task 12 fix 7: the names line's break opportunities ----

test("the names line breaks between names and after a dot, never inside a word piece (fix 7)", () => {
  // At 1920 px light the aggregate cell's names line broke inside "request" of "man.offboarding.request":
  // `overflow-wrap: anywhere` offers a break between every two characters. The line takes `break-word`
  // instead, whose own break opportunities are the spaces and hyphens, and the dots carry a `<wbr>` because
  // CSS offers no break after a period. So a line breaks between names and at ".", "-" or a space, and a
  // word piece ("offboarding", "request") stays whole.
  const names = /\.cell \.names \{([^}]*)\}/.exec(CSS);
  assert.ok(names !== null, "the names line has its own rule");
  assert.match(names[1], /overflow-wrap: break-word/);
  assert.equal(/overflow-wrap: anywhere/.test(names[1]), false, "the line no longer breaks between characters");
  // the pure splitter cuts only after a ".", "-", "_" or "/" (fix 8 generalized it), and the pieces
  // join back to the same label text
  assert.deepEqual(labelPieces("man.offboarding.request"), ["man.", "offboarding.", "request"]);
  assert.deepEqual(labelPieces("r3-1"), ["r3-", "1"]);
  assert.deepEqual(labelPieces("a, b and 3 others"), ["a, b and 3 others"]);
  assert.deepEqual(labelPieces(""), []);
  for (const label of ["man.offboarding.request", "brain-poc, ship and 3 others", "a.b.c", "trailing."]) {
    const pieces = labelPieces(label);
    assert.equal(pieces.join(""), label, "the pieces keep the label's text");
    for (const piece of pieces) {
      assert.equal(/[.\-_/]/.test(piece.slice(0, -1)), false,
        `${piece} holds a break character that is not its last character`);
    }
  }
  // the component draws those break opportunities through the one shared renderer, so the label's text
  // gains no character
  const labelSource = readFileSync(new URL("../src/components/label.tsx", import.meta.url), "utf8");
  assert.match(labelSource, /<wbr \/>/);
  assert.match(labelSource, /labelPieces\(props\.text\)/);
  assert.match(FLOOR_SOURCE, /<span className="names"><LabelText text=\{props\.names\} \/><\/span>/);
});
