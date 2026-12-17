package engines

import (
	"context"
	"testing"

	"vroom/internal/proxy"
)

func TestUnknownEngineIsUnavailable(t *testing.T) {
	eng := For("caddy", nil)
	st := eng.Status(context.Background())
	if st.State != proxy.EngineUnavailable || st.Reason != proxy.ReasonEngineUnsupported {
		t.Errorf("status = %+v, want unavailable/engine_unsupported", st)
	}
	if err := eng.Start(context.Background()); err == nil {
		t.Error("starting an unsupported engine must return an error")
	}
}

func TestPortlessEngineHasAName(t *testing.T) {
	if got := For("portless", nil).Name(); got != "portless" {
		t.Errorf("Name = %q, want portless", got)
	}
}
