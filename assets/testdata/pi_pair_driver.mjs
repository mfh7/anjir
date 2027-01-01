import { DeliveryReceiver } from "../pi/anjir2-delivery.ts";

const raw = process.argv[2];
if (!raw) {
  process.stderr.write("usage: pi_pair_driver.mjs <fixture-json>\n");
  process.exit(1);
}
const fixture = JSON.parse(raw);

const processPid = fixture.process.pid || process.pid;
const proc = {
  pid: processPid,
  name: fixture.process.name,
  argv0: fixture.process.argv0,
  cmdline: fixture.process.cmdline ?? "",
};

const handlers = new Map();
const pi = {
  on(event, handler) {
    const list = handlers.get(event) ?? [];
    list.push(handler);
    handlers.set(event, list);
    return () => {};
  },
  sendMessage(message) {
    process.stdout.write(JSON.stringify(message.content) + "\n");
    setImmediate(() => {
      for (const handler of handlers.get("message_start") ?? []) {
        handler({
          type: "message_start",
          message: { role: "custom", ...message },
        });
      }
    });
  },
};

const metadataCommand = async (args) => {
  if (args[0] === "pane" && args[1] === "get") {
    return JSON.stringify({
      result: {
        pane: {
          pane_id: fixture.pane,
          terminal_id: fixture.terminalId,
          agent: "pi",
          agent_session: {
            agent: "pi",
            kind: "path",
            source: "herdr:pi",
            value: fixture.sessionFile,
          },
        },
      },
    });
  }
  if (args[0] === "pane" && args[1] === "process-info") {
    return JSON.stringify({
      result: {
        process_info: {
          pane_id: fixture.pane,
          shell_pid: 1,
          foreground_processes: [proc],
        },
      },
    });
  }
  throw new Error("unexpected metadata command: " + args.join(" "));
};

const receiver = new DeliveryReceiver(pi, { metadataCommand });
await receiver.start({
  mode: "tui",
  sessionManager: { getSessionFile: () => fixture.sessionFile },
});

if (!receiver.path) {
  process.stderr.write("receiver did not start: path is empty\n");
  process.exit(1);
}

process.stdout.write(`ready ${process.pid} ${receiver.path}\n`);

await new Promise((resolve) => {
  process.stdin.once("end", resolve);
  process.stdin.resume();
});
await receiver.stop();
process.exit(0);
