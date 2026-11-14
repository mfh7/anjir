// API client for the page (spec R8, R9, R15). The token lives only in this module's variable; it
// never reaches the URL, storage or a copied view link. All refresh and retry timing goes through
// the single D6/R11 scheduler in scheduler.ts: this file marks sources dirty, calls tick(), reports
// done()/release(), and drives tick from one timer using nextWakeAt().
import type { CompetenceOutput, HealthOutput, InboxOutput, RunsOutput, StatusOutput } from "./api-types.ts";
import { nextDelay } from "./backoff.ts";
import { Scheduler, type Panel } from "./scheduler.ts";
import {
  cleanUrl, DEFAULT_OLD_DAYS, DEFAULT_DEAD_DAYS, Generations, readView, touchedSources, validSlice,
  writeView, type View,
} from "./view-state.ts";

export const TIMEOUT_MS = 20000;
export const MIN_TIMEOUT_RETRY_MS = 20000; // review 2 finding 7
export const STATUS_REFRESH_MS = 30000; // D6

export type Disconnected = { kind: "disconnected" };
export type Call<T> =
  | { kind: "ok"; data: T }
  | { kind: "error"; error: string }
  | { kind: "timeout" }
  | { kind: "unauthorized" }
  | Disconnected;

// What a region needs to render a failure truthfully (R9): which operation failed, how long it
// took, the timeout it is measured against, and the HTTP message when there was one. The kind is
// "http" for an answered non-200 and "timeout" for a request that never answered.
export type PanelError = {
  kind: "http" | "timeout";
  operation: Panel;
  elapsedMs: number;
  timeoutMs: number;
  message?: string;
};

// PanelState (R8, R9): `data` is the last successful read and is never cleared by a failure;
// `completedAt` is when that read finished; `loading` is the source's current in-flight state.
// Task 7 reads these for full/loading/cached-error/no-token copy.
export type PanelState<T> = {
  data: T | null;
  error: PanelError | null;
  loading: boolean;
  completedAt: number | null;
};
export type Panels = {
  status: PanelState<StatusOutput>;
  inbox: PanelState<InboxOutput>;
  runs: PanelState<RunsOutput>;
  projectRuns: PanelState<RunsOutput>;
  competence: PanelState<CompetenceOutput>;
};
export type Global = { kind: "ok" } | { kind: "no-token" } | { kind: "disconnected"; retryInS: number };
export type Listener = {
  panels: (p: Panels) => void;
  global: (g: Global) => void;
};

const EMPTY_PANEL = { data: null, error: null, loading: false, completedAt: null } as const;

export function emptyPanels(): Panels {
  return {
    status: { ...EMPTY_PANEL }, inbox: { ...EMPTY_PANEL }, runs: { ...EMPTY_PANEL },
    projectRuns: { ...EMPTY_PANEL }, competence: { ...EMPTY_PANEL },
  };
}

let token: string | null = null;
let halted = false;
let listener: Listener | null = null;
let panels: Panels = emptyPanels();
let view: View = { ...readView("") };
const generations = new Generations();
let eventsMaxId: number | null = null;
let timer: ReturnType<typeof setTimeout> | null = null;
let statusDueAt = 0;
const controllers = new Set<AbortController>();
const deferred = new Set<ReturnType<typeof setTimeout>>();

const scheduler = new Scheduler({ now: () => Date.now(), start: (panel) => void fetchPanel(panel) });

// Read the token from the fragment, then drop the fragment before any request. The search (the
// view keys) survives, so a reload keeps the filters but never the token (R15, AC15).
export function readToken(): boolean {
  const h = location.hash;
  const prefix = "#token=";
  if (h.startsWith(prefix) && h.length > prefix.length) {
    try {
      token = decodeURIComponent(h.slice(prefix.length));
    } catch {
      token = null; // a bad % sequence counts as no token
    }
  }
  if (h !== "") history.replaceState(null, "", cleanUrl(location.search));
  return token !== null;
}

export function getEventsMaxId(): number | null {
  return eventsMaxId;
}

