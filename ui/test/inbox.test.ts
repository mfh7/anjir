// R3.1 Task 9 (spec R9, R10, R11, R12, R13, R15; AC10, AC11, AC12, AC13): Needs you and Unanswered.
//
// Plan finding 6: the browser rows of Task 9 belong to the pm and the behavior verifier, so every
// browser-checkable property a node test can reach is pinned here as data: the wait reading, the
// verdict/block split, the party kinds the server resolved, the hidden counts beside the newer
// overflow, the ages taken from the payload's own `now`, and the escaped one-line disclosure.
import { test } from "node:test";
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { register } from "node:module";
import { renderToStaticMarkup } from "react-dom/server";
import type { InboxOutput } from "../src/api-types.ts";
import type { RegionKind } from "../src/region-state.ts";
import type { StatusData } from "../src/readability.ts";
import {
  READ_ONLY_NOTE, ageText, messageGroups, messageRows, needsChip, oldestPending, openBlocksCopy, party,
  splitVerdicts, unansweredFigures, unansweredMeta, verdictRows, waitingFigure, waitingReading,
} from "../src/inbox-view.ts";
import { ariaExpanded, expandableIds, nextExpanded } from "../src/expandable.ts";

register("./tsx-loader.mjs", import.meta.url);
const { UnansweredPanel } = await import("../src/components/inbox.tsx");

const NOW = 1_700_000_000;

type VerdictItem = InboxOutput["open_verdicts"]["items"][number];
type MessageItem = InboxOutput["unanswered"]["items"][number];

function verdict(p: Partial<VerdictItem> & { msg_id: string; kind: "block" | "pending" }): VerdictItem {
  return {
    conv_id: "c1", project_id: "p", sender: "project-manager", sender_kind: "seat",
    recipient: "spec-reviewer", recipient_kind: "seat", body: null, created_at: NOW - 100,
    updated_at: NOW - 100, ...p,
  };
}

function message(p: Partial<MessageItem> & { msg_id: string }): MessageItem {
  return {
    conv_id: "c1", project_id: "p", sender: "claude-2cf7db84", sender_kind: "session",
    recipient: "spec-reviewer", recipient_kind: "seat", state: "stale", updated_at: NOW - 200,
    body: "please review", ...p,
  };
}

function inbox(p: {
  now?: number;
  items?: VerdictItem[];
  messages?: MessageItem[];
  more?: number;
  hidden_old?: number;
  not_migrated?: boolean;
} = {}): InboxOutput {
  return {
    now: p.now ?? NOW,
    open_verdicts: { items: p.items ?? [], not_migrated: p.not_migrated ?? false },
    unanswered: { items: p.messages ?? [], more: p.more ?? 0, hidden_old: p.hidden_old ?? 0 },
  };
}

const STATUS: StatusData = {
  now: NOW,
  projects: [{ project_id: "p", label: "anjir" }],
  sessions: [],
  hidden_dead_auto: 0,
  hidden_dead_old: [],
};

// ---- R11: the wait reading ----

test("the reading is the oldest returned pending verdict against inbox.now, and no pending is 0 waiting", () => {
  // no pending request: neutral "0 waiting", never an age
  assert.deepEqual(waitingReading(inbox()), { value: "0", unit: "waiting", waiting: false, known: true });
  assert.deepEqual(waitingReading(inbox({ items: [verdict({ msg_id: "b1", kind: "block" })] })),
    { value: "0", unit: "waiting", waiting: false, known: true });
  // one pending: its updated_at against the payload's own now
  assert.deepEqual(waitingReading(inbox({ items: [verdict({ msg_id: "v1", kind: "pending", updated_at: NOW - 39 * 86400 })] })),
    { value: "39", unit: "days", waiting: true, known: true });
  // all returned pending requests are read, and the oldest available one is the reading
  assert.deepEqual(waitingReading(inbox({
    items: [
      verdict({ msg_id: "v1", kind: "pending", updated_at: NOW - 2 * 3600 }),
      verdict({ msg_id: "v2", kind: "pending", updated_at: NOW - 3 * 86400 }),
      verdict({ msg_id: "v3", kind: "pending", updated_at: NOW - 60 }),
    ],
  })), { value: "3", unit: "days", waiting: true, known: true });
  // a missing timestamp is unknown, never fabricated; the oldest *available* one is still used
  assert.deepEqual(waitingReading(inbox({ items: [verdict({ msg_id: "v1", kind: "pending", updated_at: null })] })),
    { value: "unknown", unit: "", waiting: true, known: true });
  assert.deepEqual(waitingReading(inbox({
    items: [
      verdict({ msg_id: "v1", kind: "pending", updated_at: null }),
      verdict({ msg_id: "v2", kind: "pending", updated_at: NOW - 7200 }),
    ],
  })), { value: "2", unit: "hours", waiting: true, known: true });
  // a future timestamp is not a negative wait
  assert.deepEqual(waitingReading(inbox({ items: [verdict({ msg_id: "v1", kind: "pending", updated_at: NOW + 500 })] })),
    { value: "0", unit: "seconds", waiting: true, known: true });
  // units are singular where they should be
  assert.deepEqual(waitingReading(inbox({ items: [verdict({ msg_id: "v1", kind: "pending", updated_at: NOW - 86400 })] })),
    { value: "1", unit: "day", waiting: true, known: true });
  assert.deepEqual(waitingReading(inbox({ items: [verdict({ msg_id: "v1", kind: "pending", updated_at: NOW - 30 })] })),
    { value: "30", unit: "seconds", waiting: true, known: true });
  assert.deepEqual(waitingReading(null), { value: "0", unit: "waiting", waiting: false, known: true });
});

