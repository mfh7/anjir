package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// seed builds a repository whose ledger holds tasks T-1..T-n (T-1 with two
// runs and events events) and closes it. The server reads it read-only.
func seed(t *testing.T, tasks, events int) (*Server, string) {
	t.Helper()
	repo := t.TempDir()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	for i := 1; i <= tasks; i++ {
		id, err := l.NewTask(fmt.Sprintf("task %d", i), "one-shot", fmt.Sprintf("anjir/T-%d", i))
		if err != nil {
			t.Fatalf("new task: %v", err)
		}
		if id != "T-1" {
			continue
		}
		runID, err := l.StartRun(id, "writer", "pi", "model-a", "pane-1", "actor-a")
		if err != nil {
			t.Fatalf("start run: %v", err)
		}
		if err := l.EndRun(runID, "done", "finished"); err != nil {
			t.Fatalf("end run: %v", err)
		}
		if _, err := l.StartRun(id, "reviewer", "claude", "model-b", "pane-2", ""); err != nil {
			t.Fatalf("start run: %v", err)
		}
		for j := 1; j <= events; j++ {
			if err := l.AddEvent(id, "dispatch", fmt.Sprintf("line %d", j)); err != nil {
				t.Fatalf("add event: %v", err)
			}
		}
	}
	if err := l.Close(); err != nil {
		t.Fatalf("close ledger: %v", err)
	}
	return &Server{Repo: repo, Version: "v-test"}, repo
}

// request serves one request against h with a loopback Host unless host is
// given.
func request(h http.Handler, method, target, host string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	if host == "" {
		req.Host = "127.0.0.1"
	} else {
		req.Host = host
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// decode decodes a response body into a generic object.
func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return got
}

// keys returns the sorted keys of m.
func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func wantKeys(t *testing.T, where string, m map[string]any, want ...string) {
	t.Helper()
	sort.Strings(want)
	if got := keys(m); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%s keys = %v, want %v", where, got, want)
	}
}

