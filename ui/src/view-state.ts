// View state (spec R8, R15; AC9, AC15 filter/URL parts). Pure: no DOM, no React, no network.
//
// `readView`/`writeView` own the only four URL keys the page has: `scheme`, `dead`, `old`, `slice`.
// `dead=1` and `old=1` mean show all rows; every other value, including an absent key, is the
// filtering default. There is no study or profile semantics and no token: the token never enters
// the URL or storage.
//
// `Generations` dates each source's last request so a slow answer to an older filter or slice
// cannot overwrite a newer selection or its counts (R8, AC9). One bump per source change.

export const DEFAULT_DEAD_DAYS = 7;
export const DEFAULT_OLD_DAYS = 7;
export const DEFAULT_SCHEME = "system";
export const SCHEMES = ["system", "light", "dark"] as const;

export type Scheme = (typeof SCHEMES)[number];

export type View = {
  scheme: Scheme;
  dead: boolean; // true = show all dead sessions (the dead_older_than_days key is omitted)
  old: boolean; // true = show all unanswered messages (the older_than_days key is omitted)
  slice: string; // exact runs slice; "" omits it
};

export const DEFAULT_VIEW: View = { scheme: "system", dead: false, old: false, slice: "" };

function isScheme(v: string | null | undefined): v is Scheme {
  return v === "system" || v === "light" || v === "dark";
}

// `dead`/`old` are show-all only for exactly "1"; every other value filters (R15).
function isAll(v: string | null): boolean {
  return v === "1";
}

// R15: the server's own slice rule (`anjirlib/core/seat_runs.py:SLICE_RE`). The page sends a slice only
// when there is none or when it matches, so a typed or pasted value the server would refuse with HTTP
// 400 never becomes a failed Runs read (review 1 finding 4). The page never rewrites the value to fit:
// the runs read is the server's exact-slice answer, so a near miss is said out loud instead.
export const SLICE_PATTERN = /^[a-z0-9][a-z0-9-]*$/;

// True for a value the server accepts; the empty value is "no slice", not an invalid one, so callers
// test it separately and this answers only the non-empty case.
export function validSlice(value: string): boolean {
  return SLICE_PATTERN.test(value);
}

// The inline note under the Slice input, or null when the value is empty or valid. The Runs region keeps
// its last answer while this shows, because nothing was sent.
export function sliceNote(value: string): string | null {
  const v = value.trim();
  if (v === "" || validSlice(v)) return null;
  return `invalid slice "${v}": use lowercase letters, digits and dashes; nothing was sent.`;
}

// The raw slice text a link carried, trimmed but not validated. The Slice input starts from this so an
// invalid value is visible with its note on the first render, while `readView` still keeps the applied
// slice empty and sends nothing (Task 13 fix 4 m1).
export function rawSlice(search: string): string {
  const raw = new URLSearchParams(search).get("slice");
  return raw === null ? "" : raw.trim();
}

// Parse a `?a=b` search string. Precedence for the scheme is the R15 rule: an explicit valid URL
// value wins, then the saved choice, then System. Only a valid saved choice counts.
export function readView(search: string, savedScheme: string | null = null): View {
  const params = new URLSearchParams(search);
  const urlScheme = params.get("scheme");
  const scheme: Scheme = isScheme(urlScheme) ? urlScheme : isScheme(savedScheme) ? savedScheme : DEFAULT_SCHEME;
  const slice = rawSlice(search);
  return {
    scheme,
    dead: isAll(params.get("dead")),
    old: isAll(params.get("old")),
    // A slice the server would refuse is dropped like an absent key, so a link carrying one opens the
    // no-slice read instead of a failed Runs panel (review 1 finding 4).
    slice: validSlice(slice) ? slice : "",
  };
}

