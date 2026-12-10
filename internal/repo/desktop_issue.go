package repo

import (
	"agentflow/internal/domain"
	"strings"
	"time"

	"errors"
	"gorm.io/gorm"
)

const DesktopIssuePrefix = "dt-i-"

// Pending offers are views of current requirements, not leases. A dispatch row
// only exists once a device wins the claim; its primary key arbitrates races.
func issueOffer(row issueRow, runner string, owner int64) (DesktopDispatch, bool) {
	var i domain.Issue
	if row.AssigneeUserID == nil || *row.AssigneeUserID != owner || jsonUnmarshal(row.Payload, &i) != nil || !i.WithoutSOP() || i.ExecutionBlockedReason() != "" || i.Completed() || i.Status == "cancelled" || i.RepositoryID == "" || len(i.RepositoryIDs) > 1 || i.ConversationSessionID != "" {
		return DesktopDispatch{}, false
	}
	prompt := strings.TrimSpace(strings.TrimSpace(i.Title) + "\n\n" + strings.TrimSpace(i.Description))
	if prompt == "" {
		return DesktopDispatch{}, false
	}
	return DesktopDispatch{ID: DesktopIssuePrefix + i.ID, IssueID: i.ID, RunnerID: runner, AssigneeID: owner, ProjectID: i.ProjectID, RepositoryID: i.RepositoryID, Prompt: prompt, Status: "pending", CreatedAt: i.CreatedAt}, true
}

func (r *RunnersRepo) issueOffers(runner string, owner int64, projects []string) ([]DesktopDispatch, error) {
	var rows []issueRow
	err := r.DB.Where("assignee_user_id=? AND project_id IN ? AND "+r.sqlPayloadJSONText("sopMode")+"=? AND NOT EXISTS (SELECT 1 FROM desktop_dispatches d WHERE d.issue_id=issues.id)", owner, projects, domain.IssueSOPNone).Order("created_at,id").Find(&rows).Error
	var offers []DesktopDispatch
	for _, row := range rows {
		if d, ok := issueOffer(row, runner, owner); ok {
			offers = append(offers, d)
		}
	}
	return offers, err
}

func (r *RunnersRepo) ClaimDesktopIssue(id string, runner domain.Runner, project, repository string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var row issueRow
		if err := r.locking(tx).Where("id=? AND project_id=? AND assignee_user_id=?", id, project, runner.OwnerUserID).Take(&row).Error; err != nil {
			return err
		}
		d, ok := issueOffer(row, runner.ID, runner.OwnerUserID)
		if !ok || d.RepositoryID != repository {
			return ErrDispatchConflict
		}
		now := time.Now().UTC()
		d.ClaimedAt = &now
		d.RunnerName = runner.Name
		d.Status = "claimed"
		res := tx.Create(&d)
		if errors.Is(res.Error, gorm.ErrDuplicatedKey) {
			return ErrDispatchConflict
		}
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return ErrDispatchConflict
		}
		return nil
	})
}

type DesktopClaimView struct {
	IssueID       string    `json:"-"`
	RunnerID      string    `json:"runnerId"`
	RunnerName    string    `json:"runnerName"`
	ClaimedAt     time.Time `json:"claimedAt"`
	Status        string    `json:"status"`
	DeliveryState string    `json:"deliveryState,omitempty"`
}

func (r *RunnersRepo) DesktopIssueClaims(issues []domain.Issue) (map[string]DesktopClaimView, error) {
	out := map[string]DesktopClaimView{}
	ids := make([]string, 0, len(issues))
	for _, i := range issues {
		ids = append(ids, i.ID)
	}
	for len(ids) > 0 {
		n := min(len(ids), 500)
		var claims []DesktopClaimView
		if err := r.DB.Model(&DesktopDispatch{}).Where("issue_id IN ? AND claimed_at IS NOT NULL", ids[:n]).Find(&claims).Error; err != nil {
			return nil, err
		}
		for _, c := range claims {
			out[c.IssueID] = c
		}
		ids = ids[n:]
	}
	return out, nil
}
