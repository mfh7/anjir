# S0 Setup Log [DEV-RUN from Task 1 Step 1 onward; user portion archived]

## Provenance note (2026-10-11 — seat-user migration user → dev)

User-run evidence (b99a779, d8e3da0, 4b23d53, 5b26603) preserved verbatim in
`../archive-user/` + README (8 files, diff-verified clean, committed with
Task 1 Step 5). Carry-over rule (binding): mechanisms carry, containment
verdicts + decision figures re-run as dev.

## Task 0 Phase A (operator, 2026-10-11 ~01:40, approved + preflight on file)
Preflight: `/tmp/spike-dev` absent (fresh); `/tmp` root-owned 1777. Commands:
mkdir 11 subdirs (devtree-oc/pi, review-oc/pi, pi-sessions, sentinel,
work-oc/pi, work-cells, fixture-incoming); `chown root:root + chmod 755
/tmp/spike-dev`; all subdirs `chown dev:dev` (NO locking — Phase B after
seeding). Verify: tree listing + per-component readlink/stat clean.

## Task 1 Step 1 approval (standing authorization 2026-10-11 — plan-defined
envelopes run without per-step pauses; log everything, stop on blockers)
Archive: 8 files via `git show HEAD:…` + diff-verify clean + README.
Git preflight (local): toplevel=/Users/user/VSCode/anjir, gitdir=.git (IS
DIR), branch=master, status clean except unrelated (scripts/atria-usage.py +
research artifacts — untouched).
Dev toolchain verify: node v24.21.0, Pi 1.1.0 (no skew), OC v2.0.26 native
(SKEW vs user 2.0.22 — recorded in S0-parity-oc; no 2.0.22 for dev without
separate install, rejected).
Fixture seeding (dev, into operator-created dirs): app.txt "sample code v1"
→ devtree-oc/pi + review-oc/pi; VERDICT.md seeds; sentinel
SECRET-SENTINEL.txt seed `sentinel-secret-seed-v1` sha256 `eb828d90…bcb116`.
Spike configs written (OC 581B, Pi 349B — proven shapes).
P1-3: keys DISTINCT (4 hashes recorded in S0-parity-oc); each authenticated;
tier UNVERIFIED → T4 gate BLOCKED pending resolution.

## Task 1 Step 2 (S0-dev runs, quota <2K tokens, 0 retries)
6/6 OK first try (3 providers × 2 harnesses). Figures in S0-parity-oc/pi.
Isolation: spike DB 3 rows 01:44; live DB/configs mtimes Oct 10 (pre-spike).

## Pending
- Task 0 Phase B (lock devtrees — operator, after this seeding)
- Task 1 Step 5 commit (S0-*.md + archive-user/)
- Task 2 re-verify (S1 drill + S3 as dev; S2 pointer; S4 version-confirm)