export function getToken(): string | null {
  return token;
}

// Hooks for live.ts: it reuses this module's scheduler and halt path.
const haltHooks: Array<() => void> = [];
export function onHalt(fn: () => void): void {
  haltHooks.push(fn);
}

export function setGlobal(g: Global): void {
  if (!halted) listener?.global(g);
}

// Every event and every successful stream (re)connection dirties all five sources (R8).
export function markAllDirty(): void {
  scheduler.markAllDirty();
  schedule();
}

export function isHalted(): boolean {
  return halted;
}

// 401 or no token: stop every timer and request.
export function halt(): void {
  halted = true;
  for (const fn of haltHooks) fn();
  if (timer !== null) clearTimeout(timer);
  timer = null;
  for (const t of deferred) clearTimeout(t);
  deferred.clear();
  for (const c of controllers) c.abort();
  controllers.clear();
  listener?.global({ kind: "no-token" });
}

export async function call<T>(path: string, init?: RequestInit): Promise<Call<T>> {
  if (token === null || halted) return { kind: "unauthorized" };
  const ctl = new AbortController();
  let timedOut = false;
  controllers.add(ctl);
  const t = setTimeout(() => {
    timedOut = true;
    ctl.abort();
  }, TIMEOUT_MS);
  try {
    const headers = new Headers(init?.headers);
    headers.set("Authorization", `Bearer ${token}`);
    const res = await fetch(path, { ...init, headers, signal: ctl.signal });
    if (res.status === 401) return { kind: "unauthorized" };
    const body: unknown = await res.json().catch(() => null);
    if (res.status === 200) return { kind: "ok", data: body as T };
    const msg = body !== null && typeof body === "object" && "error" in body ? String((body as { error: unknown }).error) : "";
    return { kind: "error", error: msg || `HTTP ${res.status}` };
  } catch {
    return timedOut ? { kind: "timeout" } : halted ? { kind: "unauthorized" } : { kind: "disconnected" };
  } finally {
    clearTimeout(t);
    controllers.delete(ctl);
  }
}

function publish(): void {
  listener?.panels(panels);
}

function setPanel<K extends Panel>(panel: K, patch: Partial<Panels[K]>): void {
  panels = { ...panels, [panel]: { ...panels[panel], ...patch } };
  publish();
}

const JSON_HEADERS = { "Content-Type": "application/json" };

export type PanelRequest = { path: string; init?: RequestInit };

// The exact request each source makes for a view (R8). status/inbox are POST so their age filters
// reach the server: the default body carries the 7-day key, show-all sends `{}`. The page never
// sends `all_sessions`. runs is limit 50 with the exact slice; projectRuns is limit 200 and never
// takes the slice.
//
// Review 1 finding 4: a slice the server's own rule refuses is never written into a request, so no
// read is spent on a value the server would answer with HTTP 400. The view guards the value before it
// gets here (`setRunsSlice`, `readView`); this keeps the body safe for a hand-built view as well.
function runsSliceKey(v: View): string | null {
  return v.slice !== "" && validSlice(v.slice) ? v.slice : null;
}

export function panelRequest(panel: Panel, v: View): PanelRequest {
  switch (panel) {
    case "status":
      return {
        path: "/v1/status",
        init: { method: "POST", headers: JSON_HEADERS,
          body: JSON.stringify(v.dead ? {} : { dead_older_than_days: DEFAULT_DEAD_DAYS }) },
      };
    case "inbox":
      return {
        path: "/v1/inbox",
        init: { method: "POST", headers: JSON_HEADERS,
          body: JSON.stringify(v.old ? {} : { older_than_days: DEFAULT_OLD_DAYS }) },
      };
    case "runs": {
      const slice = runsSliceKey(v);
      return {
        path: "/v1/runs",
        init: { method: "POST", headers: JSON_HEADERS,
          body: JSON.stringify(slice === null ? { limit: 50 } : { limit: 50, slice }) },
      };
    }
    case "projectRuns":
      return {
        path: "/v1/runs",
        init: { method: "POST", headers: JSON_HEADERS, body: JSON.stringify({ limit: 200 }) },
      };
    case "competence":
      return { path: "/v1/competence" };
  }
}

