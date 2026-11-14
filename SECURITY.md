# Security Policy

## Supported versions

Only the latest 2.x release of anjir2 receives security fixes.

## How to report a vulnerability

Report it privately through GitHub private vulnerability reporting for the repository `mfh7/anjir`:
open the **Security** tab and choose **Report a vulnerability**.

Do not open a public issue for a vulnerability.

## What to include

- The version, from `anjir2 version`
- The operating system and its version
- The steps that reproduce the problem
- What you saw, and what you expected to see

## What anjir2 is

anjir2 is a command-line orchestrator. It starts coding agents (Claude Code, pi, opencode, codex, omp) in
terminal panes of herdr, with the permissions of the user who runs it. It keeps a local ledger in the
`.anjir2/` folder of each repository.

Its read-only API (`anjir2 serve`) listens on 127.0.0.1 only. It has no authentication: anyone with a local
account that can reach that address can read the task list.

## Response

We handle reports on a best-effort basis, with no fixed timeline.
