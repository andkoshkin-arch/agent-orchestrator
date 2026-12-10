package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

var _ ports.AdministrativeDecisionReader = (*Provider)(nil)

// ReadAdministrativeDecisionSnapshot deliberately bypasses the compatibility
// body cache. No dispatch may rely on a deleted/edited source or stale PR head.
func (p *Provider) ReadAdministrativeDecisionSnapshot(ctx context.Context, ref ports.SCMPRRef, ids []string) (ports.AdministrativeDecisionSnapshot, error) {
	var result ports.AdministrativeDecisionSnapshot
	if p == nil || p.client == nil || ref.Repo.Provider != "github" || ref.Repo.Host != "github.com" || ref.Repo.Owner == "" || ref.Repo.Name == "" || ref.Number <= 0 || len(ids) != 4 {
		return result, fmt.Errorf("github administrative decision: invalid reference")
	}
	for _, id := range ids {
		v, err := strconv.ParseUint(id, 10, 64)
		if err != nil || v == 0 || strconv.FormatUint(v, 10) != id {
			return result, fmt.Errorf("github administrative decision: invalid comment id")
		}
	}
	result.Comments = make(map[string]ports.AdministrativeDecisionComment, len(ids))
	for _, id := range ids {
		resp, err := p.client.doRESTWithETag(ctx, repoPath(ref.Repo.Owner, ref.Repo.Name, "issues", "comments", id), nil, "")
		if err != nil {
			return result, err
		}
		var c struct {
			ID       uint64 `json:"id"`
			NodeID   string `json:"node_id"`
			URL      string `json:"html_url"`
			IssueURL string `json:"issue_url"`
			Body     string `json:"body"`
		}
		if err := json.Unmarshal(resp.Body, &c); err != nil || strconv.FormatUint(c.ID, 10) != id {
			return result, fmt.Errorf("github administrative decision: inconsistent comment %s", id)
		}
		result.Comments[id] = ports.AdministrativeDecisionComment{ID: id, NodeID: c.NodeID, URL: c.URL, IssueURL: c.IssueURL, Body: c.Body}
	}
	// Read the PR last, as close as possible to the guarded enqueue.
	resp, err := p.client.doRESTWithETag(ctx, repoPath(ref.Repo.Owner, ref.Repo.Name, "pulls", strconv.Itoa(ref.Number)), nil, "")
	if err != nil {
		return result, err
	}
	var pr struct {
		Number int    `json:"number"`
		State  string `json:"state"`
		Head   struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			SHA string `json:"sha"`
		} `json:"base"`
	}
	if err := json.Unmarshal(resp.Body, &pr); err != nil || pr.Number != ref.Number || pr.State == "" {
		return result, fmt.Errorf("github administrative decision: inconsistent pull request")
	}
	result.HeadSHA, result.BaseSHA, result.Closed = pr.Head.SHA, pr.Base.SHA, pr.State != "open"
	return result, nil
}
