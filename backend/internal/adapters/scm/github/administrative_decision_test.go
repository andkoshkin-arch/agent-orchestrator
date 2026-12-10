package github

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aoagents/agent-orchestrator/backend/internal/ports"
)

func TestAdministrativeSnapshotFreshFullSourcesAndPRBinding(t *testing.T) {
	body := strings.Repeat("a", 5136)
	head := "head"
	calls := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		if r.URL.Path == "/graphql" {
			nodes := []map[string]any{}
			for _, id := range []string{"1", "2", "3", "4"} {
				nodes = append(nodes, map[string]any{"id": "NODE" + id, "body": body, "url": "https://github.com/o/r/issues/331#issuecomment-" + id, "createdAt": "2026-12-10T19:00:00Z", "updatedAt": "2026-12-10T19:00:00Z", "lastEditedAt": nil})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"nodes": nodes}})
			return
		}
		if r.Method != http.MethodGet || r.Header.Get("If-None-Match") != "" {
			t.Error("source read must be a fresh GET")
		}
		w.Header().Set("ETag", "old-cached-version")
		if strings.Contains(r.URL.Path, "/pulls/") {
			_ = json.NewEncoder(w).Encode(map[string]any{"number": 332, "state": "open", "head": map[string]string{"sha": head}, "base": map[string]string{"sha": "base"}})
			return
		}
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		var numeric json.Number = json.Number(id)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": numeric, "node_id": "NODE" + id, "html_url": "https://github.com/o/r/issues/331#issuecomment-" + id, "issue_url": "https://api.github.com/repos/o/r/issues/331", "body": body, "created_at": "2026-12-10T19:00:00Z", "updated_at": "2026-12-10T19:00:00Z"})
	}))
	defer srv.Close()
	p := &Provider{client: NewClient(ClientOptions{HTTPClient: srv.Client(), RESTBase: srv.URL, GraphQLURL: srv.URL + "/graphql"})}
	ref := ports.SCMPRRef{Repo: ports.SCMRepo{Provider: "github", Host: "github.com", Owner: "o", Name: "r"}, Number: 332}
	ids := []string{"1", "2", "3", "4"}
	first, err := p.ReadAdministrativeDecisionSnapshot(context.Background(), ref, ids)
	if err != nil {
		t.Fatal(err)
	}
	if first.Comments["1"].Body != body || len(first.Comments["1"].Body) != 5136 || first.HeadSHA != "head" {
		t.Fatal("full source/current binding lost")
	}
	body = "edited"
	head = "new-head"
	second, err := p.ReadAdministrativeDecisionSnapshot(context.Background(), ref, ids)
	if err != nil {
		t.Fatal(err)
	}
	if second.Comments["1"].Body != "edited" || second.HeadSHA != "new-head" {
		t.Fatal("cached authority/head replayed")
	}
	if len(calls) != 12 || calls[5] != "/repos/o/r/pulls/332" || calls[11] != "/repos/o/r/pulls/332" || !second.Comments["1"].EditMetadataKnown {
		t.Fatalf("PR must be read last: %v", calls)
	}
}

func TestAdministrativeSnapshotRejectsUnavailableOrInconsistentSource(t *testing.T) {
	for _, mode := range []string{"deleted", "invalid_id", "missing_PR", "wrong_PR"} {
		t.Run(mode, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "deleted" {
					http.Error(w, "deleted source", http.StatusNotFound)
					return
				}
				if strings.Contains(r.URL.Path, "/pulls/") {
					if mode == "missing_PR" {
						_, _ = w.Write([]byte(`{}`))
					} else {
						_, _ = w.Write([]byte(`{"number":7,"state":"open"}`))
					}
					return
				}
				id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
				if mode == "invalid_id" {
					id = "999"
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"id": json.Number(id), "body": "full source"})
			}))
			defer srv.Close()
			p := &Provider{client: NewClient(ClientOptions{HTTPClient: srv.Client(), RESTBase: srv.URL, GraphQLURL: srv.URL + "/graphql"})}
			ref := ports.SCMPRRef{Repo: ports.SCMRepo{Provider: "github", Host: "github.com", Owner: "o", Name: "r"}, Number: 332}
			if _, err := p.ReadAdministrativeDecisionSnapshot(context.Background(), ref, []string{"1", "2", "3", "4"}); err == nil {
				t.Fatal("inconsistent source accepted")
			}
		})
	}
}
