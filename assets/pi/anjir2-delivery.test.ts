import { test as nodeTest } from "node:test";
import assert from "node:assert/strict";
import {
  chmodSync,
  existsSync,
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  statSync,
  symlinkSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { connect, createServer, type Server, type Socket } from "node:net";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import {
  ACK_LIMIT,
  CUSTOM_TYPE,
  DeliveryReceiver,
  MAX_ID_BYTES,
  REQUEST_LIMIT,
  encodeAck,
  endpointFor,
  isWindowsAbsolute,
  parseRequest,
  type MetadataCommand,
  type ReceiverOptions,
} from "./anjir2-delivery.ts";
import anjir2Delivery from "./anjir2-delivery.ts";

/**
 * The existing tests that need unix sockets, unix file modes or /tmp paths.
 * On a win32 host they skip with the reason given here; the win32 tests below
 * run there with real named pipes.
 */
const WINDOWS_SKIPS: Record<string, string> = {
  "the endpoint is deterministic and pinned for the Go side": "uses unix path text",
  "no socket without a usable pane, session file and directory": "uses chmod, a symlink and unix socket paths",
  "default dir when the env is unset": "checks unix directory modes and a unix socket",
  "unsafe existing default dir: no listen and no chmod": "checks unix directory modes",
  "env set: the env dir, no default dir created": "uses a unix socket under /tmp",
  "no HERDR_PANE_ID: no dir created": "uses a /tmp path",
  "an existing endpoint is refused and preserved": "uses a unix socket",
  "an idle delivery is acknowledged only after Pi emits its message_start": "uses a unix socket",
  "a busy delivery is acknowledged only when the follow-up is drained": "uses a unix socket",
  "an unmatched event never acknowledges": "uses a unix socket",
  "concurrent duplicates inject once and both are acknowledged": "uses a unix socket",
  "a duplicate after observation is acknowledged without a second injection": "uses a unix socket",
  "a lost ack is recovered by a reconnect without a second injection": "uses a unix socket",
  "invalid frames are refused without an ack or an injection": "uses a unix socket",
  "an oversize frame is refused": "uses a unix socket",
  "a truncated frame is refused at the frame deadline": "uses a unix socket",
  "unicode text arrives whole": "uses a unix socket",
  "an acknowledged peer that withholds its FIN frees its slot at the hard cap": "uses a unix socket half-open stream",
  "cleanup never overwrites a path it did not create": "uses a unix socket and a /tmp path",
  "the endpoint is owner-only": "checks a unix socket mode",
  "shutdown closes the listener and removes only our endpoint": "uses a unix socket",
  "a foreign path at the endpoint is preserved on shutdown": "uses a unix socket",
  "a switch closes the old endpoint and opens the new one": "uses a unix socket",
  "capacity fails closed": "uses a unix socket",
  "the client cap fails closed": "uses a unix socket",
  "an event after shutdown never acknowledges": "uses a unix socket",
  "the observation deadline closes the connection without an ack": "uses a unix socket",
  "the extension entry wires session_start, message_start and session_shutdown": "uses a unix socket under /tmp",
  "an alias and a moved pane id keep one receiver": "uses a unix socket",
  "two terminals sharing one session listen and inject apart": "uses a unix socket",
  "ambiguous or foreign processes refuse startup and injection": "uses a unix socket",
  "a session, terminal or process change after startup refuses new injections": "uses a unix socket",
  "metadata timeout, malformed, oversize and unknown replies fail closed": "uses a unix socket",
  "a shutdown during start is not reopened by the pending start": "uses a unix socket",
  "a delayed proof cannot listen or inject after stop": "uses a unix socket",
  "concurrent duplicates during the proof inject exactly once": "uses a unix socket",
  "the receiver's Pi surface carries no editor method": "uses a unix socket",
};

function test(name: string, fn: (t: any) => void | Promise<void>): void {
  if (process.platform === "win32" && WINDOWS_SKIPS[name] !== undefined) {
    nodeTest(name, { skip: WINDOWS_SKIPS[name] }, () => {});
    return;
  }
  nodeTest(name, fn);
}

/** The pid the fake process list reports as this process. */
const SELF_PID = 96107;
/** The opaque terminal id the fake herdr reports. Evidence only. */
const TERMINAL = "term_66011ee2cf8391f4";
/** One metadata reply over the receiver's 256 KiB cap. */
const OVERSIZE_REPLY = "x".repeat(256 * 1024 + 1);

type Sent = { message: any; options: any };

/**
 * A faithful stand-in for the Pi 1.5.2 message API: sendMessage returns void
 * and dispatches asynchronously (dist/core/extensions/types.d.ts:1303-1306).
 * "idle" emits message_start on the next tick, like _startRun for a custom
 * message (dist/core/agent-session.js:1972); "busy" queues it until drain(),
 * like agent.followUp (dist/core/agent-session.js:1966); "none" never emits,
 * like a session that stays busy.
 */
class FakePi {
  handlers = new Map<string, Array<(event: any, ctx: any) => unknown>>();
  sent: Sent[] = [];
  auto: "idle" | "busy" | "none" = "none";
  /** How long the idle branch takes to emit, so a test can look before it does. */
  idleDelayMs = 0;
  queued: any[] = [];
  /** What the extension put on Pi's shared event bus, in order. */
  bus: Array<[string, any]> = [];
  events = { emit: (channel: string, data: any) => void this.bus.push([channel, data]) };

  on(event: string, handler: (event: any, ctx: any) => unknown): () => void {
    const list = this.handlers.get(event) ?? [];
    list.push(handler);
    this.handlers.set(event, list);
    return () => {};
  }

  sendMessage(message: any, options: any): void {
    this.sent.push({ message, options });
    if (this.auto === "idle") {
      const emit = () => {
        void this.emit("message_start", { type: "message_start", message: { role: "custom", ...message } });
      };
      if (this.idleDelayMs > 0) setTimeout(emit, this.idleDelayMs);
      else setImmediate(emit);
    } else if (this.auto === "busy") {
      this.queued.push(message);
    }
  }

  async emit(event: string, payload: any, ctx?: any): Promise<void> {
    for (const handler of this.handlers.get(event) ?? []) await handler(payload, ctx);
  }

  async drain(): Promise<void> {
    const queued = this.queued;
    this.queued = [];
    for (const message of queued) {
      await this.emit("message_start", { type: "message_start", message: { role: "custom", ...message } });
    }
  }
}

function tempDir(): string {
  const dir = mkdtempSync("/tmp/anjir2-pi-");
  if (Buffer.byteLength(join(dir, "p-0123456789abcdef.sock"), "utf8") > 100) {
    rmSync(dir, { recursive: true, force: true });
    throw new Error("the temp directory is too long for a unix socket path");
  }
  return dir;
}

interface Harness {
  dir: string;
  sessionFile: string;
  pane: string;
  pi: FakePi;
  receiver: DeliveryReceiver;
  meta: Meta;
  env: Record<string, string | undefined>;
  endpoint: string;
  cleanup(): Promise<void>;
}

type HarnessOptions = Omit<ReceiverOptions, "env" | "metadataCommand" | "selfPid"> & {
  env?: (dir: string, pane: string) => Record<string, string | undefined>;
  canonical?: string;
  terminal?: string;
};

/** The state one fake metadata command answers from, mutable between proofs. */
interface Meta {
  pane: string;
  canonical: string;
  terminal: string;
  sessionFile: string;
  agent: string;
  procs: Array<{ pid: number; name: string; argv0: string; cmdline?: string }>;
  mode: "ok" | "reject" | "hang" | "malformed" | "oversize";
  delayMs: number;
  /** Every command the proof issued, in order. */
  calls: string[][];
}

/** A deterministic fake of the read-only herdr commands of the proof. */
function fakeMetadata(meta: Meta): MetadataCommand {
  return async (args: string[]) => {
    meta.calls.push(args);
    if (meta.delayMs > 0) await delay(meta.delayMs);
    if (meta.mode === "reject") throw new Error("herdr: socket closed");
    if (meta.mode === "hang") return new Promise<string>(() => {});
    if (meta.mode === "malformed") return "not json";
    if (meta.mode === "oversize") return OVERSIZE_REPLY;
    if (args[0] === "pane" && args[1] === "get") {
      return JSON.stringify({
        result: {
          pane: {
            pane_id: meta.canonical,
            terminal_id: meta.terminal,
            agent: meta.agent,
            agent_session: { agent: "pi", kind: "path", source: "herdr:pi", value: meta.sessionFile },
          },
        },
      });
    }
    if (args[0] === "pane" && args[1] === "process-info") {
      return JSON.stringify({
        result: { process_info: { pane_id: meta.canonical, shell_pid: 1, foreground_processes: meta.procs } },
      });
    }
    throw new Error("unexpected metadata command");
  };
}

/** The default proof state of one test session. */
function metaFor(sessionFile: string, pane: string): Meta {
  return {
    pane,
    canonical: pane,
    terminal: TERMINAL,
    sessionFile,
    agent: "pi",
    procs: [{ pid: SELF_PID, name: "node", argv0: "pi" }],
    mode: "ok",
    delayMs: 0,
    calls: [],
  };
}

function harness(options: HarnessOptions = {}): Harness {
  const dir = tempDir();
  const sessionFile = join(dir, "session.jsonl");
  writeFileSync(sessionFile, "");
  const pane = "w8:pEX";
  const pi = new FakePi();
  const env = options.env ? options.env(dir, pane) : { ANJIR2_PI_SOCKET_DIR: dir, HERDR_PANE_ID: pane };
  const meta: Meta = {
    pane,
    canonical: options.canonical ?? pane,
    terminal: options.terminal ?? TERMINAL,
    sessionFile,
    agent: "pi",
    procs: [{ pid: SELF_PID, name: "node", argv0: "pi" }],
    mode: "ok",
    delayMs: 0,
    calls: [],
  };
  const receiver = new DeliveryReceiver(pi, {
    ...options,
    env,
    metadataCommand: fakeMetadata(meta),
    selfPid: SELF_PID,
  });
  return {
    dir,
    sessionFile,
    pane,
    pi,
    receiver,
    meta,
    env,
    endpoint: endpointFor(dir, meta.terminal, sessionFile),
    cleanup: async () => {
      await receiver.stop();
      rmSync(dir, { recursive: true, force: true });
    },
  };
}

function ctxFor(sessionFile: string | undefined, mode = "tui") {
  return { mode, sessionManager: { getSessionFile: () => sessionFile } };
}

function open(endpoint: string, options: { allowHalfOpen?: boolean } = {}): Promise<Socket> {
  return new Promise((resolve, reject) => {
    const socket = connect({ path: endpoint, allowHalfOpen: options.allowHalfOpen ?? false });
    socket.once("connect", () => {
      socket.on("error", () => {});
      resolve(socket);
    });
    socket.once("error", reject);
  });
}

interface Reader {
  next(timeoutMs?: number): Promise<string>;
  readonly closed: boolean;
}

/** Reads newline-delimited ack frames, keeping a line that arrives early. */
function ackReader(socket: Socket): Reader {
  let buf = "";
  let closed = false;
  const lines: string[] = [];
  const waiters: Array<(line: string) => void> = [];
  const push = (line: string) => {
    const waiter = waiters.shift();
    if (waiter) waiter(line);
    else lines.push(line);
  };
  socket.on("data", (chunk: Buffer) => {
    buf += chunk.toString("utf8");
    for (;;) {
      const nl = buf.indexOf("\n");
      if (nl === -1) break;
      push(buf.slice(0, nl));
      buf = buf.slice(nl + 1);
    }
  });
  socket.on("close", () => {
    closed = true;
    for (const waiter of waiters.splice(0)) waiter("");
  });
  return {
    next(timeoutMs = 2000): Promise<string> {
      if (lines.length > 0) return Promise.resolve(lines.shift() as string);
      if (closed) return Promise.resolve("");
      return new Promise((resolve) => {
        let waiter: (line: string) => void = () => {};
        const timer = setTimeout(() => {
          const i = waiters.indexOf(waiter);
          if (i !== -1) waiters.splice(i, 1);
          resolve("");
        }, timeoutMs);
        waiter = (line: string) => {
          clearTimeout(timer);
          resolve(line);
        };
        waiters.push(waiter);
      });
    },
    get closed() {
      return closed;
    },
  };
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function frame(id: string, text: string): string {
  return JSON.stringify({ id, text }) + "\n";
}

function ackFor(id: string): string {
  return JSON.stringify({ ok: true, id });
}

test("the endpoint is deterministic and pinned for the Go side", () => {
  const a = endpointFor("/tmp/s", TERMINAL, "/home/u/.pi/sessions/abc.jsonl");
  assert.equal(a, "/tmp/s/p-d93a1deae6e6814b.sock");
  assert.equal(a, endpointFor("/tmp/s", TERMINAL, "/home/u/.pi/sessions/abc.jsonl"));
  assert.notEqual(a, endpointFor("/tmp/s", TERMINAL, "/home/u/.pi/sessions/def.jsonl"));
  assert.notEqual(a, endpointFor("/tmp/s", "term-other", "/home/u/.pi/sessions/abc.jsonl"));
});

test("the wire limits and the ack frame match the Go sender", () => {
  assert.equal(REQUEST_LIMIT, 8 << 20);
  assert.equal(ACK_LIMIT, 64 << 10);
  assert.equal(MAX_ID_BYTES, 1024);
  assert.equal(encodeAck("x").toString("utf8"), '{"ok":true,"id":"x"}\n');
  assert.equal(encodeAck("a\nb").toString("utf8"), '{"ok":true,"id":"a\\nb"}\n');
});

test("parseRequest accepts the exact frame and refuses everything else", () => {
  const good: Array<[string, string, string]> = [
    ['{"id":"a","text":"b"}', "a", "b"],
    ['{"text":"b","id":"a"}', "a", "b"],
    ['{"id":"a","text":"line\\nline"}', "a", "line\nline"],
    ['{"id":"a","text":"😀 漢字"}', "a", "😀 漢字"],
    [' { "id" : "a" , "text" : "b" } ', "a", "b"],
  ];
  for (const [input, id, text] of good) {
    assert.deepEqual(parseRequest(input), { id, text }, input);
  }
  const bad = [
    '{"id":"a","text":"b","id":"c"}',
    '{"id":"a","i\\u0064":"c","text":"b"}',
    '{"id":"a","text":"b","x":1}',
    '{"id":1,"text":"b"}',
    '{"id":"a","text":1}',
    '{"id":"","text":"b"}',
    '{"id":"a","text":""}',
    '{"id":"a","text":"   "}',
    '{"id":"a"}',
    '{"id":"a","text":"b"',
    '{"id":"a","text":"b",}',
    '{"id":"a","text":"b"} x',
    '{"id":"a","text":"b"}{"id":"c","text":"d"}',
    '{"id":"a","text":"\\ud800"}',
    '{"id":"a","text":"b","text":"c"}',
    "not json",
    "[]",
    "",
  ];
  for (const input of bad) {
    assert.equal(typeof parseRequest(input), "string", input);
  }
});

test("no socket without a usable pane, session file and directory", async () => {
  const cases: Array<{
    name: string;
    env?: (dir: string, pane: string) => Record<string, string | undefined>;
    setup?: (h: Harness) => void;
    mode?: string;
    file?: (h: Harness) => string | undefined;
  }> = [
    { name: "no pane", env: (dir) => ({ ANJIR2_PI_SOCKET_DIR: dir }) },
    { name: "no session file", file: () => undefined },
    { name: "not a TUI", mode: "rpc" },
    { name: "a relative directory", env: (_dir, pane) => ({ ANJIR2_PI_SOCKET_DIR: "relative", HERDR_PANE_ID: pane }) },
    { name: "a missing directory", env: (dir, pane) => ({ ANJIR2_PI_SOCKET_DIR: join(dir, "missing"), HERDR_PANE_ID: pane }) },
    {
      name: "a group-readable directory",
      setup: (h) => chmodSync(h.dir, 0o755),
    },
    {
      name: "a symlinked directory",
      env: (dir, pane) => ({ ANJIR2_PI_SOCKET_DIR: join(dir, "link"), HERDR_PANE_ID: pane }),
      setup: (h) => symlinkSync(h.dir, join(h.dir, "link")),
    },
  ];
  for (const c of cases) {
    const h = harness(c.env ? { env: c.env } : {});
    try {
      c.setup?.(h);
      await h.receiver.start(ctxFor(c.file ? c.file(h) : h.sessionFile, c.mode));
      assert.equal(existsSync(h.endpoint), false, c.name);
    } finally {
      await h.cleanup();
    }
  }
});

/**
 * Runs fn with process.env.HOME pointing at home, then restores it. The
 * receiver reads the home with os.homedir(), so the default directory follows
 * this value.
 */
async function withHome(home: string, fn: () => Promise<void>): Promise<void> {
  const savedHome = process.env.HOME;
  const savedProfile = process.env.USERPROFILE;
  process.env.HOME = home;
  process.env.USERPROFILE = home;
  try {
    await fn();
  } finally {
    if (savedHome === undefined) delete process.env.HOME;
    else process.env.HOME = savedHome;
    if (savedProfile === undefined) delete process.env.USERPROFILE;
    else process.env.USERPROFILE = savedProfile;
  }
}

test("default dir when the env is unset", async () => {
  const root = tempDir();
  const sessionFile = join(root, "session.jsonl");
  writeFileSync(sessionFile, "");
  const pane = "w8:pEX";
  const home = join(root, "home");
  mkdirSync(home, { mode: 0o700 });
  const socketDir = join(home, ".anjir2", "pi");
  const pi = new FakePi();
  const meta = metaFor(sessionFile, pane);
  const receiver = new DeliveryReceiver(pi, { env: { HERDR_PANE_ID: pane }, metadataCommand: fakeMetadata(meta), selfPid: SELF_PID });
  try {
    await withHome(home, async () => {
      await receiver.start(ctxFor(sessionFile));
    });
    assert.equal(statSync(join(home, ".anjir2")).mode & 0o777, 0o700);
    assert.equal(statSync(socketDir).mode & 0o777, 0o700);
    const endpoint = endpointFor(socketDir, TERMINAL, sessionFile);
    assert.equal(receiver.path, endpoint);
    assert.equal(existsSync(endpoint), true);
    const socket = await open(endpoint);
    socket.destroy();
  } finally {
    await receiver.stop();
    rmSync(root, { recursive: true, force: true });
  }
});

test("unsafe existing default dir: no listen and no chmod", async () => {
  const root = tempDir();
  const sessionFile = join(root, "session.jsonl");
  writeFileSync(sessionFile, "");
  const pane = "w8:pEX";
  const home = join(root, "home");
  const socketDir = join(home, ".anjir2", "pi");
  mkdirSync(socketDir, { recursive: true, mode: 0o755 });
  chmodSync(socketDir, 0o755);
  const pi = new FakePi();
  const meta = metaFor(sessionFile, pane);
  const receiver = new DeliveryReceiver(pi, { env: { HERDR_PANE_ID: pane }, metadataCommand: fakeMetadata(meta), selfPid: SELF_PID });
  try {
    await withHome(home, async () => {
      await receiver.start(ctxFor(sessionFile));
    });
    assert.equal(receiver.path, "");
    assert.equal(existsSync(endpointFor(socketDir, TERMINAL, sessionFile)), false);
    assert.equal(statSync(socketDir).mode & 0o777, 0o755);
  } finally {
    await receiver.stop();
    rmSync(root, { recursive: true, force: true });
  }
});

test("env set: the env dir, no default dir created", async () => {
  const root = tempDir();
  const home = join(root, "home");
  mkdirSync(home, { mode: 0o700 });
  const h = harness();
  try {
    await withHome(home, async () => {
      await h.receiver.start(ctxFor(h.sessionFile));
    });
    assert.equal(h.receiver.path, h.endpoint);
    assert.equal(existsSync(h.endpoint), true);
    assert.equal(existsSync(join(home, ".anjir2")), false);
  } finally {
    await h.cleanup();
    rmSync(root, { recursive: true, force: true });
  }
});

test("no HERDR_PANE_ID: no dir created", async () => {
  const root = tempDir();
  const sessionFile = join(root, "session.jsonl");
  writeFileSync(sessionFile, "");
  const home = join(root, "home");
  mkdirSync(home, { mode: 0o700 });
  const pi = new FakePi();
  const meta = metaFor(sessionFile, "w8:pEX");
  const receiver = new DeliveryReceiver(pi, { env: {}, metadataCommand: fakeMetadata(meta), selfPid: SELF_PID });
  try {
    await withHome(home, async () => {
      await receiver.start(ctxFor(sessionFile));
    });
    assert.equal(receiver.path, "");
    assert.equal(existsSync(join(home, ".anjir2")), false);
  } finally {
    await receiver.stop();
    rmSync(root, { recursive: true, force: true });
  }
});

test("an existing endpoint is refused and preserved", async () => {
  const h = harness();
  try {
    writeFileSync(h.endpoint, "foreign");
    await h.receiver.start(ctxFor(h.sessionFile));
    assert.equal(readFileSync(h.endpoint, "utf8"), "foreign");
    await assert.rejects(open(h.endpoint));
  } finally {
    await h.cleanup();
  }
});

test("an idle delivery is acknowledged only after Pi emits its message_start", async () => {
  const h = harness();
  try {
    // The fake's own idle branch emits, as _startRun does for a custom message;
    // the delay leaves a window to look before the event lands.
    h.pi.auto = "idle";
    h.pi.idleDelayMs = 120;
    await h.receiver.start(ctxFor(h.sessionFile));
    const socket = await open(h.endpoint);
    const reader = ackReader(socket);
    socket.write(frame("d1", "hello"));
    assert.equal(await reader.next(40), "");
    assert.equal(h.pi.sent.length, 1);
    const sent = h.pi.sent[0];
    assert.equal(sent.message.customType, CUSTOM_TYPE);
    assert.equal(sent.message.content, "hello");
    assert.equal(sent.message.display, true);
    assert.deepEqual(sent.options, { triggerTurn: true, deliverAs: "followUp" });
    assert.equal(sent.message.details.id, "d1");
    assert.equal(sent.message.details.session, h.sessionFile);
    assert.equal(typeof sent.message.details.nonce, "string");
    assert.equal(await reader.next(), ackFor("d1"));
  } finally {
    await h.cleanup();
  }
});

test("a busy delivery is acknowledged only when the follow-up is drained", async () => {
  const h = harness();
  try {
    h.pi.auto = "busy";
    await h.receiver.start(ctxFor(h.sessionFile));
    const socket = await open(h.endpoint);
    const reader = ackReader(socket);
    socket.write(frame("d2", "later"));
    assert.equal(await reader.next(150), "");
    assert.equal(h.pi.sent.length, 1);
    await h.pi.drain();
    assert.equal(await reader.next(), ackFor("d2"));
  } finally {
    await h.cleanup();
  }
});

test("an unmatched event never acknowledges", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const socket = await open(h.endpoint);
    const reader = ackReader(socket);
    socket.write(frame("d3", "text"));
    assert.equal(await reader.next(150), "");
    const message = { role: "custom", ...h.pi.sent[0].message };
    const wrong = [
      { ...message, customType: "other" },
      { ...message, role: "user" },
      { ...message, details: { ...message.details, id: "other" } },
      { ...message, details: { ...message.details, nonce: "other" } },
      { ...message, details: { ...message.details, session: "/other" } },
      { ...message, details: null },
      { ...message, details: "text" },
    ];
    for (const m of wrong) {
      await h.pi.emit("message_start", { type: "message_start", message: m });
    }
    assert.equal(await reader.next(150), "");
    await h.pi.emit("message_start", { type: "message_start", message });
    assert.equal(await reader.next(), ackFor("d3"));
  } finally {
    await h.cleanup();
  }
});

