package quota

import (
	"encoding/json"
	"strings"
	"time"
)

// Subscription account states. Unknown is never stored.
const (
	SubscriptionEnded        = "ended"
	SubscriptionActive       = "active"
	SubscriptionUnknown      = "unknown"
	SubscriptionNoticeHeader = "anjir2 subscription notice, for information only: lanes change only on the user's choice."
)

// SubscriptionState is the subscription.state JSON value.
type SubscriptionState struct {
	ReadAt   time.Time                     `json:"read_at"`
	Accounts map[string]SubscriptionStored `json:"accounts,omitempty"`
}

// SubscriptionStored is the stored state of one account: its last stored
// state and the state seen once that is not stored yet.
type SubscriptionStored struct {
	State   string `json:"state"`
	Pending string `json:"pending,omitempty"`
}

// DecodeSubscriptionState decodes the setting; a bad value is nothing stored.
func DecodeSubscriptionState(raw string) SubscriptionState {
	var st SubscriptionState
	if strings.TrimSpace(raw) == "" || json.Unmarshal([]byte(raw), &st) != nil {
		return SubscriptionState{}
	}
	for _, a := range st.Accounts {
		if !validSubscriptionState(a.State) || (a.Pending != "" && !validSubscriptionState(a.Pending)) {
			return SubscriptionState{}
		}
	}
	return st
}

// EncodeSubscriptionState renders st as the ledger value.
func EncodeSubscriptionState(st SubscriptionState) (string, error) {
	b, err := json.Marshal(st)
	return string(b), err
}

func validSubscriptionState(s string) bool { return s == SubscriptionEnded || s == SubscriptionActive }

// JudgeSubscriptions compares the rows with the stored state at readAt and
// returns the next stored state and the notice lines.
func JudgeSubscriptions(stored SubscriptionState, rows []SubscriptionAccount, readAt time.Time) (SubscriptionState, []string) {
	next := SubscriptionState{ReadAt: readAt, Accounts: map[string]SubscriptionStored{}}
	for n, a := range stored.Accounts {
		next.Accounts[n] = a
	}
	var lines []string
	for _, row := range rows {
		if !validSubscriptionState(row.State) {
			continue
		}
		acc, ok := next.Accounts[row.Name]
		if !ok {
			next.Accounts[row.Name] = SubscriptionStored{State: row.State}
			if row.State == SubscriptionEnded && len(row.Seats) > 0 {
				lines = append(lines, changeLine("subscription ended: ", row))
			} else if row.State == SubscriptionActive && row.Unused && !row.Doubt {
				lines = append(lines, "account not used: "+row.Name+": "+row.Advice)
			}
			continue
		}
		switch {
		case row.State == acc.State:
			acc.Pending = ""
		case row.State == acc.Pending:
			acc.State, acc.Pending = row.State, ""
			if row.State == SubscriptionEnded {
				lines = append(lines, changeLine("subscription ended: ", row))
			} else {
				lines = append(lines, changeLine("subscription active again: ", row))
			}
		default:
			acc.Pending = row.State
		}
		next.Accounts[row.Name] = acc
	}
	return next, lines
}

func changeLine(prefix string, row SubscriptionAccount) string {
	if len(row.Seats) == 0 {
		return prefix + row.Name + "; no seat uses it"
	}
	return prefix + row.Name + "; used by " + strings.Join(row.Seats, ", ")
}
