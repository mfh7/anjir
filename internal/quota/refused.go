package quota

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// LoginRefusedError is a lane read whose provider answered HTTP 401 or 403 to
// the lane's own login: the credential read is the harness's own built-in
// source or Claude home, neither a login borrowed through try_first, nor the
// own entry of a source that names try_first (pi's openai entry), nor a
// quota.toml table's credential (D-2147 b1).
type LoginRefusedError struct {
	// Status is the HTTP status, 401 or 403.
	Status int
	// Err is the read error as Read returns it otherwise.
	Err error
}

func (e *LoginRefusedError) Error() string { return e.Err.Error() }

func (e *LoginRefusedError) Unwrap() error { return e.Err }

// refused returns err as a *LoginRefusedError when it is an HTTP 401 or 403 of
// the lane's own login; any other error, and every error of a borrowed,
// try_first or table login, comes back as it is.
func (l laneCreds) refused(err error) error {
	var se *httpget.StatusError
	if l.borrowed != "" || l.first || l.table || !errors.As(err, &se) {
		return err
	}
	if se.Code != http.StatusUnauthorized && se.Code != http.StatusForbidden {
		return err
	}
	return &LoginRefusedError{Status: se.Code, Err: err}
}

// RefusedStatus is the HTTP status of a refused own login in err, 0 when err
// is no *LoginRefusedError.
func RefusedStatus(err error) int {
	var le *LoginRefusedError
	if errors.As(err, &le) {
		return le.Status
	}
	return 0
}

// RefusedText is the reason text of a refused own login, said after the lane:
// "not logged in (HTTP 401)".
func RefusedText(status int) string {
	return fmt.Sprintf("not logged in (HTTP %d)", status)
}
