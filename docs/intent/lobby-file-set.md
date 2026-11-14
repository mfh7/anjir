# Lobby file set — intent record

Not a slice yet: no roadmap row, no code, no order. This file holds the user's words and the open questions, so the proposal is not lost in the PX7 record where it came up (`docs/intent/px7.md`, section "21:55-22:13 WIB"). Written by the pm (Opus) on 2026-10-04, approved step 5 of the user's "ya" of 23:15 WIB.

## The user's words

2026-10-04 21:55 WIB, pasted by the user with the request for an analysis ("jangan asal jawab, tulis jawaban kamu di kertas kosong, baca lagi berulang, sajikan kalau sudah matang"):

> PRD.md: WHAT — kebutuhan, acceptance criteria. Stabil. Diupdate saat Scope berubah
> PLANNING.md: HOW — fase, pendekatan, urutan, open questions. Diupdate saat Rencana berubah
> TASKS.md: WORK ITEMS — semua task + status + owner (seat mana). Kayak kanban. Diupdate saat Task bergerak
> TODO.md: NOW — checklist sesi ini. Yang actionable sekarang. Diupdate Tiap sesi
> PRP/<task>.md: BRIEF — prompt lengkap siap diserahkan ke seat. Satu per task. Diupdate Per task
>
> Alurnya funnel:
> PRD (apa) → PLANNING (gimana) → TASKS (daftar kerja) → TODO (sekarang) → SPEC
>
> Aturan anti-duplikasi (biar nggak jadi 7 file isinya sama):
>
> TODO.md tidak menjelaskan kenapa — cuma checklist + link ke TASKS.
> TASKS.md tidak menjelaskan gimana — cuma status + link ke PLANNING/PRP.
> PLANNING.md tidak mengulang PRD — cuma pendekatan + link.
>
> Yang butuh "kenapa" selalu naik satu level, yang butuh "apa" selalu turun satu level.
>
> Hubungan dengan file anjir yang sudah ada:
>
> docs/plans/, docs/specs/ = rencana teknis per slice (sisi terminal, detail). PLANNING.md lobby = level produk/project, tidak sedetail itu.
> docs/decisions.md tetap log resmi (Pak PM yang tulis).

2026-10-04 22:13 WIB, to the pm's question whether this is a document rule for the anjir repository or a feature of the Lobby:

> sebagai fitur Lobby untuk setiap project yang dikelola anjir

## What is recorded as intent

- A set of five kinds of files per project that anjir manages: PRD (what), PLANNING (how, project level), TASKS (work items with status and owner seat), TODO (this session), PRP per task (the brief handed to a seat).
- A funnel: PRD, then PLANNING, then TASKS, then TODO, then the spec. Each level links to the one above instead of repeating it.
- It is a product feature of the Lobby, for every project anjir manages. It is not a document rule for the anjir repository only.
- `docs/specs/`, `docs/plans/` and `docs/decisions.md` keep their place; the PLANNING file is at project level and less detailed than a plan.

## Not decided

The order against other work, the design, where the files live, who writes them, a start. The Lobby itself has no roadmap row: it is the user's entry point in the requirement of 2026-09-26 (memory note `project_x1_dual_mechanism_lobby`, Rooms spec on branch `rooms`), today the pm pane.

## The pm's observations (not decisions)

- FH (`docs/intent/fh.md`): runtime state is read from the database and every change is an event. A TASKS or TODO file typed by hand is a second place for the same state and drifts; the same content produced from anjir's records does not.
- "Task" already means a `## Task <n>` of a plan in this repository. The file set uses it for a work item above the spec. One of the two needs another word.
- PX7 showed where the cost came from: the pm's design note, not the requirement. The three checks of `docs/process.md` §2.12 (branch `px7`) sit between PLANNING and the spec in this funnel; a PRD review alone would not have seen the PX7 flaws.
- A PRP in git needs paths relative to the worktree; today's briefs carry absolute scratchpad paths.
- The pm writing five files per project on the Claude lane is a cost; which seat writes which file is part of the design.

## Questions only the user can answer

1. Who reads the files first: the user in the Lobby (a view of the project), the seats (working input), or both?
2. Must the user be able to change them by hand (for example edit the PRD directly), or is it enough that the user tells the pm and the files follow?
3. Which project gets the file set first: anjir itself, or another project anjir manages?
4. Does the feature wait for the Lobby as a place of its own (Rooms, the UI), or does it start now with the pm pane as the Lobby?
