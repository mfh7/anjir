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
  type ReceiverOptions,
} from "./anjir2-delivery.ts";
import anjir2Delivery from "./anjir2-delivery.ts";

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
  endpoint: string;
  cleanup(): Promise<void>;
}

type HarnessOptions = Omit<ReceiverOptions, "env"> & {
  env?: (dir: string, pane: string) => Record<string, string | undefined>;
};

function harness(options: HarnessOptions = {}): Harness {
  const dir = tempDir();
  const sessionFile = join(dir, "session.jsonl");
  writeFileSync(sessionFile, "");
  const pane = "w8:pEX";
  const pi = new FakePi();
  const env = options.env ? options.env(dir, pane) : { ANJIR2_PI_SOCKET_DIR: dir, HERDR_PANE_ID: pane };
  const receiver = new DeliveryReceiver(pi, { ...options, env });
  return {
    dir,
    sessionFile,
    pane,
    pi,
    receiver,
    endpoint: endpointFor(dir, pane, sessionFile),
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
  const a = endpointFor("/tmp/s", "w8:pEX", "/home/u/.pi/sessions/abc.jsonl");
  assert.equal(a, "/tmp/s/p-160b91f6b9d26b34.sock");
  assert.equal(a, endpointFor("/tmp/s", "w8:pEX", "/home/u/.pi/sessions/abc.jsonl"));
  assert.notEqual(a, endpointFor("/tmp/s", "w8:pEX", "/home/u/.pi/sessions/def.jsonl"));
  assert.notEqual(a, endpointFor("/tmp/s", "w8:pEY", "/home/u/.pi/sessions/abc.jsonl"));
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
  const receiver = new DeliveryReceiver(pi, { env: { HERDR_PANE_ID: pane } });
  try {
    await withHome(home, async () => {
      await receiver.start(ctxFor(sessionFile));
    });
    assert.equal(statSync(join(home, ".anjir2")).mode & 0o777, 0o700);
    assert.equal(statSync(socketDir).mode & 0o777, 0o700);
    const endpoint = endpointFor(socketDir, pane, sessionFile);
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
  const receiver = new DeliveryReceiver(pi, { env: { HERDR_PANE_ID: pane } });
  try {
    await withHome(home, async () => {
      await receiver.start(ctxFor(sessionFile));
    });
    assert.equal(receiver.path, "");
    assert.equal(existsSync(endpointFor(socketDir, pane, sessionFile)), false);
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
  const receiver = new DeliveryReceiver(pi, { env: {} });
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

test("the extension entry wires session_start, message_start and session_shutdown", async () => {
  const dir = tempDir();
  const sessionFile = join(dir, "session.jsonl");
  writeFileSync(sessionFile, "");
  const pane = "w8:pEX";
  const endpoint = endpointFor(dir, pane, sessionFile);
  const pi = new FakePi();
  const savedDir = process.env.ANJIR2_PI_SOCKET_DIR;
  const savedPane = process.env.HERDR_PANE_ID;
  process.env.ANJIR2_PI_SOCKET_DIR = dir;
  process.env.HERDR_PANE_ID = pane;
  try {
    anjir2Delivery(pi as never);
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
