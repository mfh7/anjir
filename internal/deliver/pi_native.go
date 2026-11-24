package deliver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/herdr"
)

// PiDirEnv names the Pi socket directory when it is set and not empty. The
// sending anjir2 and the target Pi session read the same rule: this value when
// it is set, and <home>/.anjir2/pi otherwise (PiSocketDir). Only the receiver
// creates the default directory; a sender never does.
const PiDirEnv = "ANJIR2_PI_SOCKET_DIR"

// piEndpointMaxBytes is the receiver's ENDPOINT_MAX_BYTES: a unix socket path
// is about 104 bytes on macOS, so a longer endpoint is one the receiver would
// not have listened on.
const piEndpointMaxBytes = 100

// piBinding is the Pi native binding of one pane: the socket the receiver of
// that pane's Pi session listens on.
type piBinding struct {
	Endpoint    string
	Pane        string
	TerminalID  string
	SessionFile string
}

// piRefusalCause is why a Pi binding is not usable. Only a default socket
// directory that is not there, or an endpoint that is not there, takes a cure:
// the receiver creates the default directory and listens on the endpoint. A
// pane herdr binds to no Pi session takes the herdr integration cure instead.
type piRefusalCause int

const (
	piBindingUsable piRefusalCause = iota
	piBindingMissing
	piBindingNoSession
	piBindingOther
)

// piBindingCause names the cause of a failed check from the error itself: a
// directory that is not there and an endpoint that is not there are both
// fs.ErrNotExist, whatever their reason text says.
func piBindingCause(err error) piRefusalCause {
	if errors.Is(err, fs.ErrNotExist) {
		return piBindingMissing
	}
	return piBindingOther
}

// piDirCause names the cause of a socket directory that is not usable. A
// directory that is not there is a refusal with the receiver cure only when it
// is the default one: the receiver creates that path and never one the
// environment names, which is the user's to create.
func piDirCause(err error, fromEnv bool) piRefusalCause {
	cause := piBindingCause(err)
	if cause == piBindingMissing && fromEnv {
		return piBindingOther
	}
	return cause
}

// piCure is the remedy for a Pi socket directory or endpoint that is not
// there: the receiver that creates the directory and listens on the endpoint.
func piCure(seat string) string {
	return fmt.Sprintf("(install the receiver with `anjir2 install pi`, then restart the pi session in the %s pane)", seat)
}

// piSessionCure is the remedy for a Pi pane herdr binds to no session file:
// herdr's Pi agent integration is what records it. Unverified: a Pi pane
// without that integration is what this case describes, but it was not
// observed, because the trial ran with the integration installed.
func piSessionCure(seat string) string {
	return fmt.Sprintf("(run `herdr integration install pi`, then restart the pi session in the %s pane)", seat)
}

// PiQueueTarget is one resolved Pi native target of a queued message: the
// session file the delivery id is scoped to, and the binding the send uses.
type PiQueueTarget struct {
	// SessionFile is the Pi session file of the pane, cleaned as the receiver
	// cleans it.
	SessionFile string
	b           piBinding
}

// PiQueueBindingFor resolves the Pi native target of pane from the pane session
// the caller already read. It is piBindingFor with the session file named for
// the caller, so the queue drain can scope the delivery id to the session it is
// about to reach. The reason is empty when the target is usable.
func PiQueueBindingFor(ps herdr.PaneSession, pane string) (PiQueueTarget, string) {
	b, why, _ := piBindingFor(ps, nil, pane)
	if why != "" {
		return PiQueueTarget{}, why
	}
	return PiQueueTarget{SessionFile: b.SessionFile, b: b}, ""
}

// Send delivers text with the caller's reserved delivery id: one frame, one
// ack, no fresh id. A production caller passes ResolvePiTarget first; this
// method only sends to the endpoint of the snapshot the target was built from. A nil error means the receiver acked it. An error for which
// PiMayHaveArrived is true means the frame may have reached the receiver: the
// caller must not type, resend or fall back. Any other error means nothing
// reached the receiver.
func (t PiQueueTarget) Send(ctx context.Context, text, deliveryID string) error {
	return sendPiSocket(ctx, t.b.Endpoint, deliveryID, text)
}

// PiMayHaveArrived reports whether err means the frame may have reached the
// receiver.
func PiMayHaveArrived(err error) bool {
	var late *mayHaveArrived
	return errors.As(err, &late)
}

// PiQueueDeliveryID returns the stable delivery id of one queued message: the
// same row of the same queue in the same Pi session always gets the same id, so
// a durable record of an attempt names exactly one delivery. scope is the
// queue's identity, the repository root; a different scope, row or session is a
// different delivery.
func PiQueueDeliveryID(scope string, row int64, sessionFile string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("anjir2-pi-queue-v1\n%s\n%d\n%s", scope, row, sessionFile)))
	return "anjir2-q-" + hex.EncodeToString(sum[:16])
}

