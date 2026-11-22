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
)

// Judge reads one lane and says what the reading means. A nil reader, or one
// with no check configured, gives Unchecked and reads nothing. A failed read
// gives Unreadable and its error. The Reading comes back for Readable and
// Empty.
func Judge(ctx context.Context, r Reader, lane config.Lane) (Verdict, Reading, error) {
	if r == nil {
		return Unchecked, Reading{}, nil
	}
	reading, checked, err := r.Read(ctx, lane)
	if !checked {
		return Unchecked, Reading{}, nil
	}
	if err != nil {
		return Unreadable, Reading{}, err
	}
	if reading.Percent == 0 {
		return Empty, reading, nil
	}
	return Readable, reading, nil
}

// PickLane returns the first lane that clears the threshold, plus a skip reason
// for every lane it passed over and a warning for every lane whose quota could
// not be read. A lane with no reading is taken; a lane whose read fails is
// taken with a warning, so a broken check never refuses a launch. With no
// reader every lane is assumed fine and the first lane is returned.
func PickLane(ctx context.Context, r Reader, lanes []config.Lane, threshold int) (config.Lane, []string, []string, error) {
	if len(lanes) == 0 {
		return config.Lane{}, nil, nil, errors.New("quota: no lanes")
	}
	if r == nil {
		return lanes[0], nil, nil, nil
	}
	var skipped, warnings []string
	for _, lane := range lanes {
		verdict, reading, readErr := Judge(ctx, r, lane)
		switch verdict {
		case Unchecked:
			return lane, skipped, warnings, nil
		case Unreadable:
			warnings = append(warnings, fmt.Sprintf("%s/%s: quota unreadable, launching anyway: %v", lane.Harness, lane.Model, readErr))
			return lane, skipped, warnings, nil
		}
		if reading.Percent >= threshold {
			return lane, skipped, warnings, nil
		}
		skipped = append(skipped, fmt.Sprintf("%s/%s: %d percent under %d", lane.Harness, lane.Model, reading.Percent, threshold))
	}
	return config.Lane{}, skipped, warnings, fmt.Errorf("quota: no lane at or above %d percent: %s", threshold, strings.Join(skipped, "; "))
}
