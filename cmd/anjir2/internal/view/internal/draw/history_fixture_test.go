package draw

import (
	"time"

	"github.com/mfh7/anjir/v2/internal/board"
)

// historyZone is the zone the history fixture is shown in (WIB).
var historyZone = time.FixedZone("WIB", 7*3600)

// historySnapshot is the mockup's history: five flow landings reviewed by
// openai/gpt-6.1-sol and one hand landing.
func historySnapshot() board.Snapshot {
	at := func(d, h, m int) time.Time { return time.Date(2026, 11, d, h, m, 0, 0, historyZone) }
	sol := "openai/gpt-6.1-sol"
	return board.Snapshot{History: []board.Landing{
		{At: at(27, 2, 50), Task: "T-785", SHA: "528780a", Took: 18*time.Minute + 7*time.Second, Tier: "reviewed", ReviewOK: true, Reviewer: sol,
			Title: "# QDATA8: a harness table takes kind, and the usage and provider-error readers follow the kind, not the name"},
		{At: at(27, 2, 17), Task: "T-784", SHA: "ad622a5", Took: 12*time.Minute + 33*time.Second, Tier: "reviewed", ReviewOK: true, Reviewer: sol,
			Title: "# QDATA7b: a [provider.<name>] table with cmd reads that provider's quota from a command"},
		{At: at(27, 1, 38), Task: "T-782", SHA: "e5e8dcd", Took: 17*time.Minute + 8*time.Second, Tier: "reviewed", ReviewOK: true, Reviewer: sol,
			Title: "# QDATA7a: a [provider.<name>] table in quota.toml adds a quota provider, and its lane follows v1's four"},
		{At: at(27, 1, 10), Task: "T-781", SHA: "9df4a86", Took: 19*time.Minute + 9*time.Second, Tier: "reviewed", ReviewOK: true, Reviewer: sol,
			Title: "# SRCWIRE: the built-in credential sources and try_first are read from the provider table; the Go maps go"},
		{At: at(27, 1, 5), Task: "T-780", SHA: "0d7f5ff", Took: 16*time.Minute + 35*time.Second, Tier: "reviewed", ReviewOK: true, Reviewer: sol,
			Title: "# QDATA5: anthropic quota read through the provider table and the generic engine, Claude login and gate kept"},
		{At: at(13, 10, 2), Task: "T-2", SHA: "f76c0f1", ByHand: true, Tier: "one-shot", Title: "Seat labels"},
	}}
}
