package stopreq

import "testing"

func TestStopWord(t *testing.T) {
	cases := []struct {
		goos, signal, want string
	}{
		{"windows", "SIGTERM", "stop request"},
		{"windows", "SIGINT", "stop request"},
		{"darwin", "SIGTERM", "SIGTERM"},
		{"darwin", "SIGINT", "SIGINT"},
		{"linux", "SIGTERM", "SIGTERM"},
		{"linux", "SIGINT", "SIGINT"},
	}
	for _, c := range cases {
		if got := Word(c.goos, c.signal); got != c.want {
			t.Errorf("Word(%q, %q) = %q, want %q", c.goos, c.signal, got, c.want)
		}
	}
}