test("concurrent duplicates inject once and both are acknowledged", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const a = await open(h.endpoint);
    const b = await open(h.endpoint);
    const ra = ackReader(a);
    const rb = ackReader(b);
    a.write(frame("d4", "once"));
    b.write(frame("d4", "once"));
    assert.equal(await ra.next(150), "");
    assert.equal(await rb.next(150), "");
    assert.equal(h.pi.sent.length, 1);
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    assert.equal(await ra.next(), ackFor("d4"));
    assert.equal(await rb.next(), ackFor("d4"));
  } finally {
    await h.cleanup();
  }
});

test("a duplicate after observation is acknowledged without a second injection", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const first = await open(h.endpoint);
    const r1 = ackReader(first);
    first.write(frame("d5", "text"));
    assert.equal(await r1.next(150), "");
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    assert.equal(await r1.next(), ackFor("d5"));
    const second = await open(h.endpoint);
    const r2 = ackReader(second);
    second.write(frame("d5", "text"));
    assert.equal(await r2.next(), ackFor("d5"));
    assert.equal(h.pi.sent.length, 1);
  } finally {
    await h.cleanup();
  }
});

test("a lost ack is recovered by a reconnect without a second injection", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const first = await open(h.endpoint);
    first.write(frame("d6", "text"));
    await delay(50);
    first.destroy();
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    const second = await open(h.endpoint);
    const reader = ackReader(second);
    second.write(frame("d6", "text"));
    assert.equal(await reader.next(), ackFor("d6"));
    assert.equal(h.pi.sent.length, 1);
  } finally {
    await h.cleanup();
  }
});

