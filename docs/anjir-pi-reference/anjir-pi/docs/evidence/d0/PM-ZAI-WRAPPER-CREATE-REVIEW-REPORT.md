# PI-ZAI-WRAPPER-CREATE-REVIEW-20261015-01 — pm report (2026-10-15 08:02 WIB)

Classification: **completed (staged + reviewed)**; NOT installed, no allow rule, no inference, no network.

## Authority
Native user in the pm session, 07:36 WIB: authorizes running every request of this Pi session without per-step approval (anjir minimum HITL). Limits kept: classifier denials, installs/deletes, settings/permission edits stay gated.

## Artifacts (staged in `/Users/user/VSCode/anjir/.devrun/pi-outbox/PI-ZAI-WRAPPER-CREATE-REVIEW-20261015-01/staged/`)
- `zai_text.py` sha256 `e219d631c1e95766de0bbee3111b0f7262b6c82adc4b6436d53fb447960c1a11`
- `test_zai_text.py` sha256 `2ab5a436c54626bd0eeb644c085b12f1cb52392218e420e26a2a816b874f5ed8`
- `pm-test-run.txt` (pm's own run) sha256 `0764dee9057c68c628a3e0c2a0c47e1883cd2362c2c3a4565f1ddcdb98fa17c0`
- `BRIEF.md` (contract), `REVIEW-1.md` (findings), `DONE.md` (author log), `*.r1.py.txt` (round-1 copies).
Author: `kenari/deepseek-v4-1-flash` (headless Pi, `--thinking low`, staged dir only), 2 rounds (~2 min + fix round).

## Design (fixed, not parameterized)
URL `https://api.z.ai/api/coding/paas/v4/chat/completions` (docs.z.ai quick-start), model `glm-5.3`, body keys exactly model/messages/max_tokens/stream=false, no tools; key from env `ZAI_PI_API_KEY` only, never written, errors redacted; one attempt, redirects refused; max_tokens 1..16000; deadline 1..900 s enforced as total wall clock while reading; response capped 2,000,000 bytes; input: regular non-symlink file owned by uid, 1..400,000 bytes, UTF-8, sha256-pinned; output root fixed `~/VSCode/anjir/.devrun/zai-out/` (0700, owned, no group/other bits), run-id regex, four files O_EXCL 0600 written through the reserved fds, no overwrite; statuses ok / http_error / malformed / tool_calls / truncated / oversize / redirect_refused / write_error / unknown (exit 0/3/4; arg/input errors exit 2).

## Offline tests (pm run)
`cd /Users/user/VSCode/anjir/.devrun/pi-outbox/PI-ZAI-WRAPPER-CREATE-REVIEW-20261015-01/staged && env -u ZAI_PI_API_KEY -u ZAI_API_KEY -u ZAI_PI_KEY -u ZAI_OC_API_KEY -u ZAI_CODEX_API_KEY ~/.anjir/venv/bin/python -B -m unittest -v test_zai_text` -> `Ran 31 tests` `OK`. Tests patch `socket.socket`/`create_connection` to raise and use a stub `post`; synthetic text only; the real output root was never created.

## Review
- Round 1 by the pm (Opus) — independent of the author MODEL (DeepSeek), same pm session that wrote the brief; not an external security audit. Findings F1-F7 (`REVIEW-1.md`): total deadline (medium), unbounded body (medium), reopen-by-path TOCTOU, leftover reserved files, root mode, write error without meta, redirect status (minor). All fixed in round 2; pm re-read the diff and reran the tests.
- Residual limitations: the deadline is checked between 64 KiB reads, so one blocking read can add up to one socket timeout (worst case about 2x deadline); connect/TLS time is bounded by the same socket timeout only. Reasoning tokens vs max_tokens: provider semantics undocumented. Tool-less request is not OS containment. Raw provider output is data only.
- Nit: `_prepare_root` has an unused `env` argument.

## State and remaining gate
Staged only. To use it: (1) install by copying `zai_text.py` to a fixed path (e.g. `~/.claude/scripts/zai-text`) — an install, needs the native user's OK per CLAUDE.md; (2) the native user adds an allow rule for exactly that path (the pm cannot edit settings); (3) each Z.ai launch follows the peak rule (Mon-Fri 13:00-17:00 WIB -> kenari). Provider policy: API DPA 4(b) non-storage and Additional API Terms 3(b) no training without consent (Pi's evidence); Coding Plan applicability unconfirmed.
