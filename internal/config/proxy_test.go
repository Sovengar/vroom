package config

import "testing"

func TestProxyDefaults(t *testing.T) {
	cfg := withConfig(t, "")
	if cfg.Err != nil {
		t.Fatalf("Err = %v", cfg.Err)
	}
	if cfg.Proxy.Engine != "portless" {
		t.Errorf("proxy.engine = %q, want portless", cfg.Proxy.Engine)
	}
	if cfg.Proxy.Autostart {
		t.Error("proxy.autostart must default to false")
	}
	if got := cfg.KeyFor("proxy"); got != "P" {
		t.Errorf("KeyFor(proxy) = %q, want P", got)
	}
}

func TestProxyConfigParses(t *testing.T) {
	cfg := withConfig(t, "[proxy]\nengine = \"portless\"\nautostart = true\nstart_args = [\"proxy\", \"start\", \"-p\", \"1355\", \"--no-tls\"]\n")
	if cfg.Err != nil {
		t.Fatalf("Err = %v", cfg.Err)
	}
	if !cfg.Proxy.Autostart || len(cfg.Proxy.StartArgs) != 5 {
		t.Errorf("proxy config = %+v", cfg.Proxy)
	}
}
