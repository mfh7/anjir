package config

// unknownKeySuffix is appended to an unknown-key message by Load and
// LoadForRead, not by the checks.
const unknownKeySuffix = "; an anjir2 older than this project.toml does not know the key: update anjir2"

// UnknownKeyError is a project.toml table key this binary does not know.
type UnknownKeyError struct{ Msg string }

func (e *UnknownKeyError) Error() string { return e.Msg }

// unknownKeys collects unknown-key messages for a lenient load. A nil
// collector makes a check return the error at once.
type unknownKeys struct{ msgs []string }

// note records msg and returns nil, or returns the error when u is nil.
func (u *unknownKeys) note(msg string) error {
	if u == nil {
		return &UnknownKeyError{Msg: msg}
	}
	u.msgs = append(u.msgs, msg)
	return nil
}
