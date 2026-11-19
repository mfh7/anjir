/**
 * anjir2 delivery receiver for Pi.
 *
 * The Go sender (internal/deliver/pi.go) dials a unix socket, writes one
 * request frame and waits for one ack frame:
 *
 *   request>{"id":"<opaque>","text":"<message>"}\n
 *   ack<{"ok":true,"id":"<the same opaque id>"}\n
 *
 * Pi 1.5.2 declares sendMessage/sendUserMessage as void and dispatches them
 * asynchronously, so a call returning is not acceptance. This receiver
 * acknowledges only after Pi emits the message_start of the custom message it
 * injected, correlated by customType, delivery id, session and a per-delivery
 * nonce. No matching event means no ack; the sender then reports the delivery
 * unconfirmed and never falls back. The ack says the session observed the
 * message, not that the model read it.
 *
 * Endpoint: <ANJIR2_PI_SOCKET_DIR>/p-<16 hex>.sock, the hex being the first
 * 16 characters of sha256("anjir2-pi-v1\n" + HERDR_PANE_ID + "\n" + the
 * normalized absolute session file). <ANJIR2_PI_SOCKET_DIR> is the value of
 * that variable when it is set, and <home>/.anjir2/pi otherwise, the same rule
 * the Go side reads. The Go side derives the same endpoint name.
 */

import { createHash, randomBytes } from "node:crypto";
import { chmodSync, lstatSync, mkdirSync, renameSync, unlinkSync } from "node:fs";
import { createServer, type Server, type Socket } from "node:net";
import { homedir } from "node:os";
import { dirname, isAbsolute, join, resolve } from "node:path";
import type { ExtensionAPI, ExtensionContext } from "@earendil-works/pi-coding-agent";

/** The customType of every message this receiver injects. */
export const CUSTOM_TYPE = "anjir2-delivery";

/** One request frame, including its newline. Matches piRequestLimit. */
export const REQUEST_LIMIT = 8 << 20;

/** One ack frame, including its newline. Matches piAckLimit. */
export const ACK_LIMIT = 64 << 10;

/** The longest delivery id, so the ack always fits ACK_LIMIT. */
export const MAX_ID_BYTES = 1024;

/** A unix socket path is about 104 bytes on macOS; stay under it. */
const ENDPOINT_MAX_BYTES = 100;

const DEFAULT_MAX_CLIENTS = 8;
const DEFAULT_MAX_TRACKED = 4096;
const DEFAULT_FRAME_DEADLINE_MS = 10_000;
const DEFAULT_OBSERVE_DEADLINE_MS = 20_000;
/** Slack over the two stage deadlines, so the hard cap never cuts a live one. */
const DEFAULT_CLIENT_GRACE_MS = 1_000;

/** The Pi surface this receiver needs. sendMessage returns void. */
export interface MessageApi {
  sendMessage(
    message: { customType: string; content: string; display: boolean; details: unknown },
    options: { triggerTurn: boolean; deliverAs: "followUp" },
  ): void;
  on(event: "message_start", handler: (event: { message: unknown }) => unknown): unknown;
}

/** The session surface this receiver needs. */
export interface SessionContext {
  mode: string;
  sessionManager: { getSessionFile(): string | undefined };
}

export interface ReceiverOptions {
  maxClients?: number;
  maxTracked?: number;
  frameDeadlineMs?: number;
  observeDeadlineMs?: number;
  /** The hard cap on one connection, ack included; default: both deadlines plus a second. */
  clientLifetimeMs?: number;
  requestLimit?: number;
  ackLimit?: number;
  env?: Record<string, string | undefined>;
}

/** The deterministic endpoint name for one pane and one session file. */
export function endpointFor(dir: string, pane: string, sessionFile: string): string {
  const key = createHash("sha256")
    .update(`anjir2-pi-v1\n${pane}\n${sessionFile}`, "utf8")
    .digest("hex")
    .slice(0, 16);
  return join(dir, `p-${key}.sock`);
}

/** The ack frame for one delivery id. */
export function encodeAck(id: string): Buffer {
  return Buffer.from(JSON.stringify({ ok: true, id }) + "\n", "utf8");
}

const LONE_SURROGATE = /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/;

function wellFormed(text: string): boolean {
  return !LONE_SURROGATE.test(text);
}

const decoder = new TextDecoder("utf-8", { fatal: true });

function decodeUtf8(bytes: Buffer): string | null {
  try {
    return decoder.decode(bytes);
  } catch {
    return null;
  }
}

