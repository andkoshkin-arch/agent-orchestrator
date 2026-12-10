package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

type administrativeFixtureReader struct {
	snapshot   ports.AdministrativeDecisionSnapshot
	err        error
	calls      int
	beforeRead func()
}

func (r *administrativeFixtureReader) ReadAdministrativeDecisionSnapshot(context.Context, ports.SCMPRRef, []string) (ports.AdministrativeDecisionSnapshot, error) {
	r.calls++
	if r.beforeRead != nil {
		r.beforeRead()
	}
	return r.snapshot, r.err
}

type administrativeInputStopped struct{}

func (r *chatRelay) SendChatBound(ctx context.Context, id domain.SessionID, _ domain.SessionControllerOwner, body string) error {
	return r.Send(ctx, id, body)
}
func (r *administrativeCapturingRelay) SendChatBound(ctx context.Context, id domain.SessionID, _ domain.SessionControllerOwner, body string) error {
	return r.Send(ctx, id, body)
}

type administrativeCapturingRelay struct {
	*chatRelay
	messages []string
}

func (r *administrativeCapturingRelay) Send(ctx context.Context, id domain.SessionID, body string) error {
	r.messages = append(r.messages, body)
	return r.chatRelay.Send(ctx, id, body)
}

func TestAdministrativeDecisionRelaysCompleteSourceBeyondSend4096Limit(t *testing.T) {
	_, st, relay, r, o, c, _ := administrativeFixture(t)
	capture := &administrativeCapturingRelay{chatRelay: relay}
	m := New(st, capture)
	m.SetAdministrativeDecisionReader(r)
	if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); !errors.Is(err, errAdministrativeDecisionPending) {
		t.Fatal(err)
	}
	if len(capture.messages) != 1 || len(capture.messages[0]) <= 4096 || !strings.HasSuffix(capture.messages[0], c.Source.Body) || len(c.Source.Body) != 5136 {
		t.Fatal("complete source clipped or lost before native Chat relay")
	}
}

func (administrativeInputStopped) AcquireSessionInput(domain.SessionID) (func(), bool) {
	return func() {}, false
}

func TestAdministrativeDecisionLatePermissionAndInputStop(t *testing.T) {
	for _, name := range []string{"permission_after_source_read", "terminated_after_source_read", "input_admission_STOP"} {
		t.Run(name, func(t *testing.T) {
			m, st, relay, r, o, c, _ := administrativeFixture(t)
			if name == "input_admission_STOP" {
				m.guard.SetInputLease(administrativeInputStopped{})
			} else {
				r.beforeRead = func() {
					rec := st.sessions[c.SessionID]
					if name == "permission_after_source_read" {
						rec.Activity.State = domain.ActivityBlocked
					} else {
						rec.IsTerminated = true
					}
					st.sessions[c.SessionID] = rec
				}
			}
			if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); !errors.Is(err, errAdministrativeDecisionPending) {
				t.Fatal(err)
			}
			if len(relay.ids) != 0 {
				t.Fatal("guard boundary bypassed")
			}
		})
	}
}

func TestAdministrativeDecisionOwnershipChangesDuringFreshRead(t *testing.T) {
	m, st, relay, r, o, c, _ := administrativeFixture(t)
	r.beforeRead = func() { st.prs[c.SessionID][0].SessionID = "other" }
	if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); err == nil || len(relay.ids) != 0 {
		t.Fatal("native ownership changed before enqueue but was not refused")
	}
}

type administrativeDetailsStore struct {
	*chatNoticeStore
	details domain.PullRequestDetails
}

func (s *administrativeDetailsStore) GetPRDetails(context.Context, string) (domain.PullRequestDetails, bool, error) {
	return s.details, true, nil
}

func TestAdministrativeDecisionCachedDetailsAndSCMEntryPoint(t *testing.T) {
	m, st, relay, r, o, c, _ := administrativeFixture(t)
	cached := &administrativeDetailsStore{chatNoticeStore: st, details: *o.PR.Details}
	m = New(cached, relay)
	m.SetAdministrativeDecisionReader(r)
	o.PR.Details = nil
	if err := m.ApplySCMObservation(ctx, c.SessionID, o); !errors.Is(err, errAdministrativeDecisionPending) {
		t.Fatal(err)
	}
	if len(relay.ids) != 1 {
		t.Fatal("ordinary SCM poll did not route cached administrative envelope")
	}
}

