package runtime

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
)

var repositoryCacheRoot atomic.Value
var dockerRepositoryCacheRoot atomic.Value

// SetRepositoryCacheRoot configures host-only caches outside the workspaces.
// Native caches stay in the temporary directory hidden by native sandboxes.
// Docker caches live beside the workspace root, on the same persistent data
// mount in Compose, and are never mounted into the run containers.
func SetRepositoryCacheRoot(workspaceRoot string) error {
	repositoryCacheRoot.Store("")
	dockerRepositoryCacheRoot.Store("")
	if strings.TrimSpace(workspaceRoot) == "" {
		return nil
	}
	workspace, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return err
	}
	parent := fmt.Sprintf("/tmp/.loopforge-repository-cache-%d", os.Geteuid())
	if err := privateRepositoryCacheDirectory(parent); err != nil {
		return err
	}
	scope := sha256.Sum256([]byte(workspace))
	namespace := fmt.Sprintf("%x", scope[:16])
	dockerParent := filepath.Join(filepath.Dir(workspace), fmt.Sprintf(".loopforge-repository-cache-%d", os.Geteuid()))
	if err := privateRepositoryCacheDirectory(dockerParent); err != nil {
		return err
	}
	repositoryCacheRoot.Store(filepath.Join(parent, namespace))
	dockerRepositoryCacheRoot.Store(filepath.Join(dockerParent, namespace))
	return nil
}

func privateRepositoryCacheDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Geteuid() || !info.IsDir() || info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("repository cache directory must be private and owned by the running user")
	}
	return nil
}

// RepositoryCacheRoot is the host path selected by SetRepositoryCacheRoot.
func RepositoryCacheRoot() string {
	root, _ := repositoryCacheRoot.Load().(string)
	return root
}

// NativeSandboxDriver reports whether driver is the OS process sandbox, whose
// workspaces see the host filesystem read-only.
func NativeSandboxDriver(driver string) bool {
	switch strings.TrimSpace(driver) {
	case domain.SandboxDriverNative, domain.SandboxDriverSeatbelt, domain.SandboxDriverBwrap:
		return true
	}
	return false
}

// WithRepositoryCacheFor lets checkouts for a workspace in driver start from
// the host repository cache. Docker uses a persistent, host-only cache;
// workspace Git commands and borrowed checkouts keep their sandbox routing.
func WithRepositoryCacheFor(ctx context.Context, driver string) context.Context {
	if gitwork.HasWorkspaceExecutor(ctx) {
		return ctx
	}
	if strings.TrimSpace(driver) == domain.SandboxDriverDocker {
		root, _ := dockerRepositoryCacheRoot.Load().(string)
		return gitwork.WithRepositoryCache(ctx, root)
	}
	if !NativeSandboxDriver(driver) {
		return ctx
	}
	return gitwork.WithRepositoryCache(ctx, RepositoryCacheRoot())
}

// WithRepositoryCacheIn is WithRepositoryCacheFor the driver of sb.
func WithRepositoryCacheIn(ctx context.Context, sb Sandbox) context.Context {
	if sb == nil {
		return ctx
	}
	return WithRepositoryCacheFor(ctx, sandboxDriver(sb))
}
