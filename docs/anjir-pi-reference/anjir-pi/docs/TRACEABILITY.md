# Preparation traceability

Updated: 2026-10-13 · Status: **planned coverage, not test evidence**.

Index only: PRD owns requirements; SPEC owns checks; TASKS owns work/evidence. This map ensures the clarified product is not reduced to a delegation spike. D0-08 must expand every acceptance ID into an executable test/probe and applicable gate.

| PRD requirement | SPEC coverage | Investigation / first delivery owner |
|---|---|---|
| R-01 One PM | W-01, R-01, C-05 | D0-05; FLOW-01 |
| R-02 Complete delivery | W-01/W-04/W-07 | D0-05; FLOW-01 |
| R-03 Blocker/revision loops | W-02/W-04 | D0-05; F0-03/FLOW-01 |
| R-04 Autonomous bounded progression | W-05/W-06, C-05/C-07 | D0-05/D0-06; F0-03/CONT-01 |
| R-05 User authority | W-07, A-03/A-04, C-08 | D0-02/D0-05; F0-02/F0-03/FLOW-01 |
| R-06 Pi/CC workers | R-01…R-05, P-03 | D0-01; RUN-01/RUN-02 |
| R-07 Distinct domain identities | I-01/I-02/I-05 | D0-02; F0-02 |
| R-08 Project independence | I-03/I-04, A-03 | D0-02; F0-02/F0-03 |
| R-09 Independent review | I-05, W-03 | D0-02/D0-05; F0-03/FLOW-01 |
| R-10 Authoritative whoami | I-06, C-04/C-08 | D0-02/D0-06; F0-02/CONT-01 |
| R-11 Wrap | C-01/C-02/C-03/C-09 | D0-06; F0-04/CONT-01 |
| R-12 Continuity/autonomous wakeup | C-04…C-08, R-03 | D0-06; F0-04/CONT-01 |
| R-13 Durability | F-03/F-04, C-06/C-08 | D0-05/D0-06; F0-02/F0-04 |
| R-14 Public install | P-01…P-05 | D0-07; F0-01/CONT-01 |
| R-15 API-ready core | F-01, A-01/A-02/A-04 | D0-04; F0-01/F0-03 |
| R-16 Principals/events | A-03/A-04/A-05/A-07 | D0-02/D0-04; F0-02/F0-03/API-UI |
| R-17 Office projections | A-06/A-07 | D0-04; F0-03/API-UI |
| R-18 Baseline/measurement | B-01, C-09 | D0-03; FLOW-02/CONT-01 |
| R-19 Concurrency/self-extension | F-04, R-04, S-02/S-03 + future reviewed SPEC | D0 reserves seams; SCALE-EXT deferred |

Cross-cutting security S-01…S-04 applies to every real runtime/continuity/API trial. Foundation F-01…F-06 applies before product growth. Future R-19 acceptance must be specified at its own gate; no speculative scheduler/self-extension delivery is approved.

## Preservation of original acceptance

| Original ff6b057 criterion | Revised owner |
|---|---|
| F0-01/F0-02 ownership / dependency-negative tests | F-01 |
| F0-03 identity/legal transitions | F-02, I-01 |
| F0-04 fake port | F-02 |
| F0-05 event/result correlation | F-04 |
| F0-06 state/transcript ownership | F-03; early durability supersedes in-memory usable-product assumption |
| F0-07 commands/nonzero failure | F-05 |
| F0-08 baseline/secrets | F-05, S-01/S-04 |
| F0-09 installed SDK feasibility | F-06 |
| M0-01/M0-02 distinct worker/no copy-paste | R-01 |
| M0-03 same task ID / one result | R-02, F-04 |
| M0-04 error/rejection/interruption | R-02/R-03 |
| M0-05 observable evidence / no implicit acceptance | Runtime semantics, W-04/W-07 |
| M0-06 no real automatic release in trial | S-01 |
| M0-07 matched baseline | B-01 |
| M0-08 no fabricated/uncorrelated failure | R-02, F-04 |
| Boundary tests: pre-start throw/error/duplicate/SDK import/mixed IDs/path escape | F-01/F-02/F-04, R-02, S-02 |

Original M1/M2 verification/governance now starts in foundation and first product workflow. M3 full recovery is progressively hardened, not grounds to defer all persistence. M4 concurrency and M5 controlled self-extension remain explicitly deferred after prior contracts, now ROADMAP G6.
