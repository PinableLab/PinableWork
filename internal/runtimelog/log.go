// Package runtimelog records structured process lifecycle events for PinableWork.
// Command output, protocol traffic and task output retain their existing sinks.
package runtimelog

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/PinableAgents/mlog"
	"go.uber.org/zap"
)

// Init is called once by each daemon. An unavailable file sink must not stop
// a service whose original diagnostics remain available on stderr.
func Init(process, role, fallbackDir string) func() {
	dir := strings.TrimSpace(os.Getenv("PINABLE_WORK_LOG_DIR"))
	if dir == "" {
		dir = fallbackDir
	}
	if dir == "" {
		log.Print("PinableWork runtime log disabled: no writable data directory configured")
		return func() {}
	}
	// During an HTTP listener handover both instances may write at once.
	// Lumberjack assumes a single process owns each rotating file.
	cfg := mlog.ZapConfig{
		Director: dir, Level: "info", Format: "json",
		SingleFile: true, SingleFileName: fmt.Sprintf("%s-%d.log", process, os.Getpid()),
		MaxSize: 10, MaxBackups: 3, RetentionDay: 7,
	}
	if err := mlog.InitialZapChecked("", 0, "info", &cfg); err != nil {
		log.Print("PinableWork runtime log unavailable; continuing with stderr")
		return func() {}
	}
	mlog.InfoW("process_start", zap.String("process", process), zap.String("role", role))
	return func() {
		Event("process_stop")
		mlog.Close()
	}
}

func HomeLogDir(appDir string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, appDir, "logs")
}

// Event accepts constant telemetry names. Never pass a task or user string.
func Event(event string) { mlog.InfoW(event) }

// Failure accepts a constant stage name, never an error string, identifier,
// server address, path, or configuration value supplied by a user.
func Failure(stage string) { mlog.ErrorW("process_error", zap.String("stage", stage)) }

// Fatal keeps the original diagnostic and exit behavior. The mlog sink is
// synchronous, so the additional structured event is written before exit.
func Fatal(stage string, err any) {
	Failure(stage)
	mlog.Close()
	log.Fatal(err)
}
