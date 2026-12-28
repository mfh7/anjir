package config

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// defaultStoppedScratchDays is how long a stopped task keeps its scratch folder
// when stopped_scratch_days is absent.
const defaultStoppedScratchDays = 7

// defaultMaxScratchGB is the temporary folder limit of a repository when
// max_scratch_gb is absent.
const defaultMaxScratchGB = 20

// checkStoppedScratchDays applies stopped_scratch_days: 7 days when absent, 0
// turns the age rule off, and 0 to 1000 is accepted.
func checkStoppedScratchDays(p *Project, md toml.MetaData) error {
	switch {
	case !md.IsDefined("stopped_scratch_days"):
		p.StoppedScratchDays = defaultStoppedScratchDays
	case p.StoppedScratchDays < 0 || p.StoppedScratchDays > 1000:
		return fmt.Errorf("stopped_scratch_days must be between 0 and 1000, got %d", p.StoppedScratchDays)
	}
	return nil
}

// checkMaxScratchGB applies max_scratch_gb: 20 GiB when absent, 0 turns the
// size rule off, and 0 to 1000 is accepted.
func checkMaxScratchGB(p *Project, md toml.MetaData) error {
	switch {
	case !md.IsDefined("max_scratch_gb"):
		p.MaxScratchGB = defaultMaxScratchGB
	case p.MaxScratchGB < 0 || p.MaxScratchGB > 1000:
		return fmt.Errorf("max_scratch_gb must be between 0 and 1000, got %d", p.MaxScratchGB)
	}
	return nil
}
