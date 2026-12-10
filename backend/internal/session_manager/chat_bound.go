package sessionmanager

import (
	"context"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/errors"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// SendChatBound never falls through to a pane or the interface-transition
// outbox. The calling guard holds the existing shared input lease throughout.
func (m *Manager) SendChatBound(ctx context.Context, id domain.SessionID, owner domain.SessionControllerOwner, message string) error {
	rec, found, err := m.store.GetSession(ctx, id)
	if err != nil {
		return err
	}
	if !found || !ports.ValidChatDeliveryBinding(owner) || rec.ControllerOwner() != owner || rec.IsTerminated || rec.Activity.State.NeedsInput() || m.chat == nil {
		return errors.New("Chat binding changed or unavailable; no terminal fallback")
	}
	_, err = m.chat.RelaySessionChatTurn(ports.WithChatDeliveryBinding(ctx, owner), id, message, ports.ClientMessageIDFromContext(ctx), ports.MessageDeliveryOptions{InteractionAt: m.clock()})
	return err
}