func approvedAdministrativeEnvelope(c administrativeContract, hash string) administrativeEnvelope {
	return administrativeEnvelope{ContractSHA256: hash, SourceID: c.Source.ID, SourceSHA256: c.Source.SHA256, TaskID: c.Task.ID, AuthorityID: c.Authority.ID, SessionID: c.SessionID, PRURL: c.PRURL, HeadSHA: c.HeadSHA, BaseSHA: c.BaseSHA, SourceBody: c.Source.Body}
}
func administrativeEnvelopeBytes(e administrativeEnvelope) string {
	b, _ := json.Marshal(e)
	return administrativeEnvelopePrefix + string(b)
}

func administrativeFixture(t *testing.T) (*Manager, *chatNoticeStore, *chatRelay, *administrativeFixtureReader, ports.SCMObservation, administrativeContract, string) {
	t.Helper()
	c, hash, err := administrativePolicy()
	if err != nil {
		t.Fatal(err)
	}
	m, st, relay, _ := newChatNoticeManager(t, domain.TurnStateQueued)
	st.runs = nil
	rec := st.sessions["w-1"]
	delete(st.sessions, "w-1")
	rec.ID = c.SessionID
	rec.Harness = domain.HarnessCodex
	rec.Metadata.ProviderConversationID = "existing-provider"
	rec.Metadata.ControllerGeneration = "existing-generation"
	rec.ProjectID = domain.ProjectID(c.ProjectID)
	st.sessions[c.SessionID] = rec
	st.prs[c.SessionID] = []domain.PullRequest{{URL: c.PRURL, SessionID: c.SessionID, HeadSHA: c.HeadSHA, BaseSHA: c.BaseSHA}}
	body := administrativeEnvelopeBytes(approvedAdministrativeEnvelope(c, hash))
	comment := domain.PullRequestConversationComment{ID: "IC_REAL_FUTURE_FIXTURE_ONLY", URL: c.PRURL + "#issuecomment-90001", Author: "andkoshkin-arch", Body: body, CreatedAt: time.Date(2026, 12, 10, 19, 59, 0, 0, time.UTC)}
	o := ports.SCMObservation{Fetched: true, Provider: "github", Host: "github.com", Repo: "andkoshkin-arch/Impetus", PR: ports.SCMPRObservation{URL: c.PRURL, Number: 332, HeadSHA: c.HeadSHA, BaseSHA: c.BaseSHA, Details: &domain.PullRequestDetails{Conversation: []domain.PullRequestConversationComment{comment}}}}
	r := &administrativeFixtureReader{snapshot: ports.AdministrativeDecisionSnapshot{HeadSHA: c.HeadSHA, BaseSHA: c.BaseSHA, Comments: map[string]ports.AdministrativeDecisionComment{}}}
	for _, p := range []administrativeSourcePin{c.Source, c.Task, c.Authority} {
		r.snapshot.Comments[p.ID] = ports.AdministrativeDecisionComment{ID: p.ID, URL: p.URL, IssueURL: p.IssueURL, Body: p.Body, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, EditMetadataKnown: true}
	}
	r.snapshot.Comments["90001"] = ports.AdministrativeDecisionComment{ID: "90001", NodeID: comment.ID, URL: comment.URL, IssueURL: "https://api.github.com/repos/andkoshkin-arch/Impetus/issues/332", Body: body, CreatedAt: "2026-12-10T19:59:00Z", UpdatedAt: "2026-12-10T19:59:00Z", EditMetadataKnown: true}
	m.SetAdministrativeDecisionReader(r)
	return m, st, relay, r, o, c, hash
}