test("invalid frames are refused without an ack or an injection", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const bad: Array<string | Buffer> = [
      "not json\n",
      '{"id":"a"}\n',
      '{"id":"a","text":"b","x":1}\n',
      '{"id":"a","id":"b","text":"c"}\n',
      '{"id":"a","i\\u0064":"b","text":"c"}\n',
      '{"id":1,"text":"b"}\n',
      '{"id":"","text":"b"}\n',
      '{"id":"a","text":""}\n',
      '{"id":"a","text":"b"} trailing\n',
      Buffer.from([0x7b, 0x22, 0x69, 0x64, 0x22, 0x3a, 0x22, 0xff, 0x22, 0x7d, 0x0a]),
    ];
    for (const input of bad) {
      const socket = await open(h.endpoint);
      const reader = ackReader(socket);
      socket.write(input);
      assert.equal(await reader.next(500), "", String(input));
      assert.equal(reader.closed, true, String(input));
    }
    assert.equal(h.pi.sent.length, 0);
  } finally {
    await h.cleanup();
  }
});

test("an oversize frame is refused", async () => {
  const h = harness({ requestLimit: 1024 });
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const socket = await open(h.endpoint);
    const reader = ackReader(socket);
    socket.write(Buffer.alloc(2048, 0x61));
    assert.equal(await reader.next(500), "");
    assert.equal(reader.closed, true);
    assert.equal(h.pi.sent.length, 0);
  } finally {
    await h.cleanup();
  }
});

test("a truncated frame is refused at the frame deadline", async () => {
  const h = harness({ frameDeadlineMs: 50 });
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const socket = await open(h.endpoint);
    const reader = ackReader(socket);
    socket.write('{"id":"a","text":"b"');
    assert.equal(await reader.next(500), "");
    assert.equal(reader.closed, true);
    assert.equal(h.pi.sent.length, 0);
  } finally {
    await h.cleanup();
  }
});

test("unicode text arrives whole", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const text = "line one\nline two — emoji 😀 漢字";
    const socket = await open(h.endpoint);
    const reader = ackReader(socket);
    socket.write(frame("d7", text));
    assert.equal(await reader.next(150), "");
    assert.equal(h.pi.sent[0].message.content, text);
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    assert.equal(await reader.next(), ackFor("d7"));
  } finally {
    await h.cleanup();
  }
});

test("an acknowledged peer that withholds its FIN frees its slot at the hard cap", async () => {
  const h = harness({ maxClients: 1, frameDeadlineMs: 30, observeDeadlineMs: 30, clientLifetimeMs: 100 });
  try {
    h.pi.auto = "idle";
    await h.receiver.start(ctxFor(h.sessionFile));
    // allowHalfOpen keeps the client from answering the ack with its own FIN.
    const stuck = await open(h.endpoint, { allowHalfOpen: true });
    const r1 = ackReader(stuck);
    stuck.write(frame("h1", "text"));
    assert.equal(await r1.next(), ackFor("h1"));
    await delay(200);
    const second = await open(h.endpoint);
    const r2 = ackReader(second);
    second.write(frame("h2", "text"));
    assert.equal(await r2.next(), ackFor("h2"));
  } finally {
    await h.cleanup();
  }
});

