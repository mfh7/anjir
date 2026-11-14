# S4 Compaction Thresholds — Pi 1.1.0 [DEV-RUN confirm]

## Version provenance
dev `pi --version` = 1.1.0 == user 1.1.0 → NO SKEW. Values re-read from
dev's installed package docs (not copied from archive):
`.../pi-coding-agent/docs/compaction.md` lines 32/35/45/424-435 confirm:
enabled=true, reserveTokens=16384, keepRecentTokens=20000, trigger
`contextTokens > contextWindow - reserveTokens`. No `settings.json` in
`~/.pi-spike/agent/` → built-in defaults effective for all dev runs.
IDENTICAL to user findings — mechanism carries with version proof.

## Alignment note (C2/C5 input, not a decision — carried)
Window-relative trigger; custom-model `contextWindow` source UNVERIFIED
(flagged for Task 9). No dev session has compacted yet (all <10K tokens).
