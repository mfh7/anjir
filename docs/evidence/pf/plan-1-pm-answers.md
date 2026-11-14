# pm answer to the PF plan-1 block (Sol, `r-87d9d5d9c51c`)

Report: `docs/evidence/pf/plan-1-sol.md` (the plan author's `DONE.md`, verdict `blocked: R7 rejects safe-mode required by
process BA and Co-PM launch contracts`). The plan author stopped before decomposition; base 818 tests, exit 0.

## Finding P1 — R7 closed Claude grammar omits `--safe-mode`: accepted

Checked by the pm against the sources: spec R7 (approved revision 2.1, `ddad2a4`) lists for Claude the value options
`--output-format`, `--setting-sources`, `--permission-mode`, `--allowedTools`, `--disallowedTools`, `--tools` and the
switch `--verbose` only, and refuses unknown options. `docs/process.md` §2.19 (BA runs on a Claude model:
`claude -p --safe-mode --permission-mode plan`) and the Co-PM launcher in §2.11 (`claude -p --model claude-opus-5-5
--permission-mode plan --safe-mode`) are standing rules, not PX5-dated; only the plan/code-review delta use of the flag
is PX5-dated. Under R7 as approved, every BA and Co-PM run on Claude would be refused by P3. BA round 1 saw the flag and
read it as PX5-only (`docs/evidence/pf/ba-1-kimi.md`, open points); that reading was wrong for §2.19 and §2.11.

Decision (pm): add `--safe-mode` to R7 as an allowed Claude switch (no value; one occurrence, like other switches).
Basis: the flag narrows what the child loads (drops CLAUDE.md, skills, plugins, hooks, MCP servers); it changes no
model, cwd, stdin, prompt, account or endpoint, so it meets R7's own admission test. No process rule changes. AC11 adds
two passing cases taken verbatim from the process forms (BA form and Co-PM form, each with the seat-run model) and one
refused case (`--safe-mode` given twice).

Other current launch forms checked: the pm's Pi launcher (`pi -p --mode json --session-dir <dir> --model <m>
--exclude-tools 'mcp__*'`) already fits R7. Spike briefs use `--settings` with `claude -p`, but spikes are not seat runs
and are out of scope.

Next: spec revision 2.2 by the spec author (Sol), a BA delta check of that diff (Kimi K3), then plan-1 is run again.
