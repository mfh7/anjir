# PI1 QA (Terra) round 2

AC15 — **fail** — `devrun-facts/qa-ac15-mac/anjir-status-log.txt:13-16` records only final `seen` states; the PM summary itself says the required `busy` observation “was not caught.” AC15 requires QA to observe both `queued` and `busy` via `anjir log`. The event ordering is otherwise supported by `events.jsonl:4-12`, but no raw socket-probe/ack record supports the duplicate-id acknowledgement claim.

AC16 — **fail** — the two-way exchange and crash failure are supported by `devrun-facts/qa-ac16-vps/anjir-status-log.txt:2,10,16-25` and old-session `events.jsonl:1-4`; however, the supplied raw records do not establish the required `/new` and resume lifecycle checks: old-socket removal, the before/after PID/session state, and append preservation after each restart. Each `facts.json:1` is only a final snapshot, and the pane capture contains no restart commands or results.

AC24 — **fail** — `devrun-facts/qa-ac16-vps/2026-10-16T06-41-38-197Z_01a14371-dd94-71c1-b831-a906edcf1a4b.jsonl:1-2` identifies only a Pi session/model; it does not show `pi -p`, extension loading, mode `print`, status before/after, absence of a facts/socket directory, or the required `anjir seat-run` record. The claimed two successful headless probes are unsupported by the supplied raw artifacts.

PM observation (Mac 1, socket-path length) — **nonblocking documentation/spec-gap candidate, not a demonstrated defect**. No supplied raw record contains the claimed long endpoint, Python `AF_UNIX path too long` exception, or `alive=?` result. The specification does not require a path-length warning; the PM should provide a reproducer before adding an install-note requirement.

PM observation (Mac 2, Claude/Codex-only envelope instruction) — **expected behavior under the approved spec**. Spec §3.4 deliberately leaves the envelope unchanged and expressly adds no Pi-specific clause. The Pi transcript confirms that direct `anjir send` worked (`devrun-facts/qa-ac15-mac/pi-session.jsonl:6-8`); the model choosing the Codex-style text form for other acknowledgements is not a PI1 acceptance failure.

PM observation (VPS 1, error turn marked `seen`) — **expected behavior**. The erroring first turn is present in the Pi transcript (`...01a1436d...jsonl:6`), while its event log records `injected` then `turn_done` (`01a1436d-2e98-7272-ac3f-9ce50b0498ec.events.jsonl:1-2`). The spec defines `seen` by end of the turn containing the message, not successful completion or an answer.

PM observation (VPS 2, dead row retains registration-time `gpt-5.4-mini`) — **contradicted by the raw final status and not a demonstrated spec defect**. `devrun-facts/qa-ac16-vps/anjir-status-log.txt:2` shows the dead old row with `openai/gpt-6-luna (extension)`, not `gpt-5.4-mini`.

PM observation (VPS 3, stray `/tmp/pi1qa-before`) — **unsupported by the supplied raw artifacts; process/containment incident if independently confirmed, not a PI1 product defect**. It requires PM/user handling rather than a PI1 code change.

Findings:

- **blocking** — `devrun-facts/qa-ac15-mac/anjir-status-log.txt:13-16`; evidence: required mid-turn `busy` state was not captured, and the summary confirms it was missed. Fix: rerun the Mac mid-turn case, capture `anjir log --conv` while it is `queued` and again while it is `busy`, then capture the duplicate-id socket request and acknowledgement.
- **blocking** — `devrun-facts/qa-ac16-vps/01a1436d-2e98-7272-ac3f-9ce50b0498ec.facts.json:1`, `01a14371-4757-7160-857d-4bf588139235.facts.json:1`; evidence: final facts snapshots cannot prove the required `/new`/resume old-socket removal or pre/post restart identity and PID conditions. Fix: rerun VPS lifecycle checks with timestamped before/after `facts.json`, socket existence checks, PID/status output, and retained event-log captures.
- **blocking** — `devrun-facts/qa-ac16-vps/2026-10-16T06-41-38-197Z_01a14371-dd94-71c1-b831-a906edcf1a4b.jsonl:1-2`; evidence: no raw proof of print mode, no-registration, no facts/socket directory, or `anjir seat-run` recording. Fix: capture each exact `pi -p -e ...` command, exit status, `anjir status` before/after, directory listing before/after, and its seat-run record.
- **minor** — `docs/evidence/pi1/qa-ac16-vps-pm.md` observation 2 versus `devrun-facts/qa-ac16-vps/anjir-status-log.txt:2`; evidence: the summary observation conflicts with the captured status model. Fix: correct the PM evidence summary or provide a timestamped earlier status capture for the claimed behavior.
- **minor** — `docs/evidence/pi1/qa-ac15-mac-pm.md` observation 1; evidence: no corresponding raw path-limit failure record was supplied. Fix: either attach a reproducer/capture and submit the install-note gap to the PM, or remove the unsupported claim.

blocking: AC15, AC16, and AC24 lack required hands-on evidence; AC15 additionally missed the mandated busy-state observation.
