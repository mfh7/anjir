**Verdict: blocking.** Revision 1 of the PI1 spec follows the note's intent and traceability is fine, but five gaps would lead the developer to build the wrong thing. All five are in the Pi-specific parts.

## Findings

**1. blocking — §3.3 (injector, `turn_done`), §3.1.3, R6, AC17, O2: nothing says when a queued delivery gets its `injected` record.**
- **Problem:** for a delivery that arrives while Pi is busy, the extension writes `accepted` and calls `sendUserMessage(..., {deliverAs:"followUp"})`. The spec only says `injected` "lands only when its turn starts". It names no Pi event that tells the extension this message has now entered a turn, and the evidence names none either. The spike only shows `turn_start`, `turn_end`, `agent_end` and `agent_settled` (`spike-report.md` finding 7). A developer will either write `injected` at the moment of the call, so `queued` never shows, or guess.
- **Self-contradiction:** the spec picks `agent_end` because "a retry inside one logical turn would keep `busy`". Finding 7 says the opposite: "`agent_end` can be followed by retry, compaction recovery, steering or follow-up". Under the spec's rule, `seen` can fire before the retry ends. That breaks invariant 1.
- **Weak test:** AC17 is a Python test that writes its own fixtures. It never runs the extension, so it cannot catch either mistake.
- **After the fix:** the spec names the Pi event and the matching rule that produces `injected` for a follow-up. If the evidence can't support that, it goes to the PM as an unknown that needs a spike. The `agent_end`/`agent_settled` choice must match finding 7. The extension's record behaviour needs a criterion that can actually fail, for example `events.jsonl` captured in AC15/AC16 for one delivery while idle and one while busy.

**2. blocking — invariant 5, §3.2 `is_alive`, R3, AC3: returning `None` does not show `?`.**
- **Problem:** `views.py:78-79` and `:291-292` (also so-ref `views.py:307-308`) do `alive = "alive" if is_alive else "dead"`. So `None` shows as **dead**. Only an exception gives `?` (`:81`, `:294`), and that is the `views.py:81` the note itself cites.
- **More consumers:** `_alive_cached` (`adapters.py:289`) does `bool(...)`, which turns `None` into `False`, and handover (`handover.py:284`, `:293`) then treats the session as dead. `Claude.is_alive` never returns `None` at all (`adapters.py:133-134`). The spec cites code that does the reverse of what it claims.
- **After the fix:** the spec says how "unknown" is reported for every consumer (`views`, `_alive_cached`/handover, `notices.py:89`, `_session_dead`, `send.py:128`). Either the adapter raises when it can't tell, or the view and helper changes are listed. AC3 or AC14 must check that `status` shows `?` when the facts can't be read.

**3. blocking — §3.4 Registration vs Caller identity, AC12, O3: `register` and identity check harnesses in opposite orders.**
- **Problem:** the CLI `register` checks Pi *before* Claude. Identity (`from_env`, `_caller_row`, `_caller_name`, `whoami`) checks Pi *last*.
- **Pi inside Claude:** the note's own check 3 (`docs/intent/pi1.md:145`) records that Pi seat runs are launched with `pi -p` from the CC pm. If the extension is loaded there (O1 allows auto-load from settings), each such run registers a `pi-…` row. But its `anjir send` then resolves to the CC pm.
- **Claude inside Pi:** the user's goal is a pm on Pi, which launches seats from its bash. A Claude child's SessionStart hook inherits `PI_SESSION_ID`. The register arm takes the Pi path first, so it re-binds the Pi session with Claude's cwd, and the Claude session never registers.
- "Day-0 sessions are top-level" is an assumption, and the note's own evidence contradicts it.
- **After the fix:** one order for registration and identity. A Claude hook payload or `CLAUDE_CODE_SESSION_ID` is never overridden by an inherited `PI_SESSION_ID` when registering. The spec states what the extension does in `pi -p` / `--no-session` runs (register or skip). If which harness should win is a product choice, it goes to the PM to ask the user.

**4. blocking — §3.2 `deliver` vs §3.3 socket server; note Data flow 2: the format sent over the socket contradicts itself.**
- **Mismatch:** §3.3 says "one JSON line per delivery". §3.2 sends raw `text + "\n"`, and that text has several lines: the envelope head and instructions are joined by `\n` (`envelope.py:29`), and `send.py:136` adds `"\n\n" + text`. An extension that reads line by line would split one message into several.
- **Header extraction:** the spec doesn't say how the extension gets the `header` it records.
- **No acknowledgement:** note Data flow 2 says "the extension acknowledges". The spec has no ack, so `sent` only means the bytes were written.
- **After the fix:** one framing, either JSON with the text escaped (as `Claude.deliver`, `adapters.py:138`, does) or a defined end-of-message. The spec says how the header is taken from the text, and either specifies an ack or records the deviation from the note with its reason.

