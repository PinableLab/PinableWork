package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"io"
	"net/http"
	"strings"
)

// POST /api/runners/desktop/progress is machine-only; it cannot accept a delivery.
func (h *runnersHandlers) desktopDispatchProgress(c *gin.Context) {
	r, ok := h.runnerSessionAuth(c)
	if !ok {
		return
	}
	if r.OwnerUserID <= 0 || !strings.HasPrefix(r.ID, domain.RunnerDesktopProbeIDPrefix) {
		c.Status(403)
		return
	}
	var in struct {
		DeliveryID string `json:"deliveryId"`
		State      string `json:"state"`
		Version    uint64 `json:"version"`
		TaskID     string `json:"taskId"`
		Action     string `json:"action"`
		Summary    string `json:"summary"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || !strings.HasPrefix(in.TaskID, "dt-") || len(in.TaskID) > 64+len(repo.DesktopIssuePrefix) {
		c.Status(400)
		return
	}
	in.Summary = strings.TrimSpace(in.Summary)
	switch in.Action {
	case "claim", "sync":
		if in.Summary != "" {
			c.Status(400)
			return
		}
	case "fail":
		if len(in.Summary) == 0 || len(in.Summary) > 8192 {
			c.Status(400)
			return
		}
	default:
		c.Status(400)
		return
	}
	if in.Action == "claim" && strings.HasPrefix(in.TaskID, repo.DesktopIssuePrefix) {
		id := strings.TrimPrefix(in.TaskID, repo.DesktopIssuePrefix)
		issue, ok := h.repo.Issue(id)
		if !ok || issue.AssigneeUserID != r.OwnerUserID {
			c.Status(404)
			return
		}
		p, ok := h.repo.Project(issue.ProjectID)
		if !ok || !p.HasWritableMember(r.OwnerUserID) {
			c.Status(403)
			return
		}
		repository, ok := h.repo.Repository(issue.RepositoryID)
		if !ok || repository.ProjectID != p.ID {
			c.Status(404)
			return
		}
		err := h.repo.ClaimDesktopIssue(id, r, p.ID, repository.ID)
		if errors.Is(err, repo.ErrDispatchConflict) || errors.Is(err, gorm.ErrRecordNotFound) {
			c.Status(409)
			return
		}
		if err != nil {
			c.Status(500)
			return
		}
		c.JSON(200, gin.H{"taskId": in.TaskID, "status": "claimed"})
		return
	}
	d, err := h.repo.DeviceDispatch(in.TaskID, r.ID, r.OwnerUserID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.Status(404)
		return
	}
	if err != nil {
		c.Status(500)
		return
	}
	p, ok := h.repo.Project(d.ProjectID)
	if !ok || !p.HasWritableMember(r.OwnerUserID) {
		c.Status(403)
		return
	}
	repository, ok := h.repo.Repository(d.RepositoryID)
	if !ok || repository.ProjectID != p.ID {
		c.Status(404)
		return
	}
	if d.Engine != "" {
		c.Status(410)
		return
	}
	var state string
	if in.Action == "sync" {
		state, err = h.repo.SyncDesktopDelivery(d, in.DeliveryID, in.State, in.Version)
	} else {
		state, err = h.repo.AdvanceDesktopDispatch(d, in.Action, in.Summary)
	}
	if errors.Is(err, repo.ErrDispatchConflict) {
		c.JSON(409, gin.H{"error": "派单状态已变化，禁止重复执行"})
		return
	}
	if err != nil {
		c.Status(500)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"taskId": d.ID, "status": state})
}
