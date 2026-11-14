// The shared Region wrapper (spec R9, R12; AC10). One panel of the one seam-cut surface: a head that
// can take focus, the four honest states (full, loading, successful-empty, error/cached-error), the
// no-token instruction, the consumer annotations, and the one Retry button that routes to the
// region's owning source. Every later panel task renders its content inside this wrapper, so the
// state copy, the focus target and the failure count live in one place (plan finding 6).
import type { ReactNode } from "react";
import type { PanelError } from "../api.ts";
import {
  cachedCopy, emptyCopy, errorDetail, loadingCopy, regionErrorTitle, regionHeadId, regionName,
  type Annotation, type Region as RegionId, type RegionKind, type RegionState,
} from "../region-state.ts";

export type RegionView = { state: RegionState; now: number };

// Every region head is a real h2 with tabindex="-1": it is where Retry and every jump from another
// region land focus (R9). A head that is visually hidden (Projects) takes focus on the element itself.
function Head(props: { id: string; title: string; hidden: boolean }) {
  const { id, title, hidden } = props;
  return (
    <h2 id={id} tabIndex={-1} className={`region-head${hidden ? " visually-hidden" : ""}`}>
      {title}
    </h2>
  );
}

export type RegionProps = {
  region: RegionId;
  view: RegionView;
  hiddenHead?: boolean;
  controls?: ReactNode;
  meta?: ReactNode;
  // Always rendered, in every state, by the region that owns focus somewhere inside its body.
  // Projects' head is visually hidden and its nav takes focus, so the nav must exist while the
  // source is loading or failed as well, or Retry would have nowhere to land (R9).
  frame?: ReactNode;
  onRetry: (region: RegionId) => void;
  children: (kind: RegionKind) => ReactNode;
};

// A shared source's failure, said at the figure it fed: "blocks and pending: not read", never a zero
// and never a second failure in the count (R9, spec m1).
function Annotations(props: { items: Annotation[] }) {
  if (props.items.length === 0) return null;
  return (
    <p className="annotations">
      {props.items.map((a) => (
        <span key={a.panel + a.text} className="annotation">{a.text}</span>
      ))}
    </p>
  );
}

// The region's own error: its title, the operation with the real elapsed time or timeout, when the
// shown data was read (a cached error only), and the one Retry.
function ErrorBlock(props: { region: RegionId; error: PanelError; now: number; completedAt: number | null; onRetry: () => void }) {
  const { region, error, now, completedAt, onRetry } = props;
  return (
    <div className="region-error">
      <p className="error-title">{regionErrorTitle(region)}</p>
      <p className="error-detail">{errorDetail(error)}</p>
      {completedAt !== null ? <p className="cached">{cachedCopy(now, completedAt)}</p> : null}
      <button type="button" className="retry" onClick={onRetry}>
        Retry
      </button>
    </div>
  );
}

export function Region(props: RegionProps) {
  const { region, view, hiddenHead, controls, meta, frame, onRetry, children } = props;
  const { state, now } = view;
  // The section is labelled by its head, which is always this element's id, even for Projects where
  // the *focus* target is the nav inside the frame rather than the visually hidden head.
  const headId = regionHeadId(region);
  return (
    <section
      className={`region region-${region} region-${state.kind}`}
      aria-labelledby={headId}
      aria-busy={state.kind === "loading" ? true : undefined}
    >
      {/* R3.1 Task 12 fix 3 (D4): the mockup's head row (docs/design/r3-1-final.html lines 424-433):
          the title at the left, the region's real summary at the right, and the rule under both. */}
      <div className="region-head-row">
        <Head id={headId} title={regionName(region)} hidden={hiddenHead === true} />
        {meta === undefined ? null : <div className="region-meta">{meta}</div>}
      </div>
      <div className="region-main">
        {controls !== undefined ? <div className="region-controls">{controls}</div> : null}
        {frame !== undefined ? <div className="region-frame">{frame}</div> : null}
        <div className="region-body">
          {state.kind === "no-token" ? (
            <p className="no-token">{state.noToken}</p>
          ) : state.kind === "loading" ? (
            <>
              <p className="loading">{loadingCopy(region)}</p>
              <div className="skeleton" aria-hidden="true" />
              {children("loading")}
            </>
          ) : state.kind === "error" ? (
            <ErrorBlock region={region} error={state.error as PanelError} now={now} completedAt={null} onRetry={() => onRetry(region)} />
          ) : state.kind === "cached" ? (
            <>
              <ErrorBlock region={region} error={state.error as PanelError} now={now} completedAt={state.completedAt} onRetry={() => onRetry(region)} />
              {children("cached")}
            </>
          ) : state.kind === "empty" ? (
            <>
              <p className="empty">{emptyCopy(region)}</p>
              {children("empty")}
            </>
          ) : (
            children("full")
          )}
        </div>
        <Annotations items={state.annotations} />
      </div>
    </section>
  );
}
