// Package api is the read-only HTTP + JSON view of the ledger used by
// `anjir serve`: three GET routes over the tasks, runs and events the ledger
// already holds. It has no write endpoint and no authentication: it binds the
// loopback interface only, and any process of the local user that can reach
// that port can read this data. The ledger holds task titles, run rows and
// event lines, no prompts, transcripts or diffs, so that reach is accepted in
// M3. The host header and method checks below are cheap protections against a
// browser page reaching the server through DNS rebinding, not a login.
package api