/** One decoded member of the request object, with its raw value text. */
interface Member {
  key: string;
  raw: string;
}

/** The index after the string that starts at start, or a refusal. */
function scanString(text: string, start: number): number | string {
  if (text[start] !== '"') return "a string does not start with a quote";
  let i = start + 1;
  while (i < text.length) {
    const c = text[i];
    if (c === '"') return i + 1;
    if (c === "\\") {
      const e = text[i + 1];
      if (e === undefined) return "a string ends inside an escape";
      if (e === "u") {
        if (!/^[0-9a-fA-F]{4}$/.test(text.slice(i + 2, i + 6))) return "a string has a bad \\u escape";
        i += 6;
        continue;
      }
      if (!'"\\/bfnrt'.includes(e)) return "a string has a bad escape";
      i += 2;
      continue;
    }
    if (c < " ") return "a string holds a raw control character";
    i++;
  }
  return "a string is not closed";
}

/** The index after the value that starts at start, or a refusal. */
function scanValue(text: string, start: number): number | string {
  const c = text[start];
  if (c === '"') return scanString(text, start);
  if (c === "{" || c === "[") {
    let depth = 0;
    let i = start;
    while (i < text.length) {
      const ch = text[i];
      if (ch === '"') {
        const end = scanString(text, i);
        if (typeof end === "string") return end;
        i = end;
        continue;
      }
      if (ch === "{" || ch === "[") depth++;
      else if (ch === "}" || ch === "]") {
        depth--;
        if (depth === 0) return i + 1;
      }
      i++;
    }
    return "a nested value is not closed";
  }
  const m = /^(?:-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?|true|false|null)/.exec(text.slice(start));
  if (!m) return "a value is not JSON";
  return start + m[0].length;
}

/**
 * The members of one JSON object in wire order, decoded names kept apart, or a
 * refusal. JSON.parse folds a repeated key into one entry, so the object is
 * scanned here instead: a repeated key, however spelled, shows as two members.
 */
function scanObject(text: string): Member[] | string {
  let i = 0;
  const n = text.length;
  const ws = () => {
    while (i < n && (text[i] === " " || text[i] === "\t" || text[i] === "\n" || text[i] === "\r")) i++;
  };
  ws();
  if (text[i] !== "{") return "the request is not one JSON object";
  i++;
  const members: Member[] = [];
  ws();
  if (text[i] === "}") {
    i++;
  } else {
    for (;;) {
      ws();
      if (text[i] !== '"') return "a member name is not a JSON string";
      const keyStart = i;
      const keyEnd = scanString(text, i);
      if (typeof keyEnd === "string") return keyEnd;
      const key = JSON.parse(text.slice(keyStart, keyEnd)) as string;
      i = keyEnd;
      ws();
      if (text[i] !== ":") return "a member has no colon";
      i++;
      ws();
      const valueStart = i;
      const valueEnd = scanValue(text, i);
      if (typeof valueEnd === "string") return valueEnd;
      members.push({ key, raw: text.slice(valueStart, valueEnd) });
      i = valueEnd;
      ws();
      if (text[i] === ",") {
        i++;
        continue;
      }
      if (text[i] === "}") {
        i++;
        break;
      }
      return "a member is not followed by a comma or the closing brace";
    }
  }
  ws();
  if (i !== n) return "the request carries data after the object";
  return members;
}

/** One request frame decoded, or the reason it is refused. */
export function parseRequest(frame: string): { id: string; text: string } | string {
  const members = scanObject(frame);
  if (typeof members === "string") return members;
  if (members.length !== 2) return `the request has ${members.length} members, want exactly id and text`;
  const seen = new Map<string, string>();
  for (const m of members) {
    if (seen.has(m.key)) return `the request repeats the member ${JSON.stringify(m.key)}`;
    seen.set(m.key, m.raw);
  }
  const idRaw = seen.get("id");
  const textRaw = seen.get("text");
  if (idRaw === undefined || textRaw === undefined) return "the request needs exactly the members id and text";
  let id: unknown;
  let text: unknown;
  try {
    id = JSON.parse(idRaw);
  } catch {
    return "the id is not JSON";
  }
  try {
    text = JSON.parse(textRaw);
  } catch {
    return "the text is not JSON";
  }
  if (typeof id !== "string") return "the id is not a JSON string";
  if (typeof text !== "string") return "the text is not a JSON string";
  if (!wellFormed(id) || !wellFormed(text)) return "the request holds a lone surrogate";
  if (id.trim() === "") return "the id is empty";
  if (text.trim() === "") return "the text is empty";
  if (Buffer.byteLength(id, "utf8") > MAX_ID_BYTES) return `the id is over ${MAX_ID_BYTES} bytes`;
  return { id, text };
}

