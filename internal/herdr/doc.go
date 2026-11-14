// Package herdr is the client for the herdr CLI: creating panes, running
// commands in them, submitting prompts to agents, waiting for agent states,
// reading pane output and closing panes. The event stream of the herdr JSON
// API (events.subscribe over the unix socket) is in events.go.
//
// Every call to the herdr binary goes through the Runner interface, so callers
// such as flow can be tested with a fake instead of a live herdr.
package herdr
