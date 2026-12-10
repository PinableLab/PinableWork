package repo

import "testing"

func TestDesktopInboxIsScopedAndPersistent(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := DesktopDispatch{ID: "one", RunnerID: "mine", ProjectID: "allowed", RepositoryID: "repo", Prompt: "update README", CreatorID: 1, AssigneeID: 2, Status: "pending"}
	for i := 0; i < 6; i++ {
		d := base
		switch i {
		case 1:
			d.ID = "other-device"
			d.RunnerID = "other"
		case 2:
			d.ID = "other-user"
			d.AssigneeID++
		case 3:
			d.ID = "revoked"
			d.ProjectID = "revoked"
		case 5:
			d.ID = "legacy"
			d.Engine = "codex"
		case 4:
			d.ID = "done"
			d.Status = "done"
		}
		if err := s.CreateDesktopDispatch(&d); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		items, err := s.DesktopInbox("mine", 2, []string{"allowed"}, false)
		if err != nil || len(items) != 1 || items[0].ID != "one" || items[0].Prompt != base.Prompt {
			t.Fatalf("unexpected inbox: %v %v", items, err)
		}
	}
	items, err := s.DesktopInbox("mine", 2, nil, false)
	if err != nil || len(items) != 0 {
		t.Fatalf("revoked inbox: %v %v", items, err)
	}
}