// Serialize a view as a `?a=b` search string, defaults omitted and keys in a fixed order so a
// view change writes one stable URL (R15 history replacement).
export function writeView(v: View): string {
  const out = new URLSearchParams();
  if (v.scheme !== DEFAULT_SCHEME) out.set("scheme", v.scheme);
  if (v.dead) out.set("dead", "1");
  if (v.old) out.set("old", "1");
  if (v.slice !== "") out.set("slice", v.slice);
  const s = out.toString();
  return s === "" ? "" : `?${s}`;
}

// ---- the saved scheme choice (R15) ----
//
// Only the scheme persists, and it persists separately from the token and the view keys, under one
// named key. `System` is the default, so it is stored as *absence* rather than as a third value, and
// an unreadable or refusing storage simply leaves the page on the default: storage is never a reason
// a page fails to render. `Storage` is the two methods used, so a fake in a node test satisfies it.
export const SCHEME_STORAGE_KEY = "anjir.scheme";

export type SchemeStore = {
  getItem: (key: string) => string | null;
  setItem: (key: string, value: string) => void;
  removeItem: (key: string) => void;
};

// The saved choice, or null when absent, invalid or unreadable; a caller then reads the URL value and
// falls back to System (`readView` owns that precedence).
export function readSavedScheme(store: SchemeStore | null | undefined): Scheme | null {
  if (store === null || store === undefined) return null;
  try {
    const v = store.getItem(SCHEME_STORAGE_KEY);
    return v === "light" || v === "dark" ? v : null;
  } catch {
    return null;
  }
}

// Store an explicit choice, or clear the key when the choice is System.
export function writeSavedScheme(store: SchemeStore | null | undefined, scheme: Scheme): void {
  if (store === null || store === undefined) return;
  try {
    if (scheme === DEFAULT_SCHEME) store.removeItem(SCHEME_STORAGE_KEY);
    else store.setItem(SCHEME_STORAGE_KEY, scheme);
  } catch {
    // a refusing storage keeps the page on the default for this visit: nothing else to do
  }
}

// The browser's own storage, or null where it is absent or refuses to be reached (a private window
// that throws on access). Reading the saved scheme must never be able to stop the page rendering, and
// no test needs a real `window` because the helpers above take any store.
export function browserStorage(): SchemeStore | null {
  try {
    if (typeof window === "undefined" || window.localStorage === undefined) return null;
    return window.localStorage;
  } catch {
    return null;
  }
}

// System is the only choice that follows the operating system's setting (R15).
export function followsSystem(scheme: Scheme): boolean {
  return scheme === DEFAULT_SCHEME;
}

// The theme actually applied: the pinned choice, or the OS preference while the choice is System.
export function resolveTheme(scheme: Scheme, prefersDark: boolean): "light" | "dark" {
  if (scheme === "light" || scheme === "dark") return scheme;
  return prefersDark ? "dark" : "light";
}

// The page path with the search kept and the fragment (which carried the token) dropped.
export function cleanUrl(search: string): string {
  return `/ui${search}`;
}

// Which sources a view change dates and dirties (R8): the dead filter reaches status only, the old
// filter inbox only, and the slice `runs` only. `projectRuns` is limit-200 and slice-free, so it is
// never in this list; a scheme change is not a data change at all. Pure, so the race tests can pin it.
export function touchedSources(before: View, next: View): string[] {
  const touched: string[] = [];
  if (before.dead !== next.dead) touched.push("status");
  if (before.old !== next.old) touched.push("inbox");
  if (before.slice !== next.slice) touched.push("runs");
  return touched;
}

// Per-source request generation. A request captures `of(panel)` when it starts; `obsolete` is true
// once the source has been bumped again, i.e. the filter or slice it asked for is no longer current.
export class Generations {
  private readonly n: Record<string, number> = {};

  of(panel: string): number {
    return this.n[panel] ?? 0;
  }

  bump(panel: string): number {
    const next = this.of(panel) + 1;
    this.n[panel] = next;
    return next;
  }

  obsolete(panel: string, captured: number): boolean {
    return this.of(panel) !== captured;
  }
}
