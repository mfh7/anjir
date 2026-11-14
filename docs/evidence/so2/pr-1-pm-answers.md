# SO2a plan review round 1: pm answers (2026-10-16)

Input: `pr-1-glm-flash.md` (plan review on `kenari/glm-5-3-flash`, revision 1, `OK`, four minors). All accepted; the plan author folds them into revision 2.

| # | Decision | What revision 2 must say |
| --- | --- | --- |
| 1 | accepted | q03's Task 2 step names AC3's "facts and log paths derived from the native ID alone" assertion explicitly. |
| 2 | accepted | M15 mutants 7 and 8: the stored evidence is the inspection record (the diff that removes the assertion and the preserved merged assertion text) under `.devrun/so2/mutations/`, like every other row. |
| 3 | accepted | Task 12 states the order and the commit boundary: the manifest version is aligned in the same committed boundary as the release records, before the final gate's manifest check. |
| 4 | accepted | q13's list names "bases on default collisions". |
