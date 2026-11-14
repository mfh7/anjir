package config_test

import "testing"

// TestLoadRemote: origin when the key is absent, the value as written otherwise.
func TestLoadRemote(t *testing.T) {
	p, err := loadStall(t, "")
	if err != nil || p.Remote != "origin" {
		t.Fatalf("absent key: Remote = %q, %v; want origin", p.Remote, err)
	}
	p, err = loadStall(t, "remote = \"upstream\"\n")
	if err != nil || p.Remote != "upstream" {
		t.Fatalf("remote = upstream: got %q, %v", p.Remote, err)
	}
}
