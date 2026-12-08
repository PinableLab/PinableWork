package runtimelog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuntimeLifecycle(t *testing.T) {
	override := t.TempDir()
	fallback := t.TempDir()
	t.Setenv("PINABLE_WORK_LOG_DIR", override)
	stop := Init("agentflow", "api", fallback)
	Event("process_ready")
	Failure("listener_open")
	stop()

	b, err := os.ReadFile(filepath.Join(override, fmt.Sprintf("agentflow-%d.log", os.Getpid())))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	expected := []string{"process_start", "process_ready", "process_error", "process_stop"}
	if len(lines) != len(expected) {
		t.Fatalf("expected %d records, got %d", len(expected), len(lines))
	}
	for i, line := range lines {
		var row map[string]string
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		if row["message"] != expected[i] {
			t.Errorf("record %d = %s; want %s", i, row["message"], expected[i])
		}
		if i == 0 && (row["process"] != "agentflow" || row["role"] != "api") {
			t.Errorf("missing identity: %v", row)
		}
		if i == 2 && (row["level"] != "error" || row["stage"] != "listener_open") {
			t.Errorf("missing failure classification: %v", row)
		}
	}
	if files, err := os.ReadDir(fallback); err != nil || len(files) != 0 {
		t.Fatalf("fallback changed despite override: %v, %v", files, err)
	}
}

func TestInvalidLogDirDoesNotPreventStartup(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PINABLE_WORK_LOG_DIR", file)
	stop := Init("agentflow-runner", "runner", "")
	Event("process_ready")
	stop()
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}
