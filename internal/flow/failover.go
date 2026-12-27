package flow

// Failover is the answer of Deps.FailoverPick. A seat with no failover list
// gives the zero value; a list none of whose entries passes gives no Lane and
// one Passed line per entry.
type Failover struct {
	// Lane is the first entry that passes, and ClaudeHome the Claude home of the
	// writer seat, for a claude lane.
	Lane       Lane
	ClaudeHome string
	// Passed has one line per entry passed over before Lane, in list order:
	// "<harness>/<model> passed over: <reason>".
	Passed []string
}