test("cleanup never overwrites a path it did not create", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    unlinkSync(h.endpoint);
    writeFileSync(h.endpoint, "foreign");
    // The name an earlier version used for its backup, already taken.
    const taken = `${h.endpoint}.anjir2-foreign-${process.pid}`;
    writeFileSync(taken, "preexisting");
    await h.receiver.stop();
    assert.equal(readFileSync(h.endpoint, "utf8"), "foreign");
    assert.equal(readFileSync(taken, "utf8"), "preexisting");
    const names = readdirSync(h.dir).sort();
    assert.deepEqual(names, ["session.jsonl", taken.split("/").pop(), h.endpoint.split("/").pop()].sort());
  } finally {
    await h.cleanup();
  }
});

test("the endpoint is owner-only", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const st = lstatSync(h.endpoint);
    assert.equal(st.isSocket(), true);
    assert.equal(st.mode & 0o077, 0);
  } finally {
    await h.cleanup();
  }
});

test("shutdown closes the listener and removes only our endpoint", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    assert.equal(existsSync(h.endpoint), true);
    await h.receiver.stop();
    assert.equal(existsSync(h.endpoint), false);
    await assert.rejects(open(h.endpoint));
  } finally {
    await h.cleanup();
  }
});

test("a foreign path at the endpoint is preserved on shutdown", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    unlinkSync(h.endpoint);
    writeFileSync(h.endpoint, "foreign");
    await h.receiver.stop();
    assert.equal(readFileSync(h.endpoint, "utf8"), "foreign");
  } finally {
    await h.cleanup();
  }
});

test("a switch closes the old endpoint and opens the new one", async () => {
  const h = harness();
  try {
    const other = join(h.dir, "other.jsonl");
    writeFileSync(other, "");
    await h.receiver.start(ctxFor(h.sessionFile));
    const first = h.receiver.path;
    h.meta.sessionFile = other;
    await h.receiver.start(ctxFor(other));
    assert.equal(existsSync(first), false);
    assert.equal(existsSync(h.receiver.path), true);
    assert.notEqual(h.receiver.path, first);
  } finally {
    await h.cleanup();
  }
});

test("capacity fails closed", async () => {
  const h = harness({ maxTracked: 1 });
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const first = await open(h.endpoint);
    const r1 = ackReader(first);
    first.write(frame("d8", "one"));
    assert.equal(await r1.next(150), "");
    const second = await open(h.endpoint);
    const r2 = ackReader(second);
    second.write(frame("d9", "two"));
    assert.equal(await r2.next(500), "");
    assert.equal(r2.closed, true);
    assert.equal(h.pi.sent.length, 1);
  } finally {
    await h.cleanup();
  }
});

test("the client cap fails closed", async () => {
  const h = harness({ maxClients: 1 });
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const first = await open(h.endpoint);
    const second = await open(h.endpoint);
    const reader = ackReader(second);
    assert.equal(await reader.next(500), "");
    assert.equal(reader.closed, true);
    first.destroy();
  } finally {
    await h.cleanup();
  }
});

test("an event after shutdown never acknowledges", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const socket = await open(h.endpoint);
    const reader = ackReader(socket);
    socket.write(frame("d11", "text"));
    assert.equal(await reader.next(150), "");
    await h.receiver.stop();
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    assert.equal(await reader.next(150), "");
    assert.equal(reader.closed, true);
  } finally {
    await h.cleanup();
  }
});

test("the observation deadline closes the connection without an ack", async () => {
  const h = harness({ observeDeadlineMs: 50 });
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    const first = await open(h.endpoint);
    const r1 = ackReader(first);
    first.write(frame("d10", "text"));
    assert.equal(await r1.next(500), "");
    assert.equal(r1.closed, true);
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    const second = await open(h.endpoint);
    const r2 = ackReader(second);
    second.write(frame("d10", "text"));
    assert.equal(await r2.next(), ackFor("d10"));
    assert.equal(h.pi.sent.length, 1);
  } finally {
    await h.cleanup();
  }
});

test("a Pi dialog is reported to herdr as blocked until it closes", async () => {
  const pi = new FakePi();
  anjir2Delivery(pi as never);
  await pi.emit("ui_prompt_start", { type: "ui_prompt_start", reason: "ui_prompt", kind: "confirm", title: "Deploy?" });
  assert.deepEqual(pi.bus, [["herdr:blocked", { active: true, label: "Deploy?" }]]);
  await pi.emit("ui_prompt_end", { type: "ui_prompt_end", reason: "ui_prompt", kind: "confirm", title: "Deploy?" });
  assert.deepEqual(pi.bus.slice(1), [["herdr:blocked", { active: false }]]);
});

test("the extension entry wires session_start, message_start and session_shutdown", async () => {
  const dir = tempDir();
  const sessionFile = join(dir, "session.jsonl");
  writeFileSync(sessionFile, "");
  const pane = "w8:pEX";
  const endpoint = endpointFor(dir, TERMINAL, sessionFile);
  const pi = new FakePi();
  const meta = metaFor(sessionFile, pane);
  const savedDir = process.env.ANJIR2_PI_SOCKET_DIR;
  const savedPane = process.env.HERDR_PANE_ID;
  process.env.ANJIR2_PI_SOCKET_DIR = dir;
  process.env.HERDR_PANE_ID = pane;
  try {
    anjir2Delivery(pi as never, { metadataCommand: fakeMetadata(meta), selfPid: SELF_PID });
    await pi.emit("session_start", { type: "session_start", reason: "startup" }, ctxFor(sessionFile));
    assert.equal(existsSync(endpoint), true);
    const socket = await open(endpoint);
    const reader = ackReader(socket);
    socket.write(frame("e1", "text"));
    assert.equal(await reader.next(150), "");
    await pi.emit("message_start", { type: "message_start", message: { role: "custom", ...pi.sent[0].message } });
    assert.equal(await reader.next(), ackFor("e1"));
    await pi.emit("session_shutdown", { type: "session_shutdown", reason: "quit" });
    assert.equal(existsSync(endpoint), false);
  } finally {
    if (savedDir === undefined) delete process.env.ANJIR2_PI_SOCKET_DIR;
    else process.env.ANJIR2_PI_SOCKET_DIR = savedDir;
    if (savedPane === undefined) delete process.env.HERDR_PANE_ID;
    else process.env.HERDR_PANE_ID = savedPane;
    rmSync(dir, { recursive: true, force: true });
  }
});

test("an alias and a moved pane id keep one receiver", async () => {
  const h = harness({ canonical: "w8:pEX" });
  try {
    // The selected pane is an alias; herdr answers the canonical pane. The
    // endpoint binds the terminal and the session, so it is the same path.
    h.env.HERDR_PANE_ID = "wC:p1";
    await h.receiver.start(ctxFor(h.sessionFile));
    const first = h.receiver.path;
    assert.equal(first, endpointFor(h.dir, TERMINAL, h.sessionFile));
    assert.equal(existsSync(first), true);

    // The canonical pane moves under the same public id; the terminal and the
    // session do not. The running listener takes the move without a restart:
    // the injection proof reads the moved pane and finds this process there.
    h.meta.canonical = "w8:pM";
    const socket = await open(first);
    const reader = ackReader(socket);
    socket.write(frame("m1", "text"));
    assert.equal(await reader.next(150), "");
    assert.equal(h.pi.sent.length, 1);
    assert.equal(h.receiver.path, first);
    const proof = h.meta.calls.filter((args) => args[0] === "pane" && args[1] === "process-info").at(-1);
    assert.deepEqual(proof, ["pane", "process-info", "--pane", "w8:pM"]);
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    assert.equal(await reader.next(), ackFor("m1"));
  } finally {
    await h.cleanup();
  }
});

test("two terminals sharing one session listen and inject apart", async () => {
  const h = harness({ terminal: "term_a" });
  const piB = new FakePi();
  const metaB: Meta = { ...h.meta, terminal: "term_b", calls: [] };
  const receiverB = new DeliveryReceiver(piB, {
    env: { ANJIR2_PI_SOCKET_DIR: h.dir, HERDR_PANE_ID: h.pane },
    metadataCommand: fakeMetadata(metaB),
    selfPid: SELF_PID,
  });
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    await receiverB.start(ctxFor(h.sessionFile));
    const pathA = h.receiver.path;
    const pathB = receiverB.path;
    assert.notEqual(pathA, pathB);

    const a = await open(pathA);
    const ra = ackReader(a);
    a.write(frame("t1", "for A"));
    assert.equal(await ra.next(150), "");
    assert.equal(h.pi.sent.length, 1);
    assert.equal(piB.sent.length, 0);
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    assert.equal(await ra.next(), ackFor("t1"));

    const b = await open(pathB);
    const rb = ackReader(b);
    b.write(frame("t2", "for B"));
    await delay(50);
    assert.equal(piB.sent.length, 1);
    await piB.emit("message_start", { type: "message_start", message: { role: "custom", ...piB.sent[0].message } });
    assert.equal(await rb.next(), ackFor("t2"));
    assert.equal(h.pi.sent.length, 1);
  } finally {
    await receiverB.stop();
    await h.cleanup();
  }
});

