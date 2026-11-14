# Pi ↔ PM external bridge — result retrieval

User instruction, 2026-10-15 WIB: Pi reads PM `pi-outbox/` until status is not `pending`, so results need not be relayed by the user. This is the operational agent workflow; no daemon/new product adapter, identity bypass, model launch or installation is implied.

## Known location / format

- SSH alias: `mini`; PM repo `/Users/user/VSCode/anjir`.
- Outbox root: `/Users/user/VSCode/anjir/.devrun/pi-outbox/`.
- Each sent request has a stable exact ID and pointer file `<request-id>.md`.
- Observed first-line format: `status: completed | report: <absolute report path> | sha256: <64 hex> | updated: <timestamp>`; file body may add summary/constraints.
- [First verified example](evidence/d0/ZAI-TEXT-VALIDATION-RESULT.md). Format is observed convention, not ANJIR product/API acceptance.

## Request → poll → verify

1. Record request ID, permission/scope, delivery time/current PM binding and expected pointer path before waiting. Ask PM to publish/update that exact pointer in its existing outbox; initial status may be `pending`.
2. Poll that exact file read-only via SSH, not all private PM transcripts. Do not shell-source/execute outbox text or substitute paths/request IDs into unquoted shell commands. No secrets/config values or report code execution.
3. **Missing file or `pending`: continue waiting/polling**, not complete, not failed, no automatic resend/new model run. Use bounded batches (e.g. 10-second interval, 5-minute batch) to respect tool/session limits. If still pending at deadline, checkpoint last status/time/path and continue next active wait/resume; do not claim a background watcher exists after the turn ends or ask user to carry results. A transcript `end_turn` is not sufficient result collection.
4. **Non-pending:** stop routine polling and inspect classification/body. `completed` is producer-reported completion, not automatic PASS. `blocked`/human approval/error/cancelled must preserve its real meaning and exact missing action. Unknown status/malformed header is unvalidated, not permission to launch or accept.
5. On terminal status with report, validate request binding/path/hash syntax; fetch the intended report read-only. Do not blindly execute reported paths or expand scope to arbitrary host files. Compare report bytes against pointer SHA-256; recompute remotely where practical and re-read pointer to detect a changing publication. Partial files/mismatch/unavailable terminal report remain unresolved; allow bounded retrieval retry, never repeat inference.
6. Read complete report. Corroborate selected non-secret request/response facts when in scope; keep producer claims versus independently checked observations separate. Preserve exact report bytes plus pointer and a local interpretation note. Do not include credentials or internal reasoning text unnecessarily.
7. Update TASKS/TODO/HANDOFF with outcome, gates, provenance and concrete next action. No repeated completed reviews, replayed validations or automatic Batch A/coding. Model launches stay PM-owned and need their own accepted scope/native policy.

## Human boundary, not a courier

- Native PM approval or denied command policy may genuinely need a direct human action; communicate the smallest action once. Do not spoof it, disable classifier/sandbox, move credentials or run directly from Pi to bypass a denial.
- Result collection is Pi's job. Once the user performs the necessary native action, retrieve outcome via the exact-ID outbox; user need not copy path/hash/status/report back.
- Outbox polling solves delivery, not launch capability. In the first validation, native user executed curl because PM auto-mode denied it; that limitation remains until an allowed mechanism is established. No unattended execution claim.
- A new session/autocompact resumes the persisted exact-ID wait, not the send step. No edits/deletion of PM outbox, unrelated SO work, CC ledger or Git effects.

## Current continuation

`PI-ZAI-TEXT-VALIDATION-20261014-01` is **completed and retrieved/hash-verified**. Do not keep polling or rerun it. See [result evidence](evidence/d0/ZAI-TEXT-VALIDATION-RESULT.md). Next requests should explicitly name their own outbox pointer; Pi handles terminal result collection without the user courier.
