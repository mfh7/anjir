package config

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

// The [size] defaults: the line cap of one ticket's change and the line cap of
// a package, used when the project sets neither key.
const (
	DefaultMaxChangedLines = 600
	DefaultMaxPackageLines = 400
)

// Size is the [size] table: the line limits of a ticket and a package, and the
// paths that neither limit looks at.
type Size struct {
	MaxChangedLines int      `toml:"max_changed_lines"`
	MaxPackageLines int      `toml:"max_package_lines"`
	Exclude         []string `toml:"exclude"`
}

// checkSize refuses an unknown key in [size], applies the two default caps and
// checks the exclude globs. A cap of 0 means off.
func checkSize(p *Project, md toml.MetaData, path string, uk *unknownKeys) error {
	for _, k := range md.Undecoded() {
		if len(k) >= 2 && k[0] == "size" {
			if err := uk.note(fmt.Sprintf("unknown key %q in [size] in %s: it takes max_changed_lines, max_package_lines or exclude", k[len(k)-1], path)); err != nil {
				return err
			}
		}
	}
	switch {
	case !md.IsDefined("size", "max_changed_lines"):
		p.Size.MaxChangedLines = DefaultMaxChangedLines
	case p.Size.MaxChangedLines < 0:
		return fmt.Errorf("[size] max_changed_lines in %s must be 0 (off) or a positive number of lines, got %d", path, p.Size.MaxChangedLines)
	}
	switch {
	case !md.IsDefined("size", "max_package_lines"):
		p.Size.MaxPackageLines = DefaultMaxPackageLines
	case p.Size.MaxPackageLines < 0:
		return fmt.Errorf("[size] max_package_lines in %s must be 0 (off) or a positive number of lines, got %d", path, p.Size.MaxPackageLines)
	}
	// No built-in exclude list: nil means no exclusion, and an explicit empty
	// list means the same.
	if md.IsDefined("size", "exclude") {
		if p.Size.Exclude == nil {
			p.Size.Exclude = []string{}
		}
		if err := checkFileGlobs("size.exclude", p.Size.Exclude); err != nil {
			return err
		}
	}
	return nil
}

// TicketLineCap returns the line cap of one ticket's change. 0 means off.
func (p Project) TicketLineCap() int { return p.Size.MaxChangedLines }

// PackageLineCap returns the line cap of one package. 0 means off.
func (p Project) PackageLineCap() int { return p.Size.MaxPackageLines }

// SizeExcluded reports whether path matches a [size] exclude glob. An empty or
// nil list matches nothing.
func (p Project) SizeExcluded(path string) bool {
	return PathsMatch(p.Size.Exclude, []string{path})
}
