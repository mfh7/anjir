package seat

import (
	"context"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// The progress and the asking about a seat job (D-16 (3)). Marks live in memory,
// per job: a job's identity is its seat, its pid and its start time (the tick time
// minus the elapsed time). ps etime has whole seconds, so the computed start of one
// job moves by a second between ticks: a start within jobStartTolerance of a mark's
// start is the same job, and the mark keeps its original key. A pid with a start
// further away is another job (pid reuse). A job's CPU is the CPU of its subtree; a
// tick that reads more CPU than the last one is progress.

const (
	// jobNoticeAfter is how long a job may make no progress before its seat is
	// asked whether it is still needed.
	jobNoticeAfter = 30 * time.Minute
	// jobEscalateAfter is how long after that notice a job with still no progress
	// is escalated to the user.
	jobEscalateAfter = 30 * time.Minute
	// jobCommandRunes bounds the command text in a notice or an escalate.
	jobCommandRunes = 120
	// jobStartTolerance is how far apart two computed starts of one pid may be and
	// still be the same job: the whole-second etime moves a start by one second.
	jobStartTolerance = 2 * time.Second
)

// jobKey is the identity of one job.
type jobKey struct {
	seat    string
	pid     int
	started time.Time
}

// jobMark is the observer's memory of one job between ticks.
type jobMark struct {
	command string
	// cpu is the last CPU the job showed; a higher one is progress.
	cpu          time.Duration
	lastProgress time.Time
	// noticed is set only after the notice was typed; noticedAt is when.
	noticed   bool
	noticedAt time.Time
	// progressSinceNotice is set when progress comes after the notice. Then the
	// job is not escalated.
	progressSinceNotice bool
	escalated           bool
}

// markKey returns the key of the job with this seat, pid and computed start. It
// is the one place a mark is looked up. A mark of the same seat and pid whose
// start is within jobStartTolerance is the job: its key is returned unchanged, so
// the original start is kept. The closest such mark wins. Otherwise the job is new
// and its key is the start rounded to the second.
func (o *Seats) markKey(seat string, pid int, start time.Time) jobKey {
	var best jobKey
	bestGap := time.Duration(-1)
	for key := range o.jobs {
		if key.seat != seat || key.pid != pid {
			continue
		}
		gap := start.Sub(key.started)
		if gap < 0 {
			gap = -gap
		}
		if gap > jobStartTolerance {
			continue
		}
		if bestGap < 0 || gap < bestGap {
			best, bestGap = key, gap
		}
	}
	if bestGap >= 0 {
		return best
	}
	return jobKey{seat: seat, pid: pid, started: start.Round(time.Second)}
}

// trackJobs updates the marks of one seat's jobs and asks about those that make
// no progress. A job that is no longer in the tree is forgotten with its marks. A
// seat whose jobs were read is the only one whose marks change.
func (o *Seats) trackJobs(ctx context.Context, now time.Time, w seatWait, all []proc.Proc, jobs []proc.Proc, warnings *[]string) {
	seen := map[jobKey]bool{}
	for _, j := range jobs {
		key := o.markKey(w.seat, j.PID, now.Add(-j.Elapsed))
		seen[key] = true
		cpu := proc.SubtreeCPU(all, j.PID)
		m, ok := o.jobs[key]
		if !ok {
			// First sight: the progress clock starts now, not at the job's start.
			o.jobs[key] = &jobMark{command: j.Command, cpu: cpu, lastProgress: now}
			continue
		}
		m.command = j.Command
		// Growth over the last tick's CPU is progress. A child that exits takes
		// its CPU out of the subtree; the lower total is kept, so growth after it
		// counts.
		if cpu > m.cpu {
			m.lastProgress = now
			if m.noticed {
				m.progressSinceNotice = true
			}
		}
		m.cpu = cpu
		o.askAboutJob(ctx, now, key, m, w.pane, warnings)
	}
	for key := range o.jobs {
		if key.seat == w.seat && !seen[key] {
			delete(o.jobs, key)
		}
	}
}

// progressing returns the jobs of seat whose mark shows progress within
// jobNoticeAfter; a job with no mark yet counts. A job past that has its notice
// due or sent, and the seat no longer waits for it.
func (o *Seats) progressing(seat string, now time.Time, jobs []proc.Proc) []proc.Proc {
	var out []proc.Proc
	for _, j := range jobs {
		m, ok := o.jobs[o.markKey(seat, j.PID, now.Add(-j.Elapsed))]
		if ok && now.Sub(m.lastProgress) >= jobNoticeAfter {
			continue
		}
		out = append(out, j)
	}
	return out
}

// askAboutJob sends the one notice of a job that has made no progress for
// jobNoticeAfter, and then the one escalate, jobEscalateAfter after the notice,
// if it still makes no progress.
func (o *Seats) askAboutJob(ctx context.Context, now time.Time, key jobKey, m *jobMark, pane string, warnings *[]string) {
	if !m.noticed {
		if now.Sub(m.lastProgress) >= jobNoticeAfter {
			o.noticeJob(ctx, now, key, m, pane, warnings)
		}
		return
	}
	if !m.escalated && !m.progressSinceNotice && now.Sub(m.noticedAt) >= jobEscalateAfter {
		o.escalateJob(ctx, now, key, m, warnings)
	}
}

// noticeJob types the notice into the job's own seat pane. The input-line guard
// applies: a busy line types nothing and stores no mark, so the next tick retries.
// The mark is stored only after the text was typed.
func (o *Seats) noticeJob(ctx context.Context, now time.Time, key jobKey, m *jobMark, pane string, warnings *[]string) {
	screen, err := o.jobPanes.ReadANSI(ctx, pane, guardLines)
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s input line: %v", key.seat, pane, err))
		return
	}
	if !o.guard(screen) {
		return
	}
	text := fmt.Sprintf("anjir2: background job %d has made no progress for %d minutes: %s; is it still needed?",
		key.pid, int(jobNoticeAfter/time.Minute), truncateRunes(m.command, jobCommandRunes))
	if err := o.jobPanes.Prompt(ctx, pane, text); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s pane %s notice: %v", key.seat, pane, err))
		return
	}
	m.noticed = true
	m.noticedAt = now
}