/** Why the socket directory is unsafe, or null when it is usable. */
function checkDir(dir: string): string | null {
  if (!isAbsolute(dir)) return "the socket directory is not absolute";
  let st;
  try {
    st = lstatSync(dir);
  } catch {
    return "the socket directory does not exist";
  }
  if (st.isSymbolicLink()) return "the socket directory is a symlink";
  if (!st.isDirectory()) return "the socket directory is not a directory";
  if (typeof process.getuid !== "function") return "the platform has no file owner";
  if (st.uid !== process.getuid()) return "the socket directory is not owned by this user";
  if ((st.mode & 0o077) !== 0) return "the socket directory is not owner-only";
  return null;
}

/**
 * The socket directory of a session with no ANJIR2_PI_SOCKET_DIR:
 * <home>/.anjir2/pi, the path the Go sender derives when its environment has
 * none either.
 */
function defaultPiDir(): string {
  return join(homedir(), ".anjir2", "pi");
}

/**
 * Creates the default socket directory when it is missing, each new part
 * owner-only. An existing part keeps its mode, so an unsafe directory stays
 * unsafe and checkDir refuses it.
 */
function makeDefaultPiDir(dir: string): void {
  try {
    mkdirSync(dirname(dir), { recursive: true, mode: 0o700 });
    mkdirSync(dir, { mode: 0o700 });
  } catch {
    // EEXIST and a refused create alike: checkDir decides.
  }
}

/** True when any filesystem entry sits at path. */
function pathExists(path: string): boolean {
  try {
    lstatSync(path);
    return true;
  } catch {
    return false;
  }
}

/**
 * A free sibling name for a foreign path that has to step aside while the
 * listener closes. The random token keeps it unguessable, and the check keeps
 * it from overwriting a path that is already there;
 * "" means sixteen draws all hit names that exist.
 */
function freeAsidePath(endpoint: string): string {
  for (let i = 0; i < 16; i++) {
    const candidate = `${endpoint}.anjir2-aside-${randomBytes(8).toString("hex")}`;
    if (!pathExists(candidate)) return candidate;
  }
  return "";
}

/** One delivery waiting for its message_start. */
interface Pending {
  id: string;
  nonce: string;
  waiters: Set<(observed: boolean) => void>;
}

/**
 * The receiver of one Pi session: one listener, one dedup table, one pending
 * table. Nothing survives a restart, and a pending id stays pending after its
 * client leaves, so a reconnect never injects the same delivery twice.
 */
export class DeliveryReceiver {
  private readonly pi: MessageApi;
  private readonly maxClients: number;
  private readonly maxTracked: number;
  private readonly frameDeadlineMs: number;
  private readonly observeDeadlineMs: number;
  private readonly clientLifetimeMs: number;
  private readonly requestLimit: number;
  private readonly ackLimit: number;
  private readonly env: Record<string, string | undefined>;

  private server: Server | null = null;
  private endpoint = "";
  private own: { dev: number; ino: number } | null = null;
  private sessionFile = "";
  private started = false;
  private readonly clients = new Set<Socket>();
  private readonly pending = new Map<string, Pending>();
  private readonly observed = new Set<string>();

  constructor(pi: MessageApi, options: ReceiverOptions = {}) {
    this.pi = pi;
    this.maxClients = options.maxClients ?? DEFAULT_MAX_CLIENTS;
    this.maxTracked = options.maxTracked ?? DEFAULT_MAX_TRACKED;
    this.frameDeadlineMs = options.frameDeadlineMs ?? DEFAULT_FRAME_DEADLINE_MS;
    this.observeDeadlineMs = options.observeDeadlineMs ?? DEFAULT_OBSERVE_DEADLINE_MS;
    this.clientLifetimeMs =
      options.clientLifetimeMs ?? this.frameDeadlineMs + this.observeDeadlineMs + DEFAULT_CLIENT_GRACE_MS;
    this.requestLimit = options.requestLimit ?? REQUEST_LIMIT;
    this.ackLimit = options.ackLimit ?? ACK_LIMIT;
    this.env = options.env ?? process.env;
    pi.on("message_start", (event) => this.observe(event.message));
  }

  /** The endpoint this receiver listens on, empty when it is not listening. */
  get path(): string {
    return this.endpoint;
  }

