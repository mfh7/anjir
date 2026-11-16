package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// taskLimit is how many tasks GET /v1/tasks returns, newest first.
	taskLimit = 200
	// eventLimit is how many events GET /v1/tasks/{id} returns, the last ones.
	eventLimit = 200
	// ledgerRel is the ledger's place under a repository root.
	ledgerRel = config.StateDir + "/ledger.db"
)

// APIVersion is the version of the API contract in api/openapi.yaml. It is
// what GET /v1/health reports when the Server names no version of its own.
const APIVersion = "1"

// taskIDPattern is the only task id shape the API accepts. Anything else is a
// bad request, never a lookup.
var taskIDPattern = regexp.MustCompile(`^T-[0-9]+$`)

// Route is one route of the API: its method and its ServeMux path pattern.
type Route struct {
	Method string
	Path   string
}

// Routes is the API's route table. Handler registers exactly these routes and
// the OpenAPI contract test reads the same list, so the router and the
// contract in api/openapi.yaml cannot drift apart.
var Routes = []Route{
	{Method: http.MethodGet, Path: "/v1/health"},
	{Method: http.MethodGet, Path: "/v1/tasks"},
	{Method: http.MethodGet, Path: "/v1/tasks/{id}"},
}

// Server is the read-only API over one repository's ledger. Repo is the
// repository root; Version is reported by GET /v1/health.
type Server struct {
	Repo    string
	Version string
}

// Handler returns the API's http.Handler. It has exactly three GET routes and
// a fallback that answers 405 for a known path and 404 for anything else.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, rt := range Routes {
		mux.HandleFunc(rt.Method+" "+rt.Path, s.routeHandler(rt.Path))
	}
	mux.HandleFunc("/", s.handleFallback)
	return s.middleware(mux)
}

// routeHandler returns the handler of one route path. Every path in Routes has
// one; anything else falls back to the 404 handler.
func (s *Server) routeHandler(path string) http.HandlerFunc {
	switch path {
	case "/v1/health":
		return s.handleHealth
	case "/v1/tasks":
		return s.handleTasks
	case "/v1/tasks/{id}":
		return s.handleTask
	}
	return s.handleFallback
}

// version is the version GET /v1/health reports: the server's own, else the
// API version.
func (s *Server) version() string {
	if s.Version != "" {
		return s.Version
	}
	return APIVersion
}

// middleware sets the response headers, refuses a non-loopback Host header, a
// noncanonical path and an invalid task id, and turns a handler panic into a
// 500 without a stack trace in the body. The response is buffered until the
// handler returns, so a panic after a partial write still becomes a clean 500.
func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "application/json; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		bw := &bufferedWriter{header: make(http.Header)}
		defer func() {
			if v := recover(); v != nil {
				log.Printf("api: panic serving %s %s: %v", r.Method, r.URL.Path, v)
				writeError(w, http.StatusInternalServerError, "internal error")
				return
			}
			for k, vs := range bw.header {
				h[k] = vs
			}
			status := bw.status
			if status == 0 {
				status = http.StatusOK
			}
			w.WriteHeader(status)
			if _, err := w.Write(bw.body.Bytes()); err != nil {
				log.Printf("api: write response: %v", err)
			}
		}()
		if !loopbackHost(r.Host) {
			writeError(bw, http.StatusForbidden, "forbidden host")
			return
		}
		// ServeMux redirects a noncanonical path with an empty body, so such a
		// path is answered here as the JSON 404 it is.
		if !canonicalPath(r.URL.Path) {
			writeError(bw, http.StatusNotFound, "not found")
			return
		}
		// Only GET is served. ServeMux would answer a GET pattern for HEAD too,
		// so the method is checked here, before routing.
		if r.Method != http.MethodGet && knownPath(r.URL.Path) {
			bw.Header().Set("Allow", http.MethodGet)
			writeError(bw, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		// Validate the id before ServeMux cleans the path, so an id such as
		// "../x" is a 400 here and never a redirect or a lookup.
		if id, ok := strings.CutPrefix(r.URL.Path, "/v1/tasks/"); ok && !taskIDPattern.MatchString(id) {
			writeError(bw, http.StatusBadRequest, "invalid task id")
			return
		}
		next.ServeHTTP(bw, r)
	})
}

// bufferedWriter holds a response until the handler returns, so a panic after
// a partial write can still be replaced by a clean 500.
type bufferedWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferedWriter) Header() http.Header { return b.header }

func (b *bufferedWriter) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *bufferedWriter) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	return b.body.Write(p)
}

// canonicalPath reports whether p is already clean, so ServeMux would not
// redirect it. A redirect would answer with an empty body, not JSON.
func canonicalPath(p string) bool {
	return p == path.Clean(p)
}

// handleFallback answers a path no route matched.
func (s *Server) handleFallback(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusNotFound, "not found")
}

// knownPath reports whether p is one of the three routes.
func knownPath(p string) bool {
	if p == "/v1/health" || p == "/v1/tasks" {
		return true
	}
	id, ok := strings.CutPrefix(p, "/v1/tasks/")
	return ok && taskIDPattern.MatchString(id)
}

// handleHealth answers GET /v1/health.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, healthJSON{Status: "ok", Version: s.version()})
}

