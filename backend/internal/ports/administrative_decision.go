package ports

import (
	"context"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
)

type chatDeliveryBindingKey struct{}

func ValidChatDeliveryBinding(owner domain.SessionControllerOwner) bool {
	return owner.Mode == domain.SessionModeChat && !owner.IsTerminated && owner.Harness != "" && owner.ProviderConversationID != "" && owner.ControllerGeneration != ""
}

// WithChatDeliveryBinding requires a Chat-only transport and this exact
// controller/provider snapshot. It must never enter a TUI transition outbox.
func WithChatDeliveryBinding(ctx context.Context, owner domain.SessionControllerOwner) context.Context {
	return context.WithValue(ctx, chatDeliveryBindingKey{}, owner)
}
func ChatDeliveryBindingFromContext(ctx context.Context) (domain.SessionControllerOwner, bool) {
	v, ok := ctx.Value(chatDeliveryBindingKey{}).(domain.SessionControllerOwner)
	return v, ok
}

// ChatBoundMessenger is explicit capability, not a generic Send fallback.
type ChatBoundMessenger interface {
	SendChatBound(context.Context, domain.SessionID, domain.SessionControllerOwner, string) error
}

// AdministrativeDecisionComment is an untruncated, freshly read source object.
// A provider login or a marker is not authority: the lifecycle allowlist pins
// the complete approved source and authority bytes separately.
type AdministrativeDecisionComment struct {
	ID                string
	NodeID            string
	URL               string
	IssueURL          string
	Body              string
	CreatedAt         string
	UpdatedAt         string
	LastEditedAt      *string
	EditMetadataKnown bool
}

type AdministrativeDecisionSnapshot struct {
	HeadSHA  string
	BaseSHA  string
	Closed   bool
	Comments map[string]AdministrativeDecisionComment
}

// AdministrativeDecisionReader uses the existing authenticated SCM client.
// There is no separate listener, token, transport, or background dispatcher.
type AdministrativeDecisionReader interface {
	ReadAdministrativeDecisionSnapshot(context.Context, SCMPRRef, []string) (AdministrativeDecisionSnapshot, error)
}
