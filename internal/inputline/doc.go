// Package inputline reads the input line of a Claude Code screen and decides
// whether text may be typed into a pane without joining a draft. It is the one
// copy of that safety rule: the context refresher and the watchdog's job
// notices both call it, so the rule cannot drift between them. It imports the
// standard library only.
package inputline