// handleTasks answers GET /v1/tasks: the newest 200 tasks, newest first.
func (s *Server) handleTasks(w http.ResponseWriter, r *http.Request) {
	l, err := s.open()
	if err != nil {
		s.fail(w, err)
		return
	}
	defer l.Close()
	tasks, err := l.Tasks()
	if err != nil {
		s.fail(w, err)
		return
	}
	// The ledger orders tasks by id as text, so T-99 sorts after T-201. The
	// API orders by the number in the id, which is the creation order.
	sort.SliceStable(tasks, func(i, j int) bool { return taskNumber(tasks[i].ID) > taskNumber(tasks[j].ID) })
	if len(tasks) > taskLimit {
		tasks = tasks[:taskLimit]
	}
	out := make([]taskJSON, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, toTaskJSON(task))
	}
	writeJSON(w, http.StatusOK, out)
}

// taskNumber returns the number in a task id, or -1 when it has none.
func taskNumber(id string) int64 {
	n, err := strconv.ParseInt(strings.TrimPrefix(id, "T-"), 10, 64)
	if err != nil {
		return -1
	}
	return n
}

// handleTask answers GET /v1/tasks/{id}: the task, all its runs oldest first,
// and its last 200 events oldest first.
func (s *Server) handleTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !taskIDPattern.MatchString(id) {
		writeError(w, http.StatusBadRequest, "invalid task id")
		return
	}
	l, err := s.open()
	if err != nil {
		s.fail(w, err)
		return
	}
	defer l.Close()
	task, err := l.Task(id)
	if errors.Is(err, ledger.ErrTaskNotFound) {
		writeError(w, http.StatusNotFound, "unknown task")
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	runs, err := l.Runs(id)
	if err != nil {
		s.fail(w, err)
		return
	}
	events, err := l.Events(id)
	if err != nil {
		s.fail(w, err)
		return
	}
	if len(events) > eventLimit {
		events = events[len(events)-eventLimit:]
	}
	out := taskDetailJSON{taskJSON: toTaskJSON(task)}
	out.Runs = make([]runJSON, 0, len(runs))
	for _, run := range runs {
		out.Runs = append(out.Runs, toRunJSON(run))
	}
	out.Events = make([]eventJSON, 0, len(events))
	for _, event := range events {
		out.Events = append(out.Events, eventJSON{
			ID:   event.ID,
			Time: rfc3339(event.Time),
			Kind: event.Kind,
			Line: event.Line,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// open opens the repository's ledger read-only. The caller closes it.
func (s *Server) open() (*ledger.Ledger, error) {
	return ledger.OpenReadOnly(filepath.Join(s.Repo, ledgerRel))
}

// fail answers a read error: a missing ledger is 503, anything else is 500
// with the cause in the log and nothing of it in the body.
func (s *Server) fail(w http.ResponseWriter, err error) {
	if errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusServiceUnavailable, "no ledger")
		return
	}
	log.Printf("api: read ledger: %v", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

// healthJSON is the body of GET /v1/health.
type healthJSON struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// taskJSON is one task as the API shows it.
type taskJSON struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Tier     string  `json:"tier"`
	Status   string  `json:"status"`
	Branch   string  `json:"branch"`
	Created  string  `json:"created"`
	Finished *string `json:"finished"`
}

// taskDetailJSON is one task with its runs and events.
type taskDetailJSON struct {
	taskJSON
	Runs   []runJSON   `json:"runs"`
	Events []eventJSON `json:"events"`
}

// runJSON is one run as the API shows it.
type runJSON struct {
	ID         int64   `json:"id"`
	Role       string  `json:"role"`
	Harness    string  `json:"harness"`
	Model      string  `json:"model"`
	Pane       string  `json:"pane"`
	Status     string  `json:"status"`
	Started    string  `json:"started"`
	Ended      *string `json:"ended"`
	ExitReason *string `json:"exit_reason"`
	Actor      *string `json:"actor"`
}

// eventJSON is one event as the API shows it.
type eventJSON struct {
	ID   int64  `json:"id"`
	Time string `json:"time"`
	Kind string `json:"kind"`
	Line string `json:"line"`
}

// errorJSON is the body of every error response.
type errorJSON struct {
	Error string `json:"error"`
}

// toTaskJSON converts a ledger task.
func toTaskJSON(t ledger.Task) taskJSON {
	return taskJSON{
		ID:       t.ID,
		Title:    t.Title,
		Tier:     t.Tier,
		Status:   t.Status,
		Branch:   t.Branch,
		Created:  rfc3339(t.CreatedAt),
		Finished: nullable(t.FinishedAt.String, t.FinishedAt.Valid),
	}
}

// toRunJSON converts a ledger run.
func toRunJSON(r ledger.Run) runJSON {
	return runJSON{
		ID:         r.ID,
		Role:       r.Role,
		Harness:    r.Harness,
		Model:      r.Model,
		Pane:       r.Pane,
		Status:     r.Status,
		Started:    rfc3339(r.StartedAt),
		Ended:      nullable(r.EndedAt.String, r.EndedAt.Valid),
		ExitReason: nullable(r.Reason.String, r.Reason.Valid),
		Actor:      nullable(r.Actor.String, r.Actor.Valid),
	}
}

// nullable returns nil for an absent value and a pointer to the RFC 3339 UTC
// form of a present one.
func nullable(s string, valid bool) *string {
	if !valid {
		return nil
	}
	v := rfc3339(s)
	return &v
}

// rfc3339 returns s in RFC 3339 UTC. A value that does not parse is returned
// unchanged: the ledger wrote it, and the API does not invent a time.
func rfc3339(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// writeJSON writes v as the response body with the given status.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("api: write response: %v", err)
	}
}

// writeError writes {"error": msg} with the given status.
func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorJSON{Error: msg})
}
