package portless

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"vroom/internal/proxy"
)

func TestEngineLifecycleReadsProxyPort(t *testing.T) {
	dir := t.TempDir()
	portFile := filepath.Join(dir, "proxy.port")
	starts := 0
	c := New(
		WithBinary("/fake/portless"),
		WithStateDir(dir),
		WithExec(func(_ context.Context, _ string, args ...string) (string, int, error) {
			if len(args) >= 2 && args[0] == "proxy" && args[1] == "start" {
				starts++
				if err := os.WriteFile(portFile, []byte("1355\n"), 0o644); err != nil {
					return "", 1, err
				}
			}
			if len(args) >= 2 && args[0] == "proxy" && args[1] == "stop" {
				if err := os.Remove(portFile); err != nil && !os.IsNotExist(err) {
					return "", 1, err
				}
			}
			return "", 0, nil
		}),
	)
	if got := c.Status(context.Background()); got.State != proxy.EngineStopped || !got.Available {
		t.Fatalf("stopped status = %+v", got)
	}
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	got := c.Status(context.Background())
	if got.State != proxy.EngineRunning || !got.Running || got.Port != 1355 {
		t.Errorf("running status = %+v, want running on 1355", got)
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if got := c.Status(context.Background()); got.State != proxy.EngineStopped {
		t.Errorf("after Stop status = %+v, want stopped", got)
	}
}

func TestEngineUnavailableWithoutBinary(t *testing.T) {
	c := New(WithStateDir(t.TempDir()))
	got := c.Status(context.Background())
	if got.State != proxy.EngineUnavailable || got.Available || got.Reason != proxy.ReasonPortlessMissing {
		t.Errorf("status = %+v, want unavailable/portless_not_found", got)
	}
}