// escalateJob tells the manager pane, in one line that asks for the user, the
// same way the disk rows report a condition that belongs to no task, and writes
// the job's one taskless escalate row. The manager line goes first: a failed line
// writes no row and stores no mark, so the next tick retries both alone. Once the
// line was sent the mark is stored, so a failed row (a warning) never repeats the
// escalate.
func (o *Seats) escalateJob(ctx context.Context, now time.Time, key jobKey, m *jobMark, warnings *[]string) {
	if o.manager == nil {
		o.warnOnce(warnings, "seat background job escalate: no manager pane to tell")
		return
	}
	pane, ok, err := o.manager.Pane()
	if err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat background job escalate: manager pane: %v", err))
		return
	}
	if !ok || pane == "" {
		o.warnOnce(warnings, "seat background job escalate: no manager pane to tell")
		return
	}
	body := escalateBody(key, now.Sub(m.lastProgress), m.command)
	if err := o.jobPanes.Notify(ctx, pane, "anjir2: needs you: "+body); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat background job escalate: %v", err))
		return
	}
	m.escalated = true
	o.writeEscalateRow(key, "needs you: "+body, warnings)
}

// escalateBody is the text of an escalate of a job, without the line's prefix. It
// names the seat, the pid, the idle time and the command, cut to jobCommandRunes.
func escalateBody(key jobKey, idle time.Duration, command string) string {
	return fmt.Sprintf("background job %d of the %s seat has made no progress for %s: %s; stop it or say it is still needed",
		key.pid, key.seat, formatDuration(idle), truncateRunes(command, jobCommandRunes))
}

// writeEscalateRow writes the one taskless escalate row of a job. It is written
// the way the executor writes a taskless escalate (task "", kind "escalate"). A
// nil recorder writes nothing; a failed write is a warning.
func (o *Seats) writeEscalateRow(key jobKey, line string, warnings *[]string) {
	if err := o.writeTasklessRow("escalate", line); err != nil {
		o.warnOnce(warnings, fmt.Sprintf("seat %s background job escalate row: %v", key.seat, err))
	}
}

// writeTasklessRow is the one row writer of the seat observer: a ledger event with
// task "" and the given kind, the way the executor writes a taskless row. A nil
// recorder writes nothing. The caller decides what a failed write means.
func (o *Seats) writeTasklessRow(kind, line string) error {
	if o.jobRows == nil {
		return nil
	}
	return o.jobRows.AddEvent("", kind, line)
}

// truncateRunes truncates a string to at most n runes. It is the same rule as the
// loop's copy, kept here so the seat package imports nothing above it.
func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// formatDuration renders a duration for a ledger row or a manager line, rounded
// to the second and never negative. It is the same rule as the loop's copy.
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	return d.Round(time.Second).String()
}
