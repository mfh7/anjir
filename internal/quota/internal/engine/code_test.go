package engine

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

func TestParseShapeCode(t *testing.T) {
	p := provider(t, "zai")
	const thirtyTwo = "abcdefghijklmnopqrstuvwxyz012345"
	if len(thirtyTwo) != 32 {
		t.Fatalf("test code is %d characters, want 32", len(thirtyTwo))
	}
	cases := []struct {
		name string
		body string
		want string
	}{
		{"number", `{"code":429}`, "429"},
		{"number with punctuation", `{"code":-12.5}`, "-12.5"},
		{"string", `{"code":"rate_limited"}`, "rate_limited"},
		{"32 characters", `{"code":"` + thirtyTwo + `"}`, thirtyTwo},
		{"33 characters", `{"code":"` + thirtyTwo + `x"}`, ""},
		{"empty string", `{"code":""}`, ""},
		{"space", `{"code":"a b"}`, ""},
		{"escape character", `{"code":"a\u001bb"}`, ""},
		{"escaped newline", `{"code":"a\nb"}`, ""},
		{"non-ASCII letter", `{"code":"código"}`, ""},
		{"bool", `{"code":true}`, ""},
		{"null", `{"code":null}`, ""},
		{"object", `{"code":{"x":1}}`, ""},
		{"array", `{"code":["x"]}`, ""},
		{"absent", `{}`, ""},
		{"key Code", `{"Code":"429"}`, ""},
		{"list body", `[]`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(p, []byte(tc.body))
			if err == nil {
				t.Fatalf("Parse(%s) succeeded, want a shape error", tc.body)
			}
			if !errors.Is(err, httpget.ErrShape) {
				t.Fatalf("Parse(%s) error = %v, want ErrShape", tc.body, err)
			}
			if got := ShapeCode(err); got != tc.want {
				t.Errorf("ShapeCode(Parse(%s)) = %q, want %q", tc.body, got, tc.want)
			}
		})
	}

	// A code keeps the error text of today and never reads the message beside
	// it.
	_, plain := Parse(p, []byte(`{}`))
	_, err := Parse(p, []byte(`{"code":"E42","message":"provider secret message"}`))
	if err == nil || !errors.Is(err, httpget.ErrShape) {
		t.Fatalf("error with code = %v, want ErrShape", err)
	}
	if err.Error() != plain.Error() {
		t.Errorf("error text = %q, want today's %q", err, plain)
	}
	if got := ShapeCode(err); got != "E42" {
		t.Errorf("ShapeCode = %q, want E42", got)
	}
	if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "message") {
		t.Errorf("error text leaks another body field: %q", err)
	}

	// A syntax error stays as today and carries no code.
	_, err = Parse(p, []byte(`{"code":"E42",`))
	var se *json.SyntaxError
	if !errors.As(err, &se) || errors.Is(err, httpget.ErrShape) {
		t.Fatalf("syntax error = %v, want a *json.SyntaxError that is not ErrShape", err)
	}
	if got := ShapeCode(err); got != "" {
		t.Errorf("ShapeCode(syntax error) = %q, want empty", got)
	}

	// A good body with a code gives no error.
	good := provider(t, "openai")
	ws, err := Parse(good, []byte(`{"code":"E42","rate_limit":{"primary_window":{"used_percent":7}}}`))
	if err != nil || len(ws) != 1 || ws[0].UsedPct != 7 {
		t.Errorf("Parse(good body with code) = %+v, %v; want one window of 7%%", ws, err)
	}
}
