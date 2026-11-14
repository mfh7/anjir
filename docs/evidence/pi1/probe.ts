import { appendFileSync, existsSync, unlinkSync } from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
import type { ExtensionAPI } from "@earendil-works/pi-coding-agent";

const root = "/home/dev/tmp/pi1-spike";
const log = `${root}/probe.log`;
const trigger = `${root}/TRIGGER`;

export default function (pi: ExtensionAPI) {
  pi.on("session_start", async (_event, ctx) => {
    const model = ctx.model;
    appendFileSync(log, JSON.stringify({
      event: "session_start",
      sessionId: ctx.sessionManager.getSessionId(),
      sessionFile: ctx.sessionManager.getSessionFile() ?? null,
      pid: process.pid,
      provider: model?.provider ?? null,
      model: model?.id ?? null,
    }) + "\n");
    for (let attempt = 0; attempt < 240; attempt++) {
      if (existsSync(trigger)) {
        unlinkSync(trigger);
        appendFileSync(log, JSON.stringify({event: "trigger_seen", at: new Date().toISOString()}) + "\n");
        pi.sendUserMessage("Reply exactly OK.");
        return;
      }
      await delay(100);
    }
    appendFileSync(log, JSON.stringify({event: "probe_timeout"}) + "\n");
  });
  pi.on("message_end", (event) => {
    if (event.message.role === "assistant") {
      const text = event.message.content.filter((part) => part.type === "text").map((part) => part.text).join("");
      appendFileSync(log, JSON.stringify({event: "assistant_message_end", text}) + "\n");
    }
  });
  pi.on("agent_end", () => {
    appendFileSync(log, JSON.stringify({event: "agent_end"}) + "\n");
  });
}
