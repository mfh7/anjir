// Incremental Server-Sent-Events frame parser (spec R10). Pure: no DOM, no Node API.
export type SseEvent = { id: number | null; event: string; data: string };

export class SseParser {
  private buf = "";
  private id: number | null = null;
  private event = "";
  private data: string[] = [];
  private hasData = false;

  push(chunk: string): SseEvent[] {
    this.buf += chunk;
    const out: SseEvent[] = [];
    let start = 0;
    for (;;) {
      const m = /\r\n|\n|\r/.exec(this.buf.slice(start));
      if (m === null) break;
      // a lone trailing CR may be the first half of CRLF: wait for more input
      if (m[0] === "\r" && start + m.index + 1 === this.buf.length) break;
      const line = this.buf.slice(start, start + m.index);
      start += m.index + m[0].length;
      const ev = this.line(line);
      if (ev !== null) out.push(ev);
    }
    this.buf = this.buf.slice(start);
    return out;
  }

  private line(line: string): SseEvent | null {
    if (line === "") {
      const had = this.hasData || this.event !== "" || this.id !== null;
      const ev: SseEvent = { id: this.id, event: this.event || "message", data: this.data.join("\n") };
      this.id = null;
      this.event = "";
      this.data = [];
      this.hasData = false;
      return had ? ev : null;
    }
    if (line.startsWith(":")) return null;
    const c = line.indexOf(":");
    const field = c < 0 ? line : line.slice(0, c);
    let value = c < 0 ? "" : line.slice(c + 1);
    if (value.startsWith(" ")) value = value.slice(1);
    if (field === "id") {
      this.id = /^\d+$/.test(value) ? Number(value) : null;
    } else if (field === "event") {
      this.event = value;
    } else if (field === "data") {
      this.data.push(value);
      this.hasData = true;
    }
    return null;
  }
}

// Review 2 finding 6: if the server's newest event id is below our cursor
// (restored ledger), the cursor must drop to it.
export function resetCursor(cursor: number, eventsMaxId: number): { cursor: number; reset: boolean } {
  return eventsMaxId < cursor ? { cursor: eventsMaxId, reset: true } : { cursor, reset: false };
}