  /**
   * Opens the listener for one session, or does nothing without a pane, a
   * session file or a TUI. The default socket directory is created here, just
   * before the listener, and never by a sender; a previous listener is closed
   * first, so a reload or a switch never leaves two.
   */
  async start(ctx: SessionContext): Promise<void> {
    await this.stop();
    const pane = this.env.HERDR_PANE_ID;
    const file = ctx.sessionManager.getSessionFile();
    if (!pane || !file) return;
    if (ctx.mode !== "tui") return;
    if (!isAbsolute(file)) return;
    const envDir = this.env.ANJIR2_PI_SOCKET_DIR;
    const dir = envDir || defaultPiDir();
    if (!envDir) makeDefaultPiDir(dir);
    if (checkDir(dir) !== null) return;
    const sessionFile = resolve(file);
    const endpoint = endpointFor(dir, pane, sessionFile);
    if (Buffer.byteLength(endpoint, "utf8") > ENDPOINT_MAX_BYTES) return;
    try {
      lstatSync(endpoint);
      return;
    } catch (err) {
      if ((err as NodeJS.ErrnoException).code !== "ENOENT") return;
    }
    const server = createServer((socket) => this.handle(socket));
    try {
      await new Promise<void>((res, rej) => {
        const onError = (err: Error) => rej(err);
        server.once("error", onError);
        server.listen(endpoint, () => {
          server.removeListener("error", onError);
          res();
        });
      });
    } catch {
      try {
        server.close();
      } catch {
        // The listener never started, so there is nothing to close.
      }
      return;
    }
    let st;
    try {
      st = lstatSync(endpoint);
      chmodSync(endpoint, 0o600);
    } catch {
      try {
        server.close();
      } catch {
        // The endpoint vanished before it could be recorded.
      }
      return;
    }
    server.on("error", () => {
      void this.stop();
    });
    this.server = server;
    this.endpoint = endpoint;
    this.own = { dev: st.dev, ino: st.ino };
    this.sessionFile = sessionFile;
    this.started = true;
  }

  /** Closes the listener and every client, and removes only our own endpoint. */
  async stop(): Promise<void> {
    this.started = false;
    for (const socket of this.clients) socket.destroy();
    this.clients.clear();
    for (const pending of this.pending.values()) {
      for (const waiter of pending.waiters) waiter(false);
      pending.waiters.clear();
    }
    this.pending.clear();
    this.observed.clear();
    this.sessionFile = "";
    await this.closeServer();
  }

  /**
   * Marks the delivery of one message_start as observed and acks its waiters.
   * An event that does not carry this session's customType, id, nonce and
   * session is ignored, so a spoofed or unrelated event never acks.
   */
  observe(message: unknown): void {
    if (!this.started) return;
    const m = message as { role?: unknown; customType?: unknown; details?: unknown } | null;
    if (!m || m.role !== "custom" || m.customType !== CUSTOM_TYPE) return;
    const d = m.details as { id?: unknown; nonce?: unknown; session?: unknown } | null;
    if (!d || typeof d.id !== "string" || typeof d.nonce !== "string" || d.session !== this.sessionFile) return;
    const pending = this.pending.get(d.id);
    if (!pending || pending.nonce !== d.nonce) return;
    this.pending.delete(d.id);
    this.observed.add(d.id);
    for (const waiter of pending.waiters) waiter(true);
    pending.waiters.clear();
  }

  private async closeServer(): Promise<void> {
    const server = this.server;
    const endpoint = this.endpoint;
    const own = this.own;
    this.server = null;
    this.endpoint = "";
    this.own = null;
    if (!server) return;
    // libuv unlinks the bound path on close, whatever now sits there. Move a
    // foreign path aside so the close cannot delete another listener's socket.
    let aside = "";
    if (endpoint && own) {
      try {
        const st = lstatSync(endpoint);
        if (st.dev !== own.dev || st.ino !== own.ino) {
          // A taken name is never overwritten, so the backup cannot land on a
          // path this receiver did not create.
          aside = freeAsidePath(endpoint);
          if (aside !== "") renameSync(endpoint, aside);
        }
      } catch {
        // The path is already gone, so the close has nothing to unlink.
      }
    }
    await new Promise<void>((res) => server.close(() => res()));
    if (aside) {
      // Restore only into a free path: a file that appeared meanwhile is
      // foreign too, and the backup stays aside rather than overwrite it.
      if (!pathExists(endpoint)) {
        try {
          renameSync(aside, endpoint);
        } catch {
          // The path was taken while the close ran; the foreign file stays aside.
        }
      }
    }
    if (endpoint && own) {
      try {
        const st = lstatSync(endpoint);
        if (st.dev === own.dev && st.ino === own.ino) unlinkSync(endpoint);
      } catch {
        // Already unlinked by the close.
      }
    }
  }

