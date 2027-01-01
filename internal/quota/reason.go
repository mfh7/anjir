package quota

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// Reason maps an error to the token of v1's reason vocabulary (REASONS and
// reason_of in quota_lib.py), plus no-reader, login-expired, not-subscribed and
// api-key. It never returns error text, so a line cannot leak a credential.
func Reason(err error) string {
	var se *httpget.StatusError
	var ne net.Error
	var ue *url.Error
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	switch {
	case errors.As(err, &se):
		return fmt.Sprintf("HTTP %d", se.Code)
	case errors.Is(err, ErrNoKey):
		return "no-key"
	case errors.Is(err, ErrLoginExpired):
		return "login-expired"
	case errors.Is(err, ErrNotSubscribed):
		return "not-subscribed"
	case errors.Is(err, ErrAPIKey):
		return "api-key"
	case errors.Is(err, ErrNoReader):
		return "no-reader"
	// The file cases come before the transport cases: a missing or unreadable
	// credential file is an *fs.PathError, and the syscall.Errno inside it has
	// Timeout and Temporary, so it satisfies net.Error and would otherwise read
	// as "network". A real transport error carries ECONNREFUSED or ETIMEDOUT in
	// a *net.OpError and never matches fs.ErrNotExist, so no network row moves.
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrPermission):
		return "config"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return "timeout"
	case errors.As(err, &ue), errors.As(err, &ne):
		return "network"
	case errors.As(err, &syn), errors.As(err, &typ), errors.Is(err, httpget.ErrShape):
		return "parse"
	}
	return "error"
}
