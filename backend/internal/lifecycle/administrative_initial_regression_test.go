package lifecycle

import (
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"testing"
)

// The same regression runs against the initial reviewed head and the correction.
func TestAdministrativeLateModeInitialRegression(t *testing.T) {
	m, st, relay, r, o, c, _ := administrativeFixture(t)
	r.beforeRead = func() {
		rec := st.sessions[c.SessionID]
		rec.Mode = domain.SessionModeTUI
		st.sessions[c.SessionID] = rec
	}
	_ = m.applyAdministrativeDecision(ctx, c.SessionID, o)
	if len(relay.ids) != 0 {
		t.Fatalf("late Chat->TUI reached generic writer: calls=%d", len(relay.ids))
	}
}
