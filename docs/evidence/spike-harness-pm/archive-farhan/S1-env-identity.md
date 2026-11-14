# S1 Env Identity — Pi 1.1.0 [USER-RUN — see provenance note]

## Mechanism (source, not claim)
Pi docs `environment-variables.md` + `dist/core/tools/bash.js`
`resolveSpawnContext`: LLM-callable `bash`/`powershell` tools receive
`PI_SESSION_ID` / `PI_SESSION_FILE` / `PI_PROVIDER` / `PI_MODEL` /
`PI_REASONING_LEVEL`, resolved per command start. User-entered `!`/`!!`
commands do NOT get them. Disabled custom tools strip inherited values so
nested Pi gets no stale parent metadata. Process markers `AI_AGENT=pi` +
`PI_CODING_AGENT=true` inherited by all children (non-session-specific).

## Live proof (2026-10-10, deepseek-v4-1-flash, headless --print)
Model ran via bash tool:
`echo "SID=[$PI_SESSION_ID] SFILE=[$PI_SESSION_FILE] PROV=[$PI_PROVIDER] MOD=[$PI_MODEL]"`
Output verbatim:
```
SID=[01a12389-0fc4-715a-a7d6-09beb59aaeca] SFILE=[/tmp/spike-harness-pm/pi-sessions/2026-10-10T01-59-07-461Z_01a12389-0fc4-715a-a7d6-09beb59aaeca.jsonl] PROV=[kenari] MOD=[deepseek-v4-1-flash]
```
Checks: SID == UUID embedded in SFILE name ✓; SFILE exists and is the session
file of THIS run ✓; PROV/MOD match the `--model` flag ✓.
Outside session: `PI_SESSION_ID/FILE/MODEL` all unset (verified 23:2x) ✓.

## Voided run (recorded, not hidden)
First S1 attempt returned `ID= FILE= MODEL=/` — cause: local shell expanded
`$VARS` before SSH/Pi received them (prompt arrived already empty; transcript
shows model echoed the corrupted template and bash returned it verbatim).
Classification: harness-prompt error (ours), NOT Pi failure. No verdict drawn.
Fix: single-quoted escaping, rerun clean.

## C1 verdict input
`whoami` pattern FEASIBLE on Pi: shell tool self-reports session ID + file +
provider/model with values verified against the filesystem. C1 final verdict
assembled in Task 9 (needs OC side too — OC session_v2 id + OPENCODE_SESSION_ID
equivalent still to verify).