function request(panel: Panel): Promise<Call<unknown>> {
  const r = panelRequest(panel, view);
  return call<unknown>(r.path, r.init);
}

// What a finished panel request needs from the page; injected so the retry and discard paths can
// be tested with a fake scheduler, clock and timers (review finding 4).
export type PanelDeps = {
  isHalted: () => boolean;
  halt: () => void;
  setPanel: (panel: Panel, patch: { data?: never; error?: PanelError | null; loading?: boolean; completedAt?: number | null }) => void;
  done: (panel: Panel, ok: boolean) => void;
  release: (panel: Panel) => void;
  attempts: (panel: Panel) => number;
  setGlobal: (g: Global) => void;
  defer: (fn: () => void, ms: number) => void;
  schedule: () => void;
  now: () => number;
};

// Floor for a timed-out panel: stay in flight until MIN_TIMEOUT_RETRY_MS minus the next
// backoff step has passed, so the retry comes no sooner than 20 s after the start.
export function timeoutWaitMs(attempts: number): number {
  return Math.max(0, MIN_TIMEOUT_RETRY_MS - nextDelay(attempts) * 1000);
}

// Apply one answer. `captured` is the source generation the request asked under: once the filter or
// slice has changed the answer is obsolete, so it changes no data, no error, no counts and no
// completed-read time, and it calls release() rather than done() so its failure advances no backoff
// (plan review 1 finding 9). An obsolete 401 still halts. A discarded answer always frees its slot
// and leaves the dirty mark that dates it, so the latest read starts on the next tick.
export function finishRequest(
  d: PanelDeps, gens: Generations, panel: Panel, captured: number, r: Call<unknown>, startedAt: number,
): void {
  if (d.isHalted()) return;
  if (r.kind === "unauthorized") return d.halt();
  if (gens.obsolete(panel, captured)) {
    d.release(panel);
    d.schedule();
    return;
  }
  const elapsedMs = Math.max(0, d.now() - startedAt);
  if (r.kind === "ok") {
    d.setPanel(panel, { data: r.data as never, error: null, loading: false, completedAt: d.now() });
    d.done(panel, true);
    d.setGlobal({ kind: "ok" }); // a successful answer from any source clears the disconnected line
  } else if (r.kind === "error") {
    // An HTTP error stays local to its region: it never becomes the disconnected banner (R9).
    d.setPanel(panel, { error: { kind: "http", operation: panel, message: r.error, elapsedMs, timeoutMs: TIMEOUT_MS }, loading: false });
    d.done(panel, true);
  } else if (r.kind === "timeout") {
    d.setPanel(panel, { error: { kind: "timeout", operation: panel, elapsedMs, timeoutMs: TIMEOUT_MS }, loading: true });
    // The retry floor defers the outcome, not the answer: a filter change during the wait makes this
    // timeout obsolete, so on firing it releases the slot and lets the latest dirty read start at
    // once instead of holding the slot and advancing a backoff the old selection did not earn
    // (review 2 finding 7 refined by review 1 finding m1).
    d.defer(() => {
      if (d.isHalted()) return;
      if (gens.obsolete(panel, captured)) {
        d.release(panel);
        d.schedule();
        return;
      }
      d.done(panel, false);
      d.schedule();
    }, timeoutWaitMs(d.attempts(panel)));
  } else {
    // A network failure keeps the data and the completed-read time: the banner says the stream is
    // lost, the regions keep showing the last snapshot.
    d.setPanel(panel, { loading: false });
    d.done(panel, false);
    d.setGlobal({ kind: "disconnected", retryInS: nextDelay(d.attempts(panel) - 1) });
  }
  d.schedule();
}

