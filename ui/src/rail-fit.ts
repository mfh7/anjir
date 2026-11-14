// Rail-fit measurement trigger (R3.1 Task 7 fix 1, review 1 B4; DESIGN.md Spacing, R12).
//
// DESIGN.md: "the page measures the rail and the viewport after render and sets `data-fits`, so no
// part of it is ever out of reach". Measuring once after render and again only on a window resize
// misses the case that matters: the rail's own content changes. It renders two loading skeletons
// first, then the inbox answer can add many verdicts and messages, so a fit measured at mount can be
// stale while `position: sticky` keeps the lower half out of reach. This module owns the three
// triggers (after render, on the rail's content resizing, on a window resize) and nothing else.
//
// Pure: the element, the measure callback, the window and the observer constructor are all injected,
// so a node test drives every trigger with fakes and no browser or global.
export type RailWindow = Pick<Window, "addEventListener" | "removeEventListener">;

// The two methods this module uses of a ResizeObserver, and its constructor shape; `ResizeObserver`
// itself satisfies it, and so does a test fake.
export type RailFitObserver = {
  observe: (el: Element) => void;
  disconnect: () => void;
};

export type RailObserverCtor = new (cb: () => void) => RailFitObserver;

// Measure now, then whenever the element's content resizes or the window does. Returns the cleanup
// that removes both triggers. A host without a ResizeObserver (an older engine, or a node test) still
// measures after render and on resize.
export function watchRailFit(
  el: Element | null,
  measure: () => void,
  win: RailWindow,
  Observer?: RailObserverCtor,
): () => void {
  measure();
  let observer: RailFitObserver | null = null;
  if (el !== null && Observer !== undefined) {
    observer = new Observer(() => measure());
    observer.observe(el);
  }
  win.addEventListener("resize", measure);
  return () => {
    win.removeEventListener("resize", measure);
    if (observer !== null) observer.disconnect();
  };
}
