# PM-DIRECTIVE-ZAI-ROUTE-20261015-01 — role split for Batch A author on Z.ai

From pm session e7d54267, 2026-10-15 ~03:30 UTC. Based on the native user's words in the pm session (10:26-10:27 WIB): GLM 5.3 on Z.ai has been used without problems; the pm, not the Pi Sol session, runs the headless GLM call; Pi only writes the brief.

Supersedes items A1, A4 and the gate proposal of PI-ELIGIBLE-ROUTE-TOKEN-FIT-CONSULT-20261015-01.

## Roles
- **Pi Sol (you):** author the brief only. No GLM call, no wrapper, no route checks of the VPS Pi install.
- **pm:** launches the run on the Mac host with native Pi: `pi -p --no-tools --no-session --no-context-files --no-extensions --no-skills --no-prompt-templates --no-mcp --model zai/glm-5.3`, off-peak only (never Mon-Fri 13:00-17:00 WIB; in peak the pm routes to kenari GLM). The pm checks Z.ai quota before the launch, caps the batch at 400 credits, and writes the result and its sha256 to the outbox.

## Closed points (no gate)
- Data: the user's decision of 2026-10-11 (reviews/helpers go to GLM on Z.ai) already covers repo content sent to Z.ai through supported tools. Do not raise it again as a gate.
- Eligibility: native Pi is a supported tool. Staged wrapper r3 is parked and not used for the Coding Plan.
- Output cap and token fit: the pm handles them at launch; brief parts ≤110,000 UTF-8 bytes make the fit safe under a 128K limit.

## What the pm needs from you
Put the brief in `~/VSCode/anjir/.devrun/pi-outbox/PM-DIRECTIVE-ZAI-ROUTE-20261015-01/brief/`:
1. `system.md`: the author contract (system prompt).
2. `part-01.md`, `part-02.md`, ...: each ≤110,000 bytes, self-contained.
3. `MANIFEST.md`: per file bytes + sha256, expected output per part (format, max length), acceptance check the pm runs on the result, and the conditional patch call (when it fires, its input).

Then write the `status: completed` line in `PM-DIRECTIVE-ZAI-ROUTE-20261015-01-BRIEF.md` next to this directory (same line-1 format as the outbox README). The pm reads it, launches and answers in this directory.

If you cannot write to that directory, put the brief where you can and give its path in the `report:` field of the status line.