test("ambiguous or foreign processes refuse startup and injection", async () => {
  // Two foreground pi processes at startup.
  const two = harness();
  two.meta.procs = [
    { pid: SELF_PID, name: "node", argv0: "pi" },
    { pid: SELF_PID + 1, name: "pi", argv0: "pi" },
  ];
  try {
    await two.receiver.start(ctxFor(two.sessionFile));
    assert.equal(two.receiver.path, "");
    assert.equal(existsSync(two.endpoint), false);
  } finally {
    await two.cleanup();
  }

  // One pi process, but not this process.
  const foreign = harness();
  foreign.meta.procs = [{ pid: SELF_PID + 1, name: "node", argv0: "pi" }];
  try {
    await foreign.receiver.start(ctxFor(foreign.sessionFile));
    assert.equal(foreign.receiver.path, "");
  } finally {
    await foreign.cleanup();
  }

  // The process list changes after startup: the new injection is refused.
  const changed = harness();
  try {
    await changed.receiver.start(ctxFor(changed.sessionFile));
    assert.notEqual(changed.receiver.path, "");
    changed.meta.procs = [{ pid: SELF_PID + 1, name: "node", argv0: "pi" }];
    const socket = await open(changed.endpoint);
    const reader = ackReader(socket);
    socket.write(frame("x1", "text"));
    assert.equal(await reader.next(500), "");
    assert.equal(reader.closed, true);
    assert.equal(changed.pi.sent.length, 0);
  } finally {
    await changed.cleanup();
  }
});

test("a session, terminal or process change after startup refuses new injections", async () => {
  const cases: Array<{ name: string; change: (h: Harness) => void }> = [
    {
      name: "session",
      change: (h) => {
        h.meta.sessionFile = join(h.dir, "other.jsonl");
      },
    },
    { name: "terminal", change: (h) => (h.meta.terminal = "term_other") },
    { name: "agent", change: (h) => (h.meta.agent = "claude") },
    { name: "process", change: (h) => (h.meta.procs = [{ pid: SELF_PID + 1, name: "node", argv0: "pi" }]) },
  ];
  for (const c of cases) {
    const h = harness();
    try {
      await h.receiver.start(ctxFor(h.sessionFile));
      assert.notEqual(h.receiver.path, "", c.name);
      c.change(h);
      const socket = await open(h.endpoint);
      const reader = ackReader(socket);
      socket.write(frame(`c-${c.name}`, "text"));
      assert.equal(await reader.next(500), "", c.name);
      assert.equal(reader.closed, true, c.name);
      assert.equal(h.pi.sent.length, 0, c.name);
    } finally {
      await h.cleanup();
    }
  }
});

test("metadata timeout, malformed, oversize and unknown replies fail closed", async () => {
  const cases: Array<{ name: string; setup: (h: Harness) => void }> = [
    { name: "timeout", setup: (h) => (h.meta.mode = "hang") },
    { name: "malformed", setup: (h) => (h.meta.mode = "malformed") },
    { name: "oversize", setup: (h) => (h.meta.mode = "oversize") },
    { name: "unknown result", setup: (h) => (h.meta.canonical = "") },
    { name: "rejected command", setup: (h) => (h.meta.mode = "reject") },
  ];
  for (const c of cases) {
    const h = harness({ metadataBudgetMs: 40 });
    try {
      c.setup(h);
      await h.receiver.start(ctxFor(h.sessionFile));
      assert.equal(h.receiver.path, "", c.name);
      assert.equal(existsSync(h.endpoint), false, c.name);
    } finally {
      await h.cleanup();
    }
  }

  // A good startup, then a broken proof: the injection is refused, no ack.
  const h = harness({ metadataBudgetMs: 40 });
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    assert.notEqual(h.receiver.path, "");
    h.meta.mode = "hang";
    const socket = await open(h.endpoint);
    const reader = ackReader(socket);
    socket.write(frame("m2", "text"));
    assert.equal(await reader.next(500), "");
    assert.equal(reader.closed, true);
    assert.equal(h.pi.sent.length, 0);
  } finally {
    await h.cleanup();
  }
});

test("a shutdown during start is not reopened by the pending start", async () => {
  // The shutdown lands before the pending start resumes, so the start must not
  // claim the later generation and listen after it.
  const h = harness({ metadataBudgetMs: 500 });
  try {
    const starting = h.receiver.start(ctxFor(h.sessionFile));
    await h.receiver.stop();
    await starting;
    assert.equal(h.receiver.path, "");
    assert.equal(existsSync(h.endpoint), false);

    // The refusal is not a wedge: a later start still listens.
    await h.receiver.start(ctxFor(h.sessionFile));
    assert.equal(h.receiver.path, h.endpoint);
    assert.equal(existsSync(h.endpoint), true);
  } finally {
    await h.cleanup();
  }
});

test("a delayed proof cannot listen or inject after stop", async () => {
  // A start whose proof is still running when stop lands never listens.
  const h = harness({ metadataBudgetMs: 500 });
  try {
    h.meta.delayMs = 100;
    const starting = h.receiver.start(ctxFor(h.sessionFile));
    await delay(20);
    await h.receiver.stop();
    await starting;
    assert.equal(h.receiver.path, "");
    assert.equal(existsSync(h.endpoint), false);
  } finally {
    await h.cleanup();
  }

  // An injection whose proof is still running when stop lands never sends.
  const h2 = harness();
  try {
    await h2.receiver.start(ctxFor(h2.sessionFile));
    assert.notEqual(h2.receiver.path, "");
    h2.meta.delayMs = 100;
    const socket = await open(h2.endpoint);
    const reader = ackReader(socket);
    socket.write(frame("s1", "text"));
    await delay(20);
    await h2.receiver.stop();
    await delay(500);
    assert.equal(h2.pi.sent.length, 0);
    assert.equal(reader.closed, true);
  } finally {
    await h2.cleanup();
  }
});

test("concurrent duplicates during the proof inject exactly once", async () => {
  const h = harness();
  try {
    await h.receiver.start(ctxFor(h.sessionFile));
    h.meta.delayMs = 40;
    const a = await open(h.endpoint);
    const b = await open(h.endpoint);
    const ra = ackReader(a);
    const rb = ackReader(b);
    a.write(frame("dup", "once"));
    b.write(frame("dup", "once"));
    await delay(300);
    assert.equal(h.pi.sent.length, 1);
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    assert.equal(await ra.next(), ackFor("dup"));
    assert.equal(await rb.next(), ackFor("dup"));
  } finally {
    await h.cleanup();
  }
});

test("the receiver's Pi surface carries no editor method", async () => {
  const h = harness();
  try {
    // The receiver injects a message; it never types into an editor.
    for (const name of ["sendKeys", "type", "insert", "setEditorText", "readEditor", "prompt"]) {
      assert.equal(typeof (h.pi as unknown as Record<string, unknown>)[name], "undefined", name);
    }
    await h.receiver.start(ctxFor(h.sessionFile));
    const socket = await open(h.endpoint);
    const reader = ackReader(socket);
    socket.write(frame("p1", "text"));
    assert.equal(await reader.next(150), "");
    assert.equal(h.pi.sent.length, 1);
    await h.pi.emit("message_start", { type: "message_start", message: { role: "custom", ...h.pi.sent[0].message } });
    assert.equal(await reader.next(), ackFor("p1"));
  } finally {
    await h.cleanup();
  }
});


/** A short temp root for the win32 tests: /tmp on unix, TMP on win32. */
function winTempDir(): string {
  const base = process.platform === "win32" ? tmpdir() : "/tmp";
  return mkdtempSync(join(base, "a2w-"));
}

/** A parent pid distinct from SELF_PID for the Windows own-process check. */
const PARENT_PID = SELF_PID + 41;

const PIPE_LINE_RE = /^\\\\\.\\pipe\\anjir2-pi-[0-9a-f]{32}\n$/;

interface WinPaths {
  root: string;
  home: string;
  dir: string;
  sessionFile: string;
  pane: string;
  sockDir: string;
}

function winPaths(dir?: (home: string) => string): WinPaths {
  const root = winTempDir();
  const home = join(root, "home");
  mkdirSync(home, { recursive: true });
  const sockDir = join(root, "s");
  mkdirSync(sockDir);
  const actualDir = dir ? dir(home) : join(home, ".anjir2", "pi");
  if (!dir) mkdirSync(actualDir, { recursive: true });
  const sessionFile = join(root, "session.jsonl");
  writeFileSync(sessionFile, "");
  return { root, home, dir: actualDir, sessionFile, pane: "w8:pEX", sockDir };
}

/** The mapped listen address of a drawn pipe name: the name on win32, else a unix socket path. */
function winPipeMap(sockDir: string): (name: string) => string {
  if (process.platform === "win32") return (name) => name;
  return (name) => join(sockDir, "s-" + name.slice(-12) + ".sock");
}

/** Makes a directory link: a junction on win32, a symlink elsewhere. */
function linkDir(target: string, link: string): void {
  symlinkSync(target, link, process.platform === "win32" ? "junction" : "dir");
}

interface WinOptions {
  paths?: WinPaths;
  procs?: Array<{ pid: number; name: string; argv0: string; cmdline?: string }>;
  pipeAddress?: (name: string) => string;
  parentPid?: number;
  selfPid?: number;
  env?: Record<string, string | undefined>;
}

interface WinHarness {
  paths: WinPaths;
  root: string;
  home: string;
  dir: string;
  sessionFile: string;
  pane: string;
  sockDir: string;
  pi: FakePi;
  meta: Meta;
  receiver: DeliveryReceiver;
  map: (name: string) => string;
  address: string;
  cleanup(): Promise<void>;
}

