// End-to-end harness for the page's production request path (Task 6 fix 1, review 1 finding B1).
//
// It stubs the browser globals (`location`, `history.replaceState`, `fetch`) and the clock with
// node:test's fake timers, then imports the real `api.ts`: the module state under test is the
// shipped one — `initWithView`, `start`, `applyView`, `fetchPanel`, the module `Generations` and
// the module `Scheduler` with its one timer — not a hand-built copy of the finishing path.
//
// A caller passes a unique `?query` to `boot` so every case gets a fresh module instance (node
// treats `api.ts?case-a` and `api.ts?case-b` as two modules); `boot(null)` imports the plain
// module, which is the instance `live.ts`'s production dependencies reach.
import assert from "node:assert/strict";
import { mock } from "node:test";
import type { Global, Panels } from "../src/api.ts";
import type { Panel } from "../src/scheduler.ts";

export const T0 = 1_000_000;

export type FetchCall = {
  path: string;
  method: string;
  body: string | null;
  auth: string | null;
  at: number;
  // The page's own per-request abort controller signal, and `init.signal.aborted` recorded when the
  // page aborts the request (halt does; nothing else does). Review 2 finding B2 / m-new-1 need both
  // the signal and a recorded value, because a signal object is only readable while it is live.
  signal: AbortSignal | null;
  aborted: boolean;
  resolve: (res: unknown) => void;
  answer: (status: number, body: unknown) => void;
  fail: () => void;
};

export type Stubs = { urls: string[]; location: { hash: string; search: string } };

export function installStubs(search: string, hash: string): Stubs {
  const urls: string[] = [];
  const location = { hash, search };
  const history = {
    replaceState: (_state: unknown, _title: string, url: string): void => {
      urls.push(url);
    },
  };
  Object.defineProperty(globalThis, "location", { value: location, configurable: true, writable: true });
  Object.defineProperty(globalThis, "history", { value: history, configurable: true, writable: true });
  return { urls, location };
}

export function installFetch(calls: FetchCall[]): void {
  const stub = (input: unknown, init?: RequestInit): Promise<unknown> => new Promise((resolve, reject) => {
    const signal = init?.signal ?? null;
    const call: FetchCall = {
      path: String(input),
      method: init?.method ?? "GET",
      body: typeof init?.body === "string" ? init.body : null,
      auth: new Headers(init?.headers).get("authorization"),
      at: Date.now(),
      signal,
      aborted: signal?.aborted ?? false,
      resolve,
      answer: (status, body) => resolve({ status, json: async () => body }),
      fail: () => reject(new Error("network failure")),
    };
    calls.push(call);
    signal?.addEventListener("abort", () => {
      call.aborted = signal.aborted;
      reject(new Error("aborted"));
    });
  });
  Object.defineProperty(globalThis, "fetch", { value: stub, configurable: true, writable: true });
}

// Let every pending promise chain run: all microtasks drain before the immediate callback.
export function flush(): Promise<void> {
  return new Promise<void>((resolve) => setImmediate(resolve));
}

// Advance the fake clock and let the promises the fired timers wake run.
export async function tick(ms: number): Promise<void> {
  mock.timers.tick(ms);
  await flush();
}

export function panelOf(c: FetchCall): Panel | "health" | "events" {
  if (c.path === "/v1/health") return "health";
  if (c.path.startsWith("/v1/events")) return "events";
  if (c.path === "/v1/status") return "status";
  if (c.path === "/v1/inbox") return "inbox";
  if (c.path === "/v1/competence") return "competence";
  if (c.path === "/v1/runs") return c.body !== null && c.body.includes('"limit":200') ? "projectRuns" : "runs";
  throw new Error(`unexpected request ${c.path}`);
}

// Every recorded request of one source, in the order the page started them.
export function requests(calls: FetchCall[], panel: Panel | "health" | "events"): FetchCall[] {
  return calls.filter((c) => panelOf(c) === panel);
}