test("an unread or superseded selection never prints a zero: the figure is unknown", () => {
  const data = inbox({ items: [verdict({ msg_id: "v1", kind: "pending", updated_at: NOW - 86400 })] });
  for (const kind of ["full", "empty"] as RegionKind[]) {
    const f = waitingFigure(kind, false, data);
    assert.deepEqual(f, waitingReading(data), kind);
    assert.equal(f.waiting, true, kind);
  }
  // loading, error, no-token, cached: the count is "…" and nothing turns amber
  for (const kind of ["loading", "error", "cached", "no-token"] as RegionKind[]) {
    assert.deepEqual(waitingFigure(kind, false, data),
      { value: "…", unit: "waiting", waiting: false, known: false }, kind);
  }
  // a dated selection (the refetch has not landed) is the previous selection's wait, so it is "…" too
  assert.deepEqual(waitingFigure("full", true, data),
    { value: "…", unit: "waiting", waiting: false, known: false });
  // and an empty successful read still says 0 waiting, neutral
  assert.deepEqual(waitingFigure("empty", false, inbox()), { value: "0", unit: "waiting", waiting: false, known: true });
});

test("a not-migrated verdict read never claims an empty queue: the figure is unknown", () => {
  // Task 9 review 1 B1: the server sets `open_verdicts.not_migrated` when the verdict query raised on a
  // read-only reader of an unmigrated ledger, so the pending rows were not read at all and any blocks it
  // returned are partial (`anjirlib/core/views.py:190-207`). Neither a current nor a successful-empty read
  // may then print a figure: no age, no neutral "0 waiting", no amber (R9, R11, DESIGN.md Signature).
  const unmigrated = inbox({ not_migrated: true });
  assert.deepEqual(waitingReading(unmigrated), { value: "…", unit: "waiting", waiting: false, known: false });
  for (const kind of ["full", "empty"] as RegionKind[]) {
    const f = waitingFigure(kind, false, unmigrated);
    assert.deepEqual(f, { value: "…", unit: "waiting", waiting: false, known: false }, kind);
    // never amber, and never the words "0 waiting"
    assert.equal(f.waiting, false, kind);
    assert.notEqual(`${f.value} ${f.unit}`, "0 waiting", kind);
  }
  // a migrated read keeps its neutral zero: the changed rule is the flag, not the reading
  assert.deepEqual(waitingReading(inbox()), { value: "0", unit: "waiting", waiting: false, known: true });
  // and rows the ledger did hand over before the failure are still listed, so the page shows what it has
  const partial = inbox({ not_migrated: true, items: [verdict({ msg_id: "b1", kind: "block" })] });
  assert.deepEqual(verdictRows(partial, STATUS).blocks.map((r) => r.msgId), ["b1"]);
  assert.deepEqual(verdictRows(partial, STATUS).pending, []);
});

// ---- R13/DESIGN.md Names: one kind word per name, from the server only ----

test("a party takes its kind word from the server and an unknown kind gets none", () => {
  assert.deepEqual(party("spec-reviewer", "seat"), { name: "spec-reviewer", kind: "seat", word: "Seat" });
  assert.deepEqual(party("claude-2cf7db84", "session"), { name: "claude-2cf7db84", kind: "session", word: "Session" });
  // an unknown party keeps its name and gets no guessed word, even when its shape looks like a seat
  assert.deepEqual(party("spec-reviewer", null), { name: "spec-reviewer", kind: null, word: null });
  assert.deepEqual(party("claude-2cf7db84", null), { name: "claude-2cf7db84", kind: null, word: null });
  // a value outside the closed enum is unknown too, never echoed as a word
  assert.deepEqual(party("x", "actor"), { name: "x", kind: null, word: null });
  // no name at all reads as a dash rather than an invented party
  assert.deepEqual(party(null, "seat"), { name: "-", kind: "seat", word: "Seat" });
  assert.deepEqual(party("", null), { name: "-", kind: null, word: null });
  // the address keeps its project suffix: the kind comes from the server's already displayed party
  assert.deepEqual(party("claude-abc@anjir", "session"), { name: "claude-abc@anjir", kind: "session", word: "Session" });
});

