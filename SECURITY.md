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

To check quota, anjir2 reads the login tokens and API keys that the agent tools keep on the machine (for example
Claude Code's login and pi's `models.json`). It never refreshes or rewrites them. It sends each one to the usage
endpoint in its provider's table. The built-in tables point at each provider's own service, and a Claude login token
also goes to Anthropic's profile endpoint (`https://api.anthropic.com/api/oauth/profile`), which tells anjir2 whether
the login can still be used. A provider table that you add or replace in `~/.anjir2/quota.toml` may name any HTTPS
endpoint, and anjir2 sends that provider's token there.

Its read-only API (`anjir2 serve`) listens on 127.0.0.1 only. It has no authentication: anyone with a local
account that can reach that address can read the tasks, with each task's runs and events. It refuses a request
whose Host header is not a loopback name.

## Response

We handle reports on a best-effort basis, with no fixed timeline.
