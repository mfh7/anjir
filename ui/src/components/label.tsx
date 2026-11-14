// R3.1 Task 12 fix 8: one renderer for a project label's text pieces, shared by every place a label is
// drawn as text (the strip cell title, the aggregate names, the Floor room title, Needs you and the runs
// project line). The split is the pure `labelPieces` (`../label-breaks.ts`); here each piece is a React
// text node with a `<wbr />` between two pieces, so the browser may break after a ".", "-", "_" or "/" and
// the label's text gains no character (copying it still yields the exact label). Nothing here parses HTML
// or injects raw markup: React escapes every piece.
import { Fragment } from "react";
import { labelPieces } from "../label-breaks.ts";

export function LabelText(props: { text: string }) {
  return (
    <>
      {labelPieces(props.text).map((piece, i) => (
        <Fragment key={i}>{i === 0 ? null : <wbr />}{piece}</Fragment>
      ))}
    </>
  );
}
