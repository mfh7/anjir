/**
 * anjir2 delivery receiver for Pi.
 *
 * The Go sender (internal/deliver/pi.go) dials the receiver's endpoint, writes
 * one request frame and waits for one ack frame:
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
 * Endpoint on macOS and Linux: <ANJIR2_PI_SOCKET_DIR>/p-<16 hex>.sock, the
 * hex being the first 16 characters of sha256("anjir2-pi-native-v2\n" + the
 * verified terminal id + "\n" + the normalized absolute session file).
 * <ANJIR2_PI_SOCKET_DIR> is the value of that variable when it is set, and
 * <home>/.anjir2/pi otherwise, the same rule the Go side reads. The Go side
 * derives the same endpoint name. The public pane id never enters the hash: an
 * alias and a moved pane id reach the same endpoint, and two terminals sharing
 * a session reach two.
 *
 * On Windows the address file is <dir>/p-<16 hex>.pipe and holds one line:
 * the random named pipe \\.\pipe\anjir2-pi-<32 lower-case hex> plus a newline.
 * The folder must be a real directory strictly below the home folder, with no
 * link or junction between them. The receiver probes an existing address file,
 * listens on a new random pipe, then writes the file by rename. Its own process
 * is its own pid or its parent's pid (cmd.exe or powershell.exe), and the
 * foreground process names Pi by its name, argv0 or command line.
 *
 * The receiver proves its own binding before it listens and again before every
 * injection: pane get for HERDR_PANE_ID, pane process-info for the canonical
 * pane, then pane get for that canonical pane, under one bounded budget. The
 * one recognizable foreground pi process must be this process, so a receiver
 * never injects into a session another process owns.
 */

import { execFile } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import {
  chmodSync,
  closeSync,
  lstatSync,
  mkdirSync,
  openSync,
  readSync,
  renameSync,
  unlinkSync,
  writeFileSync,
} from "node:fs";
import { createServer, connect as netConnect, type Server, type Socket } from "node:net";
import { homedir } from "node:os";
import { basename, dirname, isAbsolute, join, resolve, win32 as winPath } from "node:path";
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

/** A Windows pipe name the address file may hold: 51 bytes plus the newline. */
const PIPE_NAME_PREFIX = "\\\\.\\pipe\\anjir2-pi-";
const PIPE_LINE_BYTES = 52;
const PIPE_LINE_READ_LIMIT = 53;
const PIPE_LINE_RE = /^\\\\\.\\pipe\\anjir2-pi-[0-9a-f]{32}\n$/;
const PIPE_PROBE_DEADLINE_MS = 1_000;

/** The Windows program names that name Pi in a program position. */
const PI_PROGRAMS = new Set(["pi", "pi.exe", "pi.cmd", "pi.ps1"]);
const POWERSHELL_PROGRAMS = new Set(["powershell", "powershell.exe", "pwsh", "pwsh.exe"]);
const PI_CLI_PATHS = ["pi-coding-agent\\dist\\cli.js", "pi-coding-agent\\dist\\bundle\\cli.js"];

/** The opaque terminal id is at most this many UTF-8 bytes. */
const TERMINAL_MAX_BYTES = 128;

/** One metadata reply is bounded; a longer reply is not a herdr answer. */
const METADATA_MAX_BYTES = 256 * 1024;

/** One identity proof, every command it issues together. */
const METADATA_BUDGET_MS = 2_000;

const DEFAULT_MAX_CLIENTS = 8;
const DEFAULT_MAX_TRACKED = 4096;
const DEFAULT_FRAME_DEADLINE_MS = 10_000;
const DEFAULT_OBSERVE_DEADLINE_MS = 20_000;
/** Slack over the two stage deadlines, so the hard cap never cuts a live one. */
const DEFAULT_CLIENT_GRACE_MS = 1_000;

/** The wait before the first background start attempt after a failed proof. */
const DEFAULT_RETRY_INITIAL_MS = 250;
/** The largest wait between background start attempts. */
const DEFAULT_RETRY_MAX_MS = 5_000;
/** No background start attempt starts later than this after session_start. */
const DEFAULT_RETRY_DEADLINE_MS = 60_000;

