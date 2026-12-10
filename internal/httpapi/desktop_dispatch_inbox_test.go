package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"encoding/json"
	"net/http"
	"testing"
)

func TestDesktopInboxNegotiatesFailedDeliveryLookup(t *testing.T) {
	t.Setenv("AGENTFLOW_AUTH_REQUIRED", "true")
	t.Setenv("AGENTFLOW_SESSION_SECRET", "desktop-recovery-test")
	h, store := newRunnerTestServerStore(t)
	owner := domain.User{ID: 42, LoginName: "alice"}
	pair := func() (string, string) {
		t.Helper()
		code := requestJSONAuthed[struct {
			Code string `json:"code"`
		}](t, h, owner, http.MethodPost, "/api/runners/bind-codes", nil, http.StatusOK)
		runtimes := []domain.RunnerRuntime{{Provider: domain.RunnerProviderDesktop, Status: domain.RuntimeStatusOnline, Capabilities: []string{domain.RunnerCapabilityDesktopProbe}}}
		rec := requestWithHeaders(t, h, http.MethodPost, "/runners/register", map[string]any{"runtimes": runtimes}, map[string]string{"X-Bootstrap-Token": code.Code})
		var device struct {
			ID    string `json:"runnerId"`
			Token string `json:"sessionToken"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &device) != nil || device.Token == "" || device.ID == "" {
			t.Fatalf("pairing failed: %d", rec.Code)
		}
		return device.ID, device.Token
	}
	runner, token := pair()
	if err := store.PutProject(domain.Project{ID: "p", Name: "Recovery", OwnerID: owner.ID}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutRepository(domain.Repository{ID: "r", ProjectID: "p", Name: "Repo", CloneURL: "https://github.com/org/repo"}); err != nil {
		t.Fatal(err)
	}
	const delivery = "01234567890123456789012345"
	d := repo.DesktopDispatch{ID: "dt-failed", RunnerID: runner, ProjectID: "p", RepositoryID: "r", AssigneeID: owner.ID, Status: "failed", DeliveryState: "failed", DeliveryVersion: 3, DeliveryID: delivery, Prompt: "Retry original"}
	if err := store.CreateDesktopDispatch(&d); err != nil {
		t.Fatal(err)
	}
	lookup := func(body any, want int) {
		t.Helper()
		rec := requestWithHeaders(t, h, http.MethodPost, "/api/runners/desktop/inbox", body, map[string]string{"Authorization": "Bearer " + token})
		var response struct {
			Tasks []repo.DesktopDispatch `json:"tasks"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &response) != nil || len(response.Tasks) != want {
			t.Fatalf("inbox: %d %s; want %d tasks", rec.Code, rec.Body, want)
		}
		if want > 0 && (response.Tasks[0].DeliveryID != delivery || response.Tasks[0].Status != "failed" || response.Tasks[0].DeliveryVersion != 3) {
			t.Fatalf("inbox returned unexpected delivery: %+v", response.Tasks[0])
		}
	}
	lookup(nil, 0)
	lookup(map[string]any{}, 0)
	lookup(map[string]bool{"includeRetryableFailed": true}, 1)
	rec := requestWithHeaders(t, h, http.MethodPost, "/api/runners/desktop/progress", map[string]any{"action": "sync", "taskId": d.ID, "deliveryId": delivery, "state": "queued", "version": 4}, map[string]string{"Authorization": "Bearer " + token})
	if rec.Code != http.StatusOK {
		t.Fatalf("retry sync: %d %s", rec.Code, rec.Body)
	}
	persisted, err := store.DeviceDispatch(d.ID, runner, owner.ID)
	if err != nil || persisted.Status != "running" || persisted.DeliveryState != "queued" || persisted.DeliveryVersion != 4 {
		t.Fatalf("missing persisted retry: %+v %v", persisted, err)
	}
}