export type Harness = {
  api: typeof import("../src/api.ts");
  stubs: Stubs;
  calls: FetchCall[];
  published: Panels[];
  globals: Global[];
  // The last published panel snapshot: setPanel publishes the whole state on every change.
  state: () => Panels;
};

// Boot the page's real first load: token from the fragment, health, then the five sources. The
// default URL is filtered (no `dead=1`), so a toggle in a case is a real view change. A boot without
// a token fragment halts before health, so that case starts no request at all. `healthStatus` answers
// the first health read with a status other than 200 (Task 6 fix 3, review 3 B3 step 2: a 401 there
// must halt the page before any source starts).
export async function boot(
  query: string | null,
  opts: { search?: string; hash?: string; healthStatus?: number } = {},
): Promise<Harness> {
  mock.timers.enable({ apis: ["setTimeout", "Date"], now: T0 });
  const stubs = installStubs(opts.search ?? "?slice=r3-1", opts.hash ?? "#token=tok");
  const calls: FetchCall[] = [];
  installFetch(calls);
  const api: typeof import("../src/api.ts") = query === null
    ? await import("../src/api.ts")
    : await import(`../src/api.ts?${query}`);
  api.initWithView(null);
  const published: Panels[] = [];
  const globals: Global[] = [];
  const started = api.start({ panels: (p) => published.push(p), global: (g) => globals.push(g) });
  await flush();
  if (api.isHalted()) {
    // no token: `start` halts before health, so the five sources never start either
    await started;
    assert.deepEqual(calls, [], "a halted first load starts no request");
    return { api, stubs, calls, published, globals, state: () => published[published.length - 1] };
  }
  const health = requests(calls, "health");
  assert.equal(health.length, 1, "start asks for health first");
  const healthStatus = opts.healthStatus ?? 200;
  health[0].answer(healthStatus, healthStatus === 200 ? { events_max_id: 5 } : { error: "unauthorized" });
  await flush();
  await started;
  return { api, stubs, calls, published, globals, state: () => published[published.length - 1] };
}

export function resetClock(): void {
  mock.timers.reset();
}

// A streaming 200 answer whose reads are delivered on demand, so a case can put a byte, a frame or
// a network drop at an exact point in the live loop. Until something is delivered a read stays
// pending, the way an open stream does; live.ts's own idle timer is what turns silence into a
// failure, so a case drives that with the fake clock.
export type StreamFeed = {
  push: (text: string) => void; // one chunk: a ping line, or a complete frame
  drop: () => void; // the next read rejects: the connection was lost
  end: () => void; // the next read reports the server closed the stream
};

// A real reader hands the page bytes (`Uint8Array`), never a string: live.ts decodes `r.value`, so
// the harness encodes every chunk and a case exercises the same decode-and-parse path the page does.
const encoder = new TextEncoder();
const chunk = (text: string): { done: false; value: Uint8Array } => ({ done: false, value: encoder.encode(text) });

export function feedStream(c: FetchCall): StreamFeed {
  type Item = { done: false; value: Uint8Array } | { done: true } | "fail";
  const queue: Item[] = [];
  let waiting: { ok: (i: Item) => void; fail: (e: Error) => void } | null = null;
  const deliver = (i: Item): void => {
    if (waiting !== null) {
      const w = waiting;
      waiting = null;
      if (i === "fail") w.fail(new Error("stream lost"));
      else w.ok(i);
    } else {
      queue.push(i);
    }
  };
  c.resolve({
    status: 200,
    body: {
      getReader: () => ({
        read: (): Promise<Item> => {
          const queued = queue.shift();
          if (queued === "fail") return Promise.reject(new Error("stream lost"));
          if (queued !== undefined) return Promise.resolve(queued);
          return new Promise<Item>((resolve, reject) => { waiting = { ok: resolve, fail: reject }; });
        },
      }),
      cancel: async () => undefined,
    },
    close: async () => undefined,
  });
  return {
    push: (text) => deliver(chunk(text)),
    drop: () => deliver("fail"),
    end: () => deliver({ done: true }),
  };
}
