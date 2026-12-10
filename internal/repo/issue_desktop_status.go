package repo

import (
	"strings"
	"time"

	"agentflow/internal/domain"
)

// DesktopClaimView is the authenticated Desktop receipt shown on a requirement.
type DesktopClaimView struct {
	IssueID       string    `json:"-"`
	ProjectID     string    `json:"-"`
	RepositoryID  string    `json:"-"`
	AssigneeID    int64     `json:"-"`
	RunnerID      string    `json:"runnerId"`
	RunnerName    string    `json:"runnerName"`
	ClaimedAt     time.Time `json:"claimedAt"`
	Status        string    `json:"status"`
	DeliveryState string    `json:"deliveryState,omitempty"`
	Historical    bool      `gorm:"-" json:"historical,omitempty"`
}

func (r *IssuesRepo) DesktopIssueClaims(issues []domain.Issue) (map[string]DesktopClaimView, error) {
	out := map[string]DesktopClaimView{}
	ids := make([]string, 0, len(issues))
	candidates := make(map[string]domain.Issue)
	for _, i := range issues {
		if !i.WithoutSOP() || i.RepositoryID == "" || len(i.RepositoryIDs) > 1 || i.ConversationSessionID != "" {
			continue
		}
		ids = append(ids, i.ID)
		candidates[i.ID] = i
	}
	for len(ids) > 0 {
		n := min(len(ids), 500)
		var claims []DesktopClaimView
		if err := r.DB.Model(&DesktopDispatch{}).Where("issue_id IN ? AND claimed_at IS NOT NULL AND engine = ''", ids[:n]).Find(&claims).Error; err != nil {
			return nil, err
		}
		for _, c := range claims {
			i, ok := candidates[c.IssueID]
			if !ok || c.ProjectID != i.ProjectID || c.RepositoryID != i.RepositoryID || c.AssigneeID != i.AssigneeUserID {
				continue
			}
			lifecycle := strings.ToLower(strings.TrimSpace(i.Status))
			c.Historical = lifecycle == "closed" || lifecycle == "cancelled" || i.TrackerClosed() || i.DeliveryLocked() ||
				i.DeliveryUpdatedAt.After(c.ClaimedAt)
			out[c.IssueID] = c
		}
		ids = ids[n:]
	}
	return out, nil
}

// ProjectDesktopIssueStatus maps the current Desktop delivery into the Work
// requirement read model. It never updates the issue, tracker or forge state.
func ProjectDesktopIssueStatus(issue domain.Issue, claim DesktopClaimView) domain.Issue {
	if claim.RunnerID == "" || claim.Historical || issue.Completed() {
		return issue
	}
	switch claim.DeliveryState {
	case "draft", "ready", "queued":
		issue.Status = "todo"
	case "running":
		issue.Status = "in_progress"
	case "awaiting_acceptance":
		issue.Status = "in_review"
	case "accepted":
		issue.Status = "done"
	case "blocked", "revision_required", "failed", "rolled_back":
		issue.Status = "blocked"
	case "cancelled":
		issue.Status = "cancelled"
	case "":
		switch claim.Status {
		case "claimed":
			issue.Status = "todo"
		case "running":
			issue.Status = "in_progress"
		case "succeeded":
			// An older dispatch can report successful execution without acceptance.
			issue.Status = "in_review"
		case "failed":
			issue.Status = "blocked"
		}
	}
	return issue
}

func (r *IssuesRepo) projectDesktopIssueStatuses(issues []domain.Issue) []domain.Issue {
	claims, err := r.DesktopIssueClaims(issues)
	if err == nil {
		for i := range issues {
			issues[i] = ProjectDesktopIssueStatus(issues[i], claims[issues[i].ID])
		}
	}
	return issues
}