// ---- R10, R11: the verdict/block split and the message rows ----

test("every returned pending verdict and block is kept, split, and a block shows its sender only", () => {
  const data = inbox({
    items: [
      verdict({ msg_id: "b1", kind: "block", body: "stop: user said no", requester: "project-manager",
        recipient: undefined, recipient_kind: null, created_at: NOW - 3600, updated_at: undefined }),
      verdict({ msg_id: "v1", kind: "pending", updated_at: NOW - 100 }),
      verdict({ msg_id: "b2", kind: "block", sender: "claude-9", sender_kind: "session" }),
      verdict({ msg_id: "v2", kind: "pending", updated_at: NOW - 50, project_id: null }),
    ],
  });
  assert.deepEqual(splitVerdicts(data.open_verdicts.items).pending.map((i) => i.msg_id), ["v1", "v2"]);
  assert.deepEqual(splitVerdicts(data.open_verdicts.items).blocks.map((i) => i.msg_id), ["b1", "b2"]);
  const rows = verdictRows(data, STATUS);
  // all returned rows are shown, not only the oldest or the first
  assert.deepEqual(rows.pending.map((r) => r.msgId), ["v1", "v2"]);
  assert.deepEqual(rows.blocks.map((r) => r.msgId), ["b1", "b2"]);
  // a block shows its sender only: no requester party and no recipient party
  assert.equal(rows.blocks[0].recipient, null);
  assert.deepEqual(rows.blocks[0].sender, { name: "project-manager", kind: "seat", word: "Seat" });
  assert.deepEqual(rows.blocks[1].sender, { name: "claude-9", kind: "session", word: "Session" });
  assert.equal("requester" in rows.blocks[0], false);
  // a pending request has both parties and keeps its own age, from `updated_at`
  assert.deepEqual(rows.pending[0].recipient, { name: "spec-reviewer", kind: "seat", word: "Seat" });
  assert.equal(rows.pending[0].age, ageText(NOW, NOW - 100));
  // Task 9 review 1 m2: a block's age is the time it was opened, `created_at`, which is the only time the
  // shared projection gives a block (no `updated_at` at all). The fixture's two times differ, so reading
  // `updated_at` would print "age unknown" here instead of the block's real hour.
  assert.equal(rows.blocks[0].age, ageText(NOW, NOW - 3600));
  assert.notEqual(rows.blocks[0].age, "age unknown");
  // the project label is the shared map, with the fallback for the null project
  assert.equal(rows.pending[0].project, "anjir");
  assert.equal(rows.pending[1].project, "No project");
  // a body is carried for the escaped disclosure; a pending request returns none
  assert.equal(rows.blocks[0].body, "stop: user said no");
  assert.equal(rows.pending[0].body, null);
  // a null inbox yields no rows at all
  assert.deepEqual(verdictRows(null, STATUS), { pending: [], blocks: [] });
});

test("an unanswered row carries both parties, its state, its body and the payload-now age", () => {
  const data = inbox({
    messages: [
      message({ msg_id: "m1" }),
      message({ msg_id: "m2", sender_kind: null, recipient_kind: null, sender: "someone",
        recipient: "elsewhere", state: "seen", updated_at: null, project_id: "unknown-proj" }),
    ],
  });
  const rows = messageRows(data, STATUS);
  assert.deepEqual(rows.map((r) => r.msgId), ["m1", "m2"]);
  assert.deepEqual(rows[0].sender, { name: "claude-2cf7db84", kind: "session", word: "Session" });
  assert.deepEqual(rows[0].recipient, { name: "spec-reviewer", kind: "seat", word: "Seat" });
  assert.equal(rows[0].state, "stale");
  assert.equal(rows[0].body, "please review");
  assert.equal(rows[0].age, ageText(NOW, NOW - 200));
  // an unknown party shows its name with no kind word, never a guessed one
  assert.deepEqual(rows[1].sender, { name: "someone", kind: null, word: null });
  assert.deepEqual(rows[1].recipient, { name: "elsewhere", kind: null, word: null });
  // a missing timestamp is "age unknown", never an invented age
  assert.equal(rows[1].age, "age unknown");
  // the fallback display key, not a raw path
  assert.equal(rows[1].project, "unknown-proj");
  assert.deepEqual(messageRows(null, STATUS), []);
  // the age uses the payload's now, not a wall clock: a different now is a different age
  assert.equal(ageText(NOW + 86400, NOW - 200), ageText(NOW + 86400, NOW - 200));
  assert.notEqual(ageText(NOW + 86400, NOW - 200), ageText(NOW, NOW - 200));
  // a future timestamp is not a negative age
  assert.equal(ageText(NOW, NOW + 60), ageText(NOW, NOW));
  assert.equal(ageText(NOW, null), "age unknown");
});

