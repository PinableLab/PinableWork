package repo

import (
	"fmt"
	"testing"
	"time"

	"agentflow/internal/domain"
)

func BenchmarkObservationTaskLookup(b *testing.B) {
	store, err := OpenTest()
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	const total = 15000
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	rows := make([]taskRow, 0, total)
	for i := 0; i < total; i++ {
		at := now.Add(time.Duration(i) * time.Second)
		id := fmt.Sprintf("fixture-%06d", i)
		run := fmt.Sprintf("run-%d", i%5000)
		task := domain.Task{ID: id, IssueID: fmt.Sprintf("issue-%d", i%1000), RunID: run, WorkflowID: "synthetic-workflow", Status: "running", CreatedAt: at, UpdatedAt: at}
		rows = append(rows, taskRow{ID: id, IssueID: task.IssueID, RunID: run, Status: task.Status, Created: &at, Updated: &at, Payload: mustJSON(task)})
	}
	if err := store.DB.CreateInBatches(rows, 200).Error; err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		found, ok := store.LatestTaskForRun("run-7")
		if !ok || found.ID != "fixture-010007" {
			b.Fatalf("got %q", found.ID)
		}
	}
}

func TestLatestTaskForRunMatchesOrderedTaskList(t *testing.T) {
	store, err := OpenTest()
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	seed := func(id, run string, when time.Time) {
		t.Helper()
		task := domain.Task{ID: id, IssueID: "test-issue", RunID: run, CreatedAt: when, UpdatedAt: when}
		if err := store.DB.Create(&taskRow{ID: id, IssueID: task.IssueID, RunID: run, Created: &when, Updated: &when, Payload: mustJSON(task)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	seed("prior", "run", now.Add(-time.Minute))
	seed("latest", "run", now)
	seed("other", "other-run", now.Add(time.Minute))
	check := func() {
		t.Helper()
		var expected domain.Task
		for _, row := range store.Tasks() {
			if row.RunID == "run" {
				expected = row
				break
			}
		}
		actual, ok := store.LatestTaskForRun("run")
		if !ok || actual.ID != expected.ID || !actual.CreatedAt.Equal(expected.CreatedAt) || actual.IssueID != expected.IssueID {
			t.Fatalf("actual=%+v want=%+v", actual, expected)
		}
	}
	check()
	seed("tied", "run", now)
	check()
	if _, ok := store.LatestTaskForRun("unknown"); ok {
		t.Fatal("unknown run matched a task")
	}
	if err := store.PutTask(domain.Task{ID: "latest", IssueID: "test-issue", RunID: "relocated", Status: "running"}); err != nil {
		t.Fatal(err)
	}
	check()
	if got, ok := store.LatestTaskForRun("relocated"); !ok || got.ID != "latest" {
		t.Fatal("lookup did not follow an updated run association")
	}
}
