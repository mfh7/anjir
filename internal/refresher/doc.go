// Package refresher keeps the manager and architect sessions from filling
// their context: when a session reaches the gate, it asks for a handoff, waits
// for it, types /clear, and then sends the continue prompt once the
// SessionStart hook has confirmed the clear. Its one job is that refresh cycle;
// it reads and writes the ledger and types into panes through interfaces.
package refresher
