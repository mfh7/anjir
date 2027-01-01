package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/mfh7/anjir/v2/internal/reap"
)

const serverReadyTimeout = 30 * time.Second

// pipeAddress is the named pipe herdr uses for its API socket below the XDG
// config directory set in prepareEnv.
func pipeAddress(configDir string) string {
	return `\\.\pipe\` + filepath.Join(configDir, "herdr", "herdr.sock")
}

func waitPipe(ctx context.Context, path string, srv *serverProc) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err == nil {
			f.Close()
			return nil
		}
		if srv.exitedAlready() {
			return fmt.Errorf("server exited before pipe %s was ready: %v; output %q", path, srv.waitErr, srv.out.String())
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("pipe %s not ready within %s: %v; server output %q", path, serverReadyTimeout, ctx.Err(), srv.out.String())
		case <-srv.exited:
			return fmt.Errorf("server exited before pipe %s was ready: %v; output %q", path, srv.waitErr, srv.out.String())
		case <-ticker.C:
		}
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type serverProc struct {
	pid     int
	cmd     *exec.Cmd
	binDir  string
	out     *lockedBuffer
	exited  chan struct{}
	waitErr error
}

func startServer(path, dir string) (*serverProc, error) {
	s := &serverProc{binDir: filepath.Dir(path), out: &lockedBuffer{}, exited: make(chan struct{})}
	cmd := exec.Command(path, "server")
	cmd.Dir = dir
	cmd.Stdout = s.out
	cmd.Stderr = s.out
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s.cmd = cmd
	s.pid = cmd.Process.Pid
	go func() {
		s.waitErr = cmd.Wait()
		close(s.exited)
	}()
	return s, nil
}

func (s *serverProc) exitedAlready() bool {
	select {
	case <-s.exited:
		return true
	default:
		return false
	}
}

func (s *serverProc) kill() error {
	if s == nil || s.cmd == nil || s.cmd.Process == nil {
		return nil
	}
	err := s.cmd.Process.Kill()
	if err == nil || errors.Is(err, os.ErrProcessDone) || s.exitedAlready() {
		return nil
	}
	return err
}

func (s *serverProc) wait(ctx context.Context) error {
	select {
	case <-s.exited:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("server did not stop: %w", ctx.Err())
	}
}

func cleanup(root string, srv *serverProc, paneRoots map[int]string) error {
	var errs []error
	stopCtx, cancelStop := context.WithTimeout(context.Background(), 20*time.Second)
	if err := stopTree(stopCtx, root, srv, paneRoots); err != nil {
		errs = append(errs, err)
	}
	cancelStop()
	if srv != nil {
		if err := srv.kill(); err != nil {
			errs = append(errs, fmt.Errorf("kill server: %w", err))
		}
		waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
		if err := srv.wait(waitCtx); err != nil {
			errs = append(errs, err)
		}
		cancelWait()
	}
	var removeErr error
	for range 20 {
		removeErr = os.RemoveAll(root)
		if removeErr == nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if removeErr != nil {
		errs = append(errs, fmt.Errorf("remove %s: %w", root, removeErr))
	}
	return errors.Join(errs...)
}

func stopTree(ctx context.Context, root string, srv *serverProc, paneRoots map[int]string) error {
	ops := reap.Real()
	all, err := ops.List(ctx)
	if err != nil {
		return fmt.Errorf("list processes: %w", err)
	}
	byPID := make(map[int]string, len(all))
	for _, p := range all {
		byPID[p.PID] = p.Command
	}
	var roots []int
	if srv != nil && !srv.exitedAlready() {
		roots = append(roots, srv.pid)
	}
	for pid, cmd := range paneRoots {
		if cmd != "" && byPID[pid] == cmd {
			roots = append(roots, pid)
		}
	}
	marks := []string{root}
	if srv != nil && srv.binDir != "" {
		marks = append(marks, srv.binDir)
	}
	targets := reap.Plan(all, roots, marks, os.Getpid())
	if len(targets) == 0 {
		return nil
	}
	if _, err := reap.Stop(ctx, targets, ops); err != nil {
		return fmt.Errorf("stop process tree: %w", err)
	}
	return nil
}