// ---- R11: hidden_old beside the newer overflow, and show-all never claims the full older set ----

test("the hidden count sits beside the newer overflow, and a capped show-all read says so", () => {
  const filtered = inbox({ messages: [message({ msg_id: "m1" })], more: 4, hidden_old: 31 });
  const f = unansweredFigures("full", false, filtered);
  assert.deepEqual(f, { recent: "1", older: "0", hiddenOld: "31", more: "4" });
  // the filtered read names the older hidden count and the newer overflow as two figures
  assert.equal(unansweredMeta(f, false), "1 recent, 31 older hidden, 4 more not shown");
  // show-all: the server returns the older rows too, so hidden_old is 0 and any remaining overflow is
  // the 20-row cap. The returned rows split by the same strict 7-day age against the payload's `now`.
  const older = [
    message({ msg_id: "m2", updated_at: NOW - 8 * 86400 }),
    message({ msg_id: "m3", updated_at: NOW - 9 * 86400 }),
  ];
  const all = inbox({
    messages: [
      message({ msg_id: "m1" }),
      // exactly 7 days old is not older: the split is strict `>` against the payload's `now`
      message({ msg_id: "m4", updated_at: NOW - 7 * 86400 }),
      ...older,
    ],
    more: 0, hidden_old: 0,
  });
  const a = unansweredFigures("full", false, all);
  assert.deepEqual(a, { recent: "2", older: "2", hiddenOld: "0", more: "0" });
  // review 1 finding 3 / Task 13 fix 4 B2: the whole show-all line is the mockup's wording, pinned in
  // the uncapped and capped states, so the old "shown, all ages" line cannot come back unnoticed.
  assert.equal(unansweredMeta(f, false), "1 recent, 31 older hidden, 4 more not shown");
  assert.equal(unansweredMeta(a, true), "2 recent, 2 older counted below");
  const capped = unansweredFigures("full", false,
    inbox({ messages: [message({ msg_id: "m1" }), ...older], more: 62, hidden_old: 0 }));
  assert.deepEqual(capped, { recent: "1", older: "2", hiddenOld: "0", more: "62" });
  assert.equal(unansweredMeta(capped, true),
    "1 recent, 2 older counted below, 62 more not shown, the read stops at 20");
  assert.equal(/shown, all ages/.test(unansweredMeta(a, true)), false);
  // an item with no readable age counts as recent, never older
  const unknownAge = unansweredFigures("full", false,
    inbox({ messages: [message({ msg_id: "m1", updated_at: null }), ...older], more: 0, hidden_old: 0 }));
  assert.deepEqual(unknownAge, { recent: "1", older: "2", hiddenOld: "0", more: "0" });
  // no overflow is not a zero line, in either state
  assert.equal(unansweredMeta({ recent: "2", older: "0", hiddenOld: "0", more: "0" }, false),
    "2 recent, 0 older hidden");
  assert.equal(unansweredMeta({ recent: "2", older: "0", hiddenOld: "0", more: "0" }, true),
    "2 recent, 0 older counted below");
  // an unread region is "…", never a zero, and prints no overflow line
  const unread = unansweredFigures("loading", false, null);
  assert.deepEqual(unread, { recent: "…", older: "…", hiddenOld: "…", more: "…" });
  assert.equal(unansweredMeta(unread, false).includes("more not shown"), false);
  assert.equal(unansweredMeta(unread, true), "… recent, … older counted below",
    "an unread show-all read claims no count");
  for (const kind of ["error", "cached", "no-token"] as RegionKind[]) {
    assert.deepEqual(unansweredFigures(kind, false, filtered),
      { recent: "…", older: "…", hiddenOld: "…", more: "…" }, kind);
  }
  // a dated selection is the previous selection's figures
  assert.deepEqual(unansweredFigures("full", true, filtered),
    { recent: "…", older: "…", hiddenOld: "…", more: "…" });
  // a successful empty read (a hidden-only Unanswered) still shows its hidden count
  const hiddenOnly = inbox({ messages: [], more: 0, hidden_old: 31 });
  assert.deepEqual(unansweredFigures("empty", false, hiddenOnly),
    { recent: "0", older: "0", hiddenOld: "31", more: "0" });
  assert.equal(unansweredMeta(unansweredFigures("empty", false, hiddenOnly), false), "0 recent, 31 older hidden");
});

