package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

type issueDeletionView struct {
	domain.Issue
	DesktopClaim          *repo.DesktopClaimView   `json:"desktopClaim,omitempty"`
	DeletionAllowed       bool                     `json:"deletionAllowed"`
	DeletionRequiresForce bool                     `json:"deletionRequiresForce,omitempty"`
	DeletionBlock         *repo.IssueDeletionBlock `json:"deletionBlock,omitempty"`
	ClosureAllowed        bool                     `json:"closureAllowed"`
}

func (h issuesHandlers) issueDeletionViews(issues []domain.Issue) ([]issueDeletionView, error) {
	claims, err := h.repo.DesktopIssueClaims(issues)
	if err != nil {
		return nil, err
	}
	for i := range issues {
		issues[i] = repo.ProjectDesktopIssueStatus(issues[i], claims[issues[i].ID])
	}
	return h.issueDeletionViewsWithClaims(issues, claims)
}

func (h issuesHandlers) issueDeletionViewsWithClaims(issues []domain.Issue, claims map[string]repo.DesktopClaimView) ([]issueDeletionView, error) {
	if issues == nil {
		return nil, nil
	}
	states, err := h.repo.IssueDeletionStates(issues)
	if err != nil {
		return nil, err
	}
	out := make([]issueDeletionView, 0, len(issues))
	for _, issue := range issues {
		var claim *repo.DesktopClaimView
		if c, ok := claims[issue.ID]; ok {
			claim = &c
		}
		state := states[issue.ID]
		out = append(out, issueDeletionView{
			Issue: issue, DesktopClaim: claim,
			DeletionAllowed:       state.Block == nil,
			DeletionRequiresForce: state.RequiresForce(),
			DeletionBlock:         state.Block,
			ClosureAllowed:        state.Block == nil,
		})
	}
	return out, nil
}

func (h issuesHandlers) writeIssueView(c *gin.Context, status int, issue domain.Issue) {
	views, err := h.issueDeletionViews([]domain.Issue{issue})
	if err != nil {
		respond(c, err)
		return
	}
	c.JSON(status, views[0])
}
