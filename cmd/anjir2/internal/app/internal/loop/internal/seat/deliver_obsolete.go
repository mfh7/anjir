package seat

import (
	"fmt"
	"time"
)

// WithQueueObsolete drops a queued message at delivery time instead of typing
// it (D-566). f reports whether the text is stale, for example a stop notice of
// a task that is no longer stopped; the drain marks such a row delivered and
// takes the next one. A nil f, the default, delivers every row as before.
func (o *Seats) WithQueueObsolete(f func(text string) bool) {
	o.queueObsolete = f
}

// dropObsolete marks, delivered, each pending row of one seat that
// queueObsolete calls stale, lowest id first, and returns the rows that are
// left. done is true when the seat's tick is used up: no row is left, or a mark
// failed, which is one warning and leaves that row and every later one in the
// queue. Nothing is typed here.
func (o *Seats) dropObsolete(now time.Time, s Seat, msgs []QueuedMessage, warnings *[]string) (left []QueuedMessage, done bool) {
	for {
		if len(msgs) == 0 {
			return nil, true
		}
		low := 0
		for i := 1; i < len(msgs); i++ {
			if msgs[i].ID < msgs[low].ID {
				low = i
			}
		}
		if !o.queueObsolete(msgs[low].Text) {
			return msgs, false
		}
		if err := o.queue.MarkPaneMessageDelivered(msgs[low].ID, now); err != nil {
			o.warnOnce(warnings, fmt.Sprintf("seat %s queued message %d: %v", s.Name, msgs[low].ID, err))
			return nil, true
		}
		rest := make([]QueuedMessage, 0, len(msgs)-1)
		rest = append(rest, msgs[:low]...)
		msgs = append(rest, msgs[low+1:]...)
	}
}
