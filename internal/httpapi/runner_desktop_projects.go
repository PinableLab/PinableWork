package httpapi

import (
	"net/http"
	"net/url"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"

	"github.com/gin-gonic/gin"
)

type desktopProjectRepository struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	CloneURL      string `json:"cloneUrl,omitempty"`
	DefaultBranch string `json:"defaultBranch,omitempty"`
}

type desktopProject struct {
	ID           string                     `json:"id"`
	Name         string                     `json:"name"`
	Repositories []desktopProjectRepository `json:"repositories"`
}

// desktopProjects 只发布设备所属用户仍然有权访问的当前项目。不会下发
// Work 服务器路径、凭据、成员列表或脚本。无可用远程地址的仓库仍保留在清单供用户排查。
func (h *runnersHandlers) desktopProjects(c *gin.Context) {
	runner, ok := h.runnerSessionAuth(c)
	if !ok {
		return
	}
	if runner.OwnerUserID <= 0 || !strings.HasPrefix(runner.ID, domain.RunnerDesktopProbeIDPrefix) {
		c.JSON(http.StatusForbidden, gin.H{"error": "需要使用个人绑定码配对 Pinable Desktop"})
		return
	}
	projects := make([]desktopProject, 0)
	index := make(map[string]int)
	for _, project := range h.repo.Projects() {
		if !project.HasMember(runner.OwnerUserID) {
			continue
		}
		index[project.ID] = len(projects)
		projects = append(projects, desktopProject{ID: project.ID, Name: project.Name, Repositories: []desktopProjectRepository{}})
	}
	if len(index) > 0 {
		for _, repository := range h.repo.Repositories() {
			position, exists := index[repository.ProjectID]
			if !exists {
				continue
			}
			projects[position].Repositories = append(projects[position].Repositories, desktopProjectRepository{
				ID: repository.ID, Name: repository.Name, CloneURL: desktopCloneURL(repository.CloneURL),
				DefaultBranch: repository.DefaultBranch,
			})
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"projects": projects})
}

func desktopCloneURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || domain.URLHasCredentials(raw) || gitwork.ValidateRemoteURL(raw, false) != nil {
		return ""
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "ssh") || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return ""
		}
	}
	return raw
}