  private handle(socket: Socket): void {
    if (!this.started) {
      socket.destroy();
      return;
    }
    if (this.clients.size >= this.maxClients) {
      socket.destroy();
      return;
    }
    this.clients.add(socket);
    // The hard cap holds through the ack: a peer that withholds its FIN after
    // reading the ack would otherwise keep a client slot for good.
    const lifetime = setTimeout(() => socket.destroy(), this.clientLifetimeMs);
    socket.on("close", () => {
      clearTimeout(lifetime);
      this.clients.delete(socket);
    });
    socket.on("error", () => socket.destroy());
    const chunks: Buffer[] = [];
    let total = 0;
    let done = false;
    const timer = setTimeout(() => {
      if (!done) socket.destroy();
    }, this.frameDeadlineMs);
    socket.on("data", (chunk: Buffer) => {
      if (done) return;
      const nl = chunk.indexOf(0x0a);
      if (nl === -1) {
        chunks.push(chunk);
        total += chunk.length;
        if (total >= this.requestLimit) {
          done = true;
          clearTimeout(timer);
          socket.destroy();
        }
        return;
      }
      done = true;
      clearTimeout(timer);
      const frameLength = total + nl;
      if (frameLength + 1 > this.requestLimit) {
        socket.destroy();
        return;
      }
      chunks.push(chunk.subarray(0, nl));
      void this.accept(socket, Buffer.concat(chunks, frameLength));
    });
  }

  private accept(socket: Socket, frame: Buffer): void {
    try {
      this.serve(socket, frame);
    } catch {
      // A delivery is never retried by the receiver, so an unexpected failure
      // closes the connection without an ack.
      socket.destroy();
    }
  }

  private serve(socket: Socket, frame: Buffer): void {
    const text = decodeUtf8(frame);
    if (text === null) {
      socket.destroy();
      return;
    }
    const request = parseRequest(text);
    if (typeof request === "string") {
      socket.destroy();
      return;
    }
    const outcome = this.submit(request.id, request.text);
    if (outcome === "observed") {
      this.ack(socket, request.id);
      return;
    }
    if (outcome === "capacity" || outcome === "failed") {
      socket.destroy();
      return;
    }
    const pending = outcome;
    let waiter: (observed: boolean) => void = () => {};
    const timer = setTimeout(() => {
      pending.waiters.delete(waiter);
      socket.destroy();
    }, this.observeDeadlineMs);
    waiter = (observed: boolean) => {
      clearTimeout(timer);
      pending.waiters.delete(waiter);
      if (observed) this.ack(socket, request.id);
      else socket.destroy();
    };
    pending.waiters.add(waiter);
    socket.once("close", () => {
      clearTimeout(timer);
      pending.waiters.delete(waiter);
    });
  }

  private submit(id: string, text: string): Pending | "observed" | "capacity" | "failed" {
    if (this.observed.has(id)) return "observed";
    const existing = this.pending.get(id);
    if (existing) return existing;
    // A full table refuses the delivery instead of evicting an id, because an
    // evicted id could be injected a second time.
    if (this.pending.size + this.observed.size >= this.maxTracked) return "capacity";
    const nonce = randomBytes(16).toString("hex");
    const pending: Pending = { id, nonce, waiters: new Set() };
    this.pending.set(id, pending);
    try {
      this.pi.sendMessage(
        {
          customType: CUSTOM_TYPE,
          content: text,
          display: true,
          details: { id, nonce, session: this.sessionFile },
        },
        { triggerTurn: true, deliverAs: "followUp" },
      );
    } catch {
      this.pending.delete(id);
      return "failed";
    }
    return pending;
  }

  private ack(socket: Socket, id: string): void {
    const line = encodeAck(id);
    if (line.length > this.ackLimit) {
      socket.destroy();
      return;
    }
    socket.end(line);
  }
}

/** The Pi extension entry: one receiver per session, wired to the lifecycle. */
export default function (pi: ExtensionAPI): void {
  const receiver = new DeliveryReceiver(pi);
  pi.on("session_start", async (_event, ctx: ExtensionContext) => {
    await receiver.start(ctx);
  });
  pi.on("session_shutdown", async () => {
    await receiver.stop();
  });
}
