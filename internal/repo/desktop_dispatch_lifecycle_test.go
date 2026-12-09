package repo

import (
	"errors"
	"gorm.io/gorm"
	"testing"
)

func TestDesktopDispatchLifecycle(t *testing.T) {
	s, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, end := range []string{"succeed", "fail"} {
		d := DesktopDispatch{ID: "dt-" + end, RunnerID: "mars", AssigneeID: 1, ProjectID: "p", RepositoryID: "r", Status: "pending"}
		if err := s.CreateDesktopDispatch(&d); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DeviceDispatch(d.ID, "other", 1); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatal(err)
		}
		for _, step := range []struct {
			act string
			ok  bool
		}{{"start", false}, {"claim", true}, {"claim", false}, {"start", true}, {end, true}, {end, false}, {"accept", false}} {
			_, err := s.AdvanceDesktopDispatch(d, step.act, "test")
			if step.ok && (err != nil) || !step.ok && !errors.Is(err, ErrDispatchConflict) {
				t.Fatalf("%s: %v", step.act, err)
			}
		}
		var receipts []DesktopDispatchReceipt
		if err := s.DB.Where("task_id = ?", d.ID).Find(&receipts).Error; err != nil || len(receipts) != 3 {
			t.Fatalf("%+v %v", receipts, err)
		}
	}
}