**5. blocking — §3.3 steps 1–2 (`session_start` for `reload`/`resume`/`new`/`fork`), AC16: what happens to the socket and files on restart is undefined.**
- **Stale socket:** O4 itself says the socket file is left behind after a kill. A restarted session with the same id then calls `listen` on that path, which fails with `EADDRINUSE` unless the file is removed first. AC16's re-register on restart depends on exactly this path.
- **Event log:** "create `events.jsonl`" doesn't say append or truncate.
- **Same-process `new`/`fork`:** `new` and `fork` inside one process leave the old session's socket and facts open while `PI_SESSION_ID` moves to the new id. The spec doesn't say which `events.jsonl` an old-socket delivery is logged to.
- **After the fix:** the spec covers unlinking a stale socket, opening the log in append mode, and closing or retiring the previous session's endpoint and facts on `new`/`fork`.

**6. minor — AC21, R14: wrong test baseline.** 723 is the master count (`baseline-suite.txt:252`). PI1 code starts from the `so` result. so-ref has 4 extra test files (`test_config`, `test_migration_so`, `test_occupancy`, `test_snapshot_so`) and 766 vs 727 `def test_` lines. N is never stated (AC1–AC14 plus AC17 = 15). After the fix: the baseline is the SO-result count, and N = 15 is written out.

**7. minor — AC3 vs §3.2/R3:** "missing socket file with live pid → `False`" (AC3) against "socket no longer exists … → `None`" (§3.2). R3 says "refused", but a missing file is `FileNotFoundError`. After the fix: one rule, the same in all three places.

**8. minor — AC15: the observation isn't specified.** It doesn't say which command shows `queued`/`busy`/`seen`, or how QA makes the send land mid-turn reliably. After the fix: name the command (`log`/`status --conv`) and the method, and record `events.jsonl` with the transcript.

**9. minor — §3.4 identity, unstated edits.**
- `identity.py:15-17` (unregistered arm) names only codex/claude, so it is not "the same code path". It needs an explicit Pi arm.
- `whoami` reads the environment itself (so-ref `cli/main.py:282-286`), not through `_caller_row`.
- "eleven-variable isolation lists" is wrong: there are 4 markers plus TMUX/TMUX_PANE, 7 after Pi is added.

**10. minor — §3.1.5/§3.3 step 3: an assumption is not stated as one.** The reply path runs through Pi's **bash tool**. Spike finding 5 covers only `pi.exec` inheriting the environment. Whether bash-tool children see a `process.env` value set at runtime is unverified. After the fix: state it as an assumption, with AC15 as its check.

**11. minor — §3.1.2/§3.2: the facts location is described inconsistently.** It is "recorded at registration / in the adapter" in one place and "keyed by native id alone" in the other. `events_log` in the facts file is never read. There is no root override like `CLAUDE_HOME`/`CODEX_HOME` (`tests/support.py:282-284`), so AC1 can't run without touching the real `~/.anjir`. After the fix: one derivation rule and a root override that both the adapter and the extension honour.

**12. minor — §3.3/§3.5 citation and republish rule.**
- `CHANGELOG.md:16-17` is cited for "followUp waits for the run's end". Those lines say no such thing (`pi-1.2.0-checked-lines.md`); the source is spike finding 3.
- The extension republishes `idle` on `agent_end`/`turn_start`, but Pi can still be busy at `agent_end` (finding 7). Facts could then stay `idle:false` with no stale guard, unlike Claude and Codex (`adapters.py:121`, `:224`).

## Facts verified
- The note's sha256 matches `fa776050…aa39` and decision row 267.
- The note's user words, decided choices 1–5, and decision rows 261–267.
- Spike findings 1–7, `probe.ts`/`probe.log`, and the checked Pi lines.
- master: `adapters.py` (44-91, 133-145, 256-295), `send.py:22-39, 116-145`, `views.py:19-22, 72-116, 288-294`, `envelope.py:10-29, 55-57`, `db.py:60`.
- so-ref: `sessions.py:316-516`, `identity.py`, `cli/main.py:279-297, 684-702`, `protocol.py:23-24`.
- `notices.py:85-93`, `handover.py` and `_alive_cached` usages.
- B2a `:80-87`.
- Baseline `Ran 723 … OK`.
- Test-file diff between master and so-ref.
- The author is kenari/glm-5-3 and this seat runs on Opus 5.5, so the seat rule holds.

## Not verified
- Pi runtime behaviour that isn't in the evidence: which event marks a follow-up entering a turn, how `followUp` behaves during run startup, whether `session_shutdown` fires on `new`/`fork`, and bash-tool environment inheritance.
- The exact so-ref suite count (I didn't run it).
- `docs/extensions.md`/`docs/json.md` lines, which are quoted only through the spike report.
- That `scripts/verify_frozen_items.py` accepts the appends.

blocking: the follow-up `injected`/`turn_done` trigger is unspecified and contradicts spike finding 7; `None` liveness shows as `dead`, not `?`; register and identity use opposite harness orders; the socket message format contradicts itself; restart and socket reuse are undefined.
