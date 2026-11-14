// Shared shell controls and navigation behaviour (spec R9, R12, R15; AC10, AC15, AC13 focus parts).
//
// Every control here is either a listed Radix package (Toggle for the two age filters, ToggleGroup
// for the scheme) or a native element (buttons, inputs, `label htmlFor`): spec m4 allows no other
// `@radix-ui/*` package, so Label and every unlisted part stay native. Every element that script
// moves focus to draws the same focus ring (app.css) and is reached only through the helpers below,
// so the remaining panel tasks reuse one focus behaviour instead of inventing another.
import type { ReactNode } from "react";
import { Toggle } from "@radix-ui/react-toggle";
import * as ToggleGroup from "@radix-ui/react-toggle-group";
import { focusElement } from "../region-state.ts";
import { SCHEMES, type Scheme } from "../view-state.ts";

// The focus helpers and `main`'s id are exported from `region-state.ts` (a `.ts` module, so a node
// test drives them) and re-exported here so a panel imports one module for every control behaviour.
export {
  MAIN_ID, focusElement, focusMain, focusRegion, focusRoomOrFloor, retryRegion,
} from "../region-state.ts";

export function Button(props: {
  onClick?: () => void;
  disabled?: boolean;
  className?: string;
  children: ReactNode;
  type?: "button" | "submit";
  id?: string;
}) {
  return (
    <button
      type={props.type ?? "button"}
      className={props.className}
      id={props.id}
      onClick={props.onClick}
      disabled={props.disabled === true}
    >
      {props.children}
    </button>
  );
}

// The two show-all filters (DESIGN.md "Filters | Toggle ×2"): a pressed control with a drawn check
// box, the hidden count the server returned, and a state cue that is not colour alone.
export function ShowAllToggle(props: {
  id: string;
  label: string;
  count: string;
  pressed: boolean;
  disabled: boolean;
  onChange: (pressed: boolean) => void;
}) {
  return (
    <Toggle
      id={props.id}
      className="toggle"
      pressed={props.pressed}
      disabled={props.disabled}
      onPressedChange={props.onChange}
    >
      <span className="toggle-box" aria-hidden="true" />
      <span className="toggle-label">{props.label}</span>
      <span className="toggle-count">{props.count}</span>
    </Toggle>
  );
}

// The scheme segment (DESIGN.md "Scheme | ToggleGroup type single (radios)"): System by default, and
// only the scheme persists (view-state.ts owns the key and the precedence).
const SCHEME_LABELS: Record<Scheme, string> = { system: "System", light: "Light", dark: "Dark" };

export function SchemeControl(props: { value: Scheme; onChange: (s: Scheme) => void }) {
  return (
    <ToggleGroup.Root
      className="scheme"
      type="single"
      aria-label="Colour scheme"
      value={props.value}
      onValueChange={(v) => {
        for (const s of SCHEMES) if (s === v) props.onChange(s);
      }}
    >
      {SCHEMES.map((s) => (
        <ToggleGroup.Item key={s} className="scheme-item" value={s}>
          {SCHEME_LABELS[s]}
        </ToggleGroup.Item>
      ))}
    </ToggleGroup.Root>
  );
}

// The runs slice (R15): the exact slice of the runs read, an empty one omitted. The value shown is the
// operator's typed text, which may not be a slice yet; `note` is the inline "invalid slice" line under
// the input for a value the server would refuse, and such a value is never sent, so the Runs region
// keeps its last answer (review 1 finding 4). "Clear slice" is disabled while there is no text to clear
// and returns focus to the input when it does clear.
export const SLICE_INPUT_ID = "runs-slice-input";
export const SLICE_NOTE_ID = "runs-slice-note";

export function SliceControl(props: { value: string; note: string | null; onChange: (v: string) => void }) {
  return (
    <div className="slice">
      <label htmlFor={SLICE_INPUT_ID}>Slice</label>
      <input
        id={SLICE_INPUT_ID}
        className="text-input"
        type="text"
        value={props.value}
        aria-invalid={props.note === null ? undefined : true}
        aria-describedby={props.note === null ? undefined : SLICE_NOTE_ID}
        onChange={(e) => props.onChange(e.target.value)}
      />
      <Button
        className="clear"
        disabled={props.value === ""}
        onClick={() => {
          props.onChange("");
          focusElement(SLICE_INPUT_ID);
        }}
      >
        Clear slice
      </Button>
      {props.note === null ? null : <p id={SLICE_NOTE_ID} className="slice-note">{props.note}</p>}
    </div>
  );
}
