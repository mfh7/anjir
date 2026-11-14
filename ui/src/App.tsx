import { useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import {
  STATUS_REFRESH_MS, TIMEOUT_MS, applyView, emptyPanels, getEventsMaxId, getToken, initWithView, isHalted,
  markDirty, setAgeFilters, setRunsSlice, start, type Global, type Panels,
} from "./api.ts";
import { startLive, stopLive } from "./live.ts";
import { CompetencePanel } from "./components/competence.tsx";
import { headMeta } from "./competence-view.ts";
import { runsMeta } from "./runs-view.ts";
import { RunsPanel } from "./components/runs.tsx";
import { NeedsYouPanel, UnansweredPanel } from "./components/inbox.tsx";
import { waitingFigure, unansweredFigures, needsChip, openBlocksCopy, unansweredMeta } from "./inbox-view.ts";
import { FloorRooms, ProjectStrip } from "./components/floor.tsx";
import { FLOOR_AGGREGATE_ID, buildFloor, buildProjects, floorMeta, floorRooms, roomTarget } from "./readability.ts";
import { fitStrip, stripCapacity } from "./strip-view.ts";
import { rootFontPx, watchStripFit } from "./strip-fit.ts";
import {
  MAIN_ID, REGIONS, announcement, bannerText, failedRegionCount, filterNote, filtersEnabled,
  focusMain, focusRegion, focusRoomOrFloor, haltCauseFor, hiddenCount, latestReadAt, railFits, regionState, regionsRead,
  retryRegion, retrySource, roomFocusPlan, topLine, type Region as RegionId,
} from "./region-state.ts";
import { dropLanded, type SourceMark } from "./source-marks.ts";
import { watchRailFit, type RailObserverCtor } from "./rail-fit.ts";
import { Region } from "./components/region.tsx";
import { SchemeControl, ShowAllToggle, SliceControl } from "./components/controls.tsx";
import type { Panel } from "./scheduler.ts";
import {
  DEFAULT_DEAD_DAYS, DEFAULT_OLD_DAYS, browserStorage, rawSlice, readSavedScheme, resolveTheme, sliceNote,
  touchedSources, type Scheme, type View, writeSavedScheme,
} from "./view-state.ts";

const EMPTY = emptyPanels();

// The OS preference as one boolean, kept current while the page is open so System follows a change
// (R15). A window without matchMedia is simply Light, never a crash.
function usePrefersDark(): boolean {
  const [dark, setDark] = useState(() =>
    typeof window !== "undefined" && typeof window.matchMedia === "function"
      ? window.matchMedia("(prefers-color-scheme: dark)").matches
      : false);
  useEffect(() => {
    if (typeof window === "undefined" || typeof window.matchMedia !== "function") return;
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (e: MediaQueryListEvent): void => setDark(e.matches);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  }, []);
  return dark;
}

// R12: the rail sticks only when the page measured it to fit the window, so no part of it is ever out
// of reach. The measurement re-runs after render, whenever the rail's own content resizes (the inbox
// answer can add many rows after the loading skeletons) and on a window resize; a rail that does not
// fit scrolls with the page. The triggers live in `rail-fit.ts` so a node test drives them.
function railObserver(): RailObserverCtor | undefined {
  return typeof ResizeObserver === "undefined" ? undefined : ResizeObserver;
}

function useRailFits(ref: RefObject<HTMLElement | null>): boolean {
  const [fits, setFits] = useState(false);
  const measure = useCallback((): void => {
    const el = ref.current;
    if (el === null) return;
    setFits(railFits(el.getBoundingClientRect().height, window.innerHeight));
  }, [ref]);
  useEffect(() => watchRailFit(ref.current, measure, window, railObserver()), [ref, measure]);
  return fits;
}

export function App() {
  const [panels, setPanels] = useState<Panels>(EMPTY);
  const [global, setGlobal] = useState<Global>({ kind: "ok" });
  // The view only ever changes through `applyView`/`setAgeFilters`/`setRunsSlice` (or the scheme,
  // which dates no source): assigning it here would skip the generation bump and let a stale answer
  // land (Task 6 note 3).
  const [view, setView] = useState<View>(() => initWithView(readSavedScheme(browserStorage())));
  // Review 1 finding 4 / Task 13 fix 4 m1: the Slice input shows the operator's typed text, which may not
  // be a slice yet. It starts from the raw URL value (trimmed), so a link carrying an invalid slice shows
  // that value and its note on the first render. Only an empty or server-valid value reaches the view (and
  // so the runs request); an invalid one draws its inline note and sends nothing, leaving the Runs region
  // on its last answer. The view's slice is therefore always a value the server accepts.
  const [sliceText, setSliceText] = useState<string>(() => rawSlice(location.search));
  const sliceNoteText = sliceNote(sliceText);
  const [now, setNow] = useState(() => Date.now());
  // Retry marks: the snapshot of the owning source at the moment Retry was pressed. The region shows
  // its loading state from that click, and the mark lasts until an outcome lands (a new error, a new
  // completed read, or the source closing), never until the first publication: the retried read's own
  // `loading: true` snapshot keeps the old error, so ending the mark there would show the stale error
  // and its Retry for the whole request (review 1 B1, `source-marks.ts`).
  const [retryMarks, setRetryMarks] = useState<ReadonlyMap<Panel, SourceMark>>(() => new Map());
  // Sources a view change dated and whose answer has not landed: the last read stays shown, and its
  // hidden count reads "…" because it describes the previous selection (review 1 m5). The generation
  // bump in `applyView` is what dates them; this map only remembers the snapshot that was shown, so it
  // ends on exactly the same rule a Retry mark does (an outcome lands), and a neighbouring source's
  // publication cannot clear it early.
  const [datedMarks, setDatedMarks] = useState<ReadonlyMap<Panel, SourceMark>>(() => new Map());
  const railRef = useRef<HTMLDivElement | null>(null);
  const fits = useRailFits(railRef);
  const prefersDark = usePrefersDark();
  const halted = global.kind === "no-token" || isHalted();
  // The token problem the page saw, said by cause rather than as one generic line (review 1 m7).
  const haltCause = haltCauseFor(getToken());

  // The scheme is applied on the document by `main.tsx` before the first render; this keeps it
  // current for an OS change while the choice is System and for a change through the segment (R15).
  useEffect(() => {
    if (typeof document !== "undefined") {
      document.documentElement.dataset.theme = resolveTheme(view.scheme, prefersDark);
    }
  }, [view.scheme, prefersDark]);

  // One clock for the "read N s ago" copy, so an age is never printed from a frozen timestamp.
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);

  useEffect(() => {
    void start({ panels: setPanels, global: setGlobal }).then(() => {
      if (!isHalted()) startLive(getEventsMaxId());
    });
    return () => stopLive();
  }, []);

  // A retried source is no longer "retrying" once an outcome has landed: its own PanelState is the
  // truth again, so the mark only bridges the click and that outcome (review 1 B1). A dated source's
  // answer makes its counts current the same way (review 1 m5).
  useEffect(() => {
    setRetryMarks((current) => dropLanded(current, panels));
    setDatedMarks((current) => dropLanded(current, panels));
  }, [panels]);

  // A scheme change still goes through `applyView`: it writes the one token-free URL and dates no
  // source (a scheme is not a data change), so the view has one writer (Task 6 note 3).
  const onScheme = (scheme: Scheme): void => {
    writeSavedScheme(browserStorage(), scheme);
    setView(applyView({ ...view, scheme }));
  };

  // A view change that dates a source: its old rows stay shown, and its counts read "…" until the
  // answer lands (review 1 m5). The scheme change dates nothing, so this never fires for it.
  const applyDated = (next: View): void => {
    const touched = touchedSources(view, next) as Panel[];
    if (touched.length > 0) {
      setDatedMarks((current) => {
        const out = new Map(current);
        for (const panel of touched) out.set(panel, panels[panel]);
        return out;
      });
    }
    setView(next);
  };

  // Review 1 finding 4: every keystroke reaches the input's own text, but only an empty or valid value
  // is applied. `setRunsSlice` returns the unchanged view for an invalid one, so no source is dated, no
  // request starts and no failed panel is counted; the Runs region keeps its last answer.
  const onSlice = (v: string): void => {
    setSliceText(v);
    applyDated(setRunsSlice(v));
  };

  // Retry puts the owning source back in flight (which also refreshes its shared consumers) and moves
  // focus to the head of the region that asked (R9).
  const onRetry = (region: RegionId): void => {
    const panel = retrySource(region);
    setRetryMarks((current) => new Map(current).set(panel, panels[panel]));
    retryRegion(region, markDirty);
  };

  const retrying: ReadonlySet<Panel> = new Set(retryMarks.keys());
  const dated: ReadonlySet<Panel> = new Set(datedMarks.keys());
  const states = {} as Record<RegionId, ReturnType<typeof regionState>>;
  for (const region of REGIONS) states[region] = regionState(region, panels, halted, retrying, dated);
  const failed = failedRegionCount(panels, retrying);
  const eventsMaxId = getEventsMaxId();
  // A halted page has no connection to report: every region carries the reopen instruction instead.
  // The all-six-failed rule lives in `topLine` itself, so the visible line and the one polite live
  // region cannot disagree about it (review 1 B2).
  const line = halted ? "" : topLine({
    connected: global.kind !== "disconnected",
    eventsMaxId,
    readAt: latestReadAt(panels),
    now,
    failed,
    read: regionsRead(panels),
  });
  const banner = bannerText(global, eventsMaxId);
  const live = announcement({ global, panels, halted: halted ? haltCause : false, eventsMaxId, retrying });

  // R11: the wait reading and the unanswered figures come from the pure inbox derivation (spec m10), fed
  // the region's own state, so a region that cannot print a figure never gets an amber reading either.
  const wait = waitingFigure(states.needs.kind, states.needs.stale, panels.inbox.data);
  const unanswered = unansweredFigures(states.unanswered.kind, states.unanswered.stale, panels.inbox.data);

  // R10: both regions read the one project-label map and their own figures. The strip counts status,
  // inbox and the independent newest-200 read, never the sliced `runs` read, so a slice change leaves it
  // untouched (AC11); the Floor is the returned sessions plus the per-project hidden evidence, never the
  // map alone (spec m10).
  const cells = buildProjects(panels.status.data, panels.inbox.data, panels.projectRuns.data);
  // D3: the inbox read supplies each project's pending verdict count, so the Floor keeps a room for a
  // project that waits on a person even when nobody sits at its desk.
  const floor = buildFloor(panels.status.data, panels.competence.data?.actors ?? null, panels.inbox.data);
  // R3.1 Task 12 fix 3 (D2): the fitted row: the ordered cells that fit the strip's own width, then the
  // aggregate for the rest (`../strip-view.ts`, node-tested). The strip's own width is measured on
  // render, on resize and on text-size change, and its rem-based cell width moves with the root font size.
  // R3.1 Task 12 fix 4 (D2 defect): the Projects region is still loading on the first render, so the strip's
  // element does not exist yet. A mount-only effect measured `null` and left the fit unmeasured, which drew
  // every cell in one row. The elements are held in state through callback refs, and a layout effect keyed on
  // them measures again whenever they arrive or are replaced, before the browser paints an unfitted frame.
  const [stripWidth, setStripWidth] = useState<number>(0);
  const [remPx, setRemPx] = useState<number>(16);
  const [stripEl, setStripEl] = useState<HTMLUListElement | null>(null);
  const [probeEl, setProbeEl] = useState<HTMLDivElement | null>(null);
  const measureStrip = useCallback((): void => {
    if (stripEl === null) return;
    setRemPx(rootFontPx(getComputedStyle(document.documentElement).fontSize));
    setStripWidth(stripEl.getBoundingClientRect().width);
  }, [stripEl]);
  useLayoutEffect(() => {
    return watchStripFit(
      [stripEl, probeEl],
      measureStrip,
      window,
      typeof ResizeObserver === "undefined" ? undefined : ResizeObserver,
    );
  }, [stripEl, probeEl, measureStrip]);
  const capacity = stripCapacity(stripWidth, remPx);
  const layout = fitStrip(cells, capacity);
  // D5: the Needs you chip's text and whether it is amber (only a known pending verdict waits).
  const needsChipText = needsChip(states.needs.kind, states.needs.stale, panels.inbox.data);
  const waitingChip = /^[1-9]/.test(needsChipText);
  // R15: a strip cell opens its room, or moves focus to the Floor head when the Floor cannot show it.
  const openProject = (projectId: string): void => {
    const target = roomTarget(states.floor.kind, floor.rooms, projectId);
    focusRoomOrFloor(target.plan, target.roomId);
  };
  // D3: the aggregate opens and focuses the Floor's own aggregate room once it exists; with the Floor not
  // showing its rooms it moves focus to the Floor head, so the control never lands nowhere.
  const openAggregate = (): void => {
    if (states.floor.kind === "full" && floorRooms(floor).aggregate !== null) {
      focusRoomOrFloor("room", FLOOR_AGGREGATE_ID);
      return;
    }
    focusRegion("floor");
  };

  return (
    <>
      <button type="button" className="skip" onClick={focusMain}>
        Skip to the console
      </button>
      <main id={MAIN_ID} tabIndex={-1} className="console">
        <header className="top">
          <h1>anjir office</h1>
          {line !== "" ? <p className="top-line">{line}</p> : null}
          {/* R3.1 Task 12 fix 3 (D1): the scheme segment and both age toggles at the right of the top
              panel (docs/design/r3-1-final.html lines 392-402), out of the footer and the two regions. */}
          <div className="controls">
            <SchemeControl value={view.scheme} onChange={onScheme} />
            <div className="filters" role="group" aria-label={`Age filters, cutoff ${DEFAULT_DEAD_DAYS} days`}>
              <ShowAllToggle
                id="filter-dead"
                label={`Show dead over ${DEFAULT_DEAD_DAYS}\u00a0d`}
                count={hiddenCount(states.floor.kind, floor.totalHidden, states.floor.stale)}
                pressed={view.dead}
                disabled={!filtersEnabled(states.floor.kind)}
                onChange={(pressed) => applyDated(setAgeFilters({ dead: pressed, old: view.old }))}
              />
              <ShowAllToggle
                id="filter-old"
                label={`Show messages over ${DEFAULT_OLD_DAYS}\u00a0d`}
                count={hiddenCount(states.unanswered.kind, panels.inbox.data?.unanswered.hidden_old ?? 0, states.unanswered.stale)}
                pressed={view.old}
                disabled={!filtersEnabled(states.unanswered.kind)}
                onChange={(pressed) => applyDated(setAgeFilters({ dead: view.dead, old: pressed }))}
              />
            </div>
          </div>
          {/* R3.1 Task 12 fix 3 (D1): the second line, the hidden counts (mockup line 404). */}
          <p className="filter-note">
            {filterNote(
              hiddenCount(states.floor.kind, floor.totalHidden, states.floor.stale), view.dead,
              hiddenCount(states.unanswered.kind, panels.inbox.data?.unanswered.hidden_old ?? 0, states.unanswered.stale), view.old,
            )}
          </p>
        </header>
        {banner !== "" ? (
          <div className="banner-row">
            <p className="banner">{banner}</p>
          </div>
        ) : null}
        <div className="layout">
          <div className="rail" data-fits={fits ? "true" : "false"}>
            <div className="rail-in" ref={railRef}>
              <Region
                region="needs"
                view={{ state: states.needs, now }}
                onRetry={onRetry}
                meta={
                  // D5: the chip is amber only while something waits; "…" or 0 is a plain chip, so the
                  // amber never marks a wait the page did not read (DESIGN.md Colour use).
                  <span className={`chip${waitingChip ? " chip--wait" : ""}`}>{needsChipText}</span>
                }
              >
                {(kind) => (
                  <NeedsYouPanel
                    state={panels.inbox}
                    status={panels.status.data}
                    kind={kind}
                    figure={wait}
                    blocks={openBlocksCopy(states.needs.kind, states.needs.stale, panels.inbox.data)}
                    floor={floor}
                    floorCurrent={states.floor.kind === "full"}
                    onOpen={(projectId: string) => {
                      const target = roomTarget(states.floor.kind, floor.rooms, projectId);
                      focusRoomOrFloor(target.plan, target.roomId);
                    }}
                  />
                )}
              </Region>
              <Region
                region="unanswered"
                view={{ state: states.unanswered, now }}
                onRetry={onRetry}
                meta={unansweredMeta(unanswered, view.old)}
              >
                {(kind) => (
                  <UnansweredPanel
                    state={panels.inbox}
                    status={panels.status.data}
                    kind={kind}
                    figures={unanswered}
                    showAll={view.old}
                  />
                )}
              </Region>
            </div>
          </div>
          <div className="maincol">
            <Region
              region="projects"
              view={{ state: states.projects, now }}
              hiddenHead
              onRetry={onRetry}
              frame={
                // The strip lives inside the Projects nav, which is the region's focus target and is
                // rendered in every state (Task 7, plan finding 10).
                <ProjectStrip
                  id="projects-nav"
                  kind={states.projects.kind}
                  layout={layout}
                  onOpen={openProject}
                  onOpenAggregate={openAggregate}
                  stripRef={setStripEl}
                  probeRef={setProbeEl}
                />
              }
            >
              {() => null}
            </Region>
            <Region
              region="floor"
              view={{ state: states.floor, now }}
              onRetry={onRetry}
              meta={
                floorMeta(floor, (states.floor.kind === "full" || states.floor.kind === "empty") && !states.floor.stale)
              }
            >
              {(kind) => <FloorRooms floor={floor} kind={kind} />}
            </Region>
            <Region
              region="runs"
              view={{ state: states.runs, now }}
              onRetry={onRetry}
              controls={<SliceControl value={sliceText} note={sliceNoteText} onChange={onSlice} />}
              meta={runsMeta(states.runs.kind, panels.runs.data)}
            >
              {(kind) => (
                <RunsPanel
                  state={panels.runs}
                  kind={kind}
                  status={panels.status.data}
                  actors={panels.competence.data?.actors ?? null}
                />
              )}
            </Region>
            <Region
              region="competence"
              view={{ state: states.competence, now }}
              onRetry={onRetry}
              meta={headMeta(panels.competence.data)}
            >
              {(kind) => <CompetencePanel state={panels.competence} kind={kind} />}
            </Region>
          </div>
        </div>
        <footer className="footer">
          <p className="meta">
            {`Status refreshes every ${STATUS_REFRESH_MS / 1000} s; a request times out after ${TIMEOUT_MS / 1000} s.`}
          </p>
        </footer>
        <p className="live-region" role="status" aria-live="polite">{live}</p>
      </main>
    </>
  );
}

// R11: the age-hidden dead count sits at the toolbar and in the Floor footer, and the auto-hidden count
// stays a separate figure there too. The toolbar figure is the derivation's own sum of the per-room counts
// (the No project room included), so the two regions can never disagree; a count that cannot be read is
// "…", never zero (R9), and a count from a view change whose answer has not landed is the previous
// selection's, so it is "…" too (review 1 m5).
