package sessionmanager

import (
	"context"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"github.com/aoagents/agent-orchestrator/backend/internal/sessionguard"
	"testing"
)

func TestChatBoundSendCannotEnterTerminalOrAnotherProvider(t *testing.T) {
	for _, change := range []string{"none", "mode", "provider", "generation", "unknown"} {
		t.Run(change, func(t *testing.T) {
			launcher := &recordingLauncher{}
			m, st, _ := newChatManager(launcher)
			terminal := &fakeMessenger{}
			m.messenger = sessionguard.New(st, terminal, nil)
			rec := domain.SessionRecord{ID: "w", ProjectID: "mer", Mode: domain.SessionModeChat, Harness: domain.HarnessCodex, Activity: domain.Activity{State: domain.ActivityIdle}}
			rec.Metadata.ProviderConversationID = "p"
			rec.Metadata.ControllerGeneration = "g"
			expected := rec.ControllerOwner()
			switch change {
			case "mode":
				rec.Mode = domain.SessionModeTUI
			case "provider":
				rec.Metadata.ProviderConversationID = "other"
			case "generation":
				rec.Metadata.ControllerGeneration = "other"
			case "unknown":
				expected.ProviderConversationID = ""
			}
			st.sessions["w"] = rec
			ctx := ports.WithClientMessageID(context.Background(), "administrative-decision:stable-operation")
			err := m.SendChatBound(ctx, "w", expected, "source decision")
			if change == "none" {
				if err != nil || len(launcher.relayed) != 1 || launcher.relayIDs[0] != "administrative-decision:stable-operation" {
					t.Fatalf("valid bound relay failed: %v", err)
				}
			} else if err == nil || len(launcher.relayed) != 0 {
				t.Fatal("wrong mode/provider entered Chat relay")
			}
			if len(terminal.msgs) != 0 {
				t.Fatal("bound send fell through to terminal")
			}
		})
	}
}
