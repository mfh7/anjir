package herdr

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"
)

// eventLine builds one subscription event line from a kind and its data.
func eventLine(kind string, data map[string]any) string {
	b, err := json.Marshal(map[string]any{"event": kind, "data": data})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// validScroll is a PaneScrollInfo with every required field.
func validScroll() map[string]any {
	return map[string]any{
		"offset_from_bottom":     3,
		"max_offset_from_bottom": 9,
		"viewport_rows":          24,
	}
}

// validRead is a PaneReadResult with every required field.
func validRead() map[string]any {
	return map[string]any{
		"pane_id":      "p",
		"workspace_id": "w",
		"tab_id":       "t",
		"source":       "visible",
		"format":       "text",
		"text":         "x",
		"revision":     7,
		"truncated":    false,
	}
}

// TestVerifyNestedRequiredFields is the reviewer's regression test: a nested
// object that is present but empty is not a valid PaneScrollInfo or
// PaneReadResult, so the event is dropped, not delivered.
func TestVerifyNestedRequiredFields(t *testing.T) {
	for _, line := range []string{
		`{"event":"pane.scroll_changed","data":{"pane_id":"p","workspace_id":"w","scroll":{}}}`,
		`{"event":"pane.output_matched","data":{"pane_id":"p","matched_line":"x","read":{}}}`,
	} {
		t.Run(line, func(t *testing.T) {
			s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
				writeOK(conn)
				conn.Write([]byte(line + "\n"))
				writeEvent(conn, EventAgentStatusChanged, map[string]any{"pane_id": "sentinel", "workspace_id": "w", "agent_status": "idle"})
				<-s.stop
			})
			c := newEventClient(s)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			ch, err := c.Subscribe(ctx, EventAgentStatusChanged+":p")
			if err != nil {
				t.Fatal(err)
			}
			select {
			case ev := <-ch:
				if ev.PaneID != "sentinel" {
					t.Errorf("malformed event delivered: %+v; Dropped=%d", ev, c.Dropped())
				}
				if c.Dropped() != 1 {
					t.Errorf("Dropped=%d, want 1", c.Dropped())
				}
			case <-ctx.Done():
				t.Fatal("no event")
			}
		})
	}
}

// TestSubscribeNestedRequiredFields checks the required fields of the nested
// objects one by one: a missing field or a wrong type drops the event, a
// complete object with extra unknown fields is delivered.
func TestSubscribeNestedRequiredFields(t *testing.T) {
	scrollFields := []string{"offset_from_bottom", "max_offset_from_bottom", "viewport_rows"}
	readFields := []string{"pane_id", "workspace_id", "tab_id", "source", "format", "text", "revision", "truncated"}

	// without returns a copy of base with one field removed.
	without := func(base map[string]any, field string) map[string]any {
		out := make(map[string]any, len(base))
		for k, v := range base {
			if k != field {
				out[k] = v
			}
		}
		return out
	}
	// with returns a copy of base with one field replaced.
	with := func(base map[string]any, field string, value any) map[string]any {
		out := make(map[string]any, len(base))
		for k, v := range base {
			out[k] = v
		}
		out[field] = value
		return out
	}

	type tc struct {
		name string
		line string
		drop bool
	}
	var cases []tc
	for _, f := range scrollFields {
		cases = append(cases, tc{
			name: "scroll missing " + f,
			line: eventLine(EventScrollChanged, map[string]any{
				"pane_id": "p", "workspace_id": "w", "scroll": without(validScroll(), f),
			}),
			drop: true,
		})
	}
	for _, f := range readFields {
		cases = append(cases, tc{
			name: "read missing " + f,
			line: eventLine(EventOutputMatched, map[string]any{
				"pane_id": "p", "matched_line": "x", "read": without(validRead(), f),
			}),
			drop: true,
		})
	}
	// Wrong types: a string where a number is required, a number where a
	// string is required, a string where a boolean is required.
	for _, f := range scrollFields {
		cases = append(cases, tc{
			name: "scroll " + f + " as string",
			line: eventLine(EventScrollChanged, map[string]any{
				"pane_id": "p", "workspace_id": "w", "scroll": with(validScroll(), f, "3"),
			}),
			drop: true,
		})
	}
	cases = append(cases,
		tc{
			name: "read revision as string",
			line: eventLine(EventOutputMatched, map[string]any{
				"pane_id": "p", "matched_line": "x", "read": with(validRead(), "revision", "7"),
			}),
			drop: true,
		},
		tc{
			name: "read pane_id as number",
			line: eventLine(EventOutputMatched, map[string]any{
				"pane_id": "p", "matched_line": "x", "read": with(validRead(), "pane_id", 1),
			}),
			drop: true,
		},
		tc{
			name: "read truncated as string",
			line: eventLine(EventOutputMatched, map[string]any{
				"pane_id": "p", "matched_line": "x", "read": with(validRead(), "truncated", "false"),
			}),
			drop: true,
		},
		tc{
			name: "read source outside the enum",
			line: eventLine(EventOutputMatched, map[string]any{
				"pane_id": "p", "matched_line": "x", "read": with(validRead(), "source", "bogus"),
			}),
			drop: true,
		},
		tc{
			name: "read format outside the enum",
			line: eventLine(EventOutputMatched, map[string]any{
				"pane_id": "p", "matched_line": "x", "read": with(validRead(), "format", "bogus"),
			}),
			drop: true,
		},
		tc{
			name: "scroll as an array",
			line: eventLine(EventScrollChanged, map[string]any{
				"pane_id": "p", "workspace_id": "w", "scroll": []any{1, 2, 3},
			}),
			drop: true,
		},
		tc{
			name: "read as a string",
			line: eventLine(EventOutputMatched, map[string]any{
				"pane_id": "p", "matched_line": "x", "read": "x",
			}),
			drop: true,
		},
		tc{
			name: "valid scroll with extra fields",
			line: eventLine(EventScrollChanged, map[string]any{
				"pane_id": "p", "workspace_id": "w", "extra": true,
				"scroll": with(validScroll(), "unknown", "ignored"),
			}),
		},
		tc{
			name: "valid read with extra fields",
			line: eventLine(EventOutputMatched, map[string]any{
				"pane_id": "p", "matched_line": "x", "extra": true,
				"read": with(validRead(), "unknown", "ignored"),
			}),
		},
	)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := newEventServer(t, func(s *eventServer, conn net.Conn, req string) {
				writeOK(conn)
				conn.Write([]byte(c.line + "\n"))
				writeEvent(conn, EventAgentStatusChanged, map[string]any{
					"pane_id": "sentinel", "workspace_id": "w", "agent_status": "idle",
				})
				<-s.stop
			})
			client := newEventClient(s)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			ch, err := client.Subscribe(ctx, EventAgentStatusChanged+":p")
			if err != nil {
				t.Fatalf("Subscribe: %v", err)
			}
			select {
			case ev := <-ch:
				if c.drop {
					if ev.PaneID != "sentinel" {
						t.Fatalf("malformed event delivered: %+v", ev)
					}
					if got := client.Dropped(); got != 1 {
						t.Fatalf("Dropped = %d, want 1", got)
					}
					return
				}
				if ev.PaneID != "p" {
					t.Fatalf("valid event dropped: %+v; Dropped=%d", ev, client.Dropped())
				}
				if got := client.Dropped(); got != 0 {
					t.Fatalf("Dropped = %d, want 0", got)
				}
			case <-ctx.Done():
				t.Fatal("no event")
			}
		})
	}
}
