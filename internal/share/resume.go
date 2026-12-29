package share

import (
	"context"
	"fmt"
	"time"

	"github.com/alexwoo79/duckdb-report/internal/model"
)

const waitingForNetworkMessage = "局域网连接暂时不可用，恢复后将自动重连"

// StartAutoResume starts the single manager-owned recovery loop. The loop
// restores a previously desired service when the network returns or an address
// changes on the same interface. It exits when ctx is canceled or Close runs.
func (m *Manager) StartAutoResume(ctx context.Context) {
	m.mu.Lock()
	if m.initErr != nil || m.autoResumeStarted {
		m.mu.Unlock()
		return
	}
	resumeCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	m.autoResumeStarted = true
	m.autoResumeCancel = cancel
	m.autoResumeDone = done
	m.mu.Unlock()

	go m.autoResumeLoop(resumeCtx, done)
}

func (m *Manager) autoResumeLoop(ctx context.Context, done chan struct{}) {
	defer close(done)
	interval := m.autoResumeInterval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		m.tryAutoResume(ctx)
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(interval)
		select {
		case <-ctx.Done():
			return
		case <-m.autoResumeWake:
		case <-timer.C:
		}
	}
}

func (m *Manager) tryAutoResume(ctx context.Context) {
	m.mu.Lock()
	if m.initErr != nil || m.running || !m.settings.DesiredRunning {
		m.mu.Unlock()
		return
	}
	settings := m.settings
	interfacesFn := m.interfacesFn
	m.mu.Unlock()
	if interfacesFn == nil {
		return
	}
	candidate, ok := matchShareInterface(interfacesFn(), settings)
	if !ok {
		m.setWaitingForNetwork()
		return
	}
	if _, err := m.Start(ctx, model.ShareServiceStartRequest{
		InterfaceAddress: candidate.Address,
		Port:             settings.Port,
	}); err != nil {
		m.mu.Lock()
		if !m.running && m.settings.DesiredRunning {
			message := fmt.Sprintf("自动恢复分享服务失败：%v", err)
			if m.lastError != message {
				m.lastError = message
				m.mu.Unlock()
				m.emitState()
				return
			}
		}
		m.mu.Unlock()
	}
}

func matchShareInterface(
	interfaces []model.ShareInterface,
	settings serviceSettings,
) (model.ShareInterface, bool) {
	for _, candidate := range interfaces {
		if settings.InterfaceAddress != "" &&
			candidate.Address == settings.InterfaceAddress {
			return candidate, true
		}
	}
	if settings.InterfaceName != "" {
		for _, candidate := range interfaces {
			if candidate.Name == settings.InterfaceName {
				return candidate, true
			}
		}
	}
	return model.ShareInterface{}, false
}

func (m *Manager) setWaitingForNetwork() {
	m.mu.Lock()
	if m.running || !m.settings.DesiredRunning ||
		m.lastError == waitingForNetworkMessage {
		m.mu.Unlock()
		return
	}
	m.lastError = waitingForNetworkMessage
	m.mu.Unlock()
	m.emitState()
}

func (m *Manager) signalAutoResume() {
	select {
	case m.autoResumeWake <- struct{}{}:
	default:
	}
}