/** One start attempt: listening, retry after a failed proof, or a final cause. */
type StartOutcome = "listening" | "retry" | "stop";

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
  /**
   * The bounded read-only herdr command of the identity proof. Test only: the
   * default runs execFile with an argument array and no shell.
   */
  metadataCommand?: MetadataCommand;
  /** The pid the proof requires of the foreground pi process. Test only. */
  selfPid?: number;
  /** The system whose receiver rules apply. Test only; the default is process.platform. */
  system?: NodeJS.Platform;
  /** Maps a drawn pipe name to the address listened on and probed. Test only. */
  pipeAddress?: (name: string) => string;
  /** The parent pid the Windows own-process check accepts. Test only; the default is process.ppid. */
  parentPid?: number;
  /** The proof budget. Test only; the default is the two-second budget. */
  metadataBudgetMs?: number;
  /** The wait before the first background attempt. Test only; default 250 ms. */
  retryInitialMs?: number;
  /** The largest wait between background attempts. Test only; default 5 s. */
  retryMaxMs?: number;
  /** No background attempt starts later than this after session_start. Test only; default 60 s. */
  retryDeadlineMs?: number;
}

/** The options of one metadata command: the proof's shared abort signal. */
export interface MetadataOptions {
  signal: AbortSignal;
}

/** One bounded read-only herdr command, answered with its stdout. */
export type MetadataCommand = (args: string[], options: MetadataOptions) => Promise<string>;

/** The default metadata command: execFile, no shell, bounded output. */
function defaultMetadataCommand(args: string[], options: MetadataOptions): Promise<string> {
  return new Promise((resolveStdout, reject) => {
    execFile(
      "herdr",
      args,
      { signal: options.signal, maxBuffer: METADATA_MAX_BYTES, shell: false, encoding: "utf8" },
      (err, stdout) => {
        if (err) {
          reject(err);
          return;
        }
        resolveStdout(stdout);
      },
    );
  });
}

/** The deterministic endpoint name for one verified terminal and one session file. */
export function endpointFor(dir: string, terminalId: string, sessionFile: string, system: string = "unix"): string {
  const key = createHash("sha256")
    .update(`anjir2-pi-native-v2\n${terminalId}\n${sessionFile}`, "utf8")
    .digest("hex")
    .slice(0, 16);
  return join(dir, `p-${key}.${system === "win32" ? "pipe" : "sock"}`);
}

/**
 * True when the path text is absolute by the Windows rule the receiver and the
 * sender share: a drive letter and a slash, or two leading slashes (UNC). Path
 * text only; no filesystem is read.
 */
