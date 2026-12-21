package seathold

import "path/filepath"

// ClaudeHomeKey is the ledger setting that holds one seat's own Claude home,
// the folder its transcripts live in.
func ClaudeHomeKey(seat string) string { return "refresh." + seat + ".claude-home" }

// claudeHomeSetting is the ledger setting that holds the shared Claude home,
// the fallback under a seat's own one.
const claudeHomeSetting = "claude.home"

// ClaudeHomeFallback returns the shared Claude home: claude.home when it is
// set, non-empty and absolute, else defaultHome. A reader that resolves several
// seats calls it once per tick and passes the result to every ClaudeHome call,
// so all seats of one tick use the same sample.
func ClaudeHomeFallback(s Settings, defaultHome string) (string, error) {
	h, ok, err := s.Setting(claudeHomeSetting)
	if err != nil {
		return "", err
	}
	if ok && h != "" && filepath.IsAbs(h) {
		return h, nil
	}
	return defaultHome, nil
}

// ClaudeHome returns the Claude home for one seat: the seat's own
// refresh.<seat>.claude-home when it is set, non-empty and absolute, else
// fallback. A ledger read error is returned unchanged.
func ClaudeHome(s Settings, seat, fallback string) (string, error) {
	h, ok, err := s.Setting(ClaudeHomeKey(seat))
	if err != nil {
		return "", err
	}
	if ok && h != "" && filepath.IsAbs(h) {
		return h, nil
	}
	return fallback, nil
}
