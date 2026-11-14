package board

// IdleHeldKey is the ledger setting in which the watchdog records why it holds
// the all-idle nudge: the reason and, for a focused manager pane, the time the
// hold ends. It is empty when nothing is held.
const IdleHeldKey = "watchdog.idle-held"

// IdleHeldPrefix starts the line the board and anjir2 status show for a hold.
const IdleHeldPrefix = "all-idle nudge held: "

// IdleHeldLine is the one line that says why the nudge is held, or "" when the
// setting value is empty.
func IdleHeldLine(value string) string {
	if value == "" {
		return ""
	}
	return IdleHeldPrefix + value
}
