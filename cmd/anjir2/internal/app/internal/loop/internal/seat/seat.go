// Package seat observes the two seats of a project, the seats of the manager and
// architect roles: the model each one really runs (D-13), and the background jobs
// its Claude Code session waits behind (D-15, D-16). Each watchdog tick calls
// ObserveModels and ObserveJobs once; they record the results in the ledger and
// watch the progress of each job. The package starts no loop and reads no
// ledger rows of its own; the loop package (watchdog/loop) owns the tick.
package seat

import (
	"context"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// Seat names one seat and the ledger setting that names its pane.
type Seat struct {
	Name    string // the seat name, as the caller reads it from the project's roles
	PaneKey string // the ledger setting that names the seat's pane
	// Manager is set for the seat of the manager role: its background jobs are
	// reported to row (f).
	Manager bool
}

// DefaultSeats pairs the manager seat with managerKey and the architect seat
// with architectKey: the two seats of a project. The names come from the
// caller, which reads them from the roles of the project.
func DefaultSeats(managerSeat, managerKey, architectSeat, architectKey string) []Seat {
	return []Seat{
		{Name: managerSeat, PaneKey: managerKey, Manager: true},
		{Name: architectSeat, PaneKey: architectKey},
	}
}

// SeatSource reads one pane's agent session, as herdr reports it.
type SeatSource interface {
	PaneSession(ctx context.Context, pane string) (herdr.PaneSession, error)
}

// SeatSettings is the ledger the seat observer reads the seat panes and the
// Claude home from, and writes each seat's observed model and background time to.
type SeatSettings interface {
	Setting(key string) (string, bool, error)
	SetSetting(key, value string) error
}

// ManagerPane gives the pane of the manager, which a job escalate is written to.
// The loop's manager source satisfies it.
type ManagerPane interface {
	Pane() (string, bool, error)
}

// Config is what a Seats observer reads and writes. A nil Panes or Settings
// turns the whole observer off; a nil Rows writes no escalate row; a nil Manager
// means an escalate has no manager pane to tell. The job readers are set with
// WithJobs.
type Config struct {
	Panes      SeatSource
	Settings   SeatSettings
	ClaudeHome string
	Seats      []Seat
	Rows       JobRows
	Manager    ManagerPane
}

// Seats is the seat observer: the sources of its Config, the job readers set by
// WithJobs, and its memory between ticks (the marks of each job and the warnings
// already passed on). A nil *Seats observes nothing.
type Seats struct {
	seatPanes  SeatSource
	settings   SeatSettings
	claudeHome string
	seats      []Seat

	jobPanes JobPanes
	procs    ProcLister
	guard    InputGuard
	jobRows  JobRows
	manager  ManagerPane

	// The delivery of queued messages, set by WithQueue (deliver.go). markRetry
	// holds, per seat name, the message typed whose mark failed; the next tick
	// retries only that mark. It is memory only: a watchdog restart loses it, and
	// one duplicate delivery is then still possible.
	queue      PaneQueue
	queuePanes QueuePanes
	queueGuard InputGuard
	markRetry  map[string]failedMark
	// queueNative is the native route of the queue drain, set by
	// WithQueueNative (deliver_native.go). Its attempts are recorded in the
	// queue, so a restart recovers them. nativeAcked holds, per seat name, the
	// row the receiver acked whose durable mark did not land: the ack is kept
	// here so the next tick retries the mark, and it is memory only, so a
	// restart falls back to the record, which is then unconfirmed and not resent.
	queueNative QueueNative
	nativeAcked map[string]nativeAck
	// queueObsolete, set by WithQueueObsolete (deliver_obsolete.go), names a
	// queued message the drain should no longer type: the row is marked
	// delivered without being typed. nil keeps every message.
	queueObsolete func(text string) bool

	// The blocked-episode notice, set by WithNotify (notify.go). blocked holds, per
	// seat name, whether its episode is open.
	notifyCmd string
	notifyRun NotifyRunner
	blocked   map[string]bool

	// The API error episodes of the seats (apierror.go): apiEpisode holds, per
	// seat name, the key of the open error record; apiTicked is set after the
	// first tick, when a label left by an earlier process is cleared.
	apiEpisode map[string]string
	apiTicked  bool

	// The nudge of a transient API error and its one desktop notification
	// (apierror.go), set by WithAPIErrorNudge: apiPanes reads the input line,
	// types the line and shows the notification, apiGuard decides whether the
	// line is free, apiDryMarker is the watchdog's dry-run marker, apiStall is
	// the notification delay of a transient record, and apiNudge holds the
	// newest record's marks per seat name.
	apiPanes     APIErrorNudgePanes
	apiGuard     InputGuard
	apiDryMarker string
	apiStall     time.Duration
	apiNudge     map[string]*apiNudgeMark

	// The odd-output notice and its guarded Escape (odd_act.go), set by WithOdd:
	// oddPanes reads the input line and sends the key, oddGuard decides whether
	// that line is clear, and oddDryMarker ends every odd row in dry-run mode.
	oddPanes     OddPanes
	oddGuard     InputGuard
	oddDryMarker string

	jobs   map[jobKey]*jobMark
	warned map[string]bool
}

// New builds a seat observer from cfg. Job observation stays off until WithJobs.
func New(cfg Config) *Seats {
	return &Seats{
		seatPanes:   cfg.Panes,
		settings:    cfg.Settings,
		claudeHome:  cfg.ClaudeHome,
		seats:       cfg.Seats,
		jobRows:     cfg.Rows,
		manager:     cfg.Manager,
		jobs:        map[jobKey]*jobMark{},
		warned:      map[string]bool{},
		blocked:     map[string]bool{},
		apiEpisode:  map[string]string{},
		apiNudge:    map[string]*apiNudgeMark{},
		nativeAcked: map[string]nativeAck{},
	}
}

// APIErrorNudgePanes is what the API error nudge reads and sends: the screen of
// the input-line guard, the direct delivery of the line, and the one desktop
// notification. *herdr.Owned satisfies it; Deliver passes the owner check of
// D-11 and never goes through the queue.
type APIErrorNudgePanes interface {
	ReadANSI(ctx context.Context, pane string, lines int) (string, error)
	Deliver(ctx context.Context, pane, text string) error
	ShowNotification(ctx context.Context, title, body string) error
}

// apiNudgeMark is what the observer remembers about the newest API error record
// of one seat. A new record replaces it, so the memory holds at most one mark
// per seat and never grows with the number of records. record names the seat,
// pane, session and record, so a new session or pane starts afresh; firstSeen
// is the tick the record was first current; attempts counts Deliver calls, at
// most apiNudgeAttempts; ended ends the nudge path of a record; typed and
// notified mark a successful line and a successful notification; dryRunRow is
// the dry-run row already written for this record in its mode.
type apiNudgeMark struct {
	record    string
	firstSeen time.Time
	attempts  int
	typed     bool
	ended     bool
	notified  bool
	dryRunRow string
}

// WithAPIErrorNudge turns on the nudge of a transient API error and the one
// desktop notification of a record (D-2289); see apierror.go. panes reads the
// input line, types the line directly and shows the notification; a nil guard
// is InputClear; a nonempty dryRunMarker is the watchdog's dry-run marker, so
// the nudge types nothing and writes one marked row instead; stall is the
// notification delay of a transient record, ten minutes when <= 0. A nil panes
// leaves the nudge off and the D-83 notice as it was.
func (o *Seats) WithAPIErrorNudge(panes APIErrorNudgePanes, guard InputGuard, dryRunMarker string, stall time.Duration) {
	if guard == nil {
		guard = InputClear
	}
	if stall <= 0 {
		stall = apiNudgeStall
	}
	if o.apiNudge == nil {
		o.apiNudge = map[string]*apiNudgeMark{}
	}
	o.apiPanes = panes
	o.apiGuard = guard
	o.apiDryMarker = dryRunMarker
	o.apiStall = stall
}
