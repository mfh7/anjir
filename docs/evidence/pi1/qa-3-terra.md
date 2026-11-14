# PI1 QA (Terra) round 3

AC15 — **pass** — `devrun-facts/qa-ac15-mac/rerun/capture.md:39-57` records `queued`, `busy`, then `seen` and the matching `accepted` → `injected` → `turn_done`; `:65-94` records duplicate-id acknowledgement with no additional event or Pi-session text.  
AC16 — **fail** — `devrun-facts/qa-ac16-vps/rerun3/capture.md:22-51` proves kill, dead status, and later same-id recovery with preserved two-record log, but contains no recorded `pi --session`/resume command; `:53-95` shows the `/new`-like outcome but no recorded `/new` or `/fork` command. The mandated hands-on `/new`/`--resume` lifecycle checks are therefore not evidenced.  
AC24 — **pass** — `devrun-facts/qa-ac16-vps/rerun3/capture.md:130-145` records the successful `anjir seat-run -- pi -p --mode json -e ...` probe; before/after Pi rows and facts directories remain 7/7, and the seat-run row is exit 0.

Round-2 finding — AC15 missing busy observation and duplicate acknowledgement: **resolved**.  
Round-2 finding — AC16 lifecycle snapshots did not prove `/new`/resume old-socket removal and preservation: **not resolved**.  
Round-2 finding — AC24 lacked print-mode/no-registration/no-facts/seat-run proof: **resolved**.  
Round-2 finding — VPS observation 2 contradicted captured model: **resolved** (withdrawn in `docs/evidence/pi1/qa-2-pm-answers.md:11`).  
Round-2 finding — Mac socket-path observation lacked a reproducer: **resolved** — `devrun-facts/qa-ac15-mac/rerun/capture.md:97-113` reproduces the 161-byte path and `PiUnknownLiveness`.

Findings:

- **blocking** — `devrun-facts/qa-ac16-vps/rerun3/capture.md:40-51,53-95`; evidence: the timestamped capture jumps from a dead session to an alive same-id session and then a new-id session, but stores neither the required resume command nor the required `/new`/`/fork` command. Thus it cannot establish that either required lifecycle operation caused the observed socket removal, facts publication, and append preservation. Fix: rerun both operations with each exact command and full output captured; immediately before/after each, capture old-socket existence, old/new facts (id and pid), event-log record count/content, and status.

blocking: AC16 lacks raw evidence of the required `/new`/`--resume` lifecycle checks.