function winHarness(options: WinOptions = {}): WinHarness {
  const p = options.paths ?? winPaths();
  const pi = new FakePi();
  const meta: Meta = {
    pane: p.pane,
    canonical: p.pane,
    terminal: TERMINAL,
    sessionFile: p.sessionFile,
    agent: "pi",
    procs: options.procs ?? [{ pid: SELF_PID, name: "node", argv0: "pi" }],
    mode: "ok",
    delayMs: 0,
    calls: [],
  };
  const map = options.pipeAddress ?? winPipeMap(p.sockDir);
  const env = options.env ?? { ANJIR2_PI_SOCKET_DIR: p.dir, HERDR_PANE_ID: p.pane };
  const receiver = new DeliveryReceiver(pi, {
    env,
    metadataCommand: fakeMetadata(meta),
    selfPid: options.selfPid ?? SELF_PID,
    parentPid: options.parentPid ?? PARENT_PID,
    system: "win32",
    pipeAddress: map,
  });
  return {
    paths: p,
    root: p.root,
    home: p.home,
    dir: p.dir,
    sessionFile: p.sessionFile,
    pane: p.pane,
    sockDir: p.sockDir,
    pi,
    meta,
    receiver,
    map,
    address: endpointFor(p.dir, TERMINAL, p.sessionFile, "win32"),
    cleanup: async () => {
      await receiver.stop();
      rmSync(p.root, { recursive: true, force: true });
    },
  };
}

/** Starts a win32 receiver with the test home set through HOME and USERPROFILE. */
async function startWin(h: WinHarness): Promise<void> {
  await withHome(h.home, async () => {
    await h.receiver.start(ctxFor(h.sessionFile));
  });
}

test("win32 address file, exact line and the acked cmd.exe parent delivery", async () => {
  const pinned = endpointFor("/tmp/s", TERMINAL, "/home/u/.pi/sessions/abc.jsonl", "win32");
  assert.match(pinned, /p-d93a1deae6e6814b\.pipe$/);
  assert.notEqual(PARENT_PID, SELF_PID);
  const h = winHarness({
    procs: [
      {
        pid: PARENT_PID,
        name: "cmd.exe",
        argv0: "C:\\WINDOWS\\system32\\cmd.exe",
        cmdline: 'C:\\WINDOWS\\system32\\cmd.exe /c ""C:\\Users\\a b\\npm\\pi.cmd""',
      },
    ],
  });
  try {
    h.pi.auto = "idle";
    await startWin(h);
    assert.equal(h.receiver.path, h.address);
    const line = readFileSync(h.address, "utf8");
    assert.equal(Buffer.byteLength(line, "utf8"), 52);
    assert.match(line, PIPE_LINE_RE);
    const name = line.slice(0, -1);
    const socket = await open(h.map(name));
    const reader = ackReader(socket);
    socket.write(frame("w-main", "hello windows"));
    assert.equal(await reader.next(1000), ackFor("w-main"));
    assert.equal(h.pi.sent[0].message.content, "hello windows");
    socket.destroy();
  } finally {
    await h.cleanup();
  }
});

test("win32 ack reaches a paused reader before the connection ends", async () => {
  const h = winHarness();
  try {
    h.pi.auto = "idle";
    await startWin(h);
    const name = readFileSync(h.address, "utf8").slice(0, -1);
    const socket = await open(h.map(name));
    const reader = ackReader(socket);
    socket.pause();
    socket.write(frame("w-pause", "paused"));
    const sentDeadline = Date.now() + 1000;
    while (h.pi.sent.length === 0 && Date.now() < sentDeadline) await delay(5);
    assert.equal(h.pi.sent.length, 1);
    await delay(100);
    assert.equal(await reader.next(50), "");
    socket.resume();
    assert.equal(await reader.next(1000), ackFor("w-pause"));
    const closeDeadline = Date.now() + 1000;
    while (!reader.closed && Date.now() < closeDeadline) await delay(5);
    assert.equal(reader.closed, true);
    socket.destroy();
  } finally {
    await h.cleanup();
  }
});

test("win32 a failed listen writes no file", async () => {
  const p = winPaths();
  const occupied =
    process.platform === "win32" ? "\\\\.\\pipe\\anjir2-pi-" + "f".repeat(32) : join(p.sockDir, "occupied.sock");
  const blocker: Server = createServer();
  await new Promise<void>((res, rej) => {
    blocker.once("error", rej);
    blocker.listen(occupied, () => res());
  });
  const h = winHarness({ paths: p, pipeAddress: () => occupied });
  try {
    await startWin(h);
    assert.equal(h.receiver.path, "");
    assert.equal(existsSync(h.address), false);
    const leftovers = readdirSync(p.dir).filter((f) => f.endsWith(".pipe") || f.endsWith(".tmp"));
    assert.deepEqual(leftovers, []);
  } finally {
    await new Promise<void>((res) => blocker.close(() => res()));
    await h.cleanup();
  }
});

test("win32 a stop during the probe leaves no new file and no listener", async () => {
  const p = winPaths();
  const deadName = "\\\\.\\pipe\\anjir2-pi-" + "a".repeat(32);
  let h: WinHarness;
  let stopped = false;
  h = winHarness({
    paths: p,
    pipeAddress: (name) => {
      if (!stopped) {
        stopped = true;
        void h.receiver.stop();
      }
      return winPipeMap(p.sockDir)(name);
    },
  });
  try {
    writeFileSync(h.address, deadName + "\n");
    await startWin(h);
    assert.equal(stopped, true);
    assert.equal(h.receiver.path, "");
    assert.equal(readFileSync(h.address, "utf8"), deadName + "\n");
    assert.deepEqual(
      readdirSync(p.dir).filter((f) => f.endsWith(".tmp")),
      [],
    );
  } finally {
    await h.cleanup();
  }
});

test("win32 a stop during the listen leaves no file and no listener", async () => {
  const p = winPaths();
  let h: WinHarness;
  let stopped = false;
  let drawn = "";
  h = winHarness({
    paths: p,
    pipeAddress: (name) => {
      drawn = name;
      if (!stopped) {
        stopped = true;
        void h.receiver.stop();
      }
      return winPipeMap(p.sockDir)(name);
    },
  });
  try {
    await startWin(h);
    assert.equal(stopped, true);
    assert.equal(h.receiver.path, "");
    assert.equal(existsSync(h.address), false);
    assert.deepEqual(
      readdirSync(p.dir).filter((f) => f.endsWith(".pipe") || f.endsWith(".tmp")),
      [],
    );
    await assert.rejects(open(h.map(drawn)));
  } finally {
    await h.cleanup();
  }
});

test("win32 two starts draw two names", async () => {
  const h = winHarness();
  try {
    await startWin(h);
    const first = readFileSync(h.address, "utf8");
    assert.match(first, PIPE_LINE_RE);
    await startWin(h);
    const second = readFileSync(h.address, "utf8");
    assert.match(second, PIPE_LINE_RE);
    assert.notEqual(second, first);
    await assert.rejects(open(h.map(first.slice(0, -1))));
    const socket = await open(h.map(second.slice(0, -1)));
    socket.destroy();
  } finally {
    await h.cleanup();
  }
});

test("win32 left file with a dead name is replaced and acked", async () => {
  const h = winHarness();
  try {
    const deadName = "\\\\.\\pipe\\anjir2-pi-" + "d".repeat(32);
    writeFileSync(h.address, deadName + "\n");
    h.pi.auto = "idle";
    await startWin(h);
    assert.equal(h.receiver.path, h.address);
    const line = readFileSync(h.address, "utf8");
    assert.match(line, PIPE_LINE_RE);
    assert.notEqual(line, deadName + "\n");
    const socket = await open(h.map(line.slice(0, -1)));
    const reader = ackReader(socket);
    socket.write(frame("w-dead", "text"));
    assert.equal(await reader.next(1000), ackFor("w-dead"));
    socket.destroy();
  } finally {
    await h.cleanup();
  }
});

test("win32 left file with a live name is kept", async () => {
  const p = winPaths();
  const liveName = "\\\\.\\pipe\\anjir2-pi-" + "e".repeat(32);
  const map = winPipeMap(p.sockDir);
  const live: Server = createServer();
  await new Promise<void>((res, rej) => {
    live.once("error", rej);
    live.listen(map(liveName), () => res());
  });
  const h = winHarness({ paths: p, pipeAddress: map });
  try {
    writeFileSync(h.address, liveName + "\n");
    await startWin(h);
    assert.equal(h.receiver.path, "");
    assert.equal(readFileSync(h.address, "utf8"), liveName + "\n");
  } finally {
    live.close();
    await h.cleanup();
  }
});

test("win32 rubbish address files are replaced", async () => {
  const good = "\\\\.\\pipe\\anjir2-pi-" + "c".repeat(32);
  const rubbish = [
    "",
    good,
    good + "\n\n",
    good + "\nx",
    "/tmp/pi.sock\n",
    "\\\\.\\pipe\\other\n",
    "\\\\.\\pipe\\anjir2-pi-" + "A".repeat(32) + "\n",
  ];
  for (const content of rubbish) {
    const h = winHarness();
    try {
      writeFileSync(h.address, content);
      await startWin(h);
      assert.equal(h.receiver.path, h.address, JSON.stringify(content));
      const line = readFileSync(h.address, "utf8");
      assert.match(line, PIPE_LINE_RE, JSON.stringify(content));
      assert.notEqual(line, content, JSON.stringify(content));
    } finally {
      await h.cleanup();
    }
  }
});

