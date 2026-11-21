package main

import (
	"context"
	"reflect"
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

func TestStopArgs(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		outside bool
		rest    []string
	}{
		{"--outside first", []string{"--outside", "T-1", "why"}, true, []string{"T-1", "why"}},
		{"--outside middle", []string{"T-1", "--outside", "why"}, true, []string{"T-1", "why"}},
		{"--outside last", []string{"T-1", "why", "--outside"}, true, []string{"T-1", "why"}},
		{"absent", []string{"T-1", "why"}, false, []string{"T-1", "why"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			outside, rest, err := stopArgs(c.args)
			if err != nil {
				t.Fatalf("stopArgs(%q) = %v", c.args, err)
			}
			if outside != c.outside || !reflect.DeepEqual(rest, c.rest) {
				t.Fatalf("stopArgs(%q) = %v, %q; want %v, %q", c.args, outside, rest, c.outside, c.rest)
			}
		})
	}
	t.Run("unknown flag refused", func(t *testing.T) {
		if _, _, err := stopArgs([]string{"T-1", "--outisde", "why"}); err == nil || !strings.Contains(err.Error(), "usage: anjir2 stop") {
			t.Fatalf("stopArgs with an unknown flag = %v, want the usage error", err)
		}
	})
}
