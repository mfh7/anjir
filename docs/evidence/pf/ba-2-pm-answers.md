# pm answers to PF spec BA review round 2 (Kimi K3, `r-1d10ace47dac`)

Report: `docs/evidence/pf/ba-2-kimi.md` (verdict `OK`; round 1 findings 1-8 resolved; new minors 9-11). All three
minors are accepted and fixed before the plan phase (revision 2.1 by the spec author, Sol), followed by a short BA
delta check of the three changes.

## Finding 9 (minor) — AC19 default-resolution leg: accepted

AC19 states: the default-resolution leg uses a fresh isolated `HOME` with no pre-existing `.anjir/state.db`;
database B is created at `<isolated-HOME>/.anjir/state.db`; the leg is POSIX-scoped (macOS and the VPS).

## Finding 10 (minor) — AC11 continue spellings: accepted

AC11 names the switch spelling used in the valid-continue case (both `-c` and `--continue` pass in separate cases)
and adds as refused inputs: `-c` together with `--continue`, and `--continue=VALUE`.

## Finding 11 (minor) — continuation of pre-PF runs: accepted as a known limit

Decision (pm): `-c` continuation of a run recorded before PF (null `pi_session_dir`) refuses in PF v1. Basis: PF is
fail-closed; runs recorded before PF are finished or restartable as a fresh launch, and adding a historical
exception would need an identity rule PF does not have. R7 or §4 states this limit; AC11's valid-continue fixture
is a post-PF row with a recorded `pi_session_dir`.
