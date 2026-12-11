package account

import (
	"finga/pkg/hub"
)

// SessionsOnly is a module with only its sessions stream, and the notifier its application tells, for the revoke reason test.
func SessionsOnly() (*Module, Notifier) {
	sessions := hub.New[Event](sessionsQueue)
	return &Module{sessions: sessions}, notifier{sessions: sessions}
}

// Cases, CasesDeps and NewCases give the external tests the use cases, which the module does not export.
type (
	Cases     = cases
	CasesDeps = casesDeps
)

var NewCases = newCases
