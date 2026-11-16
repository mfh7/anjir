package main

import (
	"context"
	"strings"
	"testing"
)

func TestStopCmdNeedsIDAndReason(t *testing.T) {
	cases := [][]string{
		{},
		{"T-1"},
		{"", "why"},
		{"T-1", ""},
	}
	for _, args := range cases {
		err := cmdStop(context.Background(), args)
		if err == nil || !strings.Contains(err.Error(), "usage: anjir2 stop") {
			t.Errorf("cmdStop(%q) = %v, want the usage error", args, err)
		}
	}
}
