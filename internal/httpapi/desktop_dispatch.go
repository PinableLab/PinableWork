package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

const desktopInboxCapability = "desktop.inbox/v1"

var desktopEngineID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

func (h *runnersHandlers) createDesktopDispatch(c *gin.Context) {
	user, ok := h.requestUser(c.Request, true)
	if !ok || user.ID <= 0 {
		c.Status(http.StatusUnauthorized)
		return
	}
	var in struct {
		ProjectID    string `json:"projectId"`
		RepositoryID string `json:"repositoryId"`
		RunnerID     string `json:"runnerId"`
		Engine       string `json:"engine"`
		Prompt       string `json:"prompt"`
		AssigneeID   int64  `json:"assigneeId"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || !desktopEngineID.MatchString(in.Engine) || strings.TrimSpace(in.Prompt) == "" || len(in.Prompt) > 16384 || in.AssigneeID <= 0 {
		c.JSON(400, gin.H{"error": "无效的桌面派单请求"})
		return
	}
	p, ok := h.repo.Project(in.ProjectID)
	if !ok || !p.HasWritableMember(user.ID) || !p.HasWritableMember(in.AssigneeID) {
		c.Status(403)
		return
	}
	repository, ok := h.repo.Repository(in.RepositoryID)
	if !ok || repository.ProjectID != p.ID {
		c.Status(404)
		return
	}
	r, ok := h.repo.Runner(in.RunnerID)
	if !ok || !strings.HasPrefix(r.ID, domain.RunnerDesktopProbeIDPrefix) || r.OwnerUserID != in.AssigneeID {
		c.Status(404)
		return
	}
	if r.Status != domain.RunnerStatusOnline || !slices.ContainsFunc(r.Runtimes, func(rt domain.RunnerRuntime) bool {
		return rt.Provider == domain.RunnerProviderDesktop && rt.Status == domain.RuntimeStatusOnline && slices.Contains(rt.Capabilities, desktopInboxCapability)
	}) {
		c.JSON(409, gin.H{"error": "目标 Desktop 未在线提供收件箱能力"})
		return
	}
	d := repo.DesktopDispatch{ID: "dt-" + randomID(), RunnerID: r.ID, RepositoryID: repository.ID, ProjectID: p.ID, Engine: in.Engine, Prompt: in.Prompt, CreatorID: user.ID, AssigneeID: in.AssigneeID, Status: "pending"}
	if err := h.repo.CreateDesktopDispatch(&d); err != nil {
		c.Status(500)
		return
	}
	c.JSON(201, d)
}
func (h *runnersHandlers) desktopInbox(c *gin.Context) {
	r, ok := h.runnerSessionAuth(c)
	if !ok {
		return
	}
	if r.OwnerUserID <= 0 || !strings.HasPrefix(r.ID, domain.RunnerDesktopProbeIDPrefix) {
		c.Status(403)
		return
	}
	var ids []string
	for _, p := range h.repo.Projects() {
		if p.HasWritableMember(r.OwnerUserID) {
			ids = append(ids, p.ID)
		}
	}
	items, err := h.repo.DesktopInbox(r.ID, r.OwnerUserID, ids)
	if err != nil {
		c.Status(500)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"tasks": items})
}
