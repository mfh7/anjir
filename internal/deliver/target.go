package deliver

import "fmt"

// Settings reads ledger settings in one query, so the values are one
// consistent snapshot. *ledger.Ledger satisfies it. A key that is not set is
// missing from the map.
type Settings interface {
	Settings(keys ...string) (map[string]string, error)
}

// Keys returns the ledger settings that bind a seat's recorded socket: the
// socket path, the pane it was recorded in and the Claude session id.
func Keys(seat string) (socket, pane, session string) {
	return seat + ".socket", seat + ".socket-pane", seat + ".socket-session"
}

// TargetFor builds the Target of a seat from its ledger settings. A setting
// that is absent reads as empty, which rules the native path out.
func TargetFor(s Settings, repo, seat, pane, inboxDir string) (Target, error) {
	sock, sp, ss := Keys(seat)
	got, err := s.Settings(sock, sp, ss)
	if err != nil {
		return Target{}, fmt.Errorf("read the socket binding of %s: %w", seat, err)
	}
	return Target{
		Repo: repo, Seat: seat, Pane: pane, InboxDir: inboxDir,
		Socket: got[sock], SocketPane: got[sp], SocketSession: got[ss],
	}, nil
}