test("win32 address file that is not a regular file is kept", async () => {
  const h = winHarness();
  try {
    mkdirSync(h.address);
    await startWin(h);
    assert.equal(h.receiver.path, "");
    assert.equal(lstatSync(h.address).isDirectory(), true);
    await assert.rejects(open(h.map("\\\\.\\pipe\\anjir2-pi-" + "0".repeat(32))));
  } finally {
    await h.cleanup();
  }
});

test("win32 unreadable address file is kept", async (t) => {
  if (process.platform === "win32") {
    t.skip("chmod does not make a file unreadable on win32");
    return;
  }
  const h = winHarness();
  try {
    const content = "\\\\.\\pipe\\anjir2-pi-" + "1".repeat(32) + "\n";
    writeFileSync(h.address, content);
    chmodSync(h.address, 0o000);
    let readable = true;
    try {
      readFileSync(h.address, "utf8");
    } catch {
      readable = false;
    }
    if (readable) {
      t.skip("the test user can still read a mode-000 file");
      return;
    }
    await startWin(h);
    assert.equal(h.receiver.path, "");
    chmodSync(h.address, 0o600);
    assert.equal(readFileSync(h.address, "utf8"), content);
  } finally {
    try {
      chmodSync(h.address, 0o600);
    } catch {
      // The file is already readable or gone.
    }
    await h.cleanup();
  }
});

test("win32 unknown connect error keeps the address file", async (t) => {
  if (process.platform === "win32") {
    t.skip("a non-dead connect error is made with unix path layout");
    return;
  }
  const p = winPaths();
  const blockerFile = join(p.root, "blocker");
  writeFileSync(blockerFile, "");
  const content = "\\\\.\\pipe\\anjir2-pi-" + "2".repeat(32) + "\n";
  const leftName = content.slice(0, -1);
  const map = winPipeMap(p.sockDir);
  const h = winHarness({
    paths: p,
    pipeAddress: (name) => (name === leftName ? join(blockerFile, "x") : map(name)),
  });
  try {
    writeFileSync(h.address, content);
    await startWin(h);
    assert.equal(h.receiver.path, "");
    assert.equal(readFileSync(h.address, "utf8"), content);
  } finally {
    await h.cleanup();
  }
});

test("win32 stop removes its own file and keeps one with another name", async () => {
  const h = winHarness();
  try {
    await startWin(h);
    assert.equal(existsSync(h.address), true);
    await h.receiver.stop();
    assert.equal(existsSync(h.address), false);
    await startWin(h);
    const other = "\\\\.\\pipe\\anjir2-pi-" + "9".repeat(32) + "\n";
    writeFileSync(h.address, other);
    await h.receiver.stop();
    assert.equal(existsSync(h.address), true);
    assert.equal(readFileSync(h.address, "utf8"), other);
  } finally {
    await h.cleanup();
  }
});

test("win32 folder refusals leave no listener and no file", async () => {
  const cases: Array<{ name: string; dir: (home: string) => string }> = [
    { name: "relative", dir: () => "relative" },
    { name: "missing", dir: (home) => join(home, ".anjir2", "pi") },
    {
      name: "a file",
      dir: (home) => {
        mkdirSync(join(home, ".anjir2"));
        const file = join(home, ".anjir2", "pi");
        writeFileSync(file, "file");
        return file;
      },
    },
    {
      name: "a link",
      dir: (home) => {
        const real = join(home, "realpi");
        mkdirSync(real);
        mkdirSync(join(home, ".anjir2"));
        const link = join(home, ".anjir2", "pi");
        linkDir(real, link);
        return link;
      },
    },
    { name: "the home folder itself", dir: (home) => home },
    {
      name: "outside home",
      dir: (home) => {
        const outside = join(dirname(home), "outside");
        mkdirSync(outside);
        return outside;
      },
    },
    {
      name: "a link part between home and folder inside home",
      dir: (home) => {
        const real = join(home, "real");
        mkdirSync(join(real, "pi"), { recursive: true });
        const link = join(home, "mid");
        linkDir(real, link);
        return join(link, "pi");
      },
    },
    {
      name: "a link part between home and folder to outside home",
      dir: (home) => {
        const target = join(dirname(home), "target");
        mkdirSync(join(target, "pi"), { recursive: true });
        const link = join(home, "midout");
        linkDir(target, link);
        return join(link, "pi");
      },
    },
  ];
  for (const c of cases) {
    const p = winPaths(c.dir);
    const h = winHarness({ paths: p });
    try {
      await startWin(h);
      assert.equal(h.receiver.path, "", c.name);
      assert.equal(existsSync(h.address), false, c.name);
      let entries: string[] = [];
      try {
        if (lstatSync(p.dir).isDirectory()) entries = readdirSync(p.dir);
      } catch {
        entries = [];
      }
      assert.deepEqual(
        entries.filter((f) => f.endsWith(".pipe") || f.endsWith(".tmp")),
        [],
        c.name,
      );
    } finally {
      await h.cleanup();
    }
  }
});

test("win32 a folder named ..x inside home is accepted", async () => {
  const h = winHarness({
    paths: winPaths((home) => {
      const d = join(home, "..x");
      mkdirSync(d);
      return d;
    }),
  });
  try {
    await startWin(h);
    assert.equal(h.receiver.path, h.address);
    assert.equal(existsSync(h.address), true);
  } finally {
    await h.cleanup();
  }
});

test("win32 absolute path rule is a pure function on every system", () => {
  for (const p of ["\\pi", "\\Users\\me\\.anjir2\\pi", "C:pi", "pi"]) {
    assert.equal(isWindowsAbsolute(p), false, p);
  }
  for (const p of ["C:\\x", "c:/x", "\\\\server\\share\\x"]) {
    assert.equal(isWindowsAbsolute(p), true, p);
  }
});

test("win32 host refuses a drive-less folder below home", async (t) => {
  if (process.platform !== "win32") {
    t.skip("drive-less Windows path text only exists on a win32 host");
    return;
  }
  const p = winPaths();
  const driveLess = p.dir.replace(/^[A-Za-z]:/, "");
  const h = winHarness({ paths: p, env: { ANJIR2_PI_SOCKET_DIR: driveLess, HERDR_PANE_ID: p.pane } });
  try {
    await startWin(h);
    assert.equal(h.receiver.path, "");
    assert.equal(existsSync(h.address), false);
    assert.deepEqual(
      readdirSync(p.dir).filter((f) => f.endsWith(".pipe") || f.endsWith(".tmp")),
      [],
    );
  } finally {
    await h.cleanup();
  }
});

test("win32 command-line table recognises Pi row for row", async () => {
  const rows: Array<[string, boolean]> = [
    [String.raw`node.exe "C:\Users\a b\npm\node_modules\@x\pi-coding-agent\dist\cli.js"`, true],
    [String.raw`node.exe C:/n/PI-CODING-AGENT/dist/bundle/CLI.js --model m`, true],
    ["pi", true],
    [String.raw`C:\n\pi.cmd --model m`, true],
    ["cmd.exe /d /s /c pi", true],
    [String.raw`C:\WINDOWS\system32\cmd.exe /c ""C:\n\pi.cmd""`, true],
    [String.raw`"C:\WINDOWS\system32\cmd.exe" /c pi.cmd`, true],
    [String.raw`C:\WINDOWS\system32\cmd.exe /c ""C:\a b\pi.cmd" --model "x y""`, true],
    [String.raw`cmd.exe /c "C:\a b\pi.cmd" --model m`, true],
    [String.raw`C:\Windows\System32\cmd.exe /k C:\n\pi.cmd`, true],
    [String.raw`powershell.exe -NoProfile -File C:\n\pi.ps1`, true],
    ["pwsh -Command pi", true],
    ["node.exe other.js pi", false],
    ["node.exe other.js pi.cmd", false],
    ["node.exe /c pi", false],
    ["cmd.exe -file pi", false],
    ["cmd.exe /c echo pi", false],
    [String.raw`cmd.exe /c ""C:\a b\other.cmd" pi.cmd"`, false],
    [String.raw`cmd.exe /c "C:\a b\pi.cmd`, false],
    ["cmd.exe pi /c pi", false],
    ["cmd.exe /c", false],
    [String.raw`node.exe C:\n\@oh-my-pi\pi-coding-agent\dist\cli.js`, false],
    [String.raw`node.exe C:\n\mypi-coding-agent\dist\cli.js`, false],
    [String.raw`node.exe C:\n\pi-coding-agent\dist\cli.js.bak`, false],
    ["pip.exe", false],
    ["", false],
    [String.raw`"cmd.exe"/c pi`, true],
  ];
  for (const [line, want] of rows) {
    const h = winHarness({ procs: [{ pid: SELF_PID, name: "node", argv0: "node", cmdline: line }] });
    try {
      await startWin(h);
      assert.equal(h.receiver.path !== "", want, line);
      assert.equal(existsSync(h.address), want, line);
    } finally {
      await h.cleanup();
    }
  }
});

