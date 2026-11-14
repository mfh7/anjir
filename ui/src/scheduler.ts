// The single D6/R11 refresh scheduler. Pure: injected clock and start functions,
// no timers, DOM, React or Node API. The caller drives it: mark panels dirty,
// call tick() when something changed or when nextWakeAt() is reached, and
// report each finished request with done(panel, ok).
import { nextDelay } from "./backoff.ts";

// R8: five independently scheduled sources. `projectRuns` is the strip's own newest-200 read; it is not
// `runs` under another name, so a slice change never touches it.
export const PANELS = ["status", "inbox", "runs", "projectRuns", "competence"] as const;
export type Panel = (typeof PANELS)[number];
export const MIN_SPACING_MS = 2000;

export type SchedulerOptions = {
  now: () => number;
  start: (panel: Panel) => void;
  spacingMs?: number;
};

type State = { dirty: boolean; inflight: boolean; lastStart: number | null; retryAt: number; attempt: number };

export class Scheduler {
  private readonly now: () => number;
  private readonly startFn: (panel: Panel) => void;
  private readonly spacing: number;
  private readonly s: Record<Panel, State>;

  constructor(opts: SchedulerOptions) {
    this.now = opts.now;
    this.startFn = opts.start;
    this.spacing = opts.spacingMs ?? MIN_SPACING_MS;
    const mk = (): State => ({ dirty: false, inflight: false, lastStart: null, retryAt: 0, attempt: 0 });
    this.s = { status: mk(), inbox: mk(), runs: mk(), projectRuns: mk(), competence: mk() };
  }

  markDirty(panel: Panel): void {
    this.s[panel].dirty = true;
  }

  // Every event, and every successful stream (re)connection (R10).
  markAllDirty(): void {
    for (const p of PANELS) this.s[p].dirty = true;
  }

  // Starts every eligible panel; returns the panels started.
  tick(): Panel[] {
    const t = this.now();
    const started: Panel[] = [];
    for (const p of PANELS) {
      const st = this.s[p];
      if (!this.eligible(st, t)) continue;
      st.dirty = false;
      st.inflight = true;
      st.lastStart = t;
      started.push(p);
      this.startFn(p);
    }
    return started;
  }

  // Report the end of a request. ok=false: network failure or timeout (R11).
  done(panel: Panel, ok: boolean): void {
    const st = this.s[panel];
    st.inflight = false;
    if (ok) {
      st.attempt = 0;
      st.retryAt = 0;
    } else {
      st.retryAt = this.now() + nextDelay(st.attempt) * 1000;
      st.attempt += 1;
      st.dirty = true; // retried through this same scheduler
    }
  }

  // Release an in-flight slot without reporting an outcome: an answer whose filter/slice generation
  // has moved on is neither a success nor a failure, so it changes no attempt count and no backoff
  // (plan review 1 finding 9). The dirty mark that made it obsolete is left for the next tick.
  release(panel: Panel): void {
    this.s[panel].inflight = false;
  }

  attempts(panel: Panel): number {
    return this.s[panel].attempt;
  }

  inFlight(panel: Panel): boolean {
    return this.s[panel].inflight;
  }

  // Earliest time (ms, injected clock) at which a currently dirty, idle panel
  // could start, or null if nothing is waiting. In-flight panels wake on done().
  nextWakeAt(): number | null {
    let best: number | null = null;
    for (const p of PANELS) {
      const st = this.s[p];
      if (!st.dirty || st.inflight) continue;
      const at = this.readyAt(st);
      if (best === null || at < best) best = at;
    }
    return best;
  }

  private readyAt(st: State): number {
    const spaced = st.lastStart === null ? 0 : st.lastStart + this.spacing;
    return Math.max(spaced, st.retryAt);
  }

  private eligible(st: State, t: number): boolean {
    return st.dirty && !st.inflight && t >= this.readyAt(st);
  }
}
