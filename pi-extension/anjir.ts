/**
 * PI1 extension (design spec §3.3, plan Tasks 6/10): one file, Node stdlib only.
 *
 * Publishes this session's facts, serves the delivery socket, injects delivered text as user turns and
 * records the accepted/injected/turn_done/unmatched transitions. On the guarded TUI path it also fetches
 * the live operation registry once (`anjir serve --schema`) and registers each allow-listed operation as a
 * deferred `anjir_<operation>` tool that runs one `anjir operation --request -` child, plus `/anjir-refresh`,
 * which runs one `anjir pi-refresh`. It is a thin transport: it holds no domain truth of its own and never
 * repeats a write.
 */
import { spawn } from "node:child_process";
import { appendFileSync, existsSync, mkdirSync, readlinkSync, renameSync, unlinkSync, writeFileSync } from "node:fs";
import { connect, createServer } from "node:net";
import { homedir } from "node:os";
import { join } from "node:path";

// M2: each delivery carries the events log of the session that accepted it, so a `/new` cannot
// write an old delivery's close-out into the new session's log.
type Delivery = { id: string; header: string; text: string; eventsPath: string };

export default function (pi: any, ctx: any) {
  let extCtx: any = ctx; // named assumption (Task 6 Step 1 item 2): the ctx stored at session_start
  let sessionId: string | null = null; // stays valid for the isIdle() calls in the socket handler.
  let dir: string | null = null;
  let socketPath: string | null = null;
  let eventsPath: string | null = null;
  let server: ReturnType<typeof createServer> | null = null;
  let lastIdle: boolean | null = null; // the idle value the extension last published
  const seenIds = new Set<string>(); // duplicate-id rule: an id accepted once is never injected twice
  const pending: Delivery[] = []; // accepted, not yet injected (FIFO)
  const injected: Delivery[] = []; // injected, awaiting turn_done

  // §3.1.2 one derivation rule: $ANJIR_PI_HOME when set, else ~/.anjir.
  const root = (): string => process.env.ANJIR_PI_HOME || join(homedir(), ".anjir");

  // PI-N1 §3 (R2, R4): the boundary allow-list, mirroring Python's `anjir operation` lists exactly. Only
  // these registry operations become tools; `register` stays this extension's own command and `send` stays
  // outside the Pi boundary.
  const ALLOWED_READS = ["health", "roster", "sessions", "whoami", "handoffs_list"];
  const ALLOWED_WRITES = ["wrap", "claim", "handover_offer", "handover_accept", "handover_cancel"];
  const API_VERSION = 1; // the one api_version both the served schema and the response envelope carry

  // PI-N1 §5 schema 2: the model fact is an object `{provider, id}` rebuilt fresh from Pi's model --
  // never the schema-1 `provider/id` string -- and `null` when the provider or id is not a nonempty
  // string. Every publication path, including the `model_select` event model, goes through this one
  // helper, so the published shape and the schema-2 reader cannot drift apart.
  const modelFact = (m: any): { provider: string; id: string } | null => {
    if (!m || typeof m.provider !== "string" || typeof m.id !== "string") return null;
    if (!m.provider || !m.id) return null; // both fields must be nonempty strings, otherwise the fact is null
    return { provider: m.provider, id: m.id };
  };

  // PI-N1 §5: the validated `{used, window}` pair from Pi's documented usage API. Anything Pi cannot
  // supply (no method, no value, `tokens: null` after compaction, non-integer or out-of-range numbers)
  // publishes `null`, and Python then prints the specified unavailable-context line. Usage is never
  // synthesized from a session row and `percent` is not used: Python computes 100*used//window itself.
  const contextUsage = (c: any): { used: number; window: number } | null => {
    if (!c || typeof c.getContextUsage !== "function") return null;
    let u: any;
    try { u = c.getContextUsage(); } catch { return null; }
    if (!u || typeof u !== "object") return null;
    const used = u.tokens, window = u.contextWindow;
    if (typeof used !== "number" || !Number.isInteger(used) || used < 0) return null;
    if (typeof window !== "number" || !Number.isInteger(window) || window <= 0) return null;
    return { used, window };
  };

  // M2: write to the delivery's own log, never the current session's.
  const record = (event: string, d: Delivery): void => {
    appendFileSync(d.eventsPath, JSON.stringify({ event, header: d.header, msg_id: d.id, at: new Date().toISOString() }) + "\n");
  };

  // PI-N1 §5: the pid namespace this Pi runs in (a bwrap sandbox has its own), so Python can apply one
  // namespace rule instead of signalling the host's unrelated pid 7. Additive: a read failure publishes
  // null and every reader still accepts the fact.
  const pidNs = (): string | null => {
    try { return readlinkSync("/proc/self/ns/pid"); } catch { return null; }
  };

  // PI-N1 §5 schema 2: one atomic object with the session id, PID, pid namespace, cwd binding, selected
  // model, context usage, idle state, endpoint and observation time. The selected model may come from the
  // event that triggered the publish (a `model_select` handler context can lag the event); everything
  // else is read from the refreshed handler context at publish time.
  const publishFacts = (idle: boolean, selected?: any): void => {
    if (!dir || !socketPath) return;
    lastIdle = idle;
    const facts = { schema: 2, session_id: sessionId, pid: process.pid, pid_ns: pidNs(), cwd: process.cwd(),
      model: modelFact(selected !== undefined ? selected : (extCtx && extCtx.model)),
      context: contextUsage(extCtx), idle, endpoint: socketPath, observed_at: new Date().toISOString() };
    const tmp = join(dir, "facts.json.tmp");
    writeFileSync(tmp, JSON.stringify(facts)); // atomic: temp file + rename
    renameSync(tmp, join(dir, "facts.json"));
  };

  // PI-N1 §5: republish before a new process is spawned (the tool/refresh callers Task 10 adds), so a
  // child never reads a fact set that predates its own start. The single facts writer above stays atomic.
  const refreshFactsBeforeSpawn = (): void => {
    publishFacts(isIdle());
  };

  // PI-N1 Task 10 (R2, R3): the one child-process seam. Node stdlib only, inherited cwd and environment (the
  // project identity is Python's), exactly one stdin.end, and never a second attempt. Every caller below
  // goes through this one function, so one tool call is one child and one request.
  const spawnAnjir = (argv: string[], input?: string): Promise<{ code: number, stdout: string, stderr: string }> =>
    new Promise((resolve, reject) => {
      const child = spawn("anjir", argv, { cwd: process.cwd(), env: process.env });
      let stdout = "";
      let stderr = "";
      child.stdout.setEncoding("utf8"); // Unicode is preserved end to end; diagnostics stay on stderr
      child.stderr.setEncoding("utf8");
      child.stdout.on("data", (chunk: string) => { stdout += chunk; });
      child.stderr.on("data", (chunk: string) => { stderr += chunk; });
      child.once("error", reject); // a missing executable or a failed spawn: reported, never repeated
      child.once("close", (code: number | null) => resolve({ code: code === null ? -1 : code, stdout, stderr }));
      child.stdin.end(input === undefined ? "" : input); // the one stdin.end; nothing is written afterwards
    });

  // PI-N1 §3 (R2, R3): the closed exit table. Exactly the success or failure envelope is accepted, and the
  // exit code must match it: a spawn failure, no/multiple/malformed response or a mismatched pairing throws.
  // Only exit 3 (DOMAIN_REFUSED) is handed back, as Python's own refusal envelope the tool reports as an error.
  const OPERATION_EXIT: { [code: string]: number } = { INVALID_REQUEST: 2, DOMAIN_REFUSED: 3, CORE_UNAVAILABLE: 4 };

  const operationResponse = (res: { code: number, stdout: string, stderr: string }): any => {
    let document: any;
    try { document = JSON.parse(String(res.stdout).trim()); } catch { throw new Error("anjir operation: no single JSON response"); }
    if (!document || typeof document !== "object" || Array.isArray(document)) throw new Error("anjir operation: the response is not a JSON object");
    if (document.api_version !== API_VERSION) throw new Error("anjir operation: unsupported response api_version");
    if (document.ok === true) {
      if (res.code !== 0) throw new Error(`anjir operation: exit ${res.code} with a success envelope`);
      if (Object.keys(document).sort().join(",") !== "api_version,ok,result") throw new Error("anjir operation: malformed success envelope");
      if (!document.result || typeof document.result !== "object" || Array.isArray(document.result)) throw new Error("anjir operation: malformed success result");
      return document.result;
    }
    if (document.ok !== false) throw new Error("anjir operation: malformed response envelope");
    if (Object.keys(document).sort().join(",") !== "api_version,error,ok") throw new Error("anjir operation: malformed failure envelope");
    const error = document.error;
    if (!error || typeof error !== "object" || Array.isArray(error)) throw new Error("anjir operation: malformed failure error");
    if (Object.keys(error).sort().join(",") !== "code,details,message") throw new Error("anjir operation: malformed failure error");
    if (typeof error.code !== "string" || typeof error.message !== "string") throw new Error("anjir operation: malformed failure code");
    if (!error.details || typeof error.details !== "object" || Array.isArray(error.details)) throw new Error("anjir operation: malformed failure details");
    if (OPERATION_EXIT[error.code] !== res.code) throw new Error(`anjir operation: exit ${res.code} does not match ${error.code}`);
    if (error.code !== "DOMAIN_REFUSED") throw new Error(`${error.code}: ${error.message}`); // 2 and 4 always throw
    return document; // exit 3: the closed refusal envelope, returned with isError
  };

  // PI-N1 §3 (R2): the request is exactly Task 2's closed envelope; args stay the registry's own input object.
  const callOperation = async (name: string, args: unknown): Promise<any> => {
    refreshFactsBeforeSpawn(); // the child must never read facts that predate its own start
    const request = JSON.stringify({ api_version: API_VERSION, operation: name, args: args === undefined ? {} : args }) + "\n";
    return operationResponse(await spawnAnjir(["operation", "--request", "-"], request));
  };

  // PI-N1 Task 10 (§3, R4): one `anjir serve --schema` per extension start, called only on the guarded TUI
  // path below. Nothing is registered until the whole document, every selected operation and every selected
  // input/output schema passes the shape check, the TypeBox `IsSchema`/`Compile` calls and the raw-schema
  // wrapper; a throw there registers nothing and becomes the one visible notice. Registration is one guarded
  // phase that records each definition before its `registerTool` call and, on any throw, re-registers every
  // attempted tool with `exposure: "hidden"` (Pi's withdrawal) before showing that one notice. Whether an
  // invalid schema is actually rejected at runtime is an open conformance item for the deferred live rows,
  // not a claim made here. The served schemas are passed through Pi's bundled TypeBox raw-schema wrapper
  // unchanged: this file never builds one.
  const loadOperationTools = async (): Promise<void> => {
    const unavailable = (reason: string): void => {
      const msg = `anjir tools unavailable: ${reason}`;
      const ui = extCtx && extCtx.ui;
      if (ui && typeof ui.notify === "function") {
        try { ui.notify(msg, "error"); return; } catch { /* fall through to console */ }
      }
      console.error(msg);
    };
    refreshFactsBeforeSpawn();
    let res: { code: number, stdout: string, stderr: string };
    try {
      res = await spawnAnjir(["serve", "--schema"]);
    } catch (e: any) {
      unavailable(`cannot run anjir serve --schema: ${(e && e.message) || e}`);
      return;
    }
    if (res.code !== 0) {
      const first = String(res.stderr || "").split("\n")[0].trim();
      unavailable(`${res.code} ${first}`.trim());
      return;
    }
    // R1 (review): a schema value must be a plain JSON object -- never an array and never another
    // non-plain object. This is a generic shape check, not per-operation schema validation.
    const isPlainObject = (value: any): boolean => {
      if (!value || typeof value !== "object" || Array.isArray(value)) return false;
      const proto = Object.getPrototypeOf(value);
      return proto === Object.prototype || proto === null;
    };
    let document: any;
    try { document = JSON.parse(res.stdout); } catch { unavailable("the schema document is not JSON"); return; }
    if (!isPlainObject(document) || document.api_version !== API_VERSION
        || !isPlainObject(document.operations)) {
      unavailable(`the schema document has no version ${API_VERSION} operations`);
      return;
    }
    const selected: { name: string, kind: string, op: any }[] = [];
    for (const name of ALLOWED_READS) selected.push({ name, kind: "read", op: document.operations[name] });
    for (const name of ALLOWED_WRITES) selected.push({ name, kind: "write", op: document.operations[name] });
    for (const { name, kind, op } of selected) {
      if (!isPlainObject(op) || op.kind !== kind || !isPlainObject(op.input) || !isPlainObject(op.output)) {
        unavailable(`the schema document has no ${kind} operation ${name}`); // no partial registration
        return;
      }
    }
    let Unsafe: any, IsSchema: any, Compile: any;
    try {
      ({ Unsafe, IsSchema } = await import("typebox")); // Pi 1.4.0 bundles TypeBox 1.3.27: its verified raw-schema wrapper
      ({ Compile } = await import("typebox/compile")); // Pi supplies the compiler as a separate virtual module
    } catch (e: any) {
      unavailable(`typebox is unavailable: ${(e && e.message) || e}`);
      return;
    }
    // R1 (review): prepare every wrapped definition first -- shape, the TypeBox `IsSchema`/`Compile` calls,
    // wrapper -- inside one failure handler. Any throw here registers nothing and becomes the one visible
    // notice; the guarded registration phase below runs only after every selected definition is prepared.
    // That an invalid schema is rejected at runtime is not claimed here: it is an open conformance item for
    // the deferred live rows.
    const definitions: any[] = [];
    try {
      for (const { name, kind, op } of selected) {
        if (!IsSchema(op.input) || !IsSchema(op.output)) throw new Error(`unsupported schema for ${name}`);
        Compile(op.input);
        Compile(op.output);
        definitions.push({
          name: `anjir_${name}`,
          label: `anjir ${name}`,
          description: op.doc || `anjir ${name} operation`,
          parameters: Unsafe<any>(op.input),
          outputSchema: Unsafe<any>(op.output),
          exposure: "deferred",
          namespace: { name: "anjir", description: "anjir core operations through the one-request JSON CLI" },
          annotations: kind === "read" ? { readOnlyHint: true } : { readOnlyHint: false, destructiveHint: true },
          async execute(toolCallId: string, params: any) {
            const outcome = await callOperation(name, params);
            if (outcome && outcome.ok === false) { // exit 3: Python's own refusal, carried as a typed failure
              return { content: [{ type: "text", text: `${outcome.error.code}: ${outcome.error.message}` }],
                structuredContent: outcome, isError: true, details: undefined };
            }
            return { content: [{ type: "text", text: JSON.stringify(outcome) }],
              structuredContent: outcome, isError: false, details: undefined };
          },
        });
      }
    } catch (e: any) {
      unavailable(`the schema document has an unsupported schema: ${(e && e.message) || e}`);
      return;
    }
    // R1 (review round 2): one guarded registration phase. A definition is recorded as attempted BEFORE its
    // `registerTool` call, because a throwing call may already have changed state; on any throw every
    // attempted tool is withdrawn by re-registering it with `exposure: "hidden"` (Pi has no unregister), each
    // in its own `try` so one failure never stops the others, and the single notice names the failed tool and
    // is shown once.
    const attempted: any[] = [];
    try {
      for (const definition of definitions) {
        attempted.push(definition);
        pi.registerTool(definition);
      }
    } catch (e: any) {
      for (const definition of attempted) {
        try { pi.registerTool({ ...definition, exposure: "hidden" }); } catch { /* keep going */ }
      }
      const failed = attempted.length ? attempted[attempted.length - 1].name : "anjir tools";
      unavailable(`cannot register ${failed}: ${(e && e.message) || e}`);
      return;
    }
  };

  // PI-N1 §5 (R7): `/anjir-refresh {"title":"...","body":"..."}` or `/anjir-refresh {"file":"..."}`. The
  // handler parses its own argument string only, rejects local syntax visibly, and runs exactly one
  // `anjir pi-refresh`; Python owns every decision and prints its own output, refusal or recovery path.
  // No other command is called, no branch is chosen here and no session is replaced.
  const refreshArgv = (args: string): string[] | null => {
    let spec: any;
    try { spec = JSON.parse(String(args || "").trim()); } catch { return null; }
    if (!spec || typeof spec !== "object" || Array.isArray(spec)) return null;
    const keys = Object.keys(spec).sort().join(",");
    const argv = ["pi-refresh"];
    if (keys === "body,title" && typeof spec.title === "string" && typeof spec.body === "string") {
      return argv.concat(["--title", spec.title, "--body", spec.body]);
    }
    if (keys === "file" && typeof spec.file === "string") return argv.concat(["--file", spec.file]);
    return null;
  };

  const notify = (msg: string, level: "info" | "error"): void => {
    const ui = extCtx && extCtx.ui;
    if (ui && typeof ui.notify === "function") {
      try { ui.notify(msg, level); return; } catch { /* fall through to console */ }
    }
    if (level === "error") console.error(msg); else console.log(msg);
  };

  const refreshCommand = async (args: string): Promise<void> => {
    const argv = refreshArgv(args);
    if (argv === null) {
      notify('usage: /anjir-refresh {"title":"...","body":"..."} or /anjir-refresh {"file":"..."}', "error");
      return;
    }
    refreshFactsBeforeSpawn();
    let res: { code: number, stdout: string, stderr: string };
    try {
      res = await spawnAnjir(argv);
    } catch (e: any) {
      notify(`anjir pi-refresh could not start: ${(e && e.message) || e}`, "error");
      return;
    }
    const output = [String(res.stdout || "").trim(), String(res.stderr || "").trim()].filter((s) => s).join("\n");
    if (res.code === 0) { notify(output || "anjir pi-refresh: started the refresh relay", "info"); return; }
    notify(output || `anjir pi-refresh refused (exit ${res.code})`, "error");
  };

  // A handler-supplied context is fresher than the one stored at session_start (the shipped named
  // assumption); adopt it whenever Pi supplies one, so model/isIdle/usage reads are current.
  const adopt = (handlerCtx: any): void => {
    if (handlerCtx) extCtx = handlerCtx;
  };

  const isIdle = (): boolean => Boolean(extCtx && typeof extCtx.isIdle === "function" && extCtx.isIdle());

  // §3.1.3 matching rule: join the content's text blocks in order; string content is used as it is.
  const joinedText = (content: any): string => {
    if (typeof content === "string") return content;
    if (Array.isArray(content)) {
      return content.filter((b: any) => b && b.type === "text").map((b: any) => b.text ?? "").join("");
    }
    return "";
  };

  const ack = (sock: any, id: string): void => {
    try { sock.write(JSON.stringify({ ok: true, id }) + "\n"); } catch { /* the sender went away */ }
  };

  // FP7: surface a failed registration without changing facts/socket behaviour.
  const notifyRegisterFailed = (detail: string): void => {
    const msg = `anjir register failed: ${detail}`;
    const ui = extCtx && extCtx.ui;
    if (ui && typeof ui.notify === "function") {
      try { ui.notify(msg, "error"); return; } catch { /* fall through to console */ }
    }
    console.error(msg);
  };

  const remove = (list: Delivery[], d: Delivery): void => {
    const i = list.indexOf(d);
    if (i >= 0) list.splice(i, 1);
  };

  // M1: no exception may leave the socket `data` listener; on a throw remove the delivery and,
  // when its accepted/injected record was written, append a best-effort `unmatched` for it.
  const handleLine = (sock: any, line: string): void => {
    let msg: any;
    try { msg = JSON.parse(line); } catch { return; }
    if (!msg || typeof msg.id !== "string" || typeof msg.header !== "string" || typeof msg.text !== "string") return;
    const d: Delivery = { id: msg.id, header: msg.header, text: msg.text, eventsPath: eventsPath as string };
    if (seenIds.has(d.id)) { ack(sock, d.id); return; } // duplicate id: ack again, nothing else
    let wrote: string | null = null;
    try {
      // m1: idle only when isIdle() and the last published idle is not false (the run-startup gap).
      if (isIdle() && lastIdle !== false) {
        record("injected", d); wrote = "injected"; // idle: injected at once, no accepted
        injected.push(d);
        pi.sendUserMessage(d.text);
      } else {
        record("accepted", d); wrote = "accepted";
        pending.push(d);
        pi.sendUserMessage(d.text, { deliverAs: "followUp" }); // never steer, never drop
      }
      seenIds.add(d.id); // only after the record and the send both succeeded
    } catch {
      remove(pending, d);
      remove(injected, d);
      if (wrote) { try { record("unmatched", d); } catch { /* best effort */ } }
      return; // send no ack
    }
    ack(sock, d.id); // only after accepted/injected is appended
  };

  // A stale socket file (no live listener) gives ECONNREFUSED; unlink then makes listen succeed.
  const probeConnect = (path: string): Promise<boolean> => new Promise((resolve) => {
    const s = connect(path);
    const done = (live: boolean) => { try { s.destroy(); } catch { /* already gone */ } resolve(live); };
    s.once("connect", () => done(true));
    s.once("error", () => done(false));
  });

  pi.on("session_start", async (event: any, handlerCtx: any) => {
    extCtx = handlerCtx || ctx;
    if (!extCtx || extCtx.mode !== "tui") return; // print/json/rpc: register nothing, open nothing
    // §3.3 step 1: identity markers only; CODEX_SANDBOX is a process fact and is kept.
    for (const name of ["CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_MESSAGING_SOCKET", "CODEX_THREAD_ID"]) {
      delete process.env[name];
    }
    sessionId = extCtx.sessionManager.getSessionId();
    dir = join(root(), "pi", sessionId);
    mkdirSync(dir, { recursive: true });
    socketPath = join(dir, "anjir.sock");
    eventsPath = join(dir, "events.jsonl");
    if (existsSync(socketPath) && !(await probeConnect(socketPath))) {
      try { unlinkSync(socketPath); } catch { /* a racing unlink is harmless */ }
    }
    const srv = createServer((sock: any) => {
      let buf = "";
      sock.setEncoding("utf8"); // M4: decode per connection (StringDecoder), never per chunk
      sock.on("data", (chunk: any) => {
        buf += chunk; // already a decoded string
        let nl = buf.indexOf("\n");
        while (nl >= 0) {
          const line = buf.slice(0, nl);
          buf = buf.slice(nl + 1);
          if (line.length) handleLine(sock, line);
          nl = buf.indexOf("\n");
        }
      });
      sock.on("error", () => {}); // a probe connect that closes without a complete line is ignored
    });
    server = srv;
    await new Promise<void>((resolve, reject) => {
      srv.once("error", reject);
      srv.listen(socketPath as string, () => resolve());
    });
    appendFileSync(eventsPath, ""); // created at session_start; per record appended, never truncated
    publishFacts(isIdle());
    process.env.PI_SESSION_ID = sessionId; // children (pi.exec and the bash tool) inherit it
    try {
      const res = await pi.exec("anjir", ["register", "--harness", "pi"], { cwd: process.cwd() }); // the only command
      if (res && typeof res.code === "number" && res.code !== 0) {
        const first = String((res && res.stderr) || "").split("\n")[0];
        notifyRegisterFailed(`${res.code} ${first}`.trim());
      }
    } catch (e: any) {
      notifyRegisterFailed(`error ${(e && e.message) || e}`); // FP7: a thrown exec is reported too
    }
    // PI-N1 Task 10 (§3): the only tool/command registration path, on this guarded TUI path only. Nothing
    // above this line fetched the schema or registered a tool, so print/json/rpc stay exactly as shipped.
    pi.registerCommand("anjir-refresh", {
      description: 'Refresh this Pi session: /anjir-refresh {"title":"...","body":"..."} or {"file":"..."}',
      handler: refreshCommand,
    });
    await loadOperationTools();
  });

  pi.on("message_start", (event: any) => {
    if (!event || !event.message || event.message.role !== "user") return;
    const text = joinedText(event.message.content);
    const i = pending.findIndex((d) => d.text === text); // first pending delivery, byte for byte
    if (i < 0) return; // a human prompt, not a delivery
    const d = pending.splice(i, 1)[0];
    record("injected", d);
    injected.push(d);
  });

  pi.on("turn_start", (event: any, handlerCtx: any) => {
    adopt(handlerCtx);
    publishFacts(false);
  }); // idle:false, never on agent_end

  pi.on("agent_settled", (event: any, handlerCtx: any) => {
    adopt(handlerCtx);
    for (const d of injected.splice(0)) record("turn_done", d); // no automatic work remains
    for (const d of pending.splice(0)) record("unmatched", d); // still pending: close it out once
    publishFacts(true); // idle:true
  });

  pi.on("model_select", (event: any, handlerCtx: any) => {
    adopt(handlerCtx);
    // the event carries the newly selected model; publish it with the last known idle state
    publishFacts(lastIdle === null ? isIdle() : lastIdle, event && event.model);
  });

  pi.on("session_shutdown", (event: any, handlerCtx: any) => {
    adopt(handlerCtx);
    if (server) { try { server.close(); } catch { /* already closed */ } server = null; }
    if (socketPath && existsSync(socketPath)) { try { unlinkSync(socketPath); } catch { /* already gone */ } }
    // M2: close out every pending delivery in its own log, then clear both lists. An
    // injected-not-done delivery stays `busy` (FP4), so it is only cleared, never recorded.
    for (const d of pending.splice(0)) { try { record("unmatched", d); } catch { /* best effort */ } }
    injected.splice(0);
  });
}
