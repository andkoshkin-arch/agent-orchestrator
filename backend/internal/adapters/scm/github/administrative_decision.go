package github

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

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
	nodeIDs := make([]string, 0, len(ids))
	byNode := map[string]string{}
	for _, id := range ids {
		resp, err := p.client.doRESTWithETag(ctx, repoPath(ref.Repo.Owner, ref.Repo.Name, "issues", "comments", id), nil, "")
		if err != nil {
			return result, err
		}
		var c struct {
			ID        uint64 `json:"id"`
			NodeID    string `json:"node_id"`
			URL       string `json:"html_url"`
			IssueURL  string `json:"issue_url"`
			Body      string `json:"body"`
			CreatedAt string `json:"created_at"`
			UpdatedAt string `json:"updated_at"`
		}
		if err := json.Unmarshal(resp.Body, &c); err != nil || strconv.FormatUint(c.ID, 10) != id || c.NodeID == "" {
			return result, fmt.Errorf("github administrative decision: inconsistent comment %s", id)
		}
		result.Comments[id] = ports.AdministrativeDecisionComment{ID: id, NodeID: c.NodeID, URL: c.URL, IssueURL: c.IssueURL, Body: c.Body, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt}
		nodeIDs = append(nodeIDs, graphQLString(c.NodeID))
		byNode[c.NodeID] = id
	}
	// lastEditedAt stays non-null after edit->restore even if the body and
	// second-resolution REST timestamps become indistinguishable again.
	data, err := p.client.doGraphQL(ctx, "query{nodes(ids:["+strings.Join(nodeIDs, ",")+"]){... on IssueComment{id body url createdAt updatedAt lastEditedAt}}}", nil)
	if err != nil {
		return result, err
	}
	metadata, ok := data["nodes"].([]any)
	if !ok || len(metadata) != len(ids) {
		return result, fmt.Errorf("administrative immutable metadata unavailable")
	}
	seen := map[string]bool{}
	for _, raw := range metadata {
		node, ok := raw.(map[string]any)
		if !ok {
			return result, fmt.Errorf("administrative immutable node unavailable")
		}
		id, known := byNode[str(node["id"])]
		if !known || seen[id] {
			return result, fmt.Errorf("administrative immutable node binding mismatch")
		}
		seen[id] = true
		c := result.Comments[id]
		edited, present := node["lastEditedAt"]
		if !present || c.Body != str(node["body"]) || c.URL != str(node["url"]) || c.CreatedAt != str(node["createdAt"]) || c.UpdatedAt != str(node["updatedAt"]) {
			return result, fmt.Errorf("administrative immutable snapshot changed")
		}
		c.EditMetadataKnown = true
		if edited != nil {
			value, valid := edited.(string)
			if !valid {
				return result, fmt.Errorf("administrative edit metadata malformed")
			}
			c.LastEditedAt = &value
		}
		result.Comments[id] = c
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
