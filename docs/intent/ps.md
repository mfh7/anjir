# PS — spec and plan process: intent and design note

User words for this slice are recorded in `docs/intent/px.md` ("User words on the roadmap proposal after PX2" and
"User words on spec and plan writing", 18:47-22:35 WIB). Decisions: `docs/decisions.md` rows from "Review order
with mutmut" to "Tabletop simulation of PR1 under the new process".

## In plain words (approved by the user with the start signal)

What changes for you: nothing in how you use anjir. This slice changes how the team writes and checks the plans
for every later piece of work, so that fewer review rounds are wasted and fewer mistakes reach you.

1. Every piece of work starts with a short plain-words explanation, without internal codes. It comes with the
   request for your start signal, so there is no extra approval step.
2. The writer of a spec or plan follows the superpowers writing rules (a plan holds decisions, not a copy of the
   code) and must check facts about the code by running commands, not by memory.
3. Every requirement gets a number, and a small script checks that each one has a test criterion and a task.
4. The writer runs its own commands before handing the document over, and records the results.
5. A reviewer blocks only for problems that would lead to wrong work; smaller points are suggestions.
6. When a reviewer's requested change is disputed, the writer shows evidence to the same reviewer; if the reviewer
   still blocks, the question comes to you.
7. Tests are checked by mutmut (automatic "can this test fail?" check) before an expensive model reviews the code;
   Copilot reviews each pull request once, triggered by the pm.
8. A table fixes which model writes and which model reviews in each period (Claude Max until 1 October 23:59,
   then Claude Pro and Terra from 4 October), and the writer and reviewer are never the same model.
9. New scope during a piece of work becomes a new piece of work instead of reopening the approved spec.

Nothing is deleted. The release is a small version step (0.18.1).

## Design (for the spec author)

Components and where each lives:

- `docs/process.md`: new and changed sections, each rule written once. §2.3 split (Python modules: mutmut per
  decision "mutmut pilot result"; shell scripts and subprocess, tmux, packaging and release code: manual
  mutation tables). New sections: authoring with superpowers v6.4.2 and the anjir exceptions (paths, headless
  seats never ask, execution method in the brief, full spec and plan path for every roadmap slice, design note
  and pm spike before the spec, scope change becomes a sub-slice); author self-check (fact commands and baseline
  suite, outputs under `.devrun/<slice>/facts/`, Codex authors get the suite from the pm clone gate); reviewer
  calibration and the refuted-finding path; review order (developer mutmut, Copilot once per PR by manual
  trigger, Opus, mutmut again after fixes; Copilot comments are input, not verdicts); seat routing table per
  period with primary and fallback model.
- `docs/templates/`: `design-note.md` (new; opens with the plain-words section), `spec.md` (requirement IDs,
  revision table with an evidence column, pointer to the design note), `plan.md` (header naming the anjir
  developer seat and §2.4, Global Constraints with spec values only, Interfaces per task, Review Focus, last
  step of each task "stop; the pm commits"), `seat-brief.md` (facts path and the per-seat fields for author,
  BA, dry run and code review).
- `roster.example.toml`: profiles for spec author, plan author, BA, dry run and code review, each with a
  pointer to its `docs/process.md` sections and no copied rule text.
- `scripts/traceability.py` (new, stdlib): reads a spec and a plan, reports each requirement ID without an
  acceptance criterion or without a task, and each criterion or task that names an unknown ID; exit 0 clean,
  1 on a gap, 2 on unreadable input. Tests in `tests/`, checked with mutmut.
- One pm gate command (`scripts/gate.sh` or an extension of an existing script, decided in the spec from the
  code facts): fresh clone, whole suite, containment check, output stored under `.devrun/<slice>/facts/`.
- `.gitignore`: `mutants/`.
- Release 0.18.1 through `scripts/release.sh` (§2.10).

Data flow: design note (user-approved) -> spec (author runs fact commands) -> BA -> plan -> plan review and
risk-targeted dry run -> developer tasks (mutmut per task) -> Copilot -> code review -> QA -> merge by the user.

Error handling: traceability script and gate command fail closed (missing input exits 2, never 0).

Decided choices: superpowers over rules-only adoption (user 20:45); MetaGPT not adopted; mutmut 3.8.0 pinned;
PS is a patch release.

Open unknowns needing a spike: none. The gate command's shape is decided in the spec from code facts.

Seats for this slice (routing table, Claude Max period): spec author Opus, BA Fable, plan author Sonnet, plan
review Opus, developer DeepSeek V4.1 Flash, code review Opus, QA GLM.

## User approval

> poin 1 menambah extra hitl dong?

(22:37; the pm folded design-note approval into the start signal.)

> ok

(22:38; approves this note, which is also the start signal for PS spec writing.)