export function isWindowsAbsolute(pathText: string): boolean {
  return /^[A-Za-z]:[\\/]/.test(pathText) || /^[\\/]{2}/.test(pathText);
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
 * Why the folder is not a private Windows socket directory, or null when it is
 * usable: a real directory strictly below home, with no link or junction
 * between home and the folder. The home folder's own path is not examined.
 */
function checkWinDir(dir: string, home: string): string | null {
  if (process.platform === "win32" && !isWindowsAbsolute(dir)) {
    return "the socket directory is not absolute";
  }
  const rel = winPath.relative(winPath.normalize(home), winPath.normalize(dir));
  if (rel === "") return "the socket directory is the home folder itself";
  if (rel === ".." || rel.startsWith("..\\") || winPath.isAbsolute(rel)) {
    return "the socket directory is outside the home folder";
  }
  const parts = rel.split(/[\\/]+/).filter((part) => part !== "" && part !== ".");
  if (parts.length === 0) return "the socket directory is the home folder itself";
  let current = home;
  for (const part of parts) {
    current = join(current, part);
    let st;
    try {
      st = lstatSync(current);
    } catch {
      return "the socket directory does not exist";
    }
    if (st.isSymbolicLink()) return "the socket directory is a link or junction";
    if (!st.isDirectory()) return "the socket directory is not a directory";
  }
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

/** Why the opaque terminal id is unusable, or null when it is usable. */
function terminalProblem(id: string): string | null {
  if (id === "") return "the terminal id is empty";
  if (LONE_SURROGATE.test(id)) return "the terminal id is not valid UTF-8";
  if (Buffer.byteLength(id, "utf8") > TERMINAL_MAX_BYTES) return "the terminal id is over the limit";
  if (id.includes("\n") || id.includes("\u0000")) return "the terminal id holds a newline or NUL";
  return null;
}

/** The verified part of one pane get reply. */
interface PaneMeta {
  canonical: string;
  terminal: string;
  session: string;
}

/** One pane get reply, or the reason it is not a usable Pi binding. */
function parsePaneGet(out: string): PaneMeta | string {
  let doc: unknown;
  try {
    doc = JSON.parse(out);
  } catch {
    return "the pane get reply is not JSON";
  }
  const pane = (doc as { result?: { pane?: Record<string, any> } })?.result?.pane;
  if (!pane || typeof pane !== "object") return "the pane get reply has no pane";
  const canonical = pane.pane_id;
  const terminal = pane.terminal_id;
  const agent = pane.agent;
  const s = pane.agent_session;
  if (typeof canonical !== "string" || canonical === "") return "the pane get reply has no pane id";
  if (typeof terminal !== "string") return "the pane get reply has no terminal id";
  const problem = terminalProblem(terminal);
  if (problem !== null) return problem;
  if (agent !== "pi") return "the pane does not hold pi";
  if (!s || typeof s !== "object" || s.kind !== "path" || s.agent !== "pi" || s.source !== "herdr:pi") {
    return "the pane has no Pi session path";
  }
  if (typeof s.value !== "string" || !isAbsolute(s.value)) return "the Pi session path is not absolute";
  return { canonical, terminal, session: resolve(s.value) };
}

/** One decoded foreground process of a process-info reply. */
interface ProcMeta {
  pid: unknown;
  name: unknown;
  argv0: unknown;
  cmdline: unknown;
}

/** One process-info reply, or the reason it is unusable. */
function parseProcessInfo(out: string): { paneId: string; procs: ProcMeta[] } | string {
  let doc: unknown;
  try {
    doc = JSON.parse(out);
  } catch {
    return "the process-info reply is not JSON";
  }
  const info = (doc as { result?: { process_info?: Record<string, any> } })?.result?.process_info;
  if (!info || typeof info !== "object") return "the process-info reply has no process info";
  const paneId = info.pane_id;
  if (typeof paneId !== "string" || paneId === "") return "the process-info reply has no pane id";
  const list = info.foreground_processes;
  if (!Array.isArray(list)) return "the process-info reply has no foreground processes";
  const procs: ProcMeta[] = [];
  for (const p of list) {
    if (!p || typeof p !== "object") return "a foreground process is not an object";
    procs.push({ pid: p.pid, name: p.name, argv0: p.argv0, cmdline: p.cmdline });
  }
  return { paneId, procs };
}

/** The Windows base name of a path, lowercased, after either slash. */
function winBaseName(value: string): string {
  const cut = Math.max(value.lastIndexOf("\\"), value.lastIndexOf("/"));
  return (cut === -1 ? value : value.slice(cut + 1)).toLowerCase();
}

/** True when a Windows word ends in one of the two Pi cli.js paths. */
function endsInPiCliPath(word: string): boolean {
  const norm = word.toLowerCase().replace(/\//g, "\\");
  for (const suffix of PI_CLI_PATHS) {
    if (!norm.endsWith(suffix)) continue;
    const before = norm.length - suffix.length;
    if (before > 0 && norm[before - 1] !== "\\") continue;
    if (norm.endsWith("@oh-my-pi\\" + suffix)) continue;
    return true;
  }
  return false;
}

/** True when a Windows program name or path names Pi. */
function windowsNamesPi(value: string): boolean {
  return PI_PROGRAMS.has(winBaseName(value)) || endsInPiCliPath(value);
}

function isWinSeparator(c: string): boolean {
  return c === " " || c === "\t";
}

/**
 * Splits a command line with the Windows rules of internal/cmdline, or returns
 * null on the same doubtful quoting it refuses: an open quote, a quoted first
 * word not followed by a separator or the end, and a closing quote followed at
 * once by a quote in a later word.
 */
function windowsWords(line: string): string[] | null {
  const words: string[] = [];
  let i = 0;
  let first = true;
  while (i < line.length) {
    while (i < line.length && isWinSeparator(line[i])) i++;
    if (i >= line.length) break;
    let word: string;
    let next: number;
    if (first) {
      first = false;
      if (line[i] === '"') {
        const q = line.indexOf('"', i + 1);
        if (q === -1) return null;
        if (q + 1 < line.length && !isWinSeparator(line[q + 1])) return null;
        word = line.slice(i + 1, q);
        next = q + 1;
      } else {
        let end = i;
        while (end < line.length && !isWinSeparator(line[end])) end++;
        word = line.slice(i, end);
        next = end;
      }
    } else {
      let text = "";
      let inQuotes = false;
      let j = i;
      let failed = false;
      while (j < line.length) {
        if (line[j] === "\\") {
          let n = 0;
          while (j < line.length && line[j] === "\\") {
            n++;
            j++;
          }
          if (j < line.length && line[j] === '"') {
            text += "\\".repeat(Math.floor(n / 2));
            if (n % 2 === 1) {
              text += '"';
              j++;
              continue;
            }
          } else {
            text += "\\".repeat(n);
            continue;
          }
        }
        const c = line[j];
        if (c === '"') {
          if (inQuotes) {
            if (j + 1 < line.length && line[j + 1] === '"') {
              failed = true;
              break;
            }
            inQuotes = false;
          } else {
            inQuotes = true;
          }
          j++;
          continue;
        }
        if (!inQuotes && isWinSeparator(c)) break;
        text += c;
        j++;
      }
      if (failed || inQuotes) return null;
      word = text;
      next = j;
    }
    words.push(word);
    i = next;
  }
  return words;
}

/** The raw first word of a command line as cmd reads it, or null. */
function rawFirstWord(line: string): { word: string; rest: string } | null {
  let i = 0;
  while (i < line.length && isWinSeparator(line[i])) i++;
  if (i >= line.length) return null;
  if (line[i] === '"') {
    const q = line.indexOf('"', i + 1);
    if (q === -1) return null;
    return { word: line.slice(i + 1, q), rest: line.slice(q + 1) };
  }
  let end = i;
  while (end < line.length && !isWinSeparator(line[end])) end++;
  return { word: line.slice(i, end), rest: line.slice(end) };
}

/** The program cmd runs, read from the raw line, or null when there is none. */
function cmdProgram(line: string): string | null {
  const first = rawFirstWord(line);
  if (!first) return null;
  const base = winBaseName(first.word);
  if (base !== "cmd" && base !== "cmd.exe") return null;
  let rest = first.rest;
  let i = 0;
  for (;;) {
    while (i < rest.length && isWinSeparator(rest[i])) i++;
    if (i >= rest.length) return null;
    if (rest[i] !== "/") return null;
    let end = i;
    while (end < rest.length && !isWinSeparator(rest[end])) end++;
    const sw = rest.slice(i, end).toLowerCase();
    i = end;
    if (sw === "/c" || sw === "/k") {
      rest = rest.slice(i);
      break;
    }
  }
  let k = 0;
  while (k < rest.length && isWinSeparator(rest[k])) k++;
  rest = rest.slice(k);
  if (rest.startsWith('""')) rest = rest.slice(1);
  if (rest.startsWith('"')) {
    const close = rest.indexOf('"', 1);
    if (close === -1) return null;
    const program = rest.slice(1, close);
    return program === "" ? null : program;
  }
  let end = 0;
  while (end < rest.length && !isWinSeparator(rest[end])) end++;
  const program = rest.slice(0, end);
  return program === "" ? null : program;
}

/** True when the Windows command line names Pi by the shared contract. */
function windowsCommandLineNamesPi(line: string): boolean {
  const program = cmdProgram(line);
  if (program !== null && PI_PROGRAMS.has(winBaseName(program))) return true;
  const words = windowsWords(line);
  if (words === null) return false;
  if (words.some((word) => endsInPiCliPath(word))) return true;
  if (words.length === 0) return false;
  const first = winBaseName(words[0]);
  if (PI_PROGRAMS.has(first)) return true;
  if (POWERSHELL_PROGRAMS.has(first)) {
    for (let i = 1; i + 1 < words.length; i++) {
      const sw = words[i].toLowerCase();
      if ((sw === "-c" || sw === "-command" || sw === "-file") && PI_PROGRAMS.has(winBaseName(words[i + 1]))) return true;
    }
  }
  return false;
}

/** True when one foreground process is Pi under the platform's rule. */
function isPiProcess(p: ProcMeta, system: NodeJS.Platform): boolean {
  if (system === "win32") {
    if (typeof p.name === "string" && windowsNamesPi(p.name)) return true;
    if (typeof p.argv0 === "string" && windowsNamesPi(p.argv0)) return true;
    return typeof p.cmdline === "string" && windowsCommandLineNamesPi(p.cmdline);
  }
  if (p.name === "pi") return true;
  return typeof p.argv0 === "string" && basename(p.argv0) === "pi";
}

/** The outcome of probing a valid address file's pipe: an answer, dead, or unknown. */
function probePipe(target: string): Promise<"answer" | "dead" | "unknown"> {
  return new Promise((resolveOutcome) => {
    let settled = false;
    let timer: NodeJS.Timeout | null = null;
    const socket = netConnect({ path: target });
    const finish = (outcome: "answer" | "dead" | "unknown") => {
      if (settled) return;
      settled = true;
      if (timer !== null) clearTimeout(timer);
      socket.destroy();
      resolveOutcome(outcome);
    };
    timer = setTimeout(() => finish("unknown"), PIPE_PROBE_DEADLINE_MS);
    socket.once("connect", () => finish("answer"));
    socket.on("error", (err: NodeJS.ErrnoException) => {
      finish(err.code === "ENOENT" || err.code === "ECONNREFUSED" ? "dead" : "unknown");
    });
    socket.once("close", () => finish("unknown"));
  });
}

/** Reads at most limit bytes of a file, or null when it cannot be read. */
function readBounded(path: string, limit: number): Buffer | null {
  try {
    const fd = openSync(path, "r");
    try {
      const buf = Buffer.alloc(limit);
      let total = 0;
      while (total < limit) {
        const n = readSync(fd, buf, total, limit - total, null);
        if (n === 0) break;
        total += n;
      }
      return buf.subarray(0, total);
    } finally {
      closeSync(fd);
    }
  } catch {
    return null;
  }
}

/** Writes the address line through an exclusive temporary file and a rename. */
function writeAddressFile(dir: string, address: string, line: string): boolean {
  const tmp = join(dir, `.p-${randomBytes(8).toString("hex")}.tmp`);
  let fd: number | null = null;
  try {
    fd = openSync(tmp, "wx", 0o600);
    writeFileSync(fd, line, "utf8");
    closeSync(fd);
    fd = null;
    renameSync(tmp, address);
    return true;
  } catch {
    if (fd !== null) {
      try {
        closeSync(fd);
      } catch {
        // The descriptor never opened or already closed.
      }
    }
    try {
      unlinkSync(tmp);
    } catch {
      // The temporary file was never created or already moved.
    }
    return false;
  }
}

/** One budget refusal that settles with the shared abort signal. */
function abortRefusal(signal: AbortSignal): Promise<never> {
  return new Promise((_, reject) => {
    if (signal.aborted) {
      reject(new Error("the metadata budget is spent"));
      return;
    }
    signal.addEventListener("abort", () => reject(new Error("the metadata budget is spent")), { once: true });
  });
}

/** One delivery waiting for its message_start. */
interface Pending {
  id: string;
  nonce: string;
  waiters: Set<(observed: boolean) => void>;
  /** proving: reserved, the proof is running; injected; failed. */
  state: "proving" | "injected" | "failed";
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
  private readonly command: MetadataCommand;
  private readonly selfPid: number;
  private readonly system: NodeJS.Platform;
  private readonly pipeAddress: (name: string) => string;
  private readonly parentPid: number;
  private readonly metadataBudgetMs: number;

  private server: Server | null = null;
  private endpoint = "";
  private own: { dev: number; ino: number } | null = null;
  private ownLine = "";
  private sessionFile = "";
  private pane = "";
  private terminal = "";
  private canonical = "";
  private started = false;
  /** A start/stop generation, so a delayed proof cannot activate an old one. */
  private generation = 0;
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
    this.command = options.metadataCommand ?? defaultMetadataCommand;
    this.selfPid = options.selfPid ?? process.pid;
    this.system = options.system ?? process.platform;
    this.pipeAddress = options.pipeAddress ?? ((name) => name);
    this.parentPid = options.parentPid ?? process.ppid;
    this.metadataBudgetMs = options.metadataBudgetMs ?? METADATA_BUDGET_MS;
    pi.on("message_start", (event) => this.observe(event.message));
  }

  /** The endpoint this receiver listens on, empty when it is not listening. */
  get path(): string {
    return this.endpoint;
  }

  /**
   * Opens the listener for one session, or does nothing without a pane, a
   * session file or a TUI. The binding is proved before anything is created:
   * the pane, its canonical process list and the pane again must name this
   * process's own Pi session. The default socket directory is created here,
   * just before the listener, and never by a sender; a previous listener is
   * closed first, so a reload or a switch never leaves two.
   *
   * One call makes one attempt. The extension entry calls startAttempt again
   * after a failed proof because herdr learns the Pi session in its own
   * session_start handler, which can run after ours.
   */
  async start(ctx: SessionContext): Promise<void> {
    await this.startAttempt(ctx);
  }

  /**
   * One start attempt. "retry" means the proof refused while this attempt was
   * still current, so herdr may report the session later. Every other outcome
   * ends the attempts.
   */
  async startAttempt(ctx: SessionContext): Promise<StartOutcome> {
    // The token is claimed before any await: a stop, or a second start, that
    // lands while this one is pending invalidates it. A pending start can then
    // never adopt a later generation and reopen a listener after a shutdown.
    const gen = ++this.generation;
    await this.closeAll();
    const pane = this.env.HERDR_PANE_ID;
    const file = ctx.sessionManager.getSessionFile();
    if (!pane || !file) return "stop";
    if (ctx.mode !== "tui") return "stop";
    if (!isAbsolute(file)) return "stop";
    const sessionFile = resolve(file);
    const meta = await this.proveMetadata(pane, sessionFile, gen);
    if (this.generation !== gen) return "stop";
    if (!meta) return "retry";
    if (this.started) return "stop";
    const envDir = this.env.ANJIR2_PI_SOCKET_DIR;
    const dir = envDir || defaultPiDir();
    if (!envDir) makeDefaultPiDir(dir);
    if (this.system === "win32") {
      return this.startWindows(gen, dir, pane, sessionFile, meta);
    }
    if (checkDir(dir) !== null) return "stop";
    const endpoint = endpointFor(dir, meta.terminal, sessionFile);
    if (Buffer.byteLength(endpoint, "utf8") > ENDPOINT_MAX_BYTES) return "stop";
    try {
      lstatSync(endpoint);
      return "stop";
    } catch (err) {
      if ((err as NodeJS.ErrnoException).code !== "ENOENT") return "stop";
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
      return "stop";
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
      return "stop";
    }
    // A stop or a new start that ran during the listen owns the endpoint now:
    // this listener must not adopt it.
    if (this.generation !== gen) {
      try {
        server.close();
      } catch {
        // Nothing to close.
      }
      return "stop";
    }
    server.on("error", () => {
      void this.stop();
    });
    this.server = server;
    this.endpoint = endpoint;
    this.own = { dev: st.dev, ino: st.ino };
    this.sessionFile = sessionFile;
    this.pane = pane;
    this.terminal = meta.terminal;
    this.canonical = meta.canonical;
    this.started = true;
    return "listening";
  }

  /**
   * Starts the Windows receiver: folder check, probe of a left address file,
   * listen on a new random pipe, then the address file by an exclusive
   * temporary file and a rename. A stop or newer start during any await leaves
   * no listener and writes no file.
   */
  private async startWindows(
    gen: number,
    dir: string,
    pane: string,
    sessionFile: string,
    meta: PaneMeta,
  ): Promise<StartOutcome> {
    if (checkWinDir(dir, homedir()) !== null) return "stop";
    const address = endpointFor(dir, meta.terminal, sessionFile, "win32");
    if ((await this.probeAddress(address)) === "keep") return "stop";
    if (this.generation !== gen) return "stop";
    const name = PIPE_NAME_PREFIX + randomBytes(16).toString("hex");
    const line = name + "\n";
    const server = createServer((socket) => this.handle(socket));
    try {
      await new Promise<void>((res, rej) => {
        const onError = (err: Error) => rej(err);
        server.once("error", onError);
        server.listen(this.pipeAddress(name), () => {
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
      return "stop";
    }
    if (this.generation !== gen) {
      try {
        server.close();
      } catch {
        // Nothing to close.
      }
      return "stop";
    }
    if (!writeAddressFile(dir, address, line)) {
      try {
        server.close();
      } catch {
        // Nothing to close.
      }
      return "stop";
    }
    server.on("error", () => {
      void this.stop();
    });
    this.server = server;
    this.endpoint = address;
    this.own = null;
    this.ownLine = line;
    this.sessionFile = sessionFile;
    this.pane = pane;
    this.terminal = meta.terminal;
    this.canonical = meta.canonical;
    this.started = true;
    return "listening";
  }

  /**
   * Reads the address file and decides between keeping it and replacing it.
   * Invalid content or a dead valid pipe name means replace; a live name, an
   * unreadable or non-regular file, an unknown connect error or the deadline
   * means keep.
   */
  private async probeAddress(address: string): Promise<"replace" | "keep"> {
    let st;
    try {
      st = lstatSync(address);
    } catch (err) {
      if ((err as NodeJS.ErrnoException).code === "ENOENT") return "replace";
      return "keep";
    }
    if (!st.isFile()) return "keep";
    const bytes = readBounded(address, PIPE_LINE_READ_LIMIT);
    if (bytes === null) return "keep";
    const text = bytes.toString("utf8");
    if (bytes.length !== PIPE_LINE_BYTES || !PIPE_LINE_RE.test(text)) return "replace";
    const outcome = await probePipe(this.pipeAddress(text.slice(0, -1)));
    if (outcome === "answer") return "keep";
    if (outcome === "dead") return "replace";
    return "keep";
  }

  /** Closes the listener and every client, and removes only our own endpoint. */
  async stop(): Promise<void> {
    this.generation++;
    await this.closeAll();
  }

  /** The cleanup of the current generation, without claiming a new one. */
  private async closeAll(): Promise<void> {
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
    this.pane = "";
    this.terminal = "";
    this.canonical = "";
    await this.closeServer();
  }

  /**
   * Proves the receiver's own binding under one bounded budget: pane get for
   * the selected pane, process-info for the canonical pane, then pane get for
   * that canonical pane. Every read must agree, exactly one foreground pi
   * process must carry this process's pid, and the session must be the one the
   * listener serves. Any other outcome is null.
   */
  private async proveMetadata(pane: string, sessionFile: string, gen: number): Promise<PaneMeta | null> {
    const budget = new AbortController();
    const timer = setTimeout(() => budget.abort(), this.metadataBudgetMs);
    try {
      const first = await this.runMetadata(["pane", "get", pane], budget.signal);
      if (first === null) return null;
      const meta = parsePaneGet(first);
      if (typeof meta === "string") return null;
      if (meta.session !== sessionFile) return null;
      const infoOut = await this.runMetadata(["pane", "process-info", "--pane", meta.canonical], budget.signal);
      if (infoOut === null) return null;
      const info = parseProcessInfo(infoOut);
      if (typeof info === "string") return null;
      if (info.paneId !== meta.canonical) return null;
      let pi: ProcMeta;
      if (this.system === "win32") {
        if (info.procs.length !== 1 || !isPiProcess(info.procs[0], this.system)) return null;
        pi = info.procs[0];
      } else {
        const pis = info.procs.filter((p) => isPiProcess(p, this.system));
        if (pis.length !== 1) return null;
        pi = pis[0];
      }
      const pid = pi.pid;
      if (typeof pid !== "number" || !Number.isInteger(pid) || pid <= 0) return null;
      const ownPid = pid === this.selfPid || (this.system === "win32" && pid === this.parentPid);
      if (!ownPid) return null;
      const againOut = await this.runMetadata(["pane", "get", meta.canonical], budget.signal);
      if (againOut === null) return null;
      const again = parsePaneGet(againOut);
      if (typeof again === "string") return null;
      if (again.canonical !== meta.canonical || again.terminal !== meta.terminal || again.session !== sessionFile) {
        return null;
      }
      if (this.generation !== gen) return null;
      return meta;
    } finally {
      clearTimeout(timer);
      budget.abort();
    }
  }

  /** One bounded metadata command: the shared budget, a size cap, no shell. */
  private async runMetadata(args: string[], signal: AbortSignal): Promise<string | null> {
    if (signal.aborted) return null;
    let out: string;
    try {
      out = await Promise.race([this.command(args, { signal }), abortRefusal(signal)]);
    } catch {
      return null;
    }
    if (typeof out !== "string") return null;
    if (Buffer.byteLength(out, "utf8") > METADATA_MAX_BYTES) return null;
    return out;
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
    if (!pending || pending.state !== "injected" || pending.nonce !== d.nonce) return;
    this.pending.delete(d.id);
    this.observed.add(d.id);
    for (const waiter of pending.waiters) waiter(true);
    pending.waiters.clear();
  }

  private async closeServer(): Promise<void> {
    const server = this.server;
    const endpoint = this.endpoint;
    const own = this.own;
    const ownLine = this.ownLine;
    this.server = null;
    this.endpoint = "";
    this.own = null;
    this.ownLine = "";
    if (!server) return;
    if (this.system === "win32") {
      await new Promise<void>((res) => server.close(() => res()));
      if (endpoint && ownLine) {
        const bytes = readBounded(endpoint, PIPE_LINE_READ_LIMIT);
        if (bytes !== null && bytes.toString("utf8") === ownLine) {
          try {
            unlinkSync(endpoint);
          } catch {
            // The address file is already gone.
          }
        }
      }
      return;
    }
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
    if (pending.state === "failed") {
      socket.destroy();
      return;
    }
    // A duplicate that was already injected and observed before this waiter
    // attached is acked at once, never injected again.
    if (this.observed.has(pending.id)) {
      this.ack(socket, pending.id);
      return;
    }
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

  /**
   * Reserves one pending injection for an id, then proves the binding before
   * the send. The reservation is synchronous, so two connections carrying the
   * same id share it and exactly one injection follows. A failed proof removes
   * the reservation and closes the waiters without an ack.
   */
  private submit(id: string, text: string): Pending | "observed" | "capacity" | "failed" {
    if (this.observed.has(id)) return "observed";
    const existing = this.pending.get(id);
    if (existing) return existing;
    // A full table refuses the delivery instead of evicting an id, because an
    // evicted id could be injected a second time.
    if (this.pending.size + this.observed.size >= this.maxTracked) return "capacity";
    const nonce = randomBytes(16).toString("hex");
    const pending: Pending = { id, nonce, waiters: new Set(), state: "proving" };
    this.pending.set(id, pending);
    void this.proveAndInject(pending, text);
    return pending;
  }

  /** Re-proves the binding, then injects once for the reserved pending. */
  private async proveAndInject(pending: Pending, text: string): Promise<void> {
    const gen = this.generation;
    const meta = await this.proveMetadata(this.pane, this.sessionFile, gen);
    // The endpoint binds the terminal and the session, and both must match the
    // listener. The canonical pane may move while they stay the same: the proof
    // already made the freshly reported canonical pane the one whose process
    // list carries this process's pid, so the move keeps the same target and
    // the stored canonical follows it.
    if (
      !meta ||
      this.generation !== gen ||
      !this.started ||
      this.sessionFile === "" ||
      meta.terminal !== this.terminal ||
      meta.session !== this.sessionFile
    ) {
      this.failPending(pending);
      return;
    }
    this.canonical = meta.canonical;
    try {
      this.pi.sendMessage(
        {
          customType: CUSTOM_TYPE,
          content: text,
          display: true,
          details: { id: pending.id, nonce: pending.nonce, session: this.sessionFile },
        },
        { triggerTurn: true, deliverAs: "followUp" },
      );
      pending.state = "injected";
    } catch {
      this.failPending(pending);
    }
  }

  /** Drops a reservation whose proof refused, and closes its waiters. */
  private failPending(pending: Pending): void {
    if (pending.state !== "proving") return;
    pending.state = "failed";
    if (this.pending.get(pending.id) === pending) this.pending.delete(pending.id);
    for (const waiter of pending.waiters) waiter(false);
    pending.waiters.clear();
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
export default function (pi: ExtensionAPI, options: ReceiverOptions = {}): void {
  const receiver = new DeliveryReceiver(pi, options);
  const retryInitialMs = options.retryInitialMs ?? DEFAULT_RETRY_INITIAL_MS;
  const retryMaxMs = options.retryMaxMs ?? DEFAULT_RETRY_MAX_MS;
  const retryDeadlineMs = options.retryDeadlineMs ?? DEFAULT_RETRY_DEADLINE_MS;
  let retryToken = 0;
  let retryTimer: NodeJS.Timeout | null = null;

  function cancelRetries(): void {
    retryToken++;
    if (retryTimer !== null) {
      clearTimeout(retryTimer);
      retryTimer = null;
    }
  }

  function scheduleRetry(token: number, session: SessionContext, deadline: number, waitMs: number): void {
    if (token !== retryToken || Date.now() + waitMs > deadline) return;
    const timer = setTimeout(() => {
      retryTimer = null;
      if (token !== retryToken || Date.now() > deadline) return;
      void runRetry(token, session, deadline, waitMs).catch(() => {});
    }, waitMs);
    timer.unref();
    retryTimer = timer;
  }

  async function runRetry(token: number, session: SessionContext, deadline: number, waitMs: number): Promise<void> {
    if (token !== retryToken) return;
    const outcome = await receiver.startAttempt(session);
    if (token !== retryToken || outcome !== "retry") return;
    scheduleRetry(token, session, deadline, Math.min(waitMs * 2, retryMaxMs));
  }

  // Pi awaits session_start handlers in turn, and herdr learns the session in
  // its own handler, which can run after this one, so the proof is retried.
  pi.on("session_start", async (_event, ctx: ExtensionContext) => {
    cancelRetries();
    const token = retryToken;
    const mode = ctx.mode;
    const file = ctx.sessionManager.getSessionFile();
    const session: SessionContext = { mode, sessionManager: { getSessionFile: () => file } };
    const startedAt = Date.now();
    const outcome = await receiver.startAttempt(session);
    if (token !== retryToken || outcome !== "retry") return;
    scheduleRetry(token, session, startedAt + retryDeadlineMs, retryInitialMs);
  });
  pi.on("session_shutdown", async () => {
    cancelRetries();
    await receiver.stop();
  });
  // Pi fires these around every ctx.ui dialog. herdr's own Pi extension reports
  // the pane as blocked only on herdr:blocked, and herdr reads no Pi screen.
  pi.on("ui_prompt_start", (event) => {
    pi.events.emit("herdr:blocked", { active: true, label: event.title });
  });
  pi.on("ui_prompt_end", () => {
    pi.events.emit("herdr:blocked", { active: false });
  });
}