func TestHealth(t *testing.T) {
	s, _ := seed(t, 1, 0)
	rec := request(s.Handler(), "GET", "/v1/health", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	got := decode(t, rec)
	wantKeys(t, "health", got, "status", "version")
	if got["status"] != "ok" || got["version"] != "v-test" {
		t.Fatalf("health = %v", got)
	}
}

func TestTasksNewestFirst(t *testing.T) {
	s, _ := seed(t, 3, 0)
	rec := request(s.Handler(), "GET", "/v1/tasks", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	wantIDs := []string{"T-3", "T-2", "T-1"}
	for i, want := range wantIDs {
		if got[i]["id"] != want {
			t.Fatalf("tasks[%d].id = %v, want %s", i, got[i]["id"], want)
		}
	}
	wantKeys(t, "tasks[0]", got[0], "id", "title", "tier", "status", "branch", "created", "finished")
	if got[0]["finished"] != nil {
		t.Fatalf("finished = %v, want null", got[0]["finished"])
	}
}

func TestTasksCap(t *testing.T) {
	s, _ := seed(t, 201, 0)
	rec := request(s.Handler(), "GET", "/v1/tasks", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 200 {
		t.Fatalf("len = %d, want 200", len(got))
	}
	if got[0]["id"] != "T-201" {
		t.Fatalf("first id = %v, want T-201", got[0]["id"])
	}
	if got[199]["id"] != "T-2" {
		t.Fatalf("last id = %v, want T-2", got[199]["id"])
	}
}

func TestTaskDetail(t *testing.T) {
	s, _ := seed(t, 1, 3)
	rec := request(s.Handler(), "GET", "/v1/tasks/T-1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	wantKeys(t, "task", got, "id", "title", "tier", "status", "branch", "created", "finished", "runs", "events")
	runs, ok := got["runs"].([]any)
	if !ok || len(runs) != 2 {
		t.Fatalf("runs = %v, want 2", got["runs"])
	}
	first := runs[0].(map[string]any)
	wantKeys(t, "runs[0]", first, "id", "role", "harness", "model", "pane", "status", "started", "ended", "exit_reason", "actor")
	if first["role"] != "writer" || first["exit_reason"] != "finished" || first["actor"] != "actor-a" {
		t.Fatalf("runs[0] = %v", first)
	}
	second := runs[1].(map[string]any)
	if second["role"] != "reviewer" || second["ended"] != nil || second["actor"] != "" {
		t.Fatalf("runs[1] = %v, want a running reviewer", second)
	}
	events, ok := got["events"].([]any)
	if !ok || len(events) != 3 {
		t.Fatalf("events = %v, want 3", got["events"])
	}
	wantKeys(t, "events[0]", events[0].(map[string]any), "id", "time", "kind", "line")
	if events[0].(map[string]any)["line"] != "line 1" {
		t.Fatalf("events order = %v, want oldest first", events)
	}
}

func TestTaskEventsCap(t *testing.T) {
	s, _ := seed(t, 1, 201)
	rec := request(s.Handler(), "GET", "/v1/tasks/T-1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body)
	}
	var got struct {
		Events []struct {
			ID   int64  `json:"id"`
			Line string `json:"line"`
		} `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Events) != 200 {
		t.Fatalf("len = %d, want 200", len(got.Events))
	}
	if got.Events[0].Line != "line 2" {
		t.Fatalf("first = %q, want line 2", got.Events[0].Line)
	}
	if got.Events[199].Line != "line 201" {
		t.Fatalf("last = %q, want line 201", got.Events[199].Line)
	}
}

func TestTaskIDValidation(t *testing.T) {
	s, _ := seed(t, 1, 0)
	h := s.Handler()
	long := "/v1/tasks/T-" + strings.Repeat("1", 198)
	cases := []struct {
		target string
		want   int
	}{
		{"/v1/tasks/T-1", http.StatusOK},
		{"/v1/tasks/T-0001", http.StatusNotFound},
		{"/v1/tasks/t-1", http.StatusBadRequest},
		{"/v1/tasks/T-1/x", http.StatusBadRequest},
		{"/v1/tasks/../x", http.StatusNotFound},
		{"/v1/tasks/T-", http.StatusBadRequest},
		{"/v1/tasks/T-1%2Fx", http.StatusBadRequest},
		{long, http.StatusNotFound},
	}
	for _, tc := range cases {
		rec := request(h, "GET", tc.target, "")
		if rec.Code != tc.want {
			t.Fatalf("GET %s = %d, want %d: %s", tc.target, rec.Code, tc.want, rec.Body)
		}
		if rec.Code != http.StatusOK {
			got := decode(t, rec)
			wantKeys(t, tc.target, got, "error")
		}
	}
}

func TestNonGETChangesNothing(t *testing.T) {
	s, repo := seed(t, 2, 2)
	h := s.Handler()
	path := filepath.Join(repo, ".anjir2", "ledger.db")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	routes := []string{"/v1/health", "/v1/tasks", "/v1/tasks/T-1"}
	methods := []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS", "HEAD"}
	for _, route := range routes {
		for _, method := range methods {
			rec := request(h, method, route, "")
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("%s %s = %d, want 405: %s", method, route, rec.Code, rec.Body)
			}
			if got := rec.Header().Get("Allow"); got != "GET" {
				t.Fatalf("%s %s Allow = %q, want GET", method, route, got)
			}
		}
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read ledger: %v", err)
	}
	if string(before) != string(after) {
		t.Fatal("ledger changed after non-GET requests")
	}
}

func TestHostHeader(t *testing.T) {
	s, _ := seed(t, 1, 0)
	h := s.Handler()
	pass := []string{"127.0.0.1", "127.0.0.1:8080", "localhost", "localhost:8080", "[::1]", "[::1]:8080"}
	for _, host := range pass {
		rec := request(h, "GET", "/v1/health", host)
		if rec.Code != http.StatusOK {
			t.Fatalf("Host %q = %d, want 200", host, rec.Code)
		}
	}
	refuse := []string{"evil.example", "evil.example:8080", "10.0.0.1", "192.168.1.5:9000"}
	for _, host := range refuse {
		rec := request(h, "GET", "/v1/health", host)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("Host %q = %d, want 403", host, rec.Code)
		}
		if got := decode(t, rec); got["error"] != "forbidden host" {
			t.Fatalf("Host %q error = %v", host, got["error"])
		}
	}
	// An empty Host header is refused too.
	req := httptest.NewRequest("GET", "/v1/health", nil)
	req.Host = ""
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("empty Host = %d, want 403", rec.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	s, _ := seed(t, 1, 0)
	h := s.Handler()
	for _, target := range []string{"/v1/health", "/v1/tasks/T-1", "/v1/nope"} {
		rec := request(h, "GET", target, "")
		head := rec.Header()
		if got := head.Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Fatalf("%s Content-Type = %q", target, got)
		}
		if got := head.Get("Cache-Control"); got != "no-store" {
			t.Fatalf("%s Cache-Control = %q", target, got)
		}
		if got := head.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Fatalf("%s X-Content-Type-Options = %q", target, got)
		}
		for name := range head {
			if strings.HasPrefix(http.CanonicalHeaderKey(name), "Access-Control-") {
				t.Fatalf("%s has CORS header %q", target, name)
			}
		}
	}
}

func TestNoncanonicalPath(t *testing.T) {
	s, _ := seed(t, 1, 0)
	h := s.Handler()
	for _, target := range []string{"/unknown/../nope", "/v1//health", "/v1/health/", "/v1/tasks/../health", "/./v1/health"} {
		rec := request(h, "GET", target, "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404: %s", target, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Location"); got != "" {
			t.Fatalf("GET %s Location = %q, want none", target, got)
		}
		if got := decode(t, rec); got["error"] != "not found" {
			t.Fatalf("GET %s error = %v, want not found", target, got["error"])
		}
	}
}

func TestUnknownPath(t *testing.T) {
	s, _ := seed(t, 1, 0)
	rec := request(s.Handler(), "GET", "/v1/nope", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := decode(t, rec); got["error"] != "not found" {
		t.Fatalf("error = %v, want not found", got["error"])
	}
}

func TestMissingLedger(t *testing.T) {
	s := &Server{Repo: t.TempDir(), Version: "v-test"}
	h := s.Handler()
	for _, target := range []string{"/v1/tasks", "/v1/tasks/T-1"} {
		rec := request(h, "GET", target, "")
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET %s = %d, want 503: %s", target, rec.Code, rec.Body)
		}
		if got := decode(t, rec); got["error"] != "no ledger" {
			t.Fatalf("GET %s error = %v, want no ledger", target, got["error"])
		}
	}
}

func TestPanicRecovered(t *testing.T) {
	s, _ := seed(t, 1, 0)
	h := s.middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	rec := request(h, "GET", "/v1/health", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"internal error"`) {
		t.Fatalf("body = %q, want internal error", body)
	}
	for _, leak := range []string{"goroutine", "runtime.", ".go:", "boom"} {
		if strings.Contains(body, leak) {
			t.Fatalf("body leaks %q: %s", leak, body)
		}
	}
}

func TestPanicAfterWrite(t *testing.T) {
	s, _ := seed(t, 1, 0)
	h := s.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		panic("boom")
	}))
	rec := request(h, "GET", "/v1/health", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := rec.Body.String(); got != "{\"error\":\"internal error\"}\n" {
		t.Fatalf("body = %q, want only the JSON error", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q", got)
	}
}
