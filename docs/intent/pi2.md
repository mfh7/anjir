# PI2 — anjir system notices reach a Pi session: intent record

## In plain words

anjir sends its own notices (sender `anjir`, for example "seen, no reply") to sessions. A Pi session never receives them: the Pi adapter refuses every text without the anjir envelope head, so the notice is recorded `failed`. PI2 makes these notices reach a Pi session, with a test that reproduces the failure. Patch release 0.24.1.

## How it was found

2026-10-16 14:41-14:42 WIB, the release check of 0.24.0 on the VPS `dev` account (installed anjir 0.24.0, tmux session `rel024`, Pi 1.3.0 with `-e ~/VSCode/anjir/pi-extension/anjir.ts`, model `kenari/deepseek-v4-1-flash`; Claude Code Haiku registered `vps-claude`). Claude -> Pi `m-7e6d14996fd6` and Pi -> Claude `m-5c9b381b0b3a` "pong-rel024" passed. One minute later anjir sent `m-af90476b64ac` (from `anjir` to `pi-01a143a6`, text `m-5c9b381b0b3a rel024 vps-claude: seen, no reply`), status `failed`; `anjir status` NEEDS ATTENTION: `failed pi deliver needs an anjir envelope head`. Source: `anjirlib/core/adapters.py:187-189` (`Pi.deliver` raises when `_PI_HEAD_RE` does not match). Raw capture: `.devrun/pi1/facts/release-vps/capture.md` (main checkout, ignored by git). PI1 QA did not cover a notice from `anjir` to a Pi session.

## The user's words

2026-10-16 14:36 WIB, on the pm's report that PR #29 was ready: "merge PR #29, lanjut tag dan install VPS".

2026-10-16 15:16 WIB, on the pm proposal (1) "patch kecil 0.24.1 ... `Pi.deliver` menerima notice sistem, ditambah test yang mereproduksi kasus ini. Prosesnya seperti biasa: plan, dev DeepSeek, review, lalu PR. Setelah itu baru SO2a dimulai", (2) hooks on the VPS, (3) QA artefact cleanup: "Setuju ketiganya".

## Scope

- In: system notices from `anjir` to a Pi session are delivered (or, if a notice must not be injected into Pi, they are handled the way Claude and Codex handle them, decided by evidence in the plan); a test reproducing `m-af90476b64ac`; patch release 0.24.1.
- Out: aborted-turn close-out (roadmap backlog row 25); any change to Claude or Codex delivery.
- Flow approved by the user: plan, plan review, development (DeepSeek), code review, QA, PR; merge is the user's decision. No spec phase: the proposal the user approved names plan -> dev -> review.
- SO2a starts after PI2 is merged.
