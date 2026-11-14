# PF spec BA review (Kimi K3) round 4

Delta check of revision 2.2 only (`git diff ddad2a4 8dbf9e3 -- docs/specs/2026-10-18-anjir-pf-design.md`), against the round 3 `OK` at 2.1, the plan-1 block (`docs/evidence/pf/plan-1-sol.md`, finding P1) and the pm decision (`docs/evidence/pf/plan-1-pm-answers.md`). Diff is far below the one-third threshold, so the round stays delta (process §2.19).

## Finding P1 — resolved

- R7 (spec line 84): Claude switches now read `--verbose`, `--safe-mode` (no value; one occurrence). This matches the pm decision exactly ("add `--safe-mode` to R7 as an allowed Claude switch (no value; one occurrence, like other switches)") and satisfies R7's own admission test: the flag changes no model, cwd, stdin, prompt, account or endpoint (§2.19: it drops CLAUDE.md, skills, plugins, hooks, MCP servers). The duplicate refusal is covered twice: the standing "duplicate options ... refuse" clause and the explicit AC11 case.
- AC11 (spec line 134): the two passing forms match the process text.
  - BA form: `claude -p --safe-mode --permission-mode plan --model <model>` vs §2.19 `claude -p --safe-mode --permission-mode plan` — verbatim with the R7-mandated `--model` appended, `<model>` equal to the seat-run model. Consistent.
  - Co-PM form: `claude -p --model claude-opus-5-5 --permission-mode plan --safe-mode` with seat-run model `claude-opus-5-5` — verbatim from the §2.21 launcher command. The spec correctly cites §2.11 as the launcher-variable contract (the eleven `-u` names, process line 256) and §2.21 as the launcher location; this matches the brief's note that the pm answer's "§2.11" naming refers to the launcher in §2.21. No reopening.
  - Refused case `--safe-mode` given twice present, as the pm decision requires.
- Traceability row (spec line 183) records finding P1 with the correct sources and disposition; no process rule changed, per the decision row of 2026-10-18 (`docs/decisions.md`).

## New gaps from the diff

None. The change is confined to R7's Claude switch list, the AC11 matrix and the traceability table; switch arity (`--safe-mode` takes no value) is covered by AC11's standing "exercise every accepted option's arity" fixture rule, and no text outside the finding was touched (§2.19 patch rule).

OK
