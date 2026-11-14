// R3.1 Task 12 fix 8: the line-break opportunities of a project label, in one place.
//
// A project label is one token to the ledger ("man.offboarding.request", "agent-orchestrator"), and at
// 1920 px light the strip's 134 px cell head was one token wider than the cell, so `overflow-wrap: anywhere`
// split it inside "request". A label may break only after a ".", "-", "_" or "/", and inside a word piece
// only when that one piece is wider than its box; a space is already a break opportunity in CSS. CSS offers
// no break after a period, an underscore or a slash, so each component draws a `<wbr>` between these pieces.
// The pieces join back to the exact label, so copying the label yields the label itself.
const BREAK_AFTER = ".-_/";

export function labelPieces(label: string): string[] {
  if (label === "") return [];
  const pieces: string[] = [];
  let start = 0;
  for (let i = 0; i < label.length; i++) {
    if (BREAK_AFTER.includes(label[i]) && i + 1 < label.length) {
      pieces.push(label.slice(start, i + 1));
      start = i + 1;
    }
  }
  pieces.push(label.slice(start));
  return pieces;
}
