// The pure parts of the shared one-line message disclosure (spec R13, R15, m10; AC13). The button's
// expanded state and the id pairing are node-testable here; `components/expandable-text.tsx` renders
// them. The pairing is derived from the scope and the row position, never from a message id: the
// ledger's ids are opaque strings, and the page builds no DOM id out of one (R10's rule for the rooms
// applies to every id the page renders).

export type ExpandableIds = { trigger: string; content: string };

// One trigger/content pair per row. The trigger and the content are always different elements, so the
// control never points `aria-controls` at itself, and two rows never share an id.
export function expandableIds(scope: string, index: number): ExpandableIds {
  return { trigger: `${scope}-${index}-trigger`, content: `${scope}-${index}-content` };
}

// Opening and closing is one toggle: no third state, and no separate open/close handlers to drift.
export function nextExpanded(expanded: boolean): boolean {
  return !expanded;
}

// The ARIA value a disclosure control carries, as text so the model is testable outside React.
export function ariaExpanded(expanded: boolean): "true" | "false" {
  return expanded ? "true" : "false";
}