func TestAdministrativeEnvelopeExactAuthorityTuple(t *testing.T) {
	c, h, err := administrativePolicy()
	if err != nil {
		t.Fatal(err)
	}
	e := approvedAdministrativeEnvelope(c, h)
	body := administrativeEnvelopeBytes(e)
	if len(c.Source.Body) != 5136 || len(body) > domain.MaxPullRequestCommentBodyBytes || len(body) <= 4096 {
		t.Fatalf("full source/envelope length %d/%d", len(c.Source.Body), len(body))
	}
	if _, ok := parseAdministrativeEnvelope(body, c, h); !ok {
		t.Fatal("approved full source rejected")
	}
	template, err := os.ReadFile("../../../docs/administrative-decision-7597051230-envelope.txt")
	if err != nil || string(template) != body {
		t.Fatalf("reviewed carrier is not the exact complete canonical envelope: %v", err)
	}
	for _, tc := range []struct {
		name   string
		change func(*administrativeEnvelope)
	}{
		{"contract", func(e *administrativeEnvelope) { e.ContractSHA256 = "other" }},
		{"source", func(e *administrativeEnvelope) { e.SourceID = "other" }},
		{"hash", func(e *administrativeEnvelope) { e.SourceSHA256 = "other" }},
		{"task", func(e *administrativeEnvelope) { e.TaskID = "other" }},
		{"authority", func(e *administrativeEnvelope) { e.AuthorityID = "other" }},
		{"session", func(e *administrativeEnvelope) { e.SessionID = "other" }},
		{"pr", func(e *administrativeEnvelope) { e.PRURL = "other" }},
		{"head", func(e *administrativeEnvelope) { e.HeadSHA = "other" }},
		{"base", func(e *administrativeEnvelope) { e.BaseSHA = "other" }},
		{"edited_source", func(e *administrativeEnvelope) { e.SourceBody += "changed" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := e
			tc.change(&bad)
			if _, ok := parseAdministrativeEnvelope(administrativeEnvelopeBytes(bad), c, h); ok {
				t.Fatal("unapproved tuple accepted")
			}
		})
	}
	for _, bad := range []string{body + "\n", body + "{}", strings.Replace(body, "{", "{\"task_id\":\"other\",", 1), strings.Replace(body, "{", "{\"extra\":true,", 1), "SUPERVISOR_DECISION " + body} {
		if _, ok := parseAdministrativeEnvelope(bad, c, h); ok {
			t.Fatal("ambiguous/marker-only envelope accepted")
		}
	}
}

func TestAdministrativeDecisionQueuedRestartAndActualStart(t *testing.T) {
	m, st, relay, r, o, c, h := administrativeFixture(t)
	if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); !errors.Is(err, errAdministrativeDecisionPending) {
		t.Fatal(err)
	}
	if len(relay.ids) != 1 || !strings.HasPrefix(relay.ids[0], "administrative-decision:") {
		t.Fatalf("operations=%v", relay.ids)
	}
	key := "administrative-decision:" + c.PRURL + ":" + string(c.SessionID) + ":" + c.Source.ID
	if m.react.seen[key] != "" {
		t.Fatal("queued marked delivered")
	}
	// Lost reaction write + restart: the durable Chat turn still fences a send.
	st.signatures = map[string]string{}
	m = New(st, relay)
	m.SetAdministrativeDecisionReader(r)
	if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); !errors.Is(err, errAdministrativeDecisionPending) {
		t.Fatal(err)
	}
	if len(relay.ids) != 1 || m.react.seen[key] != "" {
		t.Fatal("restart replayed or invented START")
	}
	st.started[relay.ids[0]] = true
	st.turns[relay.ids[0]] = domain.TurnStateRunning
	if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); err != nil {
		t.Fatal(err)
	}
	if m.react.seen[key] != h || len(relay.ids) != 1 {
		t.Fatal("actual start not settled exactly once")
	}
	// Duplicate envelopes have the same operation, independent of comment ID.
	if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); err != nil || len(relay.ids) != 1 {
		t.Fatalf("duplicate replay: %v", err)
	}
	delete(st.turns, relay.ids[0])
	delete(st.started, relay.ids[0])
	m = New(st, relay)
	m.SetAdministrativeDecisionReader(r)
	if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); err != nil || len(relay.ids) != 1 {
		t.Fatalf("durable actual-start proof lost after pruning: %v", err)
	}
}

func TestAdministrativeDecisionUnstartedTerminalNeverRetries(t *testing.T) {
	for _, state := range []domain.TurnState{domain.TurnStateFailed, domain.TurnStateInterrupted, domain.TurnStateCancelled} {
		t.Run(string(state), func(t *testing.T) {
			m, st, relay, _, o, c, _ := administrativeFixture(t)
			if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); !errors.Is(err, errAdministrativeDecisionPending) {
				t.Fatal(err)
			}
			st.turns[relay.ids[0]] = state
			if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); err == nil {
				t.Fatal("unstarted terminal must surface reconciliation gap")
			}
			key := "administrative-decision:" + c.PRURL + ":" + string(c.SessionID) + ":" + c.Source.ID
			if len(relay.ids) != 1 || m.react.seen[key] != "" {
				t.Fatal("unstarted terminal retried or marked START")
			}
		})
	}
}