const panelDeps: PanelDeps = {
  isHalted: () => halted,
  halt: () => halt(),
  setPanel: (panel, patch) => setPanel(panel, patch),
  done: (panel, ok) => scheduler.done(panel, ok),
  release: (panel) => scheduler.release(panel),
  attempts: (panel) => scheduler.attempts(panel),
  setGlobal: (g) => listener?.global(g),
  defer: (fn, ms) => {
    const h = setTimeout(() => {
      deferred.delete(h);
      fn();
    }, ms);
    deferred.add(h);
  },
  schedule: () => schedule(),
  now: () => Date.now(),
};

// Start one request: capture the generation it asks under so a slower older answer can be discarded.
async function fetchPanel(panel: Panel): Promise<void> {
  const captured = generations.of(panel);
  const startedAt = Date.now();
  setPanel(panel, { loading: true });
  const r = await request(panel);
  finishRequest(panelDeps, generations, panel, captured, r, startedAt);
}

// The one page timer wakes at whichever comes first: the scheduler's next wake, or the 30 s status
// refresh (D6). Pure, so the fake-clock tests pin the interval and the choice (R8).
export function timerWakeAt(schedulerWake: number | null, statusAt: number): number {
  return schedulerWake === null ? statusAt : Math.min(schedulerWake, statusAt);
}

// At or after `statusAt`, status alone is marked dirty and the next refresh moves 30 s on.
export function statusRefreshAt(now: number, statusAt: number): { refresh: boolean; statusAt: number } {
  return now < statusAt ? { refresh: false, statusAt } : { refresh: true, statusAt: now + STATUS_REFRESH_MS };
}

function schedule(): void {
  if (halted) return;
  if (timer !== null) clearTimeout(timer);
  timer = setTimeout(run, Math.max(0, timerWakeAt(scheduler.nextWakeAt(), statusDueAt) - Date.now()));
}

function run(): void {
  timer = null;
  if (halted) return;
  const refresh = statusRefreshAt(Date.now(), statusDueAt);
  if (refresh.refresh) scheduler.markDirty("status");
  statusDueAt = refresh.statusAt;
  scheduler.tick();
  schedule();
}

export function markDirty(panel: Panel): void {
  scheduler.markDirty(panel);
  schedule();
}

// Show-all toggles: `dead` means the status filter shows all dead sessions, `old` the unanswered
// filter. Each dates only its own source and marks only it dirty (R8).
export function setAgeFilters(f: { dead: boolean; old: boolean }): View {
  return applyView({ ...view, dead: f.dead, old: f.old });
}

// The exact runs slice; a change dates and dirties `runs` only, never `projectRuns`.
//
// Review 1 finding 4: the server's own slice rule decides whether a value is a slice at all
// (`anjirlib/core/seat_runs.py:SLICE_RE`). A typed value that does not match changes no view: it sends
// nothing, writes no URL and dates no source, so the Runs region keeps its last answer and no panel is
// counted as failed. The empty value is "no slice" and is applied as before.
export function setRunsSlice(slice: string): View {
  const next = slice.trim();
  if (next !== "" && !validSlice(next)) return view;
  return applyView({ ...view, slice: next });
}

// Replace the view, date the sources it changed, then write one token-free URL without restoring the
// fragment (R15 history replacement).
export function applyView(next: View): View {
  const touched = touchedSources(view, next);
  view = next;
  for (const p of touched) generations.bump(p);
  if (!halted) history.replaceState(null, "", cleanUrl(writeView(view)));
  for (const p of touched) markDirty(p as Panel);
  return view;
}

// Initial view from the URL plus the saved scheme choice; the fragment's token is dropped separately.
export function initWithView(savedScheme: string | null): View {
  view = readView(location.search, savedScheme);
  return view;
}

// First load: health, then the five sources; App starts the stream afterwards (live.ts).
export async function start(l: Listener): Promise<void> {
  listener = l;
  if (!readToken()) return halt();
  const h = await call<HealthOutput>("/v1/health");
  if (h.kind === "unauthorized") return halt();
  if (h.kind === "ok") eventsMaxId = h.data.events_max_id;
  statusDueAt = Date.now() + STATUS_REFRESH_MS;
  scheduler.markAllDirty();
  run();
}