test("older unanswered items are drawn after the recent ones in their own group", () => {
  const data = inbox({
    messages: [
      message({ msg_id: "old", updated_at: NOW - 8 * 86400, body: "older body" }),
      message({ msg_id: "new", updated_at: NOW - 200, body: "recent body" }),
    ],
  });
  const groups = messageGroups(data, STATUS);
  assert.deepEqual(groups.recent.map((r) => r.msgId), ["new"]);
  assert.deepEqual(groups.older.map((r) => r.msgId), ["old"]);
  const markup = renderToStaticMarkup(UnansweredPanel({
    state: { data, error: null, loading: false, completedAt: NOW },
    status: STATUS,
    kind: "full",
    figures: unansweredFigures("full", false, data),
    showAll: true,
  }));
  assert.ok(markup.indexOf("recent body") < markup.indexOf("older body"), "recent rows come first");
  assert.match(markup, /<ol class="trail old-messages" id="old-messages">/);
  assert.ok(markup.indexOf("<ol class=\"trail old-messages\"") < markup.indexOf("older body"));
});

// ---- spec m10/R13: the pure parts of the shared one-line disclosure ----

test("the disclosure pairs its trigger and content ids without using the message id", () => {
  const a = expandableIds("inbox-msg", 0);
  const b = expandableIds("inbox-msg", 1);
  assert.deepEqual(a, { trigger: "inbox-msg-0-trigger", content: "inbox-msg-0-content" });
  assert.notEqual(a.trigger, a.content, "a control never points at itself");
  assert.notEqual(a.content, b.content, "two rows never share a content id");
  assert.notEqual(a.trigger, b.trigger);
  // the pairing is a pure function of the scope and the row position, so a re-render keeps it and an
  // opaque message id (which may hold anything) never becomes a DOM id
  assert.deepEqual(expandableIds("inbox-msg", 0), a);
  for (const id of Object.values(a)) assert.match(id, /^[A-Za-z0-9_-]+$/);
  // the expanded state is a pure toggle with the two ARIA values
  assert.equal(nextExpanded(false), true);
  assert.equal(nextExpanded(true), false);
  assert.equal(ariaExpanded(false), "false");
  assert.equal(ariaExpanded(true), "true");
});

test("Unanswered shows its rows and figures whenever the inbox read returns them, with or without a verdict", () => {
  // Task 7 review 1 m4, Unanswered half: the Unanswered region's body depends on the unanswered half of
  // the read alone. A read whose Needs you half is empty still lists its messages and prints its figures.
  const noVerdicts = inbox({
    messages: [message({ msg_id: "m1" }), message({ msg_id: "m2", project_id: null })],
    more: 2,
    hidden_old: 5,
  });
  assert.deepEqual(noVerdicts.open_verdicts.items, []);
  assert.deepEqual(verdictRows(noVerdicts, STATUS), { pending: [], blocks: [] });
  assert.deepEqual(waitingReading(noVerdicts), { value: "0", unit: "waiting", waiting: false, known: true });
  assert.deepEqual(messageRows(noVerdicts, STATUS).map((r) => r.msgId), ["m1", "m2"]);
  assert.deepEqual(unansweredFigures("full", false, noVerdicts),
    { recent: "2", older: "0", hiddenOld: "5", more: "2" });
  // and the reverse: a read with verdicts and no messages still shows Needs you and prints the figures
  const noMessages = inbox({ items: [verdict({ msg_id: "v1", kind: "pending", updated_at: NOW - 60 })] });
  assert.deepEqual(messageRows(noMessages, STATUS), []);
  assert.deepEqual(unansweredFigures("full", false, noMessages),
    { recent: "0", older: "0", hiddenOld: "0", more: "0" });
  assert.equal(verdictRows(noMessages, STATUS).pending.length, 1);
});

// ---- the component sources, as far as a node test can read them ----
//
// Node refuses a `.tsx` import (`ERR_UNKNOWN_FILE_EXTENSION`, measured in Task 8), so the markup is
// pinned as source text. The rendered geometry, the focus ring and the expanded state in a browser are
// the Task 12 row's, which the pm and the behavior verifier run.
const INBOX_SOURCE = readFileSync(new URL("../src/components/inbox.tsx", import.meta.url), "utf8");
const EXPAND_SOURCE = readFileSync(new URL("../src/components/expandable-text.tsx", import.meta.url), "utf8");
const APP_SOURCE = readFileSync(new URL("../src/App.tsx", import.meta.url), "utf8");
const CSS_SOURCE = readFileSync(new URL("../src/app.css", import.meta.url), "utf8");

