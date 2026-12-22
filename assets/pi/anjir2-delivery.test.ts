import { test } from "node:test";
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
import { connect, type Socket } from "node:net";
import { join } from "node:path";
import {
  ACK_LIMIT,
  CUSTOM_TYPE,
  DeliveryReceiver,
  MAX_ID_BYTES,
  REQUEST_LIMIT,
  encodeAck,
  endpointFor,
  parseRequest,
  type MetadataCommand,
  type ReceiverOptions,
} from "./anjir2-delivery.ts";
import anjir2Delivery from "./anjir2-delivery.ts";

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
  procs: Array<{ pid: number; name: string; argv0: string }>;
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
  const saved = process.env.HOME;
  process.env.HOME = home;
  try {
    await fn();
  } finally {
    if (saved === undefined) delete process.env.HOME;
    else process.env.HOME = saved;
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
