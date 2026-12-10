package repo

import (
	"testing"
	"time"

	"agentflow/internal/domain"
)

func TestDesktopRequirementStatusProjection(t *testing.T) {
	for _, tc := range []struct{ dispatch, delivery, want string }{
		{"claimed", "", "todo"},
		{"running", "draft", "todo"},
		{"running", "ready", "todo"},
		{"running", "queued", "todo"},
		{"running", "running", "in_progress"},
		{"running", "blocked", "blocked"},
		{"running", "revision_required", "blocked"},
		{"running", "awaiting_acceptance", "in_review"},
		{"succeeded", "", "in_review"},
		{"succeeded", "accepted", "done"},
		{"failed", "", "blocked"},
		{"failed", "failed", "blocked"},
		{"failed", "cancelled", "cancelled"},
		{"failed", "rolled_back", "blocked"},
		{"failed", "archived", "backlog"},
	} {
		i := domain.Issue{Status: "backlog"}
		got := ProjectDesktopIssueStatus(i, DesktopClaimView{RunnerID: "desktop", Status: tc.dispatch, DeliveryState: tc.delivery})
		if got.Status != tc.want || got.DeliveryState != "" || got.DeliveryMRState != "" || !got.CompletedAt.IsZero() {
			t.Errorf("%+v: mapped = %+v", tc, got)
		}
	}
}

func TestDesktopRequirementProjectionRespectsCurrentBindingAndManualStatus(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	i := domain.Issue{ID: "done-desktop", ProjectID: "p", RepositoryID: "r", Status: "backlog", Title: "finish", SOPMode: "none", AssigneeUserID: 7}
	if err := s.PutIssue(i); err != nil {
		t.Fatal(err)
	}
	runner := domain.Runner{ID: "desktop", OwnerUserID: 7}
	if err := s.ClaimDesktopIssue(i.ID, runner, "p", "r"); err != nil {
		t.Fatal(err)
	}
	d, err := s.DeviceDispatch(DesktopIssuePrefix+i.ID, runner.ID, 7)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SyncDesktopDelivery(d, "01234567890123456789012345", "accepted", 1); err != nil {
		t.Fatal(err)
	}
	test := func(i domain.Issue, want string, historical bool) {
		t.Helper()
		c, err := s.DesktopIssueClaims([]domain.Issue{i})
		claim := c[i.ID]
		if got := ProjectDesktopIssueStatus(i, claim); err != nil || got.Status != want || claim.Historical != historical {
			t.Fatalf("status=%s want=%s historical=%v claim=%+v err=%v", got.Status, want, historical, claim, err)
		}
	}
	test(i, "done", false)
	if raw, _ := s.Issue(i.ID); raw.Status != "backlog" || raw.DeliveryState != "" {
		t.Fatalf("read projection mutated data: %+v", raw)
	}
	for _, l := range s.IssueAnalyticsViews() {
		if l.ID == i.ID && l.Status != "done" {
			t.Fatalf("lightweight stats status: %+v", l)
		}
	}
	changed := i
	changed.Status = "closed"
	test(changed, "closed", true)
	changed.Status = "cancelled"
	test(changed, "cancelled", true)
	changed.Status = "todo"
	changed.DeliveryUpdatedAt = d.ClaimedAt.Add(time.Second)
	test(changed, "todo", true)
	changed = i
	changed.Source = "github"
	changed.ExternalRef = &domain.ExternalRef{ExternalState: "closed"}
	test(changed, "backlog", true)
	changed = i
	changed.RepositoryID = "unrelated"
	test(changed, "backlog", false)
	changed = i
	changed.AssigneeUserID = 9
	test(changed, "backlog", false)
	changed = i
	changed.SOPMode = "sop"
	test(changed, "backlog", false)
}
