package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"vroom/internal/proxy"
)

type fakeProxyEngine struct {
	name     string
	state    string
	started  int
	stopped  int
	startErr error
}

func (f *fakeProxyEngine) Name() string { return f.name }
func (f *fakeProxyEngine) Status(context.Context) proxy.EngineStatus {
	available := f.state != proxy.EngineUnavailable
	return proxy.EngineStatus{Engine: f.name, State: f.state, Available: available, Running: f.state == proxy.EngineRunning}
}
func (f *fakeProxyEngine) Start(context.Context) error {
	f.started++
	if f.startErr != nil {
		return f.startErr
	}
	f.state = proxy.EngineRunning
	return nil
}
func (f *fakeProxyEngine) Stop(context.Context) error {
	f.stopped++
	f.state = proxy.EngineStopped
	return nil
}
func (f *fakeProxyEngine) Lookup(string) (int, bool, error) { return 0, false, nil }
func (f *fakeProxyEngine) ApplyContext(_ context.Context, name string, _ int, _ proxy.Ownership) proxy.Result {
	return proxy.Degraded(name, proxy.ReasonEngineUnsupported)
}
func (f *fakeProxyEngine) RemoveAbsent(string) error { return nil }

func TestProxyBadgeShowsEngineState(t *testing.T) {
	m := Model{proxyEngine: &fakeProxyEngine{name: "fake", state: proxy.EngineStopped}}
	m.proxyStatus = m.proxyEngine.Status(context.Background())
	if got := m.proxyBadge(); !strings.Contains(got, "○ fake") {
		t.Errorf("stopped badge = %q, want ○ fake", got)
	}
	m.proxyStatus.State = proxy.EngineRunning
	if got := m.proxyBadge(); !strings.Contains(got, "● fake") {
		t.Errorf("running badge = %q, want ● fake", got)
	}
	m.proxyStatus.State = proxy.EngineUnavailable
	if got := m.proxyBadge(); !strings.Contains(got, "⚠ fake") {
		t.Errorf("unavailable badge = %q, want ⚠ fake", got)
	}
}

func TestToggleProxyStartsAndStops(t *testing.T) {
	eng := &fakeProxyEngine{name: "fake", state: proxy.EngineStopped}
	m := Model{proxyEngine: eng}
	m.proxyStatus = eng.Status(context.Background())

	next, cmd := m.toggleProxy()
	if cmd == nil {
		t.Fatal("stopped proxy must return a start command")
	}
	if !next.(Model).proxyPending {
		t.Error("starting must set proxyPending")
	}
	msg := cmd()
	if _, ok := msg.(proxyResultMsg); !ok {
		t.Fatalf("command returned %T, want proxyResultMsg", msg)
	}
	if eng.started != 1 {
		t.Errorf("started = %d, want 1", eng.started)
	}

	m.proxyPending = false
	m.proxyStatus = eng.Status(context.Background())
	_, cmd = m.toggleProxy()
	if cmd == nil {
		t.Fatal("running proxy must return a stop command")
	}
	_ = cmd()
	if eng.stopped != 1 {
		t.Errorf("stopped = %d, want 1", eng.stopped)
	}
}

func TestToggleProxyReportsUnavailableAndFailures(t *testing.T) {
	eng := &fakeProxyEngine{name: "fake", state: proxy.EngineUnavailable}
	m := Model{proxyEngine: eng}
	next, cmd := m.toggleProxy()
	if cmd != nil {
		t.Error("unavailable engine must not return a command")
	}
	if got := next.(Model).message; !strings.Contains(got, "unavailable") {
		t.Errorf("message = %q, want unavailable", got)
	}

	eng = &fakeProxyEngine{name: "fake", state: proxy.EngineStopped, startErr: errors.New("boom")}
	m = Model{proxyEngine: eng}
	m.proxyPending = true
	if _, cmd := m.toggleProxy(); cmd != nil {
		t.Error("pending proxy operation must not start a second one")
	}
}

func TestProxyResultMsgUpdatesNotice(t *testing.T) {
	eng := &fakeProxyEngine{name: "fake", state: proxy.EngineRunning}
	m := Model{proxyEngine: eng, proxyPending: true}
	next, _ := m.Update(proxyResultMsg{action: "start"})
	got := next.(Model)
	if got.proxyPending {
		t.Error("proxyPending must clear after result")
	}
	if !strings.Contains(got.message, "proxy running") {
		t.Errorf("message = %q, want proxy running", got.message)
	}
	_ = tea.Cmd(nil)
}
