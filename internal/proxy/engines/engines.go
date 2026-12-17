// Package engines is the single registry mapping a configured engine name to its proxy adapter.
package engines

import (
	"context"
	"errors"

	"vroom/internal/portless"
	"vroom/internal/proxy"
)

// For resolves the configured engine. Unknown names return an unavailable adapter so the TUI shows a warning icon instead of crashing on a future engine not yet built.
func For(name string, startArgs []string) proxy.Engine {
	switch name {
	case "", "portless":
		opts := []portless.ClientOption{}
		if len(startArgs) > 0 {
			opts = append(opts, portless.WithStartArgs(startArgs))
		}
		if portless.IsTestBinary() {
			return portless.New(opts...)
		}
		return portless.Default(opts...)
	default:
		return unavailable{name: name}
	}
}

type unavailable struct{ name string }

func (u unavailable) Name() string { return u.name }
func (u unavailable) Status(context.Context) proxy.EngineStatus {
	return proxy.EngineStatus{Engine: u.name, State: proxy.EngineUnavailable, Reason: proxy.ReasonEngineUnsupported}
}
func (u unavailable) Start(context.Context) error { return errors.New(proxy.ReasonEngineUnsupported) }
func (u unavailable) Stop(context.Context) error  { return errors.New(proxy.ReasonEngineUnsupported) }
func (u unavailable) Lookup(string) (int, bool, error) {
	return 0, false, errors.New(proxy.ReasonEngineUnsupported)
}
func (u unavailable) ApplyContext(_ context.Context, name string, _ int, _ proxy.Ownership) proxy.Result {
	return proxy.Degraded(name, proxy.ReasonEngineUnsupported)
}
func (u unavailable) RemoveAbsent(string) error { return errors.New(proxy.ReasonEngineUnsupported) }
