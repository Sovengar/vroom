package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"vroom/internal/proxy"
)

type proxyResultMsg struct {
	action string
	err    error
}

func proxyActionCmd(engine proxy.Engine, action string) tea.Cmd {
	return func() tea.Msg {
		var err error
		if action == "stop" {
			err = engine.Stop(context.Background())
		} else {
			err = engine.Start(context.Background())
		}
		return proxyResultMsg{action: action, err: err}
	}
}

func (m Model) proxyName() string {
	if m.proxyStatus.Engine != "" {
		return m.proxyStatus.Engine
	}
	if m.proxyEngine != nil {
		return m.proxyEngine.Name()
	}
	if m.cfg.Proxy.Engine != "" {
		return m.cfg.Proxy.Engine
	}
	return "proxy"
}

// proxyBadge is the single engine-agnostic icon in the Projects box title: shape carries the state, the adapter name follows.
func (m Model) proxyBadge() string {
	name := m.proxyName()
	if m.proxyEngine == nil {
		return styleWarn.Render("⚠ " + name)
	}
	switch m.proxyStatus.State {
	case proxy.EngineRunning:
		return styleRunning.Render("● " + name)
	case proxy.EngineStopped:
		return styleStopped.Render("○ " + name)
	default:
		return styleWarn.Render("⚠ " + name)
	}
}

func (m *Model) refreshProxyStatus() {
	if m.proxyEngine != nil {
		m.proxyStatus = m.proxyEngine.Status(context.Background())
	}
}

func (m Model) toggleProxy() (tea.Model, tea.Cmd) {
	if m.proxyEngine == nil {
		m.notify("proxy engine not available")
		return m, nil
	}
	if m.proxyPending {
		m.notify("proxy operation already in progress")
		return m, nil
	}
	st := m.proxyEngine.Status(context.Background())
	m.proxyStatus = st
	switch st.State {
	case proxy.EngineUnavailable:
		reason := st.Reason
		if reason == "" {
			reason = "not available"
		}
		m.notify("proxy engine unavailable: " + reason)
		return m, nil
	case proxy.EngineRunning:
		m.proxyPending = true
		m.notify("stopping proxy...")
		return m, proxyActionCmd(m.proxyEngine, "stop")
	default:
		m.proxyPending = true
		m.notify("starting proxy...")
		return m, proxyActionCmd(m.proxyEngine, "start")
	}
}

func proxyStatusLine(st proxy.EngineStatus) string {
	parts := []string{st.Engine, st.State}
	if st.Reason != "" {
		parts = append(parts, st.Reason)
	}
	return strings.Join(parts, " · ")
}