// PiNative sends text to the Pi session of pane through the session's own
// socket when pane is a Pi target this process may reach.
//
// It is the one native decision and send of both call paths: Deliver (say and
// the seat notifier) and the seat route of the owned herdr client (task
// results and watchdog nudges). It reports true when the receiver acked the
// delivery, so the caller must type nothing and send nothing else. false with
// a nil error means the pane is not a Pi target, or the verified binding
// refused before a byte: the caller's own path applies. An error means the
// attempt may have reached the receiver: the caller must not type, resend or
// fall back.
//
// The caller has already checked that pane belongs to the repository and has no
// message waiting in the seat queue. Every production send passes
// ResolvePiTarget first, so a public pane id, an alias or an unproven process
// never authorizes a dial.
func PiNative(ctx context.Context, p Panes, pane, text string) (bool, error) {
	ps, psErr := p.PaneSession(ctx, pane)
	if psErr != nil || !ps.Exists || ps.Agent != "pi" {
		return false, nil
	}
	target, why := ResolvePiTarget(ctx, p, ps, pane)
	if why != "" {
		return false, nil
	}
	err := sendPiNative(ctx, target.b, text)
	if err == nil {
		return true, nil
	}
	var late *mayHaveArrived
	if errors.As(err, &late) {
		return false, err
	}
	return false, nil
}

// piBindingFor returns the Pi native binding of pane, the reason there is
// none, and the cause of that reason. Every unknown or unprovable value blocks:
// an unreadable home, an unsafe socket directory, a pane that is not a Pi
// session, a session file that is not an absolute path, a terminal id herdr
// does not report, an endpoint over the unix path limit, and an endpoint that
// is not a private socket of this user. It issues no herdr command: it is the
// pure endpoint and directory check of a snapshot the caller already holds.
func piBindingFor(ps herdr.PaneSession, psErr error, pane string) (piBinding, string, piRefusalCause) {
	if pane == "" {
		return piBinding{}, "the pane is empty", piBindingOther
	}
	dir, dirFromEnv, err := piSocketDir()
	if err != nil {
		return piBinding{}, err.Error(), piBindingOther
	}
	if err := checkPiDir(dir); err != nil {
		return piBinding{}, "the Pi socket directory is not usable: " + err.Error(), piDirCause(err, dirFromEnv)
	}
	switch {
	case psErr != nil:
		return piBinding{}, "herdr could not read the pane session: " + psErr.Error(), piBindingOther
	case !ps.Exists:
		return piBinding{}, "herdr does not know the pane", piBindingOther
	case ps.Agent != "pi":
		return piBinding{}, fmt.Sprintf("the pane holds agent %q, not pi", ps.Agent), piBindingOther
	case ps.SessionPath == "":
		return piBinding{}, "herdr reports no Pi session file for the pane", piBindingNoSession
	}
	file, err := normalizeSessionFile(ps.SessionPath)
	if err != nil {
		return piBinding{}, err.Error(), piBindingOther
	}
	if err := checkPiTerminal(ps.TerminalID); err != nil {
		return piBinding{}, err.Error(), piBindingOther
	}
	endpoint, err := piEndpoint(dir, ps.TerminalID, file)
	if err != nil {
		return piBinding{}, err.Error(), piBindingOther
	}
	if err := checkPiEndpoint(endpoint); err != nil {
		return piBinding{}, err.Error(), piBindingCause(err)
	}
	return piBinding{Endpoint: endpoint, Pane: pane, TerminalID: ps.TerminalID, SessionFile: file}, "", piBindingUsable
}

// normalizeSessionFile is the receiver's resolve(): the path must be absolute,
// and it is cleaned lexically, so the sender and the receiver hash the same
// string. Symbolic links are not resolved, as on the receiver's side.
func normalizeSessionFile(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("the Pi session file %q is not an absolute path", path)
	}
	return filepath.Clean(path), nil
}

// piEndpoint is the receiver's endpointFor: p- plus the first 16 hex characters
// of sha256("anjir2-pi-native-v2\n" + terminalID + "\n" + sessionFile), in dir.
// The terminal and the session are the verified binding; a public or canonical
// pane string never enters the hash, so aliases and a moved pane id reach one
// endpoint and two terminals sharing a session reach two. A path over the unix
// limit is refused, because the receiver would not have listened there.
func piEndpoint(dir, terminalID, sessionFile string) (string, error) {
	sum := sha256.Sum256([]byte("anjir2-pi-native-v2\n" + terminalID + "\n" + sessionFile))
	path := filepath.Join(dir, "p-"+hex.EncodeToString(sum[:])[:16]+".sock")
	if len(path) > piEndpointMaxBytes {
		return "", fmt.Errorf("the Pi endpoint %s is over the %d-byte unix path limit", path, piEndpointMaxBytes)
	}
	return path, nil
}

// sendPiNative is the one native send of both call paths: one fresh opaque id
// per logical attempt, one frame, one ack, no retry.
func sendPiNative(ctx context.Context, b piBinding, text string) error {
	id, err := newDeliveryID()
	if err != nil {
		return err
	}
	return sendPiSocket(ctx, b.Endpoint, id, text)
}

// newDeliveryID returns one opaque id for one delivery attempt. The receiver
// dedupes on it, so it must never repeat: a repeated id would be acked without
// injecting the message a second time.
func newDeliveryID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("deliver: no delivery id: %w", err)
	}
	return "anjir2-" + hex.EncodeToString(b[:]), nil
}
