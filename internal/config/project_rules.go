package config

// ProjectRule is one [rules.<id>] table of .anjir2/project.toml: a rule the
// repository gives its own seats. Locking is the user's, so there is no locked
// key here.
type ProjectRule struct {
	// Seats is "all" or a comma-separated list of seat names, as in rules.toml.
	Seats       string `toml:"seats"`
	Words       string `toml:"words"`
	Text        string `toml:"text,omitempty"`
	Translation string `toml:"translation,omitempty"`
	Source      string `toml:"source,omitempty"`
}
