//go:build linux

package power

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

type linuxAssertion struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	active bool
}

func New() Assertion {
	return &linuxAssertion{}
}

func (a *linuxAssertion) Acquire(reason string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active {
		return nil
	}
	path, err := exec.LookPath("systemd-inhibit")
	if err != nil {
		return fmt.Errorf("locate systemd-inhibit: %w", err)
	}
	cmd := exec.Command(
		path,
		"--what=idle:sleep",
		"--who=DuckDB Report Studio",
		"--why="+reason,
		"--mode=block",
		"cat",
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("open systemd-inhibit stdin: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return fmt.Errorf("start systemd-inhibit: %w", err)
	}
	a.cmd = cmd
	a.stdin = stdin
	a.active = true
	return nil
}

func (a *linuxAssertion) Release() error {
	a.mu.Lock()
	cmd := a.cmd
	stdin := a.stdin
	a.cmd = nil
	a.stdin = nil
	a.active = false
	a.mu.Unlock()
	if cmd == nil {
		return nil
	}
	closeErr := stdin.Close()
	if closeErr != nil && !errors.Is(closeErr, io.ErrClosedPipe) {
		closeErr = fmt.Errorf("close systemd-inhibit stdin: %w", closeErr)
	} else {
		closeErr = nil
	}
	waitErr := cmd.Wait()
	if waitErr != nil {
		waitErr = fmt.Errorf("wait for systemd-inhibit: %w", waitErr)
	}
	return errors.Join(closeErr, waitErr)
}
