package portless

import (
	"context"
	"errors"
	"fmt"
	"time"

	"vroom/internal/proxy"
)

// Name identifies the adapter in config and in the TUI status.
func (c *Client) Name() string { return "portless" }

// Status reads the binary presence and proxy.port; it never assumes a fixed port and never starts anything.
func (c *Client) Status(ctx context.Context) proxy.EngineStatus {
	st := proxy.EngineStatus{Engine: c.Name(), State: proxy.EngineUnavailable, Reason: ReasonPortlessMissing}
	if !c.HasBinary() {
		return st
	}
	st.Available = true
	if port, err := c.ProxyPort(); err == nil && port > 0 {
		st.State = proxy.EngineRunning
		st.Running = true
		st.Port = port
		return st
	}
	st.State = proxy.EngineStopped
	st.Reason = ReasonProxyNotRunning
	return st
}

// Start launches the adapter's proxy daemon. The command is argv, never a shell string.
func (c *Client) Start(ctx context.Context) error {
	if !c.HasBinary() {
		return errors.New(ReasonPortlessMissing)
	}
	// Idempotent: an already-running proxy is left untouched (autostart and a manual toggle can race).
	if st := c.Status(ctx); st.Running {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	_, code, err := c.exec(runCtx, c.bin, c.startArgs...)
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("%s: portless proxy start exited %d", ReasonPortlessFailed, code)
	}
	// Give the daemon a short window to publish proxy.port so the icon flips on the same tick.
	if c.verifyWait > 0 {
		deadline := time.Now().Add(min(c.verifyWait, time.Second))
		for time.Now().Before(deadline) {
			if port, err := c.ProxyPort(); err == nil && port > 0 {
				return nil
			}
			if runCtx.Err() != nil {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	return nil
}

// Stop stops the adapter's proxy daemon.
func (c *Client) Stop(ctx context.Context) error {
	if !c.HasBinary() {
		return errors.New(ReasonPortlessMissing)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	_, code, err := c.exec(runCtx, c.bin, "proxy", "stop")
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("%s: portless proxy stop exited %d", ReasonPortlessFailed, code)
	}
	return nil
}
