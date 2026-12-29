//go:build windows

package power

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

var setThreadExecutionState = syscall.NewLazyDLL("kernel32.dll").NewProc("SetThreadExecutionState")

type windowsAssertion struct {
	mu     sync.Mutex
	stop   chan chan error
	active bool
}

func New() Assertion {
	return &windowsAssertion{}
}

func (a *windowsAssertion) Acquire(string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active {
		return nil
	}
	ready := make(chan error, 1)
	stop := make(chan chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		result, _, callErr := setThreadExecutionState.Call(esContinuous | esSystemRequired)
		if result == 0 {
			if callErr == nil || errors.Is(callErr, syscall.Errno(0)) {
				callErr = errors.New("SetThreadExecutionState returned zero")
			}
			ready <- fmt.Errorf("enable Windows wake assertion: %w", callErr)
			return
		}
		ready <- nil
		ack := <-stop
		result, _, callErr = setThreadExecutionState.Call(esContinuous)
		if result == 0 && callErr != nil && !errors.Is(callErr, syscall.Errno(0)) {
			ack <- fmt.Errorf("release Windows wake assertion: %w", callErr)
			return
		}
		ack <- nil
	}()
	if err := <-ready; err != nil {
		return err
	}
	a.stop = stop
	a.active = true
	return nil
}

func (a *windowsAssertion) Release() error {
	a.mu.Lock()
	stop := a.stop
	a.stop = nil
	a.active = false
	a.mu.Unlock()
	if stop == nil {
		return nil
	}
	ack := make(chan error, 1)
	stop <- ack
	return <-ack
}
