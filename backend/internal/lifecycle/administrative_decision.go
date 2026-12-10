package lifecycle

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/aoagents/agent-orchestrator/backend/internal/domain"
	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

// This is an explicitly owner-approved, single-use downstream qualification,
// not a general command inbox. Adding a tuple is an authority/code change.
//
//go:embed administrative_decision_allowlist.json
var administrativeAllowlistJSON []byte

const administrativeEnvelopePrefix = "INC_ADMINISTRATIVE_DECISION_V1\n"

var errAdministrativeDecisionPending = errors.New("administrative decision not started; retain SCM cursor and reconcile same operation")

type administrativeSourcePin struct {
	ID           string  `json:"id"`
	URL          string  `json:"url"`
	IssueURL     string  `json:"issue_url"`
	SHA256       string  `json:"sha256"`
	Body         string  `json:"body"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
	LastEditedAt *string `json:"last_edited_at"`
}

type administrativeContract struct {
	Version   int                     `json:"version"`
	SessionID domain.SessionID        `json:"session_id"`
	ProjectID string                  `json:"project_id"`
	PRURL     string                  `json:"pr_url"`
	HeadSHA   string                  `json:"head_sha"`
	BaseSHA   string                  `json:"base_sha"`
	Source    administrativeSourcePin `json:"source"`
	Task      administrativeSourcePin `json:"task"`
	Authority administrativeSourcePin `json:"authority"`
}

type administrativeEnvelope struct {
	ContractSHA256 string           `json:"contract_sha256"`
	SourceID       string           `json:"source_id"`
	SourceSHA256   string           `json:"source_sha256"`
	TaskID         string           `json:"task_id"`
	AuthorityID    string           `json:"authority_id"`
	SessionID      domain.SessionID `json:"session_id"`
	PRURL          string           `json:"pr_url"`
	HeadSHA        string           `json:"head_sha"`
	BaseSHA        string           `json:"base_sha"`
	SourceBody     string           `json:"source_body"`
}

func administrativeSHA(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func administrativePolicy() (administrativeContract, string, error) {
	var c administrativeContract
	err := json.Unmarshal(administrativeAllowlistJSON, &c)
	if err != nil || c.Version != 1 || c.SessionID == "" || c.ProjectID == "" || c.PRURL == "" || len(c.HeadSHA) != 40 || len(c.BaseSHA) != 40 {
		return c, "", fmt.Errorf("invalid administrative decision allowlist")
	}
	for _, pin := range []administrativeSourcePin{c.Source, c.Task, c.Authority} {
		if pin.ID == "" || pin.URL == "" || pin.IssueURL == "" || pin.Body == "" || administrativeSHA(pin.Body) != pin.SHA256 || !administrativeUnedited(pin.CreatedAt, pin.UpdatedAt) || pin.LastEditedAt != nil {
			return c, "", fmt.Errorf("invalid administrative decision source pin")
		}
	}
	return c, fmt.Sprintf("%x", sha256.Sum256(administrativeAllowlistJSON)), nil
}

func administrativeUnedited(created, updated string) bool {
	c, err := time.Parse(time.RFC3339Nano, created)
	if err != nil || c.IsZero() {
		return false
	}
	u, err := time.Parse(time.RFC3339Nano, updated)
	return err == nil && !u.IsZero() && c.Equal(u)
}

func parseAdministrativeEnvelope(body string, c administrativeContract, contractSHA string) (administrativeEnvelope, bool) {
	var e administrativeEnvelope
	if !strings.HasPrefix(body, administrativeEnvelopePrefix) || len(body) > domain.MaxPullRequestCommentBodyBytes {
		return e, false
	}
	d := json.NewDecoder(bytes.NewBufferString(strings.TrimPrefix(body, administrativeEnvelopePrefix)))
	d.DisallowUnknownFields()
	if d.Decode(&e) != nil || d.Decode(new(any)) != io.EOF {
		return e, false
	}
	// Canonical exact bytes exclude duplicate JSON keys, trailing material and
	// ambiguous envelope encodings. The reviewed example is the byte carrier.
	canonical, err := json.Marshal(e)
	if err != nil || body != administrativeEnvelopePrefix+string(canonical) {
		return e, false
	}
	return e, e.ContractSHA256 == contractSHA && e.SourceID == c.Source.ID && e.SourceSHA256 == c.Source.SHA256 && e.TaskID == c.Task.ID && e.AuthorityID == c.Authority.ID && e.SessionID == c.SessionID && e.PRURL == c.PRURL && e.HeadSHA == c.HeadSHA && e.BaseSHA == c.BaseSHA && e.SourceBody == c.Source.Body && administrativeSHA(e.SourceBody) == c.Source.SHA256
}

func (m *Manager) SetAdministrativeDecisionReader(reader ports.AdministrativeDecisionReader) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.administrativeDecisions = reader
}

// applyAdministrativeDecision consumes only a fetched observation for the
// already-owned, exact PR. All source objects are re-read before enqueue; the
// existing guard rechecks permission/liveness/input admission at the boundary.
func (m *Manager) applyAdministrativeDecision(ctx context.Context, id domain.SessionID, o ports.SCMObservation) error {
	c, contractSHA, err := administrativePolicy()
	if err != nil {
		return err
	}
	if !o.Fetched || id != c.SessionID || o.Provider != "github" || o.Host != "github.com" || o.Repo != "andkoshkin-arch/Impetus" || o.PR.Number != 332 || o.PR.URL != c.PRURL || o.PR.HeadSHA != c.HeadSHA || o.PR.BaseSHA != c.BaseSHA || o.PR.Closed || o.PR.Merged {
		return nil
	}
	rec, ok, err := m.store.GetSession(ctx, id)
	if err != nil || !ok {
		return err
	}
	pr, owned, err := m.store.GetPR(ctx, c.PRURL)
	if err != nil || !owned {
		return err
	}
	if pr.SessionID != id || pr.HeadSHA != c.HeadSHA || pr.BaseSHA != c.BaseSHA || pr.Closed || pr.Merged {
		return nil
	}
	details := o.PR.Details
	if details == nil {
		if store, ok := m.store.(interface {
			GetPRDetails(context.Context, string) (domain.PullRequestDetails, bool, error)
		}); ok {
			d, found, err := store.GetPRDetails(ctx, c.PRURL)
			if err != nil {
				return err
			}
			if found {
				details = &d
			}
		}
	}
	if details == nil {
		return nil
	}
	m.mu.Lock()
	reader := m.administrativeDecisions
	m.mu.Unlock()
	// Keep the existing <type>:<PRURL>:<extra> persistence grouping.
	key := "administrative-decision:" + c.PRURL + ":" + string(id) + ":" + c.Source.ID
	// Serialize validation and delivery; sendOnce has its own existing key lock.
	defer m.react.lockKey("validate:" + key)()
	for _, comment := range details.Conversation {
		if _, ok := parseAdministrativeEnvelope(comment.Body, c, contractSHA); !ok {
			continue
		}
		// An actual approved envelope must not be acknowledged and forgotten
		// while permission/STOP/controller readiness prevents its delivery.
		// The observer already retains its cursor on lifecycle errors.
		if string(rec.ProjectID) != c.ProjectID || rec.Harness != domain.HarnessCodex || !ports.ValidChatDeliveryBinding(rec.ControllerOwner()) || rec.IsTerminated || rec.Activity.State == domain.ActivityExited || rec.Activity.State.NeedsInput() || domain.NormalizeSessionMode(rec.Mode) != domain.SessionModeChat || m.guard == nil || reader == nil {
			return errAdministrativeDecisionPending
		}
		if _, ok := m.store.(reviewNoticeChatStore); !ok {
			return errAdministrativeDecisionPending // No terminal fallback.
		}
		envelopeID := strings.TrimPrefix(comment.URL, c.PRURL+"#issuecomment-")
		n, err := strconv.ParseUint(envelopeID, 10, 64)
		if err != nil || n == 0 || strconv.FormatUint(n, 10) != envelopeID {
			continue
		}
		checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		snapshot, err := reader.ReadAdministrativeDecisionSnapshot(checkCtx, ports.SCMPRRef{Repo: ports.SCMRepo{Provider: "github", Host: "github.com", Owner: "andkoshkin-arch", Name: "Impetus", Repo: o.Repo}, Number: 332, URL: c.PRURL}, []string{c.Source.ID, c.Task.ID, c.Authority.ID, envelopeID})
		cancel()
		if err != nil {
			return err
		}
		if snapshot.Closed || snapshot.HeadSHA != c.HeadSHA || snapshot.BaseSHA != c.BaseSHA {
			return fmt.Errorf("administrative decision: current PR binding changed")
		}
		for _, pin := range []administrativeSourcePin{c.Source, c.Task, c.Authority} {
			actual, found := snapshot.Comments[pin.ID]
			if !found || actual.ID != pin.ID || actual.URL != pin.URL || actual.IssueURL != pin.IssueURL || actual.Body != pin.Body || administrativeSHA(actual.Body) != pin.SHA256 || actual.CreatedAt != pin.CreatedAt || actual.UpdatedAt != pin.UpdatedAt || !administrativeUnedited(actual.CreatedAt, actual.UpdatedAt) || !actual.EditMetadataKnown || actual.LastEditedAt != nil {
				return fmt.Errorf("administrative decision: source/authority mismatch for %s", pin.ID)
			}
		}
		actual, found := snapshot.Comments[envelopeID]
		if !found || actual.NodeID != comment.ID || actual.ID != envelopeID || actual.URL != comment.URL || actual.IssueURL != "https://api.github.com/repos/andkoshkin-arch/Impetus/issues/332" || actual.Body != comment.Body || !administrativeUnedited(actual.CreatedAt, actual.UpdatedAt) || !actual.EditMetadataKnown || actual.LastEditedAt != nil {
			return fmt.Errorf("administrative decision: envelope changed")
		}
		// Native ownership may have changed during the provider reads.
		current, owned, err := m.store.GetPR(ctx, c.PRURL)
		if err != nil {
			return err
		}
		if !owned || current.SessionID != id || current.HeadSHA != c.HeadSHA || current.BaseSHA != c.BaseSHA || current.Closed || current.Merged {
			return fmt.Errorf("administrative decision: native PR binding changed before enqueue")
		}
		msg := fmt.Sprintf("INC administrative decision — exact owner-approved diagnostic delivery.\nOperation: %s\nEnvelope: %s\nCanonical source: %s\nSource task: %s\nOwner record: %s\nContract SHA256: %s\nSource body SHA256: %s\nTarget session: %s\nExpected PR head/base: %s / %s\n\nValidate these bindings and record actual UTC/monotonic receipt through the accepted writer. The useful action is safe validation and a durable diagnostic receipt ONLY. Do not automatically resume product task7590298014, Prod or BDP. No new permission, session or retry handle is created.\n\nComplete immutable canonical source body follows:\n%s", reviewFeedbackClientID(key, contractSHA, 0), comment.URL, c.Source.URL, c.Task.ID, c.Authority.URL, contractSHA, c.Source.SHA256, id, c.HeadSHA, c.BaseSHA, c.Source.Body)
		// maxAttempts=1: settle the same durable Chat operation after UNKNOWN,
		// failure or restart; never manufacture a second operation/retry ID.
		outcome, err := m.sendOnce(ports.WithChatDeliveryBinding(ctx, rec.ControllerOwner()), id, c.PRURL, key, contractSHA, msg, 1, false)
		slog.Default().InfoContext(ctx, "administrative decision reconciled", "session", id, "source", c.Source.ID, "envelope", envelopeID, "operation", reviewFeedbackClientID(key, contractSHA, 0), "outcome", outcome, "err", err)
		if err == nil && outcome == sendOnceSuppressed {
			return errAdministrativeDecisionPending
		}
		return err
	}
	return nil
}
