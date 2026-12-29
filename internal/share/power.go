package share

import (
	"fmt"

	"github.com/alexwoo79/duckdb-report/internal/model"
	"github.com/alexwoo79/duckdb-report/internal/power"
)

const sharePowerReason = "DuckDB Report Studio is serving a local network share"

// SetPowerAssertion configures the operating-system sleep assertion used while
// the share service is running. It should be called before starting the
// service; passing nil disables power management, which is useful in tests.
func (m *Manager) SetPowerAssertion(assertion power.Assertion) {
	m.mu.Lock()
	m.powerAssertion = assertion
	m.mu.Unlock()
}

// SetKeepAwake persists whether an active share should prevent automatic idle
// system sleep and immediately applies the decision to the live server.
func (m *Manager) SetKeepAwake(enabled bool) (model.ShareState, error) {
	m.mu.Lock()
	if m.initErr != nil {
		err := m.initErr
		m.mu.Unlock()
		return model.ShareState{}, err
	}
	previous := m.settings.KeepAwake
	if previous == enabled {
		state := m.stateLocked()
		m.mu.Unlock()
		return state, nil
	}
	m.settings.KeepAwake = enabled
	if err := m.persistLocked(); err != nil {
		m.settings.KeepAwake = previous
		m.mu.Unlock()
		return model.ShareState{}, err
	}
	m.mu.Unlock()

	m.syncPowerAssertion()
	m.emitState()
	return m.State(), nil
}

func (m *Manager) syncPowerAssertion() {
	m.powerMu.Lock()
	defer m.powerMu.Unlock()

	for {
		m.mu.Lock()
		desired := m.running && m.settings.KeepAwake
		active := m.powerActive
		assertion := m.powerAssertion
		m.mu.Unlock()
		if assertion == nil || desired == active {
			if !desired {
				m.mu.Lock()
				m.powerError = ""
				m.mu.Unlock()
			}
			return
		}
		if desired {
			if err := assertion.Acquire(sharePowerReason); err != nil {
				m.mu.Lock()
				m.powerActive = false
				m.powerError = fmt.Sprintf("无法阻止电脑自动休眠：%v", err)
				m.mu.Unlock()
				return
			}
			m.mu.Lock()
			stillDesired := m.running && m.settings.KeepAwake
			if stillDesired {
				m.powerActive = true
				m.powerError = ""
				m.mu.Unlock()
				return
			}
			m.mu.Unlock()
			if err := assertion.Release(); err != nil {
				m.mu.Lock()
				m.powerActive = true
				m.powerError = fmt.Sprintf("释放防休眠断言失败：%v", err)
				m.mu.Unlock()
				return
			}
			continue
		}

		if err := assertion.Release(); err != nil {
			m.mu.Lock()
			m.powerError = fmt.Sprintf("释放防休眠断言失败：%v", err)
			m.mu.Unlock()
			return
		}
		m.mu.Lock()
		m.powerActive = false
		m.powerError = ""
		m.mu.Unlock()
	}
}
