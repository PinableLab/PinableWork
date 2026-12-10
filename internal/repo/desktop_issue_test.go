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
		ds, e := s.DesktopInbox(r, owner, []string{"p"})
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
