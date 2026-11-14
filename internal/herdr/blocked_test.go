package herdr

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const blockedBody = `{"error":{"code":"agent_blocked","message":"agent w8:p1 is blocked and requires interactive input"},"id":"cli:agent:prompt"}`

func TestPromptBlockedDetection(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		blocked bool
	}{
		{"exact body", errors.New("herdr: " + blockedBody), true},
		{"body with trailing text", errors.New("herdr: " + blockedBody + " trailing words"), true},
		{"other code, message names agent_blocked", errors.New(`herdr: {"error":{"code":"pane_send_failed","message":"agent_blocked"},"id":"x"}`), false},
		{"plain text with the words", errors.New("herdr: agent_blocked: agent is blocked"), false},
		{"clipped body", errors.New("herdr: " + blockedBody[:60] + "…"), false},
		{"malformed body", errors.New(`herdr: {"error":{"code":"agent_blocked"`), false},
		{"no error object", errors.New(`herdr: {"code":"agent_blocked"}`), false},
		{"code with extra characters", errors.New(`herdr: {"error":{"code":"agent_blocked_x","message":"m"}}`), false},
		{"other error", errors.New("herdr: connection refused"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := newFake(t, reply{err: tt.err})
			err := c.Prompt(context.Background(), "p1", "hello")
			if err == nil {
				t.Fatal("Prompt returned nil")
			}
			if got := errors.Is(err, ErrAgentBlocked); got != tt.blocked {
				t.Errorf("errors.Is(ErrAgentBlocked) = %v, want %v (%v)", got, tt.blocked, err)
			}
			if want := "agent prompt: " + tt.err.Error(); err.Error() != want {
				t.Errorf("error text = %q, want %q", err.Error(), want)
			}
			if !errors.Is(err, tt.err) {
				t.Errorf("the original error is not wrapped: %v", err)
			}
		})
	}
}

func TestPromptBlockedKeepsOriginalText(t *testing.T) {
	c, _ := newFake(t, reply{err: errors.New("herdr: " + blockedBody)})
	err := c.Prompt(context.Background(), "p1", "x")
	if !errors.Is(err, ErrAgentBlocked) || !strings.Contains(err.Error(), "is blocked and requires interactive input") {
		t.Fatalf("err = %v", err)
	}
}
