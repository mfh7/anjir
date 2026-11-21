package board

// IdleHeldPrefix starts the line the board and anjir2 status show for a hold.
const IdleHeldPrefix = "all-idle nudge held: "

// IdleHeldLine is the one line that says why the nudge is held, or "" when the
// value of the setting watchdogstate.IdleHeldKey is empty.
func IdleHeldLine(value string) string {
	if value == "" {
		return ""
	}
	return IdleHeldPrefix + value
}
