#!/usr/bin/env python3
"""Rebuild DISPOSITIONS.md from the recorded raw runs (read-only over `runs/`).

Kept so the prose table and the machine-readable summary cannot drift: run it after a mutation pass.
"""
import json, os

BASE = os.path.dirname(os.path.abspath(__file__))
rows = [json.loads(line) for line in open(os.path.join(BASE, "runs", "SUMMARY-manual.jsonl")) if line.strip()]
killed = sum(1 for row in rows if row["status"] == "killed")
survived = [row["id"] for row in rows if row["status"] != "killed"]
header = """# Task 12 — mutation table and survivor dispositions

Plan: `docs/plans/2026-10-18-anjir-px8.md` **revision 5**, Task 12. Mutation rows: **M23** (pm launcher/runner)
and **M27** (production wiring), plus the rows Task 12 re-uses for the PM edges it adds: **M3d**
(`occupancy.context_pointers` on a PM row) and the §13 policy row **M5** (the reserved-id platform selection).

Class **(b)**, so no mutmut and no class-(a) module touched: `core/pm_launcher.py` is the plan's "direct
exec/tty boundary", `core/seat_runner.py`/`cli/main.py` are the socket/peer/spawn/daemon and CLI boundaries,
`core/seat_sandbox.py` is the native/backend boundary. Process §2.3's manual procedure applies: save bytes ->
one independent edit -> named focused `U` run -> restore by file write -> byte equality -> identical rerun -> OK.
The frozen structural scanners were not edited, retargeted or exempted.

## Summary

| measure | value |
| --- | --- |
| independent edits | %d |
| killed (a named assertion naming the property) | %d |
| survivors needing a disposition | %d |
| timeouts | 0 |
| every restore byte-equal | %s |
| every rerun `rc=0` | %s |

Driver: `mutate.py`. Config: `edits.json`. Raw runs: `runs/` (one `.saved` per edited file plus
`.mut.{err,out,cmd}` and `.rerun.err` per mutant), `runs/SUMMARY-manual.jsonl` (machine-readable) and
`runs/MUTATION-TABLE.md` (derived table).
""" % (len(rows), killed, len(survived), all(row["restore_equal"] for row in rows),
       all(v["rerun_rc"] == 0 for row in rows for v in row["per_test"].values()))
table = ["", "## Per-mutant disposition", "",
         "| id | row | target | status | restore byte-equal | rerun |",
         "| --- | --- | --- | --- | --- | --- |"]
for row in rows:
    value = list(row["per_test"].values())[0]
    table.append(f'| `{row["id"]}` | {row["row"]} | `{row["target"]}` | **{row["status"]}** | '
                 f'{row["restore_equal"]} | rc={value["rerun_rc"]} |')
table += ["", "## Not mutated, with the reason", "",
          "- The named-assertion kill rule in `mutate.py` is the measuring instrument for every row.",
          "- The refusal *prose* around `Claude or Pi` is diagnostic text; the tests pin the stable substring.",
          "- The `''` slice/phase literals are asserted directly by `test_pm_registration`, and a separate edit "
          "would duplicate `M27-pm-log-path`'s row-shape kill.",
          "- \"A Pi PM sets no `ANJIR_CLAUDE_COMMAND`\" is the reverse direction of "
          "`M23-launch-literal-claude-refresh`; one independent edit per property is enough."]
open(os.path.join(BASE, "DISPOSITIONS.md"), "w").write("\n".join([header] + table) + "\n")
print(len(rows), killed, survived)