func TestAdministrativeDecisionRejectsFreshMismatchBeforeEnqueue(t *testing.T) {
	for _, name := range []string{"source", "task", "authority", "missing_authority", "fresh_head", "fresh_base", "closed", "edited_envelope", "envelope_issue", "source_issue", "source_url", "reader_error"} {
		t.Run(name, func(t *testing.T) {
			m, _, relay, r, o, c, _ := administrativeFixture(t)
			switch name {
			case "source", "task", "authority":
				p := c.Source
				if name == "task" {
					p = c.Task
				}
				if name == "authority" {
					p = c.Authority
				}
				v := r.snapshot.Comments[p.ID]
				v.Body += "edited"
				r.snapshot.Comments[p.ID] = v
			case "missing_authority":
				delete(r.snapshot.Comments, c.Authority.ID)
			case "fresh_head":
				r.snapshot.HeadSHA = "wrong"
			case "fresh_base":
				r.snapshot.BaseSHA = "wrong"
			case "closed":
				r.snapshot.Closed = true
			case "edited_envelope":
				v := r.snapshot.Comments["90001"]
				v.Body += "edited"
				r.snapshot.Comments["90001"] = v
			case "envelope_issue":
				v := r.snapshot.Comments["90001"]
				v.IssueURL = "wrong"
				r.snapshot.Comments["90001"] = v
			case "source_issue":
				v := r.snapshot.Comments[c.Source.ID]
				v.IssueURL = "wrong"
				r.snapshot.Comments[c.Source.ID] = v
			case "source_url":
				v := r.snapshot.Comments[c.Source.ID]
				v.URL = "wrong"
				r.snapshot.Comments[c.Source.ID] = v
			case "reader_error":
				r.err = errors.New("offline fixture failure")
			}
			if err := m.applyAdministrativeDecision(ctx, c.SessionID, o); err == nil {
				t.Fatal("fresh mismatch not reported")
			}
			if len(relay.ids) != 0 {
				t.Fatal("invalid authority/source enqueued")
			}
		})
	}
}

func TestAdministrativeDecisionGuardsAndOrdinaryComments(t *testing.T) {
	for _, name := range []string{"terminated", "exited", "permission", "waiting_input", "TUI", "wrong_owner", "wrong_project", "wrong_session", "wrong_PR", "wrong_PR_number", "wrong_head", "wrong_base", "not_fetched", "ordinary_comment", "missing_reader"} {
		t.Run(name, func(t *testing.T) {
			m, st, relay, r, o, c, _ := administrativeFixture(t)
			id := c.SessionID
			rec := st.sessions[id]
			switch name {
			case "terminated":
				rec.IsTerminated = true
			case "exited":
				rec.Activity.State = domain.ActivityExited
			case "permission":
				rec.Activity.State = domain.ActivityBlocked
			case "waiting_input":
				rec.Activity.State = domain.ActivityWaitingInput
			case "TUI":
				rec.Mode = domain.SessionModeTUI
			case "wrong_owner":
				st.prs[id][0].SessionID = "other"
			case "wrong_project":
				rec.ProjectID = "other"
			case "wrong_session":
				id = "other"
			case "wrong_PR":
				o.PR.URL = "other"
			case "wrong_PR_number":
				o.PR.Number = 7
			case "wrong_head":
				o.PR.HeadSHA = "other"
			case "wrong_base":
				o.PR.BaseSHA = "other"
			case "not_fetched":
				o.Fetched = false
			case "ordinary_comment":
				o.PR.Details.Conversation[0].Body = "SUPERVISOR_REVIEW ordinary human message"
			case "missing_reader":
				m.SetAdministrativeDecisionReader(nil)
			}
			st.sessions[c.SessionID] = rec
			if err := m.applyAdministrativeDecision(ctx, id, o); err != nil && !errors.Is(err, errAdministrativeDecisionPending) {
				t.Fatal(err)
			}
			if len(relay.ids) != 0 || r.calls != 0 {
				t.Fatal("ineligible administrative source entered delivery")
			}
		})
	}
}
