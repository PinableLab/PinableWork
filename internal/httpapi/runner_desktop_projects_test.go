package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestDesktopProjectsUseLiveMembershipAndSafeRemoteMetadata(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "desktop-project-catalog-test")
	h, store := newRunnerTestServerStore(t)
	owner := domain.User{ID: 42, LoginName: "alice"}
	code := requestJSONAuthed[struct {
		Code string `json:"code"`
	}](t, h, owner, http.MethodPost, "/api/runners/bind-codes", nil, http.StatusOK)
	runtimes := []domain.RunnerRuntime{{Provider: domain.RunnerProviderDesktop, Status: domain.RuntimeStatusOnline, Capabilities: []string{domain.RunnerCapabilityDesktopProbe}}}
	rec := requestWithHeaders(t, h, http.MethodPost, "/runners/register", map[string]any{"runtimes": runtimes}, map[string]string{"X-Bootstrap-Token": code.Code})
	var device struct {
		Token string `json:"sessionToken"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &device) != nil || device.Token == "" {
		t.Fatalf("pairing failed: %d", rec.Code)
	}
	for _, p := range []domain.Project{{ID: "owner-project", Name: "Owner", OwnerID: owner.ID}, {ID: "foreign-project", Name: "Foreign", OwnerID: 43}} {
		if err := store.PutProject(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range []domain.Repository{
		{ID: "repo-1", Name: "Repo", ProjectID: "owner-project", CloneURL: "git@github.com:org/app.git", DefaultBranch: "main", LocalPath: "/private/data"},
		{ID: "repo-2", Name: "Legacy", ProjectID: "owner-project", CloneURL: "https://token-secret@github.com/org/legacy.git"},
		{ID: "repo-3", Name: "Foreign", ProjectID: "foreign-project", CloneURL: "https://github.com/org/foreign.git"},
	} {
		if err := store.PutRepository(r); err != nil {
			t.Fatal(err)
		}
	}
	const path = "/api/runners/desktop/projects"
	request := func(token string, status int) string {
		t.Helper()
		rec := requestWithHeaders(t, h, http.MethodPost, path, nil, map[string]string{"Authorization": "Bearer " + token})
		if rec.Code != status {
			t.Fatalf("want %d, got %d: %s", status, rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	body := request(device.Token, http.StatusOK)
	for _, denied := range []string{"token-secret", "/private/data", "foreign-project", "repo-3"} {
		if strings.Contains(body, denied) {
			t.Fatalf("catalog leaked %q: %s", denied, body)
		}
	}
	var response struct {
		Projects []desktopProject `json:"projects"`
	}
	if err := json.Unmarshal([]byte(body), &response); err != nil || len(response.Projects) != 1 || response.Projects[0].ID != "owner-project" || len(response.Projects[0].Repositories) != 2 || !strings.Contains(body, "git@github.com:org/app.git") {
		t.Fatalf("unexpected catalog: %s (%v)", body, err)
	}
	now := time.Now()
	if err := store.SetProjectArchived("owner-project", &now, owner.ID); err != nil {
		t.Fatal(err)
	}
	if body := request(device.Token, http.StatusOK); strings.Contains(body, "owner-project") {
		t.Fatalf("archived project visible: %s", body)
	}
	request("invalid", http.StatusUnauthorized)
}
