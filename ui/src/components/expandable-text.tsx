// The shared one-line message disclosure (spec R13, R15; AC13). DESIGN.md Components "Message bodies":
// the markup holds plain text, the trigger is the first line as a 44px button with an ellipsis, and
// `aria-controls` points at a separate content element holding the full body, which expands to fully
// wrapped escaped text. The mockup's markup-inline variant (the button holding the whole body, no
// `aria-controls`) and its no-scripting reading are mockup-only.
//
// Both the body and every id are React text nodes, which React escapes, and the page parses no HTML at
// all: a body that looks like markup stays the literal characters the ledger holds.
// The two pure parts — the id pairing and the expanded toggle — live in `../expandable.ts`, so a node
// test drives them (spec m10).
import { useState } from "react";
import { ariaExpanded, nextExpanded, type ExpandableIds } from "../expandable.ts";

export type ExpandableTextProps = {
  ids: ExpandableIds;
  // null or empty renders a plain dash: the page shows nothing it was not given, and never a blank
  // control the operator could press with nothing to reveal.
  text: string | null | undefined;
};

export function ExpandableText(props: ExpandableTextProps) {
  const [expanded, setExpanded] = useState(false);
  const text = props.text;
  if (text === null || text === undefined || text === "") {
    return <span className="expand-empty">-</span>;
  }
  return (
    <div className={`expand${expanded ? " expand--open" : ""}`}>
      <button
        type="button"
        className="expand-trigger"
        id={props.ids.trigger}
        aria-expanded={ariaExpanded(expanded)}
        aria-controls={props.ids.content}
        onClick={() => setExpanded(nextExpanded(expanded))}
      >
        <span className="expand-line">{text}</span>
      </button>
      <p className="expand-full" id={props.ids.content} hidden={!expanded}>
        {text}
      </p>
    </div>
  );
}
