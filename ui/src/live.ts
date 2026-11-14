// Live updates (spec R10, R11, D5, D6). The stream is read with fetch and a stream
// reader. Events are only a refresh signal and a numeric id cursor: name, data and
// detail text is never kept. All refreshing goes through api.ts and its single
// scheduler; this file adds no refresh or retry path of its own.
import type { HealthOutput } from "./api-types.ts";
import { call, getToken, halt, markAllDirty, onHalt, setGlobal, type Call, type Global } from "./api.ts";
import { nextDelay } from "./backoff.ts";
import { SseParser, resetCursor } from "./sse.ts";

export type StreamAnswer = "ok" | "halt" | "retry";
export type Failure = { line: boolean; retryInS: number };

// Follow each event's numeric id; a frame without an id keeps the cursor.
export function followCursor(cursor: number, id: number | null): number {
  return id === null ? cursor : id;
}

// 200 connects, 401 stops everything, any other answer (503 included) retries.
export function classifyStream(status: number): StreamAnswer {
  return status === 200 ? "ok" : status === 401 ? "halt" : "retry";
}

// Only a network failure shows the disconnected line; a 503 backs off silently.
export function failure(network: boolean, attempt: number): Failure {
  return { line: network, retryInS: nextDelay(attempt) };
}

// After a successful (re)connection: fix the cursor against the server's newest id,
// (the loop marks all five sources dirty on every connection, finding 5, 6; R8).
export function afterConnect(cursor: number, eventsMaxId: number | null): { cursor: number; reset: boolean } {
  const r = eventsMaxId === null ? { cursor, reset: false } : resetCursor(cursor, eventsMaxId);
  return r;
}

export const HEARTBEAT_S = 15; // the server pings every 15 s (http.py HEARTBEAT_S)
export const IDLE_MS = 3 * HEARTBEAT_S * 1000; // nothing for 3 pings: the stream is dead (finding 2)
export const STABLE_MS = HEARTBEAT_S * 1000; // open this long, or deliver a byte, before the backoff resets (finding 3)

export type ReadResult = { done: true } | { done: false; text: string } | { idle: true };
export type Stream = {
  status: number;
  hasBody: boolean;
  read: (idleMs: number) => Promise<ReadResult>; // rejects on a network failure
  close: () => Promise<void>; // abort the connection
};

// Everything the loop touches, injected like the Scheduler's clock (finding 4).
export type LiveDeps = {
  token: () => string | null;
  open: (cursor: number, token: string) => Promise<Stream>; // rejects on a network failure
  health: () => Promise<Call<HealthOutput>>;
  sleep: (s: number) => Promise<void>;
  now: () => number;
  stopped: () => boolean;
  markAllDirty: () => void;
  setGlobal: (g: Global) => void;
  halt: () => void;
};

export async function runLive(d: LiveDeps, firstCursor: number | null): Promise<void> {
  let cursor = firstCursor;
  let attempt = 0;
  let first = true;
  const backoff = async (network: boolean): Promise<void> => {
    const f = failure(network, attempt);
    if (f.line) d.setGlobal({ kind: "disconnected", retryInS: f.retryInS });
    attempt += 1;
    await d.sleep(f.retryInS);
  };
  // An unknown cursor (health failed on first load) never opens the stream at after=0:
  // read health under the backoff first (finding 1).
  while (cursor === null && !d.stopped()) {
    const h = await d.health();
    if (d.stopped()) return;
    if (h.kind === "unauthorized") return d.halt();
    if (h.kind === "ok") {
      cursor = h.data.events_max_id;
      break;
    }
    await backoff(h.kind === "disconnected");
  }
  while (!d.stopped() && cursor !== null) {
    const token = d.token();
    if (token === null) return;
    // a fresh parser per connection: a frame cut off by the last stream never joins the next one
    const parser = new SseParser();
    let network = false;
    let stream: Stream | null = null;
    try {
      stream = await d.open(cursor, token);
      const answer = classifyStream(stream.status);
      if (answer === "halt") {
        await stream.close();
        d.halt(); // shows the no-token instruction, stops panels and this loop
        return;
      }
      if (answer === "ok" && stream.hasBody) {
        const openedAt = d.now();
        d.setGlobal({ kind: "ok" });
        let reconnect = false;
        if (!first) {
          const h = await d.health();
          if (h.kind === "unauthorized") return d.halt();
          const a = afterConnect(cursor, h.kind === "ok" ? h.data.events_max_id : null);
          cursor = a.cursor;
          reconnect = a.reset; // reopen so the stream starts at the lowered cursor
        }
        first = false;
        d.markAllDirty();
        if (!reconnect && !d.stopped()) {
          for (;;) {
            const r = await stream.read(IDLE_MS);
            if ("idle" in r) {
              network = true; // silent server: the normal network-failure path
              break;
            }
            if (r.done) break;
            attempt = 0; // a byte arrived (a ping counts): the connection is alive
            const evs = parser.push(r.text);
            for (const ev of evs) cursor = followCursor(cursor, ev.id);
            if (evs.length > 0) d.markAllDirty();
          }
        }
        if (d.now() - openedAt >= STABLE_MS) attempt = 0;
        await stream.close();
        if (reconnect) continue;
      }
    } catch {
      if (d.stopped()) return;
      network = true;
    }
    if (d.stopped()) return;
    await stream?.close().catch(() => undefined);
    await backoff(network);
  }
}

let running = false;
let stopped = false;
let ctl: AbortController | null = null;
let sleeper: ReturnType<typeof setTimeout> | null = null;
let wake: (() => void) | null = null;

export function stopLive(): void {
  stopped = true;
  ctl?.abort();
  if (sleeper !== null) clearTimeout(sleeper);
  sleeper = null;
  wake?.();
}

function sleep(s: number): Promise<void> {
  return new Promise((resolve) => {
    wake = resolve;
    sleeper = setTimeout(resolve, s * 1000);
  });
}

async function openStream(cursor: number, token: string): Promise<Stream> {
  const c = new AbortController();
  ctl = c;
  const res = await fetch("/v1/events?after=" + cursor, {
    headers: { Authorization: `Bearer ${token}` },
    signal: c.signal,
  });
  const reader = res.status === 200 && res.body !== null ? res.body.getReader() : null;
  const dec = new TextDecoder();
  return {
    status: res.status,
    hasBody: reader !== null,
    read: async (idleMs) => {
      if (reader === null) return { done: true };
      let timer: ReturnType<typeof setTimeout> | undefined;
      const idle = new Promise<ReadResult>((resolve) => {
        timer = setTimeout(() => resolve({ idle: true }), idleMs);
      });
      try {
        const data = reader.read().then((r): ReadResult =>
          r.done ? { done: true } : { done: false, text: dec.decode(r.value, { stream: true }) });
        return await Promise.race([data, idle]);
      } finally {
        clearTimeout(timer);
      }
    },
    close: async () => {
      c.abort();
      await res.body?.cancel().catch(() => undefined);
    },
  };
}

// One stream per page: a second call while running does nothing.
export function startLive(firstCursor: number | null): void {
  if (running) return;
  running = true;
  stopped = false;
  onHalt(stopLive);
  void runLive(
    {
      token: getToken,
      open: openStream,
      health: () => call<HealthOutput>("/v1/health"),
      sleep,
      now: () => Date.now(),
      stopped: () => stopped,
      markAllDirty,
      setGlobal,
      halt,
    },
    firstCursor,
  );
}