test("win32 accepts each Pi form as name or argv0", async () => {
  const forms = [
    "pi",
    "PI.EXE",
    "pi.Cmd",
    "pi.ps1",
    String.raw`C:\n\pi.exe`,
    "C:/N/PI.CMD",
    String.raw`C:\n\pi-coding-agent\dist\cli.js`,
    "C:/n/PI-CODING-AGENT/Dist/BUNDLE/CLI.JS",
  ];
  for (const form of forms) {
    for (const position of ["name", "argv0"] as const) {
      const procs =
        position === "name"
          ? [{ pid: SELF_PID, name: form, argv0: "node", cmdline: "" }]
          : [{ pid: SELF_PID, name: "node", argv0: form, cmdline: "" }];
      const h = winHarness({ procs });
      try {
        await startWin(h);
        assert.equal(h.receiver.path !== "", true, `${position}: ${form}`);
        assert.equal(existsSync(h.address), true, `${position}: ${form}`);
      } finally {
        await h.cleanup();
      }
    }
  }
});

test("win32 own-process check accepts the parent pid and refuses all else", async () => {
  const cases: Array<{
    name: string;
    procs: Array<{ pid: number; name: string; argv0: string; cmdline?: string }>;
    want: boolean;
  }> = [
    {
      name: "two processes",
      procs: [
        { pid: SELF_PID, name: "node", argv0: "pi" },
        { pid: SELF_PID + 1, name: "node", argv0: "node" },
      ],
      want: false,
    },
    { name: "no process", procs: [], want: false },
    { name: "foreign pid", procs: [{ pid: SELF_PID + 7, name: "node", argv0: "pi" }], want: false },
    { name: "grandparent", procs: [{ pid: PARENT_PID + 3, name: "node", argv0: "pi" }], want: false },
    {
      name: "parent pid",
      procs: [
        {
          pid: PARENT_PID,
          name: "cmd.exe",
          argv0: "cmd.exe",
          cmdline: String.raw`C:\WINDOWS\system32\cmd.exe /c ""C:\n\pi.cmd""`,
        },
      ],
      want: true,
    },
  ];
  for (const c of cases) {
    const h = winHarness({ procs: c.procs, parentPid: PARENT_PID, selfPid: SELF_PID });
    try {
      await startWin(h);
      assert.equal(h.receiver.path !== "", c.want, c.name);
      assert.equal(existsSync(h.address), c.want, c.name);
    } finally {
      await h.cleanup();
    }
  }
});

interface RetryHarness {
  paths: WinPaths;
  home: string;
  pi: FakePi;
  meta: Meta;
  env: Record<string, string | undefined>;
  gate: { known: boolean };
  map: (name: string) => string;
  address: string;
}

/** Builds the extension entry with the win32 rules and short retry waits. */
function retryHarness(overrides: Partial<ReceiverOptions> = {}): RetryHarness {
  const p = winPaths();
  const pi = new FakePi();
  const meta = metaFor(p.sessionFile, p.pane);
  const map = winPipeMap(p.sockDir);
  const env: Record<string, string | undefined> = { ANJIR2_PI_SOCKET_DIR: p.dir, HERDR_PANE_ID: p.pane };
  const gate = { known: true };
  const base = fakeMetadata(meta);
  const metadataCommand: MetadataCommand = async (args, options) => {
    const out = await base(args, options);
    if (gate.known) return out;
    const doc = JSON.parse(out);
    if (doc?.result?.pane) delete doc.result.pane.agent_session;
    return JSON.stringify(doc);
  };
  anjir2Delivery(pi as never, {
    env,
    metadataCommand,
    selfPid: SELF_PID,
    parentPid: PARENT_PID,
    system: "win32",
    pipeAddress: map,
    retryInitialMs: 10,
    retryMaxMs: 40,
    retryDeadlineMs: 400,
    ...overrides,
  });
  return {
    paths: p,
    home: p.home,
    pi,
    meta,
    env,
    gate,
    map,
    address: endpointFor(p.dir, TERMINAL, p.sessionFile, "win32"),
  };
}

async function withRetryHarness(
  overrides: Partial<ReceiverOptions>,
  fn: (h: RetryHarness) => Promise<void>,
): Promise<void> {
  const h = retryHarness(overrides);
  try {
    await withHome(h.home, async () => {
      try {
        await fn(h);
      } finally {
        await h.pi.emit("session_shutdown", { type: "session_shutdown", reason: "quit" });
      }
    });
  } finally {
    rmSync(h.paths.root, { recursive: true, force: true });
  }
}

async function waitForCondition(condition: () => boolean, timeoutMs = 2000): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  while (!condition()) {
    if (Date.now() > deadline) throw new Error("timed out waiting for condition");
    await delay(5);
  }
}

async function ackOneDelivery(h: RetryHarness, id: string, text: string): Promise<void> {
  const line = readFileSync(h.address, "utf8");
  assert.match(line, PIPE_LINE_RE);
  const socket = await open(h.map(line.slice(0, -1)));
  const reader = ackReader(socket);
  socket.write(frame(id, text));
  assert.equal(await reader.next(2000), ackFor(id));
  socket.destroy();
}

test("pi retry: herdr learns the session after session_start", async () => {
  await withRetryHarness({}, async (h) => {
    h.gate.known = false;
    h.pi.auto = "idle";
    await h.pi.emit("session_start", { type: "session_start", reason: "startup" }, ctxFor(h.paths.sessionFile));
    assert.equal(existsSync(h.address), false);
    assert.equal(h.meta.calls.length, 1);
    h.gate.known = true;
    await waitForCondition(() => existsSync(h.address));
    await ackOneDelivery(h, "r1", "hello");
    assert.equal(h.pi.sent.length, 1);
    assert.equal(h.pi.sent[0].message.content, "hello");
  });
});

test("pi retry: herdr reports an older session path at first", async () => {
  await withRetryHarness({}, async (h) => {
    const older = join(h.paths.root, "older.jsonl");
    writeFileSync(older, "");
    h.meta.sessionFile = older;
    h.pi.auto = "idle";
    await h.pi.emit("session_start", { type: "session_start", reason: "startup" }, ctxFor(h.paths.sessionFile));
    assert.equal(existsSync(h.address), false);
    assert.equal(h.meta.calls.length, 1);
    h.meta.sessionFile = h.paths.sessionFile;
    await waitForCondition(() => existsSync(h.address));
    await ackOneDelivery(h, "r2", "hello");
    assert.equal(h.pi.sent.length, 1);
    assert.equal(h.pi.sent[0].message.content, "hello");
  });
});

test("pi retry: session_shutdown ends the attempts", async () => {
  await withRetryHarness({ retryInitialMs: 100, retryMaxMs: 200, retryDeadlineMs: 5000 }, async (h) => {
    h.gate.known = false;
    await h.pi.emit("session_start", { type: "session_start", reason: "startup" }, ctxFor(h.paths.sessionFile));
    const calls = h.meta.calls.length;
    await h.pi.emit("session_shutdown", { type: "session_shutdown", reason: "quit" });
    h.gate.known = true;
    await delay(400);
    assert.equal(h.meta.calls.length, calls);
    assert.equal(existsSync(h.address), false);
    assert.deepEqual(
      readdirSync(h.paths.dir).filter((f) => f.endsWith(".pipe") || f.endsWith(".tmp")),
      [],
    );
    assert.deepEqual(readdirSync(h.paths.sockDir), []);
  });
});

test("pi retry: a newer session_start ends the older attempts", async () => {
  await withRetryHarness({ retryInitialMs: 50, retryMaxMs: 50, retryDeadlineMs: 5000 }, async (h) => {
    const newer = join(h.paths.root, "newer.jsonl");
    writeFileSync(newer, "");
    h.gate.known = false;
    await h.pi.emit("session_start", { type: "session_start", reason: "startup" }, ctxFor(h.paths.sessionFile));
    const oldAddress = h.address;
    h.meta.sessionFile = newer;
    h.gate.known = true;
    await h.pi.emit("session_start", { type: "session_start", reason: "resume" }, ctxFor(newer));
    const newAddress = endpointFor(h.paths.dir, TERMINAL, newer, "win32");
    assert.equal(existsSync(newAddress), true);
    assert.equal(existsSync(oldAddress), false);
    await delay(250);
    assert.equal(existsSync(newAddress), true);
    assert.equal(existsSync(oldAddress), false);
    assert.deepEqual(
      readdirSync(h.paths.dir)
        .filter((f) => f.endsWith(".pipe"))
        .map((f) => join(h.paths.dir, f)),
      [newAddress],
    );
    const line = readFileSync(newAddress, "utf8");
    const socket = await open(h.map(line.slice(0, -1)));
    socket.destroy();
  });
});

test("pi retry: attempts stop at the retry deadline", async () => {
  await withRetryHarness({ retryInitialMs: 10, retryMaxMs: 30, retryDeadlineMs: 120 }, async (h) => {
    h.gate.known = false;
    const started = Date.now();
    await h.pi.emit("session_start", { type: "session_start", reason: "startup" }, ctxFor(h.paths.sessionFile));
    await waitForCondition(() => h.meta.calls.length >= 2);
    while (Date.now() < started + 120 + 60) await delay(5);
    const calls = h.meta.calls.length;
    assert.ok(calls >= 2);
    await delay(100);
    assert.equal(h.meta.calls.length, calls);
    assert.equal(existsSync(h.address), false);
  });
});

test("pi retry: no pane id makes no herdr call later", async () => {
  await withRetryHarness({ retryInitialMs: 10, retryMaxMs: 20, retryDeadlineMs: 60 }, async (h) => {
    delete h.env.HERDR_PANE_ID;
    await h.pi.emit("session_start", { type: "session_start", reason: "startup" }, ctxFor(h.paths.sessionFile));
    await delay(120);
    assert.equal(h.meta.calls.length, 0);
    assert.equal(existsSync(h.address), false);
  });
});

