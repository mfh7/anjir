# PI1 plan review (Sol) round 5

No findings in the revision-4 → revision-5 contract-prose delta.

- **F1 resolved** — `docs/plans/2026-10-15-anjir-pi1.md:548`: replaces the removed lookup-chain instruction with Pi-last marker selection; the selected identity feeds both consumers while preserving SO rendering. Related mutation and survivor wording is updated at lines 135 and 121.
- **F2 resolved** — plan lines 426 and 439: distinguishes the seven-field public projection from the stored row; `harness == "pi"` is asserted on the projection and `socket=None` on storage, without expanding the API.
- **F3 resolved** — plan lines 22, 38–50, 84–85 and the affected task citations: records 789 as observed, retains 805 as expected, substitutes SO-result spans and identifies semantic changes. The parser correction to line 413 agrees with `.devrun/pi1/facts/step0/line-map.md`.
- **F4 resolved** — plan lines 84, 607 and 740 cite the AC22 substitution recorded in `docs/decisions.md:338`.

Facts not independently verified: runtime behavior, fixture assumptions, suite results and revision-5 command/hash claims. This round was read-only; no commands or dry run were executed, and no code correctness was judged.

OK
