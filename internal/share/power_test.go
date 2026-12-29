package share

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

type fakePowerAssertion struct {
	mu           sync.Mutex
	active       bool
	acquireCalls int
	releaseCalls int
	acquireErr   error
}

func (f *fakePowerAssertion) Acquire(string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.acquireCalls++
	if f.acquireErr != nil {
		return f.acquireErr
	}
	f.active = true
	return nil
}

func (f *fakePowerAssertion) Release() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.releaseCalls++
	f.active = false
	return nil
}

func (f *fakePowerAssertion) snapshot() (active bool, acquires, releases int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active, f.acquireCalls, f.releaseCalls
}

func configureTestInterface(t *testing.T, manager *Manager, address string) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	manager.interfacesFn = func() []model.ShareInterface {
		return []model.ShareInterface{{
			Name:    "test-lan",
			Address: address,
			Label:   "test-lan · " + address,
		}}
	}
	return port
}

func TestKeepAwakePowerAssertionFollowsServiceLifecycle(t *testing.T) {
	t.Parallel()

	fixture := newShareFixture(t)
	port := configureTestInterface(t, fixture.manager, "127.0.0.1")
	assertion := &fakePowerAssertion{}
	fixture.manager.SetPowerAssertion(assertion)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	fixture.manager.StartAutoResume(ctx)
	t.Cleanup(fixture.manager.Close)

	state, err := fixture.manager.Start(t.Context(), model.ShareServiceStartRequest{
		InterfaceAddress: "127.0.0.1",
		Port:             port,
	})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if !state.KeepAwake || !state.SleepPrevented || state.PowerError != "" {
		t.Fatalf("started power state = %#v", state)
	}
	if active, _, _ := assertion.snapshot(); !active {
		t.Fatal("power assertion is inactive after Start()")
	}

	state, err = fixture.manager.SetKeepAwake(false)
	if err != nil {
		t.Fatalf("SetKeepAwake(false) error = %v", err)
	}
	if state.KeepAwake || state.SleepPrevented {
		t.Fatalf("disabled power state = %#v", state)
	}
	if active, _, _ := assertion.snapshot(); active {
		t.Fatal("power assertion is active after SetKeepAwake(false)")
	}

	state, err = fixture.manager.SetKeepAwake(true)
	if err != nil {
		t.Fatalf("SetKeepAwake(true) error = %v", err)
	}
	if !state.KeepAwake || !state.SleepPrevented {
		t.Fatalf("re-enabled power state = %#v", state)
	}

	if err := fixture.manager.Stop(t.Context()); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	state = fixture.manager.State()
	if state.SleepPrevented || state.DesiredRunning {
		t.Fatalf("stopped power state = %#v", state)
	}
	if active, _, _ := assertion.snapshot(); active {
		t.Fatal("power assertion is active after Stop()")
	}
}

func TestKeepAwakePowerFailureKeepsServiceRunning(t *testing.T) {
	t.Parallel()

	fixture := newShareFixture(t)
	port := configureTestInterface(t, fixture.manager, "127.0.0.1")
	assertion := &fakePowerAssertion{acquireErr: errors.New("permission denied")}
	fixture.manager.SetPowerAssertion(assertion)
	t.Cleanup(fixture.manager.Close)

	state, err := fixture.manager.Start(t.Context(), model.ShareServiceStartRequest{
		InterfaceAddress: "127.0.0.1",
		Port:             port,
	})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if !state.Running {
		t.Fatal("share service stopped because the sleep assertion failed")
	}
	if state.SleepPrevented || state.PowerError == "" {
		t.Fatalf("power failure state = %#v", state)
	}
	state, err = fixture.manager.SetKeepAwake(false)
	if err != nil {
		t.Fatalf("SetKeepAwake(false) error = %v", err)
	}
	if state.PowerError != "" {
		t.Fatalf("disabled power error = %#v", state)
	}
}
