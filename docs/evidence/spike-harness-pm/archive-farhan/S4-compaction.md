# S4 Compaction Thresholds — Pi 1.1.0

## Source
Shipped docs inside installed package (v1.1.0, read on VPS, not fetched):
`.../pi-coding-agent/docs/compaction.md` + `settings.md` lines 70-79.
No `settings.json` exists in spike config (`~/.pi-spike/agent/` holds only
`models.json`; `cat settings.json` = absent) → BUILT-IN DEFAULTS APPLY.

## Values (defaults, effective for all spike runs unless overridden)
- Auto-compaction: ENABLED (`compaction.enabled = true`)
- Trigger: `contextTokens > contextWindow - reserveTokens`, `reserveTokens = 16384`
- Kept recent: `keepRecentTokens = 20000` (walk-back cut point)
- Summarization call: LLM-generated, iterative (previous summary as context),
  prompt-cache writes DISABLED for the summary request (one-off)
- Entry: `CompactionEntry` appended with `firstKeptEntryId`; next request sees
  summary + messages from `firstKeptEntryId` onward
- Manual: `/compact [instructions]`; overflow recovery: one compact-and-retry
  on provider context-overflow or early `stopReason: "length"`
- Per-model overrides: `compaction.modelOverrides` keyed by exact
  `provider/modelId`; resolution: model override → setting → built-in default

## Alignment note (C2/C5 input, not a decision)
- Gate need (Anjir PX-series): refresh BEFORE ceiling, predictable headroom.
  Pi's trigger is window-relative (`window - 16K`), not absolute — headroom
  scales with model context (deepseek 1M → trigger ~984K est; agnes-free 256K
  → trigger ~240K est). Usable IF `contextWindow` resolves correctly per
  custom model (catalog has no entry for ours — window source for custom
  models.json entries UNVERIFIED, needed for C2 mapping; flagged for Task 9).
- No spike run has compacted yet (all sessions <10K tokens) — mechanism
  documented, behavior unobserved. Any T4 session crossing trigger will record
  the `CompactionEntry` as data.
