package share

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

type mutableInterfaces struct {
	mu         sync.Mutex
	interfaces []model.ShareInterface
}

func (m *mutableInterfaces) list() []model.ShareInterface {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]model.ShareInterface{}, m.interfaces...)
}

func (m *mutableInterfaces) set(interfaces ...model.ShareInterface) {
	m.mu.Lock()
	m.interfaces = append([]model.ShareInterface{}, interfaces...)
	m.mu.Unlock()
}

func waitForShareState(
	t *testing.T,
	manager *Manager,
	description string,
	condition func(model.ShareState) bool,
) model.ShareState {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		state := manager.State()
		if condition(state) {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: state = %#v", description, state)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestShareServiceAutoResumesAfterNetworkChange(t *testing.T) {
	t.Parallel()

	fixture := newShareFixture(t)
	port := configureTestInterface(t, fixture.manager, "127.0.0.1")
	interfaces := &mutableInterfaces{}
	interfaces.set(model.ShareInterface{
		Name: "test-lan", Address: "127.0.0.1", Label: "test-lan · 127.0.0.1",
	})
	fixture.manager.interfacesFn = interfaces.list
	fixture.manager.interfacePollInterval = 10 * time.Millisecond
	fixture.manager.autoResumeInterval = 10 * time.Millisecond
	fixture.manager.StartAutoResume(t.Context())
	t.Cleanup(fixture.manager.Close)

	if _, err := fixture.manager.Start(t.Context(), model.ShareServiceStartRequest{
		InterfaceAddress: "127.0.0.1",
		Port:             port,
	}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	interfaces.set()
	waitForShareState(t, fixture.manager, "waiting for network", func(state model.ShareState) bool {
		return !state.Running && state.DesiredRunning &&
			state.LastError == waitingForNetworkMessage
	})

	interfaces.set(model.ShareInterface{
		Name: "test-lan", Address: "0.0.0.0", Label: "test-lan · 0.0.0.0",
	})
	state := waitForShareState(t, fixture.manager, "resumed on changed address", func(state model.ShareState) bool {
		return state.Running && state.BindIP == "0.0.0.0"
	})
	if state.Port != port || !strings.Contains(state.BaseURL, "0.0.0.0:") {
		t.Fatalf("auto-resumed state = %#v", state)
	}
}

func TestShareServiceManualStopPreventsAutoResume(t *testing.T) {
	t.Parallel()

	fixture := newShareFixture(t)
	port := configureTestInterface(t, fixture.manager, "127.0.0.1")
	fixture.manager.interfacePollInterval = 10 * time.Millisecond
	fixture.manager.autoResumeInterval = 10 * time.Millisecond
	fixture.manager.StartAutoResume(t.Context())
	t.Cleanup(fixture.manager.Close)

	if _, err := fixture.manager.Start(t.Context(), model.ShareServiceStartRequest{
		InterfaceAddress: "127.0.0.1",
		Port:             port,
	}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if err := fixture.manager.Stop(t.Context()); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	state := fixture.manager.State()
	if state.Running || state.DesiredRunning {
		t.Fatalf("manual stop state = %#v", state)
	}
}

func TestShareServiceResumesAfterApplicationRestart(t *testing.T) {
	t.Parallel()

	fixture := newShareFixture(t)
	port := configureTestInterface(t, fixture.manager, "127.0.0.1")
	if _, err := fixture.manager.Start(t.Context(), model.ShareServiceStartRequest{
		InterfaceAddress: "127.0.0.1",
		Port:             port,
	}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	fixture.manager.Close()

	restarted := New(fixture.store, fixture.database)
	t.Cleanup(restarted.Close)
	restarted.interfacesFn = fixture.manager.interfacesFn
	restarted.interfacePollInterval = 10 * time.Millisecond
	restarted.autoResumeInterval = 10 * time.Millisecond
	restarted.StartAutoResume(t.Context())

	state := waitForShareState(t, restarted, "resumed after restart", func(state model.ShareState) bool {
		return state.Running
	})
	if state.Port != port || !strings.Contains(state.BaseURL, "127.0.0.1:") {
		t.Fatalf("resumed state = %#v, want port %d", state, port)
	}
}
