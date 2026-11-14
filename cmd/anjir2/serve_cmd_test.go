package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// serveLinePrefix is the one startup line's fixed front.
const serveLinePrefix = "anjir2: serving the read-only API on http://127.0.0.1:"

// TestServeCommandIsRegistered: the command registers itself from its own file,
// without editing the commands map literal, and main's usage names it.
func TestServeCommandIsRegistered(t *testing.T) {
	cmd, ok := commands["serve"]
	if !ok || cmd == nil {
		t.Fatal(`commands["serve"] is not registered`)
	}
	if !strings.Contains(usage, "serve [--port N]") {
		t.Error("main's usage does not name serve [--port N]")
	}
}

// TestServeUsageErrors: a non-integer port, a port outside 0..65535 and an
// extra argument are the one usage line.
func TestServeUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--port", "abc"},
		{"--port", "65536"},
		{"--port", "-1"},
		{"1934"},
		{"--port", "0", "extra"},
	} {
		err := cmdServe(context.Background(), args)
		if err == nil || err.Error() != usageServe {
			t.Errorf("args %v: error = %v, want %q", args, err, usageServe)
		}
	}
}

// TestServePortZeroPrintsRealPortAndServes: port 0 prints the real port, the
// server answers GET /v1/health on it with JSON, and a cancel (what SIGTERM
// does to the command context) stops it cleanly.
func TestServePortZeroPrintsRealPortAndServes(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	oldOut := serveOut
	serveOut = w
	defer func() {
		serveOut = oldOut
		w.Close()
		r.Close()
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- cmdServe(ctx, []string{"--port", "0"}) }()

	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatalf("read the startup line: %v", err)
	}
	if !strings.HasPrefix(line, serveLinePrefix) || !strings.HasSuffix(line, "\n") {
		t.Fatalf("startup line = %q, want %q<port>\\n", line, serveLinePrefix)
	}
	port := strings.TrimSuffix(strings.TrimPrefix(line, serveLinePrefix), "\n")
	n, err := strconv.Atoi(port)
	if err != nil || n <= 0 {
		t.Fatalf("startup line names port %q, want the real port that 0 picked", port)
	}

	url := "http://127.0.0.1:" + port + "/v1/health"
	client := &http.Client{Timeout: 5 * time.Second}
	var resp *http.Response
	for i := 0; i < 50; i++ {
		resp, err = client.Get(url)
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read the body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type = %q, want JSON", ct)
	}
	var health struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatalf("decode health: %v: %s", err, body)
	}
	if health.Status != "ok" || health.Version != version {
		t.Fatalf("health = %+v, want status ok and the binary's version %q", health, version)
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("cmdServe returned %v after cancel, want nil (exit status 0)", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("cmdServe did not stop after cancel")
	}
}

// TestServeListenErrorExits: a port already taken is an error, which the caller
// prints and turns into exit status 1.
func TestServeListenErrorExits(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	err = cmdServe(context.Background(), []string{"--port", strconv.Itoa(port)})
	if err == nil {
		t.Fatal("cmdServe on a taken port returned nil, want a port-in-use error")
	}
	want := fmt.Sprintf("port %d is in use (another anjir2 serve?); use --port %d, or --port 0 for a free one", port, port+1)
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}
