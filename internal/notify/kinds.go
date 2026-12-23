package notify

import "strings"

// Kinds of notices a person can set up. The stored values are data: add new ones, never rename.
const (
	KindApprovalWaiting = "approval_waiting"
	KindApprovalDecided = "approval_decided"
	KindPostPublished   = "post_published"
	KindPostProblem     = "post_problem"
	KindDecisionNeeded  = "decision_needed"
	KindAccount         = "account"
	KindEmergencyStop   = "emergency_stop"
	KindQueue           = "queue"
	KindBudget          = "budget"
	KindAutomation      = "automation"
	KindBilling         = "billing"
	KindSecurity        = "security"
)

// How a kind reaches somebody by e-mail.
const (
	EmailNow    = "now"
	EmailDigest = "digest"
	EmailOff    = "off"
)

// Preference is what one person wants for one kind.
type Preference struct {
	InApp bool   `json:"in_app"`
	Email string `json:"email"`
}

type kindInfo struct {
	name   string
	def    Preference
	locked bool // cannot be switched off
}

// kinds in the order they are shown.
var kinds = []kindInfo{
	{KindApprovalWaiting, Preference{true, EmailDigest}, false},
	{KindApprovalDecided, Preference{true, EmailDigest}, false},
	{KindPostPublished, Preference{true, EmailOff}, false},
	{KindPostProblem, Preference{true, EmailNow}, false},
	{KindDecisionNeeded, Preference{true, EmailNow}, true},
	{KindAccount, Preference{true, EmailNow}, false},
	{KindEmergencyStop, Preference{true, EmailNow}, true},
	{KindQueue, Preference{true, EmailDigest}, false},
	{KindBudget, Preference{true, EmailDigest}, false},
	{KindAutomation, Preference{true, EmailDigest}, false},
	{KindBilling, Preference{true, EmailNow}, false},
	{KindSecurity, Preference{true, EmailNow}, true},
}

func kindByName(name string) (kindInfo, bool) {
	for _, k := range kinds {
		if k.name == name {
			return k, true
		}
	}
	return kindInfo{}, false
}

// KindOf says which kind a notice belongs to, from its catalogue code and, without one, its type.
func KindOf(code, typ string) string {
	switch {
	case code == "approval_requested" || code == "automation_ai_review" || code == "" && typ == TypeApprovalRequested:
		return KindApprovalWaiting
	case strings.HasPrefix(code, "approval_decided") || code == "" && typ == TypeApprovalDecided:
		return KindApprovalDecided
	case code == "post_published" || code == "" && typ == TypePostPublished:
		return KindPostPublished
	case code == "post_partial" || code == "post_failed" || code == "post_unknown" || code == "tcas_missed" || code == "series_missed" || code == "" && (typ == TypePostFailed || typ == TypePostUnknown):
		return KindPostProblem
	case code == "posts_overdue" || code == "series_paused" || code == "series_stopped":
		return KindDecisionNeeded
	case code == "token_expiring" || code == "account_disconnected" || code == "" && (typ == TypeTokenExpiring || typ == TypeAccountDisconnected):
		return KindAccount
	case code == "emergency_stop":
		return KindEmergencyStop
	case code == "queue_paused_long" || code == "brand_archived":
		return KindQueue
	case strings.HasPrefix(code, "ai_budget") || typ == "ai_budget":
		return KindBudget
	case strings.HasPrefix(code, "billing"):
		return KindBilling
	case typ == "security":
		return KindSecurity
	}
	return KindAutomation
}
