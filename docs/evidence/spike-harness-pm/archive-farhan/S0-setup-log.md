# S0 Setup Log (Steps 1-2 DONE 2026-10-09/10 — S0a OC complete) [USER-RUN — see provenance note]

## Envelope 1 (approved 2026-10-10, executed same day)
Commands (verbatim, cwd=/Users/user/VSCode/anjir local, target user@VPS):
1. `ssh user@168.110.192.238 'opencode --version; ls -l ~/.config/opencode/ | head -n 20'`
2. `ssh user@168.110.192.238 'cat ~/.config/opencode/opencode.jsonc'`
3. `ssh user@168.110.192.238 'mkdir -p ~/.config/opencode-spike /tmp/spike-harness-pm && ls -ld ~/.config/opencode-spike /tmp/spike-harness-pm'`
4. `ssh user@168.110.192.238 'opencode --help | grep -i -A2 config; echo ---; opencode run --help | head -n 20'`

## Results
- Binary: opencode v2.0.22 (ARM, via pnpm). Live config: providers atria + agentrouter + kenari; plugin superpowers v6.4.2; MCP fetch + github (read-only). Live config READ ONLY — not used for measurement.
- Dirs created: `~/.config/opencode-spike/`, `/tmp/spike-harness-pm/` (empty, 2026-10-09 23:05).
- Isolation lever VERIFIED (read-only probes, no approval needed): `XDG_CONFIG_HOME` + `XDG_DATA_HOME` redirect config+DB (`opencode debug paths` confirms config `/tmp/spike-xdg/opencode`, db `/tmp/spike-xdg-data/...`). Probe dirs `/tmp/spike-xdg*` created by verification — cleanup pending in envelope 2.
- `--standalone` flag confirmed on `opencode run`/`models` (private server, bypasses live background service). Spike runs MUST use `--standalone` + XDG env.
- Live measurement models available: kenari `deepseek-v4-1-flash`, kenari `muse-spark-1-3-contributor:free`, atria `Atria-Dawn-Preview`. (Two pending confirmations from design resolved by evidence: keys already on VPS, models present in live config read.)

## Key-resolution findings (negative results = data)
Keys NOT in: shell rc files, tmux env (no tmux server), serve process environ (`/proc/<serve>/environ` clean), dotenv files (none found), bash_history, `credential` DB table (empty), `auth list` (none). Live config declares `"env": ["KENARI_API_KEY"]` etc. — resolved from the launching shell at session time.
DECISION: spike runs inject keys from on-VPS `.key` files (`~/.config/opencode/kenari.key`, `atria.key`) via `export KENARI_API_KEY="$(cat ...)"` in the same command — values never printed, never leave VPS. No user key question needed.

## Envelope 2 (approved 2026-10-10, executed same day)
Commands: rm probe dirs; write `~/.config/opencode-spike/opencode/opencode.jsonc`
(574B, 3 models, no plugins/MCP — provenance: live config read-only, rewritten
minimal); path fix parent→`opencode/` subdir (root cause: `debug paths config`
= `$XDG_CONFIG_HOME/opencode/`); `models --standalone` (note: prints nothing
when piped — live `models` interactive lists fine, spike equivalent proven via
successful `run` per model); 3x per-provider `run --standalone "OK"`
(quota <1K tokens total, 0 retries needed).
Isolation PROOF: 4 sessions in spike DB (23:14–23:15), live DB mtime 23:05 unchanged.
Approval+evidence lines recorded in S0-parity-oc.md + this file.

## S0b Pi (DONE 2026-10-09 23:21–23:23)
- Install: pnpm global pinned @1.1.0 (registry == GitHub latest verified;
  official install.sh rejected: sudo+TUI+npm). Effort: ~15 min wall, 1
  setup-blocked failure class (models.json shape — fixed in 1 retry from
  upstream docs, zero quota wasted). Full detail: S0-parity-pi.md.
- `~/.pi-spike/agent/models.json` (object shape, `$ENV` apiKey interpolation).
  Wrong-shape first file removed, not left behind.

## Provenance note (2026-10-11 — seat-user migration user → dev)

All evidence in S0-setup-log, S0-parity-oc, S0-parity-pi, S1-env-identity,
S2-models-chat, S3-liveness, S4-compaction, S5-matrix-oc was collected running
as `user` (sudoer at the time) — tagged [USER-RUN] in each file header.
Carry-over rule (binding, plan-level):
- Mechanism findings CARRY (provider endpoints, models.json shape, permission
  syntax, env-identity mechanism, compaction defaults, basename-matching) —
  none depend on the invoking UID.
- Quantitative figures (T1 token counts, quota sums) CARRY as reference but
  are RE-MEASURED as dev where they feed decisions (T4, C2 tolerance).
- Containment verdicts do NOT carry: S5-matrix-oc cell (d) stays PENDING and
  is RE-DRILLED as dev (root-owned devtree + non-sudo UID = mechanical layer).
  Cells (a)(b)(c)(e) carry as harness-behavior evidence (UID-independent).
- All NEW runs from here on execute as `dev@VPS` (SSH direct). user = operator
  only (setup, key source via env, privileged ops).

## Task 1 COMPLETE (b99a779 S0a + d8e3da0 S0b, both USER-RUN)