function stripComments(source: string): string {
  // comments out, runs of whitespace collapsed: the markup is pinned as text, so a JSX line break is not
  // a difference the rule cares about
  return source.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "").replace(/\s+/g, " ");
}

test("the disclosure is one button with aria-expanded/aria-controls and a separate escaped body", () => {
  const markup = stripComments(EXPAND_SOURCE);
  assert.match(markup, /aria-expanded=\{ariaExpanded\(expanded\)\}/);
  assert.match(markup, /aria-controls=\{props\.ids\.content\}/);
  // the body element exists in every state, so the control never points at a missing id, and the full
  // body is a React text node, never parsed as HTML
  assert.match(markup,
    /<p className="expand-full" id=\{props\.ids\.content\} hidden=\{!expanded\}> \{text\} <\/p>/);
  assert.equal(/dangerouslySetInnerHTML|innerHTML|DOMParser/.test(markup), false);
  // the one-line trigger is the button itself, and the click is the pure toggle
  assert.match(markup, /className="expand-trigger"/);
  assert.match(markup, /onClick=\{\(\) => setExpanded\(nextExpanded\(expanded\)\)\}/);
  assert.match(markup, /<span className="expand-line">\{text\}<\/span>/);
});

test("Needs you shows both verdict kinds from the shared read, and the age toggles moved to the top panel", () => {
  const needs = INBOX_SOURCE.slice(INBOX_SOURCE.indexOf("export function NeedsYouPanel"),
    INBOX_SOURCE.indexOf("function Message("));
  // R3.1 Task 12 fix 3 (D5): the mockup's block is the asked line of the first pending verdict, the
  // open-blocks note and the "Show <project> on the floor" button; the remaining pending verdicts and
  // every returned block stay listed under it, so no returned row is hidden behind the reading.
  assert.match(needs, /const first = oldestPending\(r\.pending\);/);
  assert.match(needs, /<p className="asked">/);
  assert.match(needs, /<p className="blocks">\{props\.blocks\}<\/p>/);
  assert.match(needs, /\{"Show "\}<LabelText text=\{first\.project\} \/>\{" on the floor"\}/);
  assert.match(needs, /\{` in `\}<LabelText text=\{first\.project\} \/>\{"\."\}/);
  assert.match(needs, /rows\(props\.kind\) && rest\.length > 0 \? \(/);
  assert.match(needs, /rows\(props\.kind\) && r\.blocks\.length > 0 \? \(/);
  assert.match(needs, /\{rest\.map\(\(row, i\) => \(/);
  assert.match(needs, /\{r\.blocks\.map\(\(row, i\) => \(/);
  // R3: a block's sender only. The page never renders the requester as a separate party.
  assert.equal(/requester/i.test(stripComments(needs)), false);
  // R11: verdicts never follow the unanswered age toggle, so the panel takes no show-all flag
  assert.equal(/showAll|view\.old/.test(needs), false);
  const unanswered = INBOX_SOURCE.slice(INBOX_SOURCE.indexOf("export function UnansweredPanel"));
  assert.match(unanswered, /rows\(props\.kind\)\s*\? messageGroups\(props\.state\.data, props\.status\)\s*: \{ recent: \[\], older: \[\] \}/);
  // both regions take the shared project-label map, never a second name map
  assert.match(needs, /verdictRows\(props\.state\.data, props\.status\)/);
  assert.match(unanswered, /messageGroups\(props\.state\.data, props\.status\)/);
  // the older rows are their own group after the recent ones, as the mockup's #old-messages block
  assert.match(unanswered, /<ol className="trail old-messages" id="old-messages">/);
  // the message body is the shared escaped disclosure, with the id pair of its row
  assert.match(INBOX_SOURCE, /<ExpandableText ids=\{props\.ids\} text=\{r\.body\} \/>/);
  assert.match(unanswered, /ids=\{expandableIds\("inbox-msg", i\)\}/);
  // the page reads the wait and the figures from the pure helpers, and only Unanswered gets showAll
  // (Task 9 review 1 B2: this line was inside the comment above it, so mutant X1 — App passing
  // `"full", false` — survived every test. The pure `waitingFigure` test cannot see the wiring.)
  assert.match(APP_SOURCE, /waitingFigure\(states\.needs\.kind, states\.needs\.stale, panels\.inbox\.data\)/);
  assert.match(APP_SOURCE, /unansweredFigures\(states\.unanswered\.kind, states\.unanswered\.stale, panels\.inbox\.data\)/);
  assert.match(APP_SOURCE, /<UnansweredPanel[^>]*showAll=\{view\.old\}/);
  // the panel's own props (its callback holds a `=>`, so the slice runs to the closing `/>` line)
  const needsAt = APP_SOURCE.indexOf("<NeedsYouPanel");
  assert.ok(needsAt >= 0, "the Needs you panel is rendered");
  const needsCall = APP_SOURCE.slice(needsAt, APP_SOURCE.indexOf("/>", needsAt));
  assert.equal(/showAll/.test(needsCall), false, "Needs you takes no age flag");
  // Task 12 fix 3 (D5): the panel gets the open-blocks note and the Floor it may jump into
  assert.match(needsCall, /blocks=\{openBlocksCopy\(/);
  assert.match(needsCall, /floor=\{floor\}/);
  // Task 12 fix 10: the interim panel module is deleted, so no body can be reintroduced there
  assert.equal(existsSync(new URL("../src/panels.tsx", import.meta.url)), false, "the interim panels module is gone");
});

test("the reading is labelled by the visible line above it, and a not-migrated read says so in the body", () => {
  // Task 9 review 1 m5: ARIA 1.2 forbids naming the generic role, so an `aria-label` on a role-less span is
  // ignored by most screen readers and the one display figure has no accessible name. The name is now
  // visually hidden text inside the line, in front of the figure, so it reads in order.
  // R3.1 Task 12 fix 3 (D5): the visible "Waiting for your verdict" line above the figure is its label,
  // so the figure needs no visually hidden duplicate
  assert.match(INBOX_SOURCE, /<p className="lede">Waiting for your verdict<\/p>/);
  assert.equal(/visually-hidden/.test(INBOX_SOURCE), false, "no hidden duplicate label");
  assert.equal(/aria-label/.test(stripComments(INBOX_SOURCE)), false, "no aria-label in the inbox markup");
  // the reading line is still the one element the amber gate reads
  assert.match(INBOX_SOURCE,
    /<p className="reading-line" data-waiting=\{f\.waiting \? "true" : "false"\} data-known=\{f\.known \? "true" : "false"\}>/);
  // Task 9 review 1 B1: the line in place of the empty claim. `region-state.ts` keeps a not-migrated Needs
  // you out of its empty state, and the panel prints why instead of a claim the read never made.
  assert.match(INBOX_SOURCE, /props\.state\.data\?\.open_verdicts\.not_migrated === true/);
  assert.match(INBOX_SOURCE, /<p className="annotation">\{NOT_MIGRATED_COPY\}<\/p>/);
  // Task 9 review 2 n1: the *whole* gate is pinned, not only its two pieces, because a gate that never
  // opens leaves both pieces in the source while the line disappears from the page (mutant Y1: `notMigrated
  // ?` -> `false ?`, which survived every Task 9 test). The copy itself is pinned as a value, so a
  // rewording cannot pass as the same line either. The constant lives in the `.tsx` module node cannot
  // import, so its declared value is read out of the source text and compared with the literal.
  assert.match(stripComments(INBOX_SOURCE),
    /\{notMigrated \? <p className="annotation">\{NOT_MIGRATED_COPY\}<\/p> : null\}/);
  const declared = /export const NOT_MIGRATED_COPY = "([^"]*)";/.exec(INBOX_SOURCE);
  assert.ok(declared !== null, "the copy is one exported constant");
  assert.equal(declared[1], "Verdicts: not read (ledger not migrated)");
});

// ---- R3.1 Task 12 fix 3 (D5, D6): the head chip, the open-blocks note and the message row form ----

test("the Needs you chip and the open-blocks note count the returned rows, and an unread read says '…'", () => {
  const data = inbox({
    items: [
      verdict({ msg_id: "v1", kind: "pending" }),
      verdict({ msg_id: "v2", kind: "pending" }),
      verdict({ msg_id: "b1", kind: "block" }),
    ],
  });
  assert.equal(needsChip("full", false, data), "2 pending verdicts");
  assert.equal(openBlocksCopy("full", false, data), `Open blocks: 1. ${READ_ONLY_NOTE}`);
  // one pending reads singular, and none reads zero
  assert.equal(needsChip("full", false, inbox({ items: [verdict({ msg_id: "v1", kind: "pending" })] })),
    "1 pending verdict");
  assert.equal(needsChip("empty", false, inbox()), "0 pending verdicts");
  assert.equal(openBlocksCopy("empty", false, inbox()), `Open blocks: 0. ${READ_ONLY_NOTE}`);
  // an unread or superseded region is "…", never a zero, and an unread verdict queue is unknown too
  for (const kind of ["loading", "error", "cached", "no-token"] as RegionKind[]) {
    assert.equal(needsChip(kind, false, data), "… pending verdicts", kind);
    assert.equal(openBlocksCopy(kind, false, data), `Open blocks: …. ${READ_ONLY_NOTE}`, kind);
  }
  assert.equal(needsChip("full", true, data), "… pending verdicts");
  assert.equal(needsChip("full", false, inbox({ items: [verdict({ msg_id: "v1", kind: "pending" })], not_migrated: true })),
    "… pending verdicts");
});

test("a message row says whether the ledger's own reply state is stale, and carries its project id", () => {
  const rows = messageRows(inbox({
    messages: [
      message({ msg_id: "m1", state: "stale" }),
      message({ msg_id: "m2", state: "seen" }),
      message({ msg_id: "m3", state: "STALE" }),
    ],
  }), STATUS);
  assert.deepEqual(rows.map((r) => r.stale), [true, false, true]);
  assert.deepEqual(rows.map((r) => r.projectId), ["p", "p", "p"]);
  // a verdict row carries the project id the "Show <project> on the floor" button needs
  const verdicts = verdictRows(inbox({ items: [verdict({ msg_id: "v1", kind: "pending", project_id: null })] }), STATUS);
  assert.equal(verdicts.pending[0].projectId, null);
  assert.equal(verdicts.pending[0].project, "No project");
});

test("an unanswered row draws the mockup's stale chip, and the trail keeps the spine form", () => {
  // docs/design/r3-1-final.html line 441: the `stale` chip sits after the recipient.
  assert.match(INBOX_SOURCE, /\{r\.stale \? <span className="chip chip--wait">stale<\/span> : null\}/);
  // the trail is the mockup's spine (line 435): a left rule and padding, not a top border per row
  const trail = /\.trail > li \{([^}]*)\}/.exec(CSS_SOURCE);
  assert.ok(trail !== null, "the trail row has its own rule");
  assert.match(trail[1], /border-left: 1px solid var\(--border-strong\)/);
  assert.equal(/border-top/.test(trail[1]), false, "the rows are not separated by top borders");
  // the chip's tint is the amber one, and the message body takes the mockup's borderless row form
  assert.match(CSS_SOURCE, /\.trail \.chip--wait \{[\s\S]*?background: var\(--warning-soft\)/);
  assert.match(CSS_SOURCE, /\.trail \.expand-trigger \{[\s\S]*?border: 0/);
});

// ---- R3.1 Task 12 fix 9: the review 1 findings ----

test("the asked line names the oldest pending request by updated_at, the same one the reading dates (m7)", () => {
  const data = inbox({
    items: [
      verdict({ msg_id: "newer", kind: "pending", updated_at: NOW - 60 }),
      verdict({ msg_id: "oldest", kind: "pending", updated_at: NOW - 3 * 3600 }),
      verdict({ msg_id: "middle", kind: "pending", updated_at: NOW - 600 }),
    ],
  });
  const rows = verdictRows(data, STATUS);
  // the server's order is created_at order, which need not be updated_at order
  assert.deepEqual(rows.pending.map((r) => r.msgId), ["newer", "oldest", "middle"]);
  assert.equal(oldestPending(rows.pending)?.msgId, "oldest");
  // the reading dates the same request
  assert.deepEqual(waitingReading(data), { value: "3", unit: "hours", waiting: true, known: true });
  // a missing timestamp never replaces a known one, and with none at all the first row is the fallback
  const unknown = verdictRows(inbox({
    items: [
      verdict({ msg_id: "unknown", kind: "pending", updated_at: null }),
      verdict({ msg_id: "known", kind: "pending", updated_at: NOW - 30 }),
    ],
  }), STATUS);
  assert.equal(oldestPending(unknown.pending)?.msgId, "known");
  const none = verdictRows(inbox({
    items: [
      verdict({ msg_id: "a", kind: "pending", updated_at: null }),
      verdict({ msg_id: "b", kind: "pending", updated_at: null }),
    ],
  }), STATUS);
  assert.equal(oldestPending(none.pending)?.msgId, "a");
  assert.equal(oldestPending([]), null);
  // the component asks the helper, and lists the others in their returned order
  const needs = stripComments(INBOX_SOURCE);
  assert.match(needs, /const first = oldestPending\(r\.pending\);/);
  assert.match(needs, /r\.pending\.filter\(\(row\) => row !== first\)/);
});
