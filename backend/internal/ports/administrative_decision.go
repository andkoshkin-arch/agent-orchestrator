package ports

import "context"

// AdministrativeDecisionComment is an untruncated, freshly read source object.
// A provider login or a marker is not authority: the lifecycle allowlist pins
// the complete approved source and authority bytes separately.
type AdministrativeDecisionComment struct {
	ID       string
	NodeID   string
	URL      string
	IssueURL string
	Body     string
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
