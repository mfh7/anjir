// R3.1 Task 7 fix 1 (review 1 B3, m6): the seam surface and the reduced-motion off switch, pinned
// against the stylesheet source. No stylesheet test existed for CSS rules, so this one reads
// `ui/src/app.css` and asserts the two rules the review named. The browser rows of Task 12 still check
// the rendered result (a gutter at 360/900/1400 px, no seam-coloured frame inside the card, and the
// press not moving under prefers-reduced-motion).
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const RAW = readFileSync(new URL("../src/app.css", import.meta.url), "utf8");
const CSS = RAW.replace(/\/\*[\s\S]*?\*\//g, "");

// Every top-level `@media` block, as its prelude and its body.
function atBlocks(): Array<{ prelude: string; body: string }> {
  const out: Array<{ prelude: string; body: string }> = [];
  let i = 0;
  while (i < CSS.length) {
    const at = CSS.indexOf("@", i);
    if (at < 0) break;
    const open = CSS.indexOf("{", at);
    if (open < 0) break;
    let depth = 0;
    let j = open;
    for (; j < CSS.length; j++) {
      if (CSS[j] === "{") depth += 1;
      else if (CSS[j] === "}") {
        depth -= 1;
        if (depth === 0) break;
      }
    }
    out.push({ prelude: CSS.slice(at, open).trim(), body: CSS.slice(open + 1, j) });
    i = j + 1;
  }
  return out;
}

// The stylesheet with every at-rule block removed, so only the unconditional rules remain.
const FLAT = (() => {
  let out = "";
  let i = 0;
  while (i < CSS.length) {
    const at = CSS.indexOf("@", i);
    if (at < 0) {
      out += CSS.slice(i);
      break;
    }
    out += CSS.slice(i, at);
    const open = CSS.indexOf("{", at);
    if (open < 0) break;
    let depth = 0;
    let j = open;
    for (; j < CSS.length; j++) {
      if (CSS[j] === "{") depth += 1;
      else if (CSS[j] === "}") {
        depth -= 1;
        if (depth === 0) break;
      }
    }
    i = j + 1;
  }
  return out;
})();

// Split a selector list on the commas that separate selectors, never on a comma inside a quoted
// attribute value (`.runs-table td[data-label="Slice, phase"]`) or inside parentheses. Without this a
// selector list like the runs token-column rule is read as four broken names and cannot be matched.
function splitSelectors(selectorList: string): string[] {
  const out: string[] = [];
  let depth = 0;
  let quote: string | null = null;
  let start = 0;
  for (let i = 0; i < selectorList.length; i++) {
    const ch = selectorList[i];
    if (quote !== null) {
      if (ch === quote) quote = null;
      continue;
    }
    if (ch === '"' || ch === "'") { quote = ch; continue; }
    if (ch === "(") depth += 1;
    else if (ch === ")") depth -= 1;
    else if (ch === "," && depth === 0) { out.push(selectorList.slice(start, i).trim()); start = i + 1; }
  }
  out.push(selectorList.slice(start).trim());
  return out;
}

// The declarations of every rule whose selector list holds `selector`, in source order.
function rules(selector: string, css = FLAT): string[] {
  const out: string[] = [];
  for (const m of css.matchAll(/([^{}]+)\{([^{}]*)\}/g)) {
    const names = splitSelectors(m[1]);
    if (names.includes(selector)) out.push(m[2]);
  }
  return out;
}

function decl(body: string, name: string): string | null {
  const m = new RegExp(`(?:^|;)\\s*${name}\\s*:\\s*([^;]+)`).exec(body);
  return m === null ? null : m[1].trim();
}

test("the gutter is outside the surface and the surface itself has no padding (review 1 B3)", () => {
  // DESIGN.md Spacing: "The page is one `--card` surface with a 1px `--border` edge, cut into panels by
  // 1px seams." The gutter is the page wrapper's, so it is the existing --gutter variable on body.
  const body = rules("body");
  assert.ok(body.length >= 1, "body has a rule");
  assert.equal(decl(body[0], "padding"), "var(--gutter)");
  assert.equal(decl(body[0], "margin"), "0");
  // the surface keeps no padding of its own: its only fill is the 1px seam gap over --border
  const surface = rules(".console");
  assert.ok(surface.length >= 1, "console has a rule");
  assert.equal(decl(surface[0], "padding"), "0");
  assert.equal(decl(surface[0], "gap"), "1px");
  assert.equal(decl(surface[0], "background"), "var(--border)");
  assert.equal(decl(surface[0], "border"), "1px solid var(--border)");
  assert.deepEqual(surface.map((r) => decl(r, "padding")), surface.map(() => "0"),
    "no later .console rule reintroduces padding");
  // and no width media query raises it into a painted band either
  for (const block of atBlocks()) {
    for (const r of rules(".console", block.body)) {
      assert.equal(decl(r, "padding"), "0", `padding reappears in ${block.prelude}`);
    }
  }
  // the three gutter widths are the tokens DESIGN.md names
  assert.match(CSS, /--gutter:\s*16px/);
  assert.match(CSS, /--gutter:\s*24px/);
  assert.match(CSS, /--gutter:\s*40px/);
  // every panel inside the surface is the card colour, so the 1px gaps are the only seams
  for (const selector of [".top", ".banner-row", ".footer", ".region"]) {
    const painted = rules(selector).filter((r) => decl(r, "background") !== null);
    assert.ok(painted.length >= 1, `${selector} paints the card`);
    for (const r of painted) assert.equal(decl(r, "background"), "var(--card)");
  }
});

test("a room summary draws its focus ring inset against the seam (Task 8 review 1 B1)", () => {
  // DESIGN.md Controls/States: the ring is 2px --ring at offset 2px, and at offset -3px "for what sits
  // edge to edge with a seam (strip cells, room summaries, a region that takes focus itself ...) so no
  // neighbour paints over it". A room is the same 1px seam grid as the surface, so its summary is one
  // of those targets, not a control inside panel padding.
  const roomSummary = rules(".room > summary:focus-visible");
  assert.equal(roomSummary.length, 1, "exactly one .room > summary:focus-visible rule");
  assert.equal(decl(roomSummary[0], "outline"), "2px solid var(--ring)");
  assert.equal(decl(roomSummary[0], "outline-offset"), "-3px");
  // the positive control: the strip cell already has the inset ring, and the generic summary rule keeps
  // the 2px offset for the controls that do sit inside panel padding
  assert.equal(decl(rules(".cell:focus-visible")[0], "outline-offset"), "-3px");
  assert.equal(decl(rules("summary:focus-visible")[0], "outline-offset"), "2px");
});

test("a chip carries the chip shape wherever it is drawn (Task 8 review 1 m4, review 2 n3)", () => {
  // DESIGN.md Spacing: chips are padding, a 1px edge and a 4px radius. The strip's `refused` chip and
  // the room's live chip are the same chip, so the shape is one unscoped rule and the variants only
  // recolour it. Review 2 n3: the refused chip's edge is the destructive colour too, so its shape is not
  // half the base chip and half the default edge (the base edge is --border-strong).
  const chip = rules(".chip");
  assert.equal(chip.length, 1, "one base .chip rule");
  assert.equal(decl(chip[0], "padding"), "0 6px");
  assert.equal(decl(chip[0], "border"), "1px solid var(--border-strong)");
  assert.equal(decl(chip[0], "border-radius"), "4px");
  // the strip's refused chip adds colour, not a second shape: the width, the style and the radius stay
  // the base rule's, and the edge colour follows the text and ground it already recolours
  const bad = rules(".cell .chip--bad");
  assert.equal(bad.length, 1, "the refused chip recolours the base shape");
  assert.equal(decl(bad[0], "border"), null, "the strip chip does not re-declare the shape");
  assert.equal(decl(bad[0], "border-color"), "var(--destructive)");
  assert.equal(decl(bad[0], "color"), "var(--destructive)");
  // the room's live chip does the same with the success colour
  assert.equal(decl(rules(".room .chip--ok")[0], "border-color"), "var(--success)");
});

// One parsed rule: its selector list and its declarations.
type Rule = { selects: string[]; decls: Array<{ name: string; value: string }> };

function parseDecls(body: string): Array<{ name: string; value: string }> {
  return body.split(";").map((s) => s.trim()).filter((s) => s !== "").map((d) => {
    const at = d.indexOf(":");
    return { name: d.slice(0, at).trim(), value: d.slice(at + 1).trim() };
  });
}

function parseRules(css: string): Rule[] {
  return [...css.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map((m) => ({
    selects: splitSelectors(m[1]).filter((s) => s !== ""),
    decls: parseDecls(m[2]),
  }));
}

// The reset selector that reaches the same elements a rule selector does: the universal selector for a
// plain element, and the matching pseudo-element tree for `::before` / `::after` (a universal selector
// does not match a pseudo-element, so `*` cannot stand in for either).
function resetSelectorFor(selector: string): string {
  const pseudo = /(?:^|[^:]):{1,2}(before|after)\b/.exec(selector);
  return pseudo === null ? "*" : `*::${pseudo[1]}`;
}

// The reduced-motion reset the cascade rule needs: a declaration of `prop: none !important` on `selector`.
const RESET = /^none\s*!important$/;
function resets(rules: Rule[], selector: string, prop: string): boolean {
  return rules.some((r) => r.selects.includes(selector)
    && r.decls.some((d) => d.name === prop && RESET.test(d.value)));
}

test("the reduced-motion block beats every more specific animation rule (review 2 N1)", () => {
  // DESIGN.md Motion: "Background colour over --dur-short ... the 1px press. ... Under
  // prefers-reduced-motion: reduce all of it stops." A media query adds no specificity, so the reset
  // has to win the cascade against the rules it turns off: assert the reset the cascade needs, not the
  // presence of a string. This test fails on a block whose declarations lack `!important` (the reset
  // then loses to `button` at (0,0,1) and to `button:active:not(:disabled)` at (0,2,1)).
  const block = atBlocks().find((b) => /prefers-reduced-motion:\s*reduce/.test(b.prelude));
  assert.ok(block !== undefined, "there is a reduced-motion block");
  const resetRules = parseRules(block.body);
  assert.ok(resetRules.length > 0, "the reduced-motion block holds a rule");

  // 1. every declaration in the block is `!important`, and it touches motion only
  for (const rule of resetRules) {
    for (const d of rule.decls) {
      assert.match(d.value, /!important$/, `${rule.selects.join(", ")} { ${d.name}: ${d.value} } is not !important`);
      assert.ok(["transition", "animation", "transform"].includes(d.name),
        `${d.name} is not a motion property, so the block would change more than motion`);
    }
  }

  // 2. the block resets each motion property where the page animates something
  assert.ok(resets(resetRules, "*", "transition"), "the block resets transition on *");
  assert.ok(resets(resetRules, "*::before", "transition"), "the block resets transition on *::before");
  assert.ok(resets(resetRules, "*::after", "transition"), "the block resets transition on *::after");
  assert.ok(resets(resetRules, "*", "animation"), "the block resets animation on *");
  assert.ok(resets(resetRules, "*:active", "transform"), "the block resets the press transform on *:active");

  // 3. every rule outside the block that animates is covered by such a reset
  const outside: Rule[] = [
    ...parseRules(FLAT),
    ...atBlocks().filter((b) => !/prefers-reduced-motion:\s*reduce/.test(b.prelude)).flatMap((b) => parseRules(b.body)),
  ];
  let animated = 0;
  let press = 0;
  for (const rule of outside) {
    for (const prop of ["transition", "animation"]) {
      if (!rule.decls.some((d) => d.name === prop)) continue;
      for (const selector of rule.selects) {
        animated += 1;
        const need = resetSelectorFor(selector);
        assert.ok(resets(resetRules, need, prop),
          `${selector} declares ${prop} outside the block, so the block must reset ${prop} on ${need}`);
      }
    }
    // the 1px press is a transform, not a transition, so it needs its own reset
    if (rule.selects.some((s) => s.includes(":active")) && rule.decls.some((d) => d.name === "transform")) {
      press += 1;
      assert.ok(resets(resetRules, "*:active", "transform"),
        `${rule.selects.join(", ")} declares transform under :active outside the block, so the block must reset it on *:active`);
    }
  }
  // the loops above are not vacuous: the page really does animate and press outside the block
  assert.ok(animated > 0, "some rule outside the block declares a transition or an animation");
  assert.ok(press > 0, "some rule outside the block declares a transform under :active");
});

test("the wait reading is amber only while something waits, and its unit is Sans (Task 9, R11/R12)", () => {
  // DESIGN.md Signature: the reading is Plex Mono at display size, tracking -0.04em, line-height 1, and
  // its unit is Sans at xl. DESIGN.md Colour use: amber marks what waits on a person, so the colour is
  // gated on the waiting state and an unread figure ("…") stays in --foreground-2.
  const reading = rules(".reading");
  assert.equal(reading.length, 1, "one .reading rule");
  assert.equal(decl(reading[0], "font-size"), "48px");
  assert.equal(decl(reading[0], "letter-spacing"), "-0.04em");
  assert.equal(decl(reading[0], "line-height"), "1");
  const unit = rules(".reading-line .unit");
  assert.equal(unit.length, 1, "one unit rule");
  assert.equal(decl(unit[0], "font-family"), "var(--font-sans)");
  assert.equal(decl(unit[0], "font-size"), "23px");
  // the amber is on the waiting state alone; the base reading rule declares no colour of its own
  const waiting = atBlocks().find((b) => /min-width:\s*72rem/.test(b.prelude));
  assert.ok(waiting !== undefined, "the 72rem block exists");
  assert.equal(decl(rules(".reading", waiting.body)[0], "font-size"), "72px");
  const amber = rules('.reading-line[data-waiting="true"] .reading');
  assert.equal(amber.length, 1, "the amber reading rule is gated on the waiting state");
  assert.equal(decl(amber[0], "color"), "var(--warning)");
  // the reading line itself names the second ink, so "…" is never amber
  assert.equal(decl(rules(".reading-line")[0], "color"), "var(--foreground-2)");
});

test("the one-line disclosure is a 44px button that wraps, never a clipped nowrap label (Task 9, R13)", () => {
  // DESIGN.md Controls: disclosure rows are 44px real. DESIGN.md Layout/Not allowed: text that grows must
  // wrap and no control label may be `nowrap`; the single-line preview is a line clamp, so enlarged text
  // grows the button instead of clipping it.
  const trigger = rules(".expand-trigger");
  assert.equal(trigger.length, 1, "one .expand-trigger rule");
  assert.equal(decl(trigger[0], "min-height"), "44px");
  assert.equal(decl(trigger[0], "width"), "100%");
  const line = rules(".expand-line");
  assert.equal(line.length, 1, "one .expand-line rule");
  assert.equal(decl(line[0], "white-space"), null, "the preview is not a nowrap label");
  assert.equal(decl(line[0], "-webkit-line-clamp"), "1");
  // the expanded body is the full wrapped text, never clipped
  const full = rules(".expand-full");
  assert.equal(full.length, 1, "one .expand-full rule");
  assert.equal(decl(full[0], "overflow-wrap"), "anywhere");
  // no rule on the whole sheet hides an overflow the text should wrap into
  const nowrap = [...FLAT.matchAll(/([^{}]+)\{([^{}]*)\}/g)]
    .filter((m) => /white-space\s*:\s*nowrap/.test(m[2]))
    .map((m) => m[1].trim());
  // the only nowrap is the visually-hidden utility, which draws no control label, the run id (Task 12
  // fix 2), a fixed token in the runs table that must never wrap, the strip's figure label/value
  // (Task 12 fix 5), data tokens that must never split inside the word, the runs table's Time lines and
  // Slice/phase head (Task 12 fix 7), measured data tokens and a column head rather than control labels,
  // and the ledger table's column heads (Task 13 fix 11, mockup line 333), which are heads and not control
  // labels; no control label is nowrap
  assert.deepEqual(nowrap.filter((s) => !s.includes("visually-hidden") && !s.includes("live-region")
    && !s.includes(".run-id") && !s.includes(".cell .figures dt") && !s.includes(".cell .figures dd")
    && !s.includes('data-label="Time"') && !s.includes(".runs-table th:nth-child(2)")
    && !s.includes(".ledger-table th")), []);
});

test("the runs records restack by the panel's own 40rem container, hiding no field (Task 10, R12/RF5)", () => {
  // R12/DESIGN.md Layout: "The runs table restacks into labelled records when its own panel is under 40rem
  // (container query), so larger text restacks it too. A media query in rem would not: media queries ignore
  // the root font size." So the panel is a size container and the restack is an `@container` block, never a
  // width media query, and the restacked record is a two-column grid whose labelled cells carry their heads.
  assert.equal(decl(rules(".runs")[0], "container-type"), "inline-size");
  assert.equal(decl(rules(".runs")[0], "container-name"), "runs");
  const restacks = atBlocks().filter((b) => /@?container\s+runs/.test(b.prelude));
  assert.equal(restacks.length, 1, "exactly one runs container block");
  assert.match(restacks[0].prelude, /max-width:\s*39\.99rem/);
  // the restack is not reachable from any width media query: rem media queries ignore the root font size
  for (const block of atBlocks()) {
    if (!/min-width|max-width/.test(block.prelude) || /container/.test(block.prelude)) continue;
    assert.equal(/\.runs-table/.test(block.body), false, `the restack leaked into ${block.prelude}`);
  }
  // the record is a two-column grid, and every cell shows its own label
  const record = rules(".runs-table tr", restacks[0].body);
  assert.ok(record.length >= 1, "the restacked row is a grid");
  const grid = record.find((r) => decl(r, "grid-template-columns") !== null);
  assert.ok(grid !== undefined, "the record grid is declared");
  assert.equal(decl(grid, "grid-template-columns"), "repeat(2, minmax(0, 1fr))");
  assert.equal(decl(rules(".runs-table td::before", restacks[0].body)[0], "content"), "attr(data-label)");
  // the identity cell spans both columns and drops the group label rather than repeating it
  assert.equal(decl(rules('.runs-table td[data-span="full"]', restacks[0].body)[0], "grid-column"), "1 / -1");
  assert.equal(decl(rules('.runs-table td[data-span="full"]::before', restacks[0].body)[0], "content"), "none");
  // D7: the wide form right-aligns the time; the record form reads left to right like every other field
  assert.equal(decl(rules(".runs-table .r", restacks[0].body)[0], "text-align"), "left");
  // the wide table still wraps text rather than clipping it, and the run id is a measured mono id
  assert.equal(decl(rules(".region td")[0], "overflow-wrap"), "anywhere");
  // a refused record is the one tinted row, on the destructive ground (DESIGN.md Colour use)
  assert.equal(decl(rules(".runs-table tr.run--refused td")[0], "background"), "var(--destructive-soft)");
  // the chip variants recolour the one base shape and add no second shape
  for (const [selector, colour] of [["runs .chip--ok", "--success"], ["runs .chip--bad", "--destructive"]] as const) {
    const rule = rules("." + selector);
    assert.equal(rule.length, 1, selector);
    assert.equal(decl(rule[0], "border-radius"), null, selector);
    assert.equal(decl(rule[0], "border-color"), `var(${colour})`, selector);
  }
});

test("the wide runs table keeps a token whole in every column that holds one (Task 12 fix 1, F2/R12)", () => {
  // F2 (docs/evidence/r3-1/t12-pm-gate.md "Safari by hand and finding F2"): the shared `.region td`
  // rule wraps with `overflow-wrap: anywhere`, which in this auto-layout table also drops every cell's
  // min-content width to about one character. At a 1037px panel the Result cell (one-line clamp, long
  // max-content) took about 600px and Run, Slice/phase, Project, Time and Stack fell to 25-68px, so
  // their tokens broke mid-word (`verdic`/`t-`/`guard`, `anj`/`ir`, `14.`/`2 m`, `containme`/`nt`).
  //
  // The token columns therefore take `break-word`: its soft breaks do not count toward min-content, so
  // each of those columns grows to its longest token and never splits one, while the table still fits
  // the panel. The Result cell keeps the shared `anywhere`, whose breaks do count toward min-content, so a
  // very long unbroken value there still wraps inside its cell instead of pushing the table wider than its
  // panel; it keeps the one-line clamp that stops it growing a second line and takes the remaining width.
  // (The identity cell's own rule is Task 12 fix 2, pinned in its test below; fix 1's claim that this rule
  // never splits a run id was wrong, because `break-word` still breaks an id at its hyphen.)
  const tokenColumns = [
    ".runs-table th",
    '.runs-table td[data-label="Run"]',
    '.runs-table td[data-label="Slice, phase"]',
    '.runs-table td[data-label="Time"]',
  ];
  for (const selector of tokenColumns) {
    const declared = rules(selector).map((r) => decl(r, "overflow-wrap")).filter((v) => v !== null);
    assert.deepEqual(declared, ["break-word"], `${selector} wraps with break-word, never anywhere`);
  }
  // the shared rule keeps `anywhere` (the long-unbroken-value safety every other `.region` table keeps)
  assert.equal(decl(rules(".region th")[0], "overflow-wrap"), "anywhere");
  assert.equal(decl(rules(".region td")[0], "overflow-wrap"), "anywhere");
  // the Result cell keeps that safety; the identity cell's own rule is Task 12 fix 2, pinned below
  assert.deepEqual(rules('.runs-table td[data-label="Result"]')
    .map((r) => decl(r, "overflow-wrap")).filter((v) => v !== null), []);
  // and the Result cell still draws the shared one-line clamp on its expandable line
  assert.equal(decl(rules(".expand-line")[0], "-webkit-line-clamp"), "1");
});

test("the run id never wraps and the identity cell breaks only between words (Task 12 fix 2, F2/R12)", () => {
  // F2 residual (docs/evidence/r3-1/t12-pm-gate.md; the pm's check on live data at 1920px, a 1037px runs
  // panel, Safari and Edge): fix 1 left two breaks. (1) A run id is one fixed 14-character token
  // (`r-74f2f877f6f1`), and `break-word` still breaks it at its hyphen (`r-` / `74f2f877f6f1` in a 117px
  // Run column), so the token is nowrap and its column grows to fit it. DESIGN.md's "never nowrap" rule is
  // about a control label, not a data token; no control label takes this rule.
  const id = rules(".runs-table .run-id");
  assert.equal(id.length, 1, "exactly one rule holds a run id whole");
  assert.equal(decl(id[0], "white-space"), "nowrap");
  // (2) The identity cell inherited the shared `anywhere`, so model names and actor ids split inside a word
  // (`kenari/deepsee`/`k-v4-1-flash`, `claude-opus-5-`/`5`). It takes `break-word`: a seat name, actor name,
  // actor id or model name breaks only at a hyphen, slash or space, and inside a word only when that one word
  // is wider than the whole column. The shared `.actor-id` rule is `anywhere`, so the id follows the cell's
  // rule instead of splitting mid-word.
  const identity = [
    '.runs-table td[data-label="Seat, actor, model"]',
    ".runs-table .actor-id",
  ];
  for (const selector of identity) {
    assert.deepEqual(rules(selector).map((r) => decl(r, "overflow-wrap")).filter((v) => v !== null),
      ["break-word"], selector);
  }
  // Below the runs container's own 40rem the record restacks into two columns half the panel wide, so the
  // identity cell keeps the shared `anywhere` there: one word longer than the whole restacked cell must wrap
  // inside it rather than spill out of the grid track. The restack itself is unchanged.
  const restack = atBlocks().find((b) => /@?container\s+runs/.test(b.prelude));
  assert.ok(restack !== undefined, "the runs container block exists");
  assert.match(restack.prelude, /max-width:\s*39\.99rem/);
  for (const selector of identity) {
    assert.deepEqual(rules(selector, restack.body).map((r) => decl(r, "overflow-wrap")).filter((v) => v !== null),
      ["anywhere"], selector);
  }
  // and the other `.region` tables keep the shared `anywhere` every panel's long unbroken value relies on
  assert.equal(decl(rules(".region td")[0], "overflow-wrap"), "anywhere");
});

test("seat and actor names in the runs are Sans 500, and the actor id is the small muted line (Task 10 review 1 B1)", () => {
  // DESIGN.md Names: "One look per kind, everywhere on the page: … seat and actor names Sans 500 in ink;
  // model names Plex Mono in ink", and a configured actor's id is "the small actor id". The Floor gets the
  // weight through `.named > span:not(.lbl)`; Runs puts the names in `className="nm"` inside its own cells,
  // so the weight needs a runs rule or the names render at the `td`'s inherited 400 (Sans 400 = the model's
  // look, which DESIGN.md forbids).
  const names = rules(".runs-table .nm");
  assert.equal(names.length, 1, "exactly one .runs-table .nm rule");
  assert.equal(decl(names[0], "font-weight"), "500");
  // the id beside a configured name is mono, so it stays at 400 exactly as `.named > span.mono` does
  const id = rules(".runs-table .nm.mono");
  assert.equal(id.length, 1, "exactly one .runs-table .nm.mono rule");
  assert.equal(decl(id[0], "font-weight"), "400");
  // the small actor id rule reaches Runs as well as the desks: 12px muted ink that never overflows the
  // cell, at weight 400 (it is an id, not a name). One rule for both places, so the two cannot drift.
  const actorId = [...new Set([...FLAT.matchAll(/([^{}]+)\{([^{}]*)\}/g)]
    .filter((m) => m[1].split(",").map((s) => s.trim()).includes(".actor-id"))
    .map((m) => m[2]))];
  assert.equal(actorId.length, 1, "one unscoped .actor-id rule");
  assert.equal(decl(actorId[0], "font-size"), "12px");
  assert.equal(decl(actorId[0], "color"), "var(--muted-foreground)");
  assert.equal(decl(actorId[0], "overflow-wrap"), "anywhere");
  // Task 10 review 2 n1: the weight is declared, not inherited. An id is not a name, so it stays 400 even
  // where it follows a Sans 500 actor name (mutant N-4 raises it to 500 and this assertion kills it).
  assert.equal(decl(actorId[0], "font-weight"), "400");
  // and no scoped `.desk .actor-id` override is left behind to disagree with it
  assert.equal(rules(".desk .actor-id").length, 0, "the small id rule is not desk-only");
});

// ---- R3.1 Task 12 fix 5: the mockup's residuals of parts 1-2 ----

test("the Needs you button is as wide as its label and sits 16px under the note (fix 5, mockup lines 414-426)", () => {
  const go = rules(".needs .go");
  assert.equal(go.length, 1, "one rule places the Show <project> on the floor button");
  // the button is a flex child: without `align-self` it stretches across the rail; the mockup's inline
  // button is only as wide as its label
  assert.equal(decl(go[0], "align-self"), "flex-start");
  // the column gap is 8px, so an 8px margin gives the mockup's 16px (`--space-4`) above the button
  assert.equal(decl(go[0], "margin-top"), "8px");
});

test("the runs table keeps the identity column wide and Result narrow, with the labels in a grid (fix 5)", () => {
  // the mockup's two-column label grid (lines 550-578): the shared `.kv` rule already does it, so the
  // runs panel must not override it with a stacked flex column that puts Actor above its value
  assert.equal(rules(".runs-table .kv").length, 0, "the runs panel does not restack the label grid");
  assert.equal(decl(rules(".kv")[0], "grid-template-columns"), "max-content minmax(0, 1fr)");
  assert.equal(decl(rules(".kv > div")[0], "display"), "contents");
  // the reason stays one clamped muted line inside the narrow Result column
  assert.equal(decl(rules(".expand-line")[0], "-webkit-line-clamp"), "1");
});

// ---- R3.1 Task 12 fix 6: the last mockup residuals ----

test("the identity cell's first line sits on the row's top line (fix 6, mockup line 136)", () => {
  // the mockup resets the `dl` margin, so the Seat/Actor/Model block starts on the same top line as the
  // run id, slice, chip and time. Without the reset the browser's `1em` block margin pushes it down
  // (about 19 px in the pm's browser check).
  const kv = rules(".kv");
  assert.equal(kv.length, 1, "one .kv rule");
  assert.equal(decl(kv[0], "margin"), "0", "the dl margin is reset, so the first line is not pushed down");
});

test("the runs columns are content-driven, with the identity column on the remainder (fix 6, mockup lines 550-578)", () => {
  // Run and Time shrink to their content (`width: 1%` under an auto layout, never under the column's
  // min-content), Slice/phase takes a 7rem share so its head and a typical slice name stay on one line
  // (fix 7), Result is a narrow fixed share, and the identity column takes the remainder. A fixed layout
  // equalised the token columns and squeezed the identity column at a 1280 px window.
  assert.equal(decl(rules(".runs-table")[0], "table-layout"), "auto");
  for (const n of [1, 5]) {
    const col = rules(`.runs-table th:nth-child(${n})`);
    assert.equal(col.length, 1, `column ${n} has its own width rule`);
    assert.equal(decl(col[0], "width"), "1%", `column ${n} takes only what its content needs`);
  }
  // fix 7: Slice/phase is a fixed 7rem share (its head and a typical slice name on one line), so the
  // identity column keeps the remainder from the runs container's 40rem up
  assert.equal(decl(rules(".runs-table th:nth-child(2)")[0], "width"), "7rem");
  assert.equal(rules(".runs-table th:nth-child(3)").length, 0, "the identity column takes the remainder");
  assert.equal(decl(rules(".runs-table th:nth-child(4)")[0], "width"), "9rem", "Result is a narrow fixed share");
  // a long reason cannot inflate the Result column past that share
  assert.equal(decl(rules(".runs-table .expand-trigger")[0], "max-width"), "8rem");
  // the model, seat and actor-name values follow the identity cell's `break-word`, not the shared
  // `.kv dd` `anywhere`, so a model name breaks only at a hyphen, a slash or a space
  assert.equal(decl(rules(".runs-table .kv dd")[0], "overflow-wrap"), "break-word");
});

test("the floor grid paints no filler and seams fall only between rooms (fix 6, mockup lines 242-243)", () => {
  // the mockup's `.rooms` is the panel surface and each room draws its own 1px right/bottom shadow, so
  // the ragged end of the grid shows the card and a seam falls only between real rooms. The old 1px gap
  // over --border painted the empty tracks a muted grey (seen at 1920 light and 1440 dark).
  const rooms = rules(".rooms");
  assert.equal(rooms.length, 1, "one .rooms rule");
  assert.equal(decl(rooms[0], "background"), "var(--card)", "the empty tracks are the panel surface");
  assert.equal(decl(rooms[0], "gap"), null, "no seam gap paints the empty tracks");
  const room = rules(".room");
  assert.equal(room.length, 1, "one .room rule");
  assert.equal(decl(room[0], "box-shadow"), "1px 1px 0 var(--border)", "each room draws its own seam");
  assert.equal(decl(room[0], "background"), null, "the room stays transparent, so its seam is not covered");
});

test("the competence table restacks by its own 40rem container and fills the panel (Task 11, R12/RF5; fix 5)", () => {
  // R12/DESIGN.md Layout and the Components table: Competence "restacks into records under its own 40rem
  // container like the runs table". R3.1 Task 12 fix 5 removes the 42rem cap so the Actor (model) column
  // stays wide enough for "Name (model)" on one line at a 957px panel, as the mockup draws it.
  assert.equal(decl(rules(".competence")[0], "container-type"), "inline-size");
  assert.equal(decl(rules(".competence")[0], "container-name"), "competence");
  assert.equal(decl(rules(".competence-table")[0], "max-width"), "none");
  const restacks = atBlocks().filter((b) => /@?container\s+competence/.test(b.prelude));
  assert.equal(restacks.length, 1, "exactly one competence container block");
  assert.match(restacks[0].prelude, /max-width:\s*39\.99rem/);
  // a rem media query would ignore the root font size, so the restack never lives in one
  for (const block of atBlocks()) {
    if (!/min-width|max-width/.test(block.prelude) || /container/.test(block.prelude)) continue;
    assert.equal(/\.competence-table/.test(block.body), false, `the restack leaked into ${block.prelude}`);
  }
  // the record form is the runs table's shape: two columns, each cell's own `data-label`
  assert.equal(decl(rules(".competence-table tr", restacks[0].body).find((r) => decl(r, "grid-template-columns") !== null),
    "grid-template-columns"), "repeat(2, minmax(0, 1fr))");
  assert.equal(decl(rules(".competence-table td::before", restacks[0].body)[0], "content"), "attr(data-label)");
  // the actor head spans both columns and keeps its own name/id/tier words instead of a group label
  assert.equal(decl(rules('.competence-table th[scope="row"]', restacks[0].body)[0], "grid-column"), "1 / -1");
  // Task 13 fix 11: the ledger disclosure's table takes the same record shape, so its four nowrap heads
  // and 16px cell padding never overflow a 360px panel (R12)
  assert.equal(decl(rules(".ledger-table tr", restacks[0].body).find((r) => decl(r, "grid-template-columns") !== null),
    "grid-template-columns"), "repeat(2, minmax(0, 1fr))");
  assert.equal(decl(rules(".ledger-table td::before", restacks[0].body)[0], "content"), "attr(data-label)");
  // no column is hidden in the narrow form
  assert.equal(rules(".competence-table", restacks[0].body).some((r) => decl(r, "display") === "none"), false);
});

test("the competence statuses are a green chip, neutral ink and a muted absence (Task 11, R14)", () => {
  // DESIGN.md Colour use: "`proven` is the green chip, and `unproven`, `probation`, `retired` and "stale
  // evidence" are neutral words in ink, so `stale` never reads as the amber message chip." An absent cell
  // is its own look so "no evidence" never reads as a status. No competence rule takes the amber.
  const proven = rules(".competence .chip--ok");
  assert.equal(proven.length, 1, "one proven chip rule");
  assert.equal(decl(proven[0], "color"), "var(--success)");
  assert.equal(decl(proven[0], "border-color"), "var(--success)");
  // the chip reuses the one base shape and adds no second one
  assert.equal(decl(proven[0], "border-radius"), null);
  assert.equal(decl(rules(".cell-neutral")[0], "color"), "var(--foreground)");
  assert.equal(decl(rules(".cell-absent")[0], "color"), "var(--muted-foreground)");
  // nothing in the panel paints a status amber (amber marks what waits on a person, R12/DESIGN.md).
  // Task 12 fix 3 (D2) adds the strip's own `.cell--wait` amber, which is the waiting project cell rather
  // than a competence status, so this check reads the panel's own selectors only.
  const amberSelectors = [...FLAT.matchAll(/([^{}]+)\{([^{}]*)\}/g)]
    .filter((m) => /competence|ledger|select-/.test(m[1]) && /var\(--warning/.test(m[2]))
    .map((m) => m[1].trim());
  assert.deepEqual(amberSelectors, []);
  // and the two competence status looks themselves never take the amber
  for (const selector of [".cell-neutral", ".cell-absent", ".competence .chip--ok"]) {
    for (const body of rules(selector)) assert.equal(/var\(--warning/.test(body), false, selector);
  }
});

test("the ledger disclosure is a real 44px control, and the table keeps the mockup's right-aligned columns (D8)", () => {
  // DESIGN.md Controls: "disclosure rows, inputs and selects are 44px real" (not the 40px visual plus a hit
  // extension `::after`), and the ledger disclosure is one of those rows.
  assert.equal(decl(rules(".ledger-trigger")[0], "min-height"), "44px");
  assert.equal(decl(rules(".ledger-trigger")[0], "width"), "100%");
  // a control label never stops wrapping (DESIGN.md "Not allowed")
  assert.equal(decl(rules(".ledger-trigger")[0], "white-space"), null);
  // R3.1 Task 12 fix 4 (D8): the stack columns are right aligned, and a status word may wrap in its cell
  assert.equal(decl(rules(".competence-table .r")[0], "text-align"), "right");
  assert.equal(decl(rules(".competence-table thead .r")[0], "width"), "10rem");
  assert.equal(decl(rules(".competence-table td.r")[0], "white-space"), "normal");
  // the notes under the table are muted ink with a rule above them
  assert.equal(decl(rules(".comp-notes")[0], "border-top"), "1px solid var(--border)");
  assert.equal(decl(rules(".comp-notes")[0], "color"), "var(--muted-foreground)");
  // the Skill select and its popover are gone with the stack selection
  for (const selector of [".select-trigger", ".select-item", ".select-content", ".competence-controls"]) {
    assert.equal(rules(selector).length, 0, selector);
  }
});

test("competence names and models keep one look per kind (Task 11, DESIGN.md Names)", () => {
  // An actor name is Sans 500 in ink and a model is Plex Mono in ink: the weight is on the name spans only,
  // so a model inside the same head never renders at the name's weight (mutant: weight the whole head).
  const nm = rules(".competence-table .who .nm");
  assert.equal(nm.length, 1, "one actor-name weight rule");
  assert.equal(decl(nm[0], "font-weight"), "500");
  const mono = rules(".competence-table .who .mono");
  assert.equal(mono.length, 1, "one model weight rule");
  assert.equal(decl(mono[0], "font-weight"), "400");
  // Task 11 review 1 B1: the actor id in the row head is the one shared `.actor-id mono` look a desk and a
  // run already carry (DESIGN.md Names: "the same secondary line … so the actor in a run can be found in
  // Competence"), never a second look. Competence may only place it: the scoped rule declares layout and
  // nothing else, so a swapped-in `sub` class would be the only way to give it another font, size, colour
  // or weight, and `ui/test/competence.test.ts` fails that swap.
  const headId = rules(".competence-table .actor-head .actor-id");
  assert.equal(headId.length, 1, "one competence rule places the actor id");
  assert.equal(decl(headId[0], "display"), "block");
  for (const name of ["font-family", "font-size", "color", "font-weight"]) {
    assert.equal(decl(headId[0], name), null, `the competence actor id must not redeclare ${name}`);
  }
  // and no competence rule anywhere redeclares the id's look (`.actor-id` stays the one rule for it)
  const redeclared = [...FLAT.matchAll(/([^{}]+)\{([^{}]*)\}/g)]
    .filter((m) => m[1].includes(".actor-id") && !m[1].trim().startsWith(".actor-id"))
    .flatMap((m) => ["font-family", "font-size", "color", "font-weight"]
      .filter((name) => decl(m[2], name) !== null)
      .map((name) => `${m[1].trim()} { ${name} }`));
  assert.deepEqual(redeclared, [], "no competence rule gives the shared actor id a second look");
  // the actor head is a data row's first cell, not a column head: it reads at the body size in ink, so the
  // shared `.region th` xs muted column-head look does not turn a name into a label
  const head = rules(".competence-table .actor-head");
  assert.equal(head.length, 1, "one actor-head rule");
  assert.equal(decl(head[0], "font-size"), "14px");
  assert.equal(decl(head[0], "color"), "var(--foreground)");
});

// ---- R3.1 Task 12 fix 7: the mockup's one-line Time and Slice/phase columns ----

test("the Time column keeps a duration, 'not run' and the stack and tier lines on one line (fix 7)", () => {
  // The pm's check (Edge 1440 dark, live ledger) measured the Time column at 70 px: "not run" wrapped to
  // "not" / "run" and the muted "stack docs" to "stack" / "docs". The mockup keeps "not run" and every
  // duration on one line (docs/design/r3-1-final.html lines 556-576), and its right-aligned cell is nowrap
  // (line 337). The duration, the "stack <name>" and the "tier <level>" lines are measured data tokens, so
  // they take nowrap; the column keeps `width: 1%`, so its min-content is now exactly their one-line width
  // and the identity column keeps the remainder.
  const lines = rules('.runs-table td[data-label="Time"] > span:nth-child(-n+3)');
  assert.equal(lines.length, 1, "one rule keeps the time lines whole");
  assert.equal(decl(lines[0], "white-space"), "nowrap");
  // the duration is the cell's first span, the stack line the second and the tier line the third, so the
  // optional containment line (the fourth) stays wrappable: a long diagnostic can still break at its space
  // instead of widening the column past the mockup's proportions
  assert.equal(rules('.runs-table td[data-label="Time"]')
    .some((r) => decl(r, "white-space") === "nowrap"), false,
  "the whole cell is not nowrap, so the containment line still wraps");
  assert.equal(rules('.runs-table td[data-label="Time"] > span:nth-child(n+4)').length, 0,
    "no rule reaches the optional containment line");
  // the column still takes only what its content needs
  assert.equal(decl(rules(".runs-table th:nth-child(5)")[0], "width"), "1%");
});

test("the Slice, phase column holds its head and a typical slice name on one line (fix 7)", () => {
  // The same check measured Slice/phase at 64 px, so the head "Slice, phase" wrapped to two lines. The
  // mockup keeps a column head on one line (line 333: `.tbl th { white-space: nowrap }`), and a typical
  // slice name whole: "verdict-guard" measures 85 px at 14 px Plex Sans in the shipped face, and the cell
  // adds 16 px padding, so 7rem (112 px) holds it with slack. A longer name still breaks at a hyphen or a
  // space (`break-word` above), never inside a word.
  const col = rules(".runs-table th:nth-child(2)");
  assert.equal(col.length, 1, "the slice column has its own rule");
  assert.equal(decl(col[0], "white-space"), "nowrap", "the mockup's column head is one line");
  assert.equal(decl(col[0], "width"), "7rem", "wide enough for a typical slice name plus the cell's padding");
  // it no longer shares the `width: 1%` token rule with Run and Time: at 1% it shrank to 64 px
  assert.equal(col.some((r) => decl(r, "width") === "1%"), false);
  for (const n of [1, 5]) {
    assert.equal(decl(rules(`.runs-table th:nth-child(${n})`)[0], "width"), "1%", `column ${n} stays content-driven`);
  }
});

// ---- R3.1 Task 13 fix 12: the tables sit on the region's 16px text line ----

// The one rule that makes `selector` span the region edge to edge: a negative inline margin equal to the
// region's 16px inline padding, with the width grown by the same 32px, so the box starts at the region
// edge while its outer width still matches the region's content width.
function edgeToEdge(selector: string): void {
  const found = rules(selector).filter((r) => decl(r, "margin-inline") !== null);
  assert.equal(found.length, 1, `${selector} has one edge-to-edge rule`);
  assert.equal(decl(found[0], "margin-inline"), "-16px",
    `${selector} takes back the region's 16px inline padding`);
  assert.equal(decl(found[0], "width"), "calc(100% + 32px)",
    `${selector} grows by both inline paddings`);
}

// The one `@container <name> (max-width: ...)` block that restacks a table.
function restackBlock(container: string): string {
  const block = atBlocks().find((b) => new RegExp(`@?container\\s+${container}`).test(b.prelude)
    && /max-width/.test(b.prelude));
  assert.ok(block !== undefined, `there is a ${container} restack block`);
  return block.body;
}

// The narrow form must put the table back at the region's content width, so the restacked records keep
// the inset they had before the wide table went edge to edge (R12: no sideways scroll from 360px up).
function restackKeepsInset(container: string, selector: string): void {
  const reset = rules(selector, restackBlock(container)).filter((r) => decl(r, "margin-inline") !== null);
  assert.equal(reset.length, 1, `${selector} is put back in the restack`);
  assert.equal(decl(reset[0], "margin-inline"), "0");
  assert.equal(decl(reset[0], "width"), "100%");
}

// R3.1 Task 13 fix 13: the mockup pads every cell `var(--space-2) var(--space-4)` (8px 16px,
// docs/design/r3-1-final.html lines 333-334), so each of the two tables pads every `th` and `td` that way
// in the wide form, not only its first and last columns.
function wideCellPadding(table: string): void {
  for (const cell of ["th", "td"]) {
    const found = rules(`${table} ${cell}`).filter((r) => decl(r, "padding") !== null);
    assert.equal(found.length, 1, `${table} ${cell} has one wide-form padding rule`);
    assert.equal(decl(found[0], "padding"), "var(--space-2) var(--space-4)",
      `${table} ${cell} pads the mockup's 8px 16px`);
    // fix 12's first/last 16px rules are redundant now that every cell pads 16px, so they are gone
    for (const edge of ["first-child", "last-child"]) {
      assert.equal(rules(`${table} ${cell}:${edge}`).filter((r) => decl(r, "padding") !== null).length, 0,
        `${table} ${cell}:${edge} needs no padding rule of its own`);
    }
  }
  // the shared rule the other panels rely on is untouched
  assert.equal(decl(rules(".region th")[0], "padding"), "4px 8px", "other panels keep the shared 4px 8px");
}

// The restacked record keeps the padding it had before the wide form took the mockup's 8px 16px: the
// container block's own cell rule comes later in the file at the same specificity, so it wins (R12: no
// sideways scroll from 360px up).
function restackKeepsCellPadding(container: string, table: string, cells: string[]): void {
  const body = restackBlock(container);
  for (const cell of cells) {
    const found = rules(`${table} ${cell}`, body).filter((r) => decl(r, "padding") !== null);
    assert.equal(found.length, 1, `${table} ${cell} has one restacked padding rule`);
    assert.equal(decl(found[0], "padding"), "2px 8px", `${table} ${cell} keeps its record padding`);
  }
}

test("the runs table spans the region edge to edge and pads every cell 8px 16px", () => {
  // docs/design/r3-1-final.html lines 331-335: the table spans the region and every cell pads 8px 16px,
  // so the first column's text sits on the region head's 16px line and the interior columns get the
  // mockup's 32px gutter. The shared `.region th, .region td` rule keeps 4px 8px for the other panels.
  edgeToEdge(".region .runs-table");
  wideCellPadding(".runs-table");
  restackKeepsInset("runs", ".region .runs-table");
  // the restacked records keep the narrow-form padding; the runs head row is hidden there, so only the
  // cells carry a padding rule
  restackKeepsCellPadding("runs", ".runs-table", ["td"]);
});

test("the runs caption takes the mockup's 16px inline padding, and the record form keeps its caption box", () => {
  // R3.1 Task 13 fix 14: fix 12 moved the runs table edge to edge, so without its own inline padding the
  // caption drew flush at the region card's edge. The mockup pads the caption on the same rule it pads the
  // cells (docs/design/r3-1-final.html:332: `padding: var(--space-2) var(--space-4) 0`), the box fix 11
  // already gave the ledger caption. The restacked table is back at the region's content width, so the
  // container resets the caption to the flush-left box a record's caption had before fix 12.
  const wide = rules(".runs-table caption").filter((r) => decl(r, "padding") !== null);
  assert.equal(wide.length, 1, "the runs caption has one wide-form box rule");
  assert.equal(decl(wide[0], "padding"), "var(--space-2) var(--space-4) 0",
    "the caption keeps the region head's 16px inline line (a `0 0 44px` mutant fails here)");
  const restacked = rules(".runs-table caption", restackBlock("runs")).filter((r) => decl(r, "padding") !== null);
  assert.equal(restacked.length, 1, "the restacked caption has one box rule");
  assert.equal(decl(restacked[0], "padding"), "0 0 4px",
    "the restacked record's caption keeps its flush-left box");
});

test("the competence matrix spans the region edge to edge and pads every cell 8px 16px", () => {
  // the same mockup rule as the runs table (lines 331-335, 579-620): the matrix spans the region, its
  // first column's actor name sits on the region head's 16px line and every cell pads 8px 16px.
  edgeToEdge(".region .competence-table");
  wideCellPadding(".competence-table");
  restackKeepsInset("competence", ".region .competence-table");
  restackKeepsCellPadding("competence", ".competence-table", ["th", "td"]);
});

test("the competence ledger and its summary row span the region edge to edge, with the first column at 16px", () => {
  // the mockup's disclosure (lines 320-335, 615-624): the summary row and the table span the region, and
  // the summary text and the first column's actor id sit on the same 16px line as the region head.
  edgeToEdge(".region .ledger-table");
  edgeToEdge(".ledger-trigger");
  assert.equal(decl(rules(".ledger-table th:first-child")[0], "padding-left"), "var(--space-4)",
    "the first head starts 16px from the region edge");
  assert.equal(decl(rules(".ledger-table td:first-child")[0], "padding-left"), "var(--space-4)",
    "the first cell starts 16px from the region edge");
  assert.equal(decl(rules(".ledger-table th:last-child")[0], "padding-right"), "var(--space-4)",
    "the last head ends 16px from the right edge");
  assert.equal(decl(rules(".ledger-table td:last-child")[0], "padding-right"), "var(--space-4)",
    "the last cell ends 16px from the right edge");
  restackKeepsInset("competence", ".region .ledger-table");
  restackKeepsInset("competence", ".ledger-trigger");
  // fix 14: the hairline above the disclosure sits on the edge-to-edge trigger, so it spans the region
  // card like the mockup's `.ledger` rule (line 319) instead of stopping at the inset `.ledger` wrapper.
  assert.ok(rules(".ledger-trigger").some((r) => decl(r, "border-top") === "1px solid var(--border)"),
    "the trigger draws the edge-to-edge hairline");
  assert.equal(rules(".ledger").some((r) => decl(r, "border-top") !== null), false,
    "the inset `.ledger` wrapper draws no hairline");
});
