package lifecycle

import (
	"context"
	"errors"
	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
	"testing"
)

type administrativeBoundaryLease struct{ change func() }

func (l administrativeBoundaryLease) AcquireSessionInput(domain.SessionID) (func(), bool) {
	return func() {}, true
}
func (l administrativeBoundaryLease) ValidateSessionMessageInput(context.Context, domain.SessionRecord, string) error {
	l.change()
	return nil
}

func TestAdministrativeLateModeAndProviderNeverEnterPTY(t *testing.T) {
	for _, point := range []string{"provider_read", "guarded_write"} {
		for _, change := range []string{"mode", "harness", "provider", "generation"} {
			t.Run(point+"_"+change, func(t *testing.T) {
				m, st, relay, r, o, c, h := administrativeFixture(t)
				original := st.sessions[c.SessionID]
				mutate := func() {
					v := st.sessions[c.SessionID]
					switch change {
					case "mode":
						v.Mode = domain.SessionModeTUI
					case "harness":
						v.Harness = domain.HarnessClaudeCode
					case "provider":
						v.Metadata.ProviderConversationID = "different"
					case "generation":
						v.Metadata.ControllerGeneration = "different"
					}
					st.sessions[c.SessionID] = v
				}
				if point == "provider_read" {
					r.beforeRead = mutate
				} else {
					m.guard.SetInputLease(administrativeBoundaryLease{mutate})
				}
				if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); !errors.Is(err, errAdministrativeDecisionPending) {
					t.Fatal(err)
				}
				key := "administrative-decision:" + c.PRURL + ":" + string(c.SessionID) + ":" + c.Source.ID
				operation := reviewFeedbackClientID(key, h, 0)
				if len(relay.ids) != 0 || m.react.seen[key] != "" || m.react.attempts[key] != 0 {
					t.Fatal("late binding change wrote or fabricated delivery")
				}
				st.sessions[c.SessionID] = original
				r.beforeRead = nil
				m.guard.SetInputLease(nil)
				if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); !errors.Is(err, errAdministrativeDecisionPending) {
					t.Fatal(err)
				}
				if len(relay.ids) != 1 || relay.ids[0] != operation {
					t.Fatal("same operation was not preserved after refusal")
				}
			})
		}
	}
}

type administrativeGenericOnly struct{ sends int }

func (r *administrativeGenericOnly) Send(context.Context, domain.SessionID, string) error {
	r.sends++
	return nil
}
func TestAdministrativeUnknownTransportHasNoGenericFallback(t *testing.T) {
	_, st, _, r, o, c, _ := administrativeFixture(t)
	transport := &administrativeGenericOnly{}
	m := New(st, transport)
	m.SetAdministrativeDecisionReader(r)
	if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); err == nil || transport.sends != 0 {
		t.Fatal("unknown generic transport was allowed")
	}
}

func TestAdministrativeEqualBodyEditedMetadataRefusesEnqueue(t *testing.T) {
	for _, which := range []string{"source", "task", "authority", "envelope"} {
		for _, change := range []string{"edit_restore", "missing_created", "missing_updated", "malformed", "missing_edit_metadata", "same_second_edit"} {
			t.Run(which+"_"+change, func(t *testing.T) {
				m, _, relay, r, o, c, _ := administrativeFixture(t)
				id := c.Source.ID
				switch which {
				case "task":
					id = c.Task.ID
				case "authority":
					id = c.Authority.ID
				case "envelope":
					id = "90001"
				}
				v := r.snapshot.Comments[id]
				switch change {
				case "edit_restore":
					v.UpdatedAt = "2026-12-10T20:00:00Z"
				case "missing_created":
					v.CreatedAt = ""
				case "missing_updated":
					v.UpdatedAt = ""
				case "malformed":
					v.CreatedAt = "invalid"
				case "missing_edit_metadata":
					v.EditMetadataKnown = false
				case "same_second_edit":
					edited := v.CreatedAt
					v.LastEditedAt = &edited
				}
				r.snapshot.Comments[id] = v
				if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); err == nil || len(relay.ids) != 0 {
					t.Fatal("identical restored body or unusable immutable metadata enqueued")
				}
			})
		}
	}
}

var _ ports.ChatBoundMessenger = (*chatRelay)(nil)
