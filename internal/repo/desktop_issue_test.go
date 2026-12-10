package repo

import (
	"agentflow/internal/domain"
	"errors"
	"testing"
)

func TestDesktopIssueClaimAndDelivery(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	i := domain.Issue{ID: "iss", ProjectID: "p", Title: "修复导出", Description: "保留文件名", RepositoryID: "r", AssigneeUserID: 7, SOPMode: "none"}
	if err := s.PutIssue(i); err != nil {
		t.Fatal(err)
	}
	inbox := func(r string, owner int64, n int) {
		t.Helper()
		ds, e := s.DesktopInbox(r, owner, []string{"p"}, false)
		if e != nil || len(ds) != n {
			t.Fatalf("inbox %s: %v %v", r, ds, e)
		}
		if n > 0 && (ds[0].RunnerID != r || ds[0].Prompt != "修复导出\n\n保留文件名") {
			t.Fatalf("invalid offer: %+v", ds)
		}
	}
	inbox("mars", 7, 1)
	inbox("moon", 7, 1)
	inbox("moon", 8, 0)
	r := domain.Runner{ID: "mars", Name: "Mars Desktop", OwnerUserID: 7}
	if err := s.ClaimDesktopIssue(i.ID, r, "p", "r"); err != nil {
		t.Fatal(err)
	}
	r.ID = "moon"
	if err := s.ClaimDesktopIssue(i.ID, r, "p", "r"); !errors.Is(err, ErrDispatchConflict) {
		t.Fatalf("second claim: %v", err)
	}
	inbox("moon", 7, 0)
	d, err := s.DeviceDispatch(DesktopIssuePrefix+i.ID, "mars", 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SyncDesktopDelivery(d, "01234567890123456789012345", "awaiting_acceptance", 1); err != nil {
		t.Fatal(err)
	}
	claims, err := s.DesktopIssueClaims([]domain.Issue{i})
	c := claims[i.ID]
	if err != nil || c.RunnerName != "Mars Desktop" || c.ClaimedAt.IsZero() || c.DeliveryState != "awaiting_acceptance" {
		t.Fatalf("claim view: %+v %v", c, err)
	}
}

func TestDesktopFailedDeliveryRetryDoesNotRedispatch(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	i := domain.Issue{ID: "iss-failed", ProjectID: "p", Title: "Fix", Description: "Original requirement", RepositoryID: "r", AssigneeUserID: 7, SOPMode: "none"}
	if err := s.PutIssue(i); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimDesktopIssue(i.ID, domain.Runner{ID: "mars", Name: "Mars Desktop", OwnerUserID: 7}, "p", "r"); err != nil {
		t.Fatal(err)
	}
	d, err := s.DeviceDispatch(DesktopIssuePrefix+i.ID, "mars", 7)
	if err != nil {
		t.Fatal(err)
	}
	const id = "01234567890123456789012345"
	sync := func(scope DesktopDispatch, delivery, state string, version uint64, want string) {
		t.Helper()
		got, err := s.SyncDesktopDelivery(scope, delivery, state, version)
		if want == "" {
			if err == nil {
				t.Fatalf("accepted conflicting snapshot: %s v%d", state, version)
			}
			return
		}
		if err != nil || got != want {
			t.Fatalf("sync %s v%d: %q %v, want %q", state, version, got, err, want)
		}
	}
	inbox := func(runner string, member int64, projects []string, opt bool, want int) {
		t.Helper()
		items, err := s.DesktopInbox(runner, member, projects, opt)
		if err != nil || len(items) != want {
			t.Fatalf("inbox: %+v %v, want %d", items, err, want)
		}
		if want > 0 && (items[0].ID != d.ID || items[0].DeliveryID != id || items[0].DeliveryVersion != 2 || items[0].DeliveryState != "failed") {
			t.Fatalf("unexpected recovery item: %+v", items)
		}
	}
	sync(d, id, "failed", 2, "failed")
	sync(d, id, "failed", 2, "failed")
	sync(d, id, "queued", 2, "")
	sync(d, id, "queued", 1, "")
	sync(d, "11234567890123456789012345", "queued", 3, "")
	for _, bad := range []DesktopDispatch{
		{ID: d.ID, RunnerID: "moon", AssigneeID: 7, ProjectID: "p", RepositoryID: "r"},
		{ID: d.ID, RunnerID: "mars", AssigneeID: 8, ProjectID: "p", RepositoryID: "r"},
		{ID: d.ID, RunnerID: "mars", AssigneeID: 7, ProjectID: "other", RepositoryID: "r"},
		{ID: d.ID, RunnerID: "mars", AssigneeID: 7, ProjectID: "p", RepositoryID: "other"},
	} {
		sync(bad, id, "queued", 3, "")
	}
	inbox("mars", 7, []string{"p"}, false, 0)
	inbox("mars", 7, []string{"p"}, true, 1)
	inbox("moon", 7, []string{"p"}, true, 0)
	inbox("mars", 8, []string{"p"}, true, 0)
	inbox("mars", 7, []string{"other"}, true, 0)
	sync(d, id, "queued", 3, "running")
	sync(d, id, "failed", 2, "")
	sync(d, id, "awaiting_acceptance", 4, "running")
	sync(d, id, "accepted", 5, "succeeded")
	sync(d, id, "queued", 6, "")
	inbox("mars", 7, []string{"p"}, true, 0)

	for _, terminal := range []string{"cancelled", "rolled_back", "archived"} {
		idTask := "terminal-" + terminal
		testDispatch := DesktopDispatch{ID: idTask, RunnerID: "mars", ProjectID: "p", RepositoryID: "r", AssigneeID: 7, Status: "claimed"}
		if err := s.CreateDesktopDispatch(&testDispatch); err != nil {
			t.Fatal(err)
		}
		sync(testDispatch, id, terminal, 1, "failed")
		sync(testDispatch, id, "queued", 2, "")
	}
	inbox("mars", 7, []string{"p"}, true, 0)
}
