// Package httpget is the one GET helper the quota readers share.
package httpget

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	neturl "net/url"
	"time"
)

// maxBody is the largest response body Get accepts.
const maxBody = 1 << 20

// timeout is the client timeout when the caller passes no client (v1 get_json).
const timeout = 15 * time.Second

// StatusError is a non-2xx response.
type StatusError struct{ Code int }

func (e *StatusError) Error() string { return fmt.Sprintf("HTTP %d", e.Code) }

// ErrShape is what a reader wraps when a 2xx body is not the shape it parses
// (v1's QuotaError with reason "parse").
var ErrShape = errors.New("response is not the expected shape")

// timeoutError reports a request that ran out of time. Its text is fixed, so it
// cannot carry a header value or a Location header.
type timeoutError struct{}

func (timeoutError) Error() string { return "request timed out" }

func (timeoutError) Timeout() bool { return true }

func (timeoutError) Temporary() bool { return true }

// requestError replaces the error of a failed round trip. The client's own error
// can quote a Location header (net/http parses it before the redirect check),
// so only its class survives: a deadline or a net timeout stays a timeout,
// everything else becomes a plain failure.
func requestError(url string, err error) error {
	var x error
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		x = context.DeadlineExceeded
	default:
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			x = timeoutError{}
		} else {
			x = errors.New("request failed")
		}
	}
	return &neturl.Error{Op: "Get", URL: url, Err: x}
}

// Get sends one GET with a single request header and returns the body. A nil
// client uses one with a 15 second timeout. Get never follows a redirect: a 3xx
// is a *StatusError like any other non-2xx code. Neither the header value nor a
// Location header appears in an error.
func Get(ctx context.Context, c *http.Client, url, header, value string) ([]byte, error) {
	return GetHeaders(ctx, c, url, map[string]string{header: value})
}

// GetHeaders is Get with every header of the map set on the request, for the
// readers whose endpoint wants more than one. The same rules hold: a nil client
// uses one with a 15 second timeout, no redirect is followed, and no header
// value appears in an error.
func GetHeaders(ctx context.Context, c *http.Client, url string, headers map[string]string) ([]byte, error) {
	if c == nil {
		c = &http.Client{Timeout: timeout}
	}
	cc := *c
	cc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := cc.Do(req)
	if err != nil {
		return nil, requestError(url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &StatusError{Code: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBody {
		return nil, errors.New("response over 1 MiB")
	}
	return body, nil
}
