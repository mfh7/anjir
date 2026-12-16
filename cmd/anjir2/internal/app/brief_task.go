package app

import (
	"fmt"

	"github.com/mfh7/anjir/v2/internal/briefwrite"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// refuseBriefTask refuses a resume or a continue of a brief-writing task, by
// the kind of its stored request (spec AC-8): there is no stage to pick up, and
// a new call writes the brief again. The refusal changes nothing.
func refuseBriefTask(l *ledger.Ledger, id string) error {
	_, ok, err := briefwrite.TaskOut(l, id)
	if err != nil || !ok {
		return err
	}
	return fmt.Errorf("brief write: %s is a brief-writing task; there is no resume or continue for it: start a new call with anjir2 brief write, and close this task with anjir2 close %s \"<reason>\"", id, id)
}
