// The strip's fit measurement triggers (R3.1 Task 12 fix 3, diff row D2; DESIGN.md Layout).
//
// DESIGN.md: the strip is "one row of seam-cut cells" whose count comes from "the strip's own width",
// recomputed "on resize and on text-size change". Measuring once after render misses both: a window
// resize changes the strip's width, and a text-size change moves the rem-based cell width while the
// strip's own width stays put. The caller therefore hands in two elements to observe: the strip (its
// width) and a probe sized in rem (its width moves with the root font size).
//
// Pure: the elements, the measure callback, the window and the observer constructor are all injected,
// so a node test drives every trigger with fakes and no browser or global.
export type StripWindow = Pick<Window, "addEventListener" | "removeEventListener">;

// The two methods this module uses of a ResizeObserver, and its constructor shape; `ResizeObserver`
// itself satisfies it, and so does a test fake.
export type StripFitObserver = {
  observe: (el: Element) => void;
  disconnect: () => void;
};

export type StripObserverCtor = new (cb: () => void) => StripFitObserver;

// Measure now, then whenever an observed element resizes or the window does. Returns the cleanup that
// removes both triggers. A host without a ResizeObserver (an older engine, or a node test) still
// measures after render and on resize.
export function watchStripFit(
  elements: (Element | null)[],
  measure: () => void,
  win: StripWindow,
  Observer?: StripObserverCtor,
): () => void {
  measure();
  let observer: StripFitObserver | null = null;
  const targets = elements.filter((el): el is Element => el !== null);
  if (Observer !== undefined && targets.length > 0) {
    observer = new Observer(() => measure());
    for (const el of targets) observer.observe(el);
  }
  win.addEventListener("resize", measure);
  return () => {
    win.removeEventListener("resize", measure);
    if (observer !== null) observer.disconnect();
  };
}

// The root font size in px, from the computed style the caller read: `1rem` is what the CSS uses for
// the cell's minimum width. An unreadable value falls back to the browser default 16px, so a broken
// computed style never hides the strip.
export function rootFontPx(fontSize: string | null | undefined): number {
  const px = fontSize === null || fontSize === undefined ? Number.NaN : Number.parseFloat(fontSize);
  return Number.isFinite(px) && px > 0 ? px : 16;
}
