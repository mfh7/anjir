package quota

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
)

// Reader reads one lane's remaining capacity. checked is false when the reader
// has no check configured for the lane, and a read that fails is an error.
// Checker is the command-backed reader.
type Reader interface {
	Read(ctx context.Context, lane config.Lane) (Reading, bool, error)
}

// Verdict is what one lane read says about the lane.
type Verdict int

const (
	// Unchecked means nothing was read: no reader, or a reader with no check
	// configured. A lane judged Unchecked is taken.
	Unchecked Verdict = iota
	// Readable means the lane's remaining percent was read and is above zero.
	Readable
	// Empty means the lane has 0 percent left.
	Empty
	// Unreadable means the read failed.
	Unreadable
	// Refused means the provider refused the lane's own login, HTTP 401 or
	// 403 (a *LoginRefusedError): the lane is skipped like one with no quota.
	Refused
)

// Judge reads one lane and says what the reading means. A nil reader, or one
// with no check configured, gives Unchecked and reads nothing. A failed read
// gives Unreadable and its error, or Refused for a *LoginRefusedError. The
// Reading comes back for Readable and Empty.
func Judge(ctx context.Context, r Reader, lane config.Lane) (Verdict, Reading, error) {
	if r == nil {
		return Unchecked, Reading{}, nil
	}
	reading, checked, err := r.Read(ctx, lane)
	if !checked {
		return Unchecked, Reading{}, nil
	}
	if RefusedStatus(err) != 0 {
		return Refused, Reading{}, err
	}
	if err != nil {
		return Unreadable, Reading{}, err
	}
	if reading.Percent == 0 {
		return Empty, reading, nil
	}
	return Readable, reading, nil
}

// Under is one lane a pick passed over because it is under its ask line, with
// the reading that said so. Line is the ask line the lane was judged by, 0 for
// a lane with no quota left, which is skipped at any line. Status is the HTTP
// status of a lane whose own login was refused, 0 otherwise.
type Under struct {
	Lane    config.Lane
	Reading Reading
	Line    int
	Status  int
}

// text is the skip reason of this lane, the same line a pick prints.
func (u Under) text() string {
	if u.Status != 0 {
		return fmt.Sprintf("%s/%s: %s", u.Lane.Harness, u.Lane.Model, RefusedText(u.Status))
	}
	if u.Reading.Inactive {
		return fmt.Sprintf("%s/%s: subscription not active", u.Lane.Harness, u.Lane.Model)
	}
	if u.Reading.Percent == 0 {
		return fmt.Sprintf("%s/%s: 0 percent left", u.Lane.Harness, u.Lane.Model)
	}
	return fmt.Sprintf("%s/%s: %d percent, under its ask line %d", u.Lane.Harness, u.Lane.Model, u.Reading.Percent, u.Line)
}

// UnderError is a pick that found no lane at or above its ask line: every lane
// it read is under its line, or has no quota left.
type UnderError struct{ Lanes []Under }

func (e *UnderError) Error() string {
	texts := make([]string, len(e.Lanes))
	for i, u := range e.Lanes {
		texts[i] = u.text()
	}
	return "quota: no lane at or above its ask line: " + strings.Join(texts, "; ")
}

// AllEmpty reports that every lane it names has 0 percent left or a refused
// own login, so no lane can run even with the user's answer.
func (e *UnderError) AllEmpty() bool {
	if len(e.Lanes) == 0 {
		return false
	}
	for _, u := range e.Lanes {
		if u.Reading.Percent > 0 {
			return false
		}
	}
	return true
}

// PickLane returns the first lane that is at or above its ask line, plus a skip
// reason for every lane it passed over and a warning for every lane whose quota
// could not be read. A lane with no reading is taken; a lane whose read fails is
// taken with a warning, so a broken check never refuses a launch. A lane with 0
// percent left, or whose own login was refused (Refused), is never taken. askBelow gives the ask line of a model; nil means
// 0 for every model, so nothing asks. With no reader every lane is assumed fine
// and the first lane is returned. When no lane is taken the error is an
// *UnderError naming every lane that was passed over.
func PickLane(ctx context.Context, r Reader, lanes []config.Lane, askBelow func(model string) int) (config.Lane, []string, []string, error) {
	if len(lanes) == 0 {
		return config.Lane{}, nil, nil, errors.New("quota: no lanes")
	}
	if r == nil {
		return lanes[0], nil, nil, nil
	}
	var skipped, warnings []string
	var under []Under
	for _, lane := range lanes {
		verdict, reading, readErr := Judge(ctx, r, lane)
		switch verdict {
		case Unchecked:
			return lane, skipped, warnings, nil
		case Unreadable:
			warnings = append(warnings, fmt.Sprintf("%s/%s: quota unreadable, launching anyway: %v", lane.Harness, lane.Model, readErr))
			return lane, skipped, warnings, nil
		}
		if verdict == Empty || verdict == Refused {
			u := Under{Lane: lane, Reading: reading, Status: RefusedStatus(readErr)}
			skipped = append(skipped, u.text())
			under = append(under, u)
			continue
		}
		line := 0
		if askBelow != nil {
			line = askBelow(lane.Model)
		}
		if reading.Percent < line {
			u := Under{Lane: lane, Reading: reading, Line: line}
			skipped = append(skipped, u.text())
			under = append(under, u)
			continue
		}
		return lane, skipped, warnings, nil
	}
	return config.Lane{}, skipped, warnings, &UnderError{Lanes: under}
}
