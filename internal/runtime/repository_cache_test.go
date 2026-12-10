package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"agentflow/internal/domain"
	"agentflow/internal/gitwork"
	"agentflow/internal/procwatch"
)

func TestWithRepositoryCacheForSupportedDrivers(t *testing.T) {
	preserveRepositoryCacheRoots(t)
	if err := SetRepositoryCacheRoot(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	root := RepositoryCacheRoot()
	if !strings.HasPrefix(root, "/tmp/.loopforge-repository-cache-") {
		t.Fatalf("cache root = %q", root)
	}
	dockerRoot := gitwork.RepositoryCacheFrom(WithRepositoryCacheFor(context.Background(), domain.SandboxDriverDocker))
	if dockerRoot == "" || dockerRoot == root {
		t.Fatalf("Docker cache must have a separate persistent root: %q", dockerRoot)
	}
	for driver, want := range map[string]string{
		domain.SandboxDriverNative: root, domain.SandboxDriverSeatbelt: root, domain.SandboxDriverBwrap: root,
		domain.SandboxDriverDocker: dockerRoot, domain.SandboxDriverLocal: "", "": "",
	} {
		if got := gitwork.RepositoryCacheFrom(WithRepositoryCacheFor(context.Background(), driver)); got != want {
			t.Fatalf("%q workspace cache = %q, want %q", driver, got, want)
		}
	}
	inside := gitwork.WithWorkspaceExecutor(context.Background(), func(context.Context, string, gitwork.WorkspaceCommand) (string, error) {
		t.Fatal("cache selection should not execute commands")
		return "", nil
	})
	if got := gitwork.RepositoryCacheFrom(WithRepositoryCacheFor(inside, domain.SandboxDriverDocker)); got != "" {
		t.Fatalf("sandbox-managed checkout was given the host cache %q", got)
	}
}

func preserveRepositoryCacheRoots(t *testing.T) {
	t.Helper()
	previous := RepositoryCacheRoot()
	dockerPrevious, _ := dockerRepositoryCacheRoot.Load().(string)
	t.Cleanup(func() {
		repositoryCacheRoot.Store(previous)
		dockerRepositoryCacheRoot.Store(dockerPrevious)
	})
}

func TestDockerRepositoryCachePersistsAcrossConfiguration(t *testing.T) {
	preserveRepositoryCacheRoots(t)
	data := t.TempDir()
	workspace := filepath.Join(data, "workspaces")
	configure := func(workspace string) string {
		t.Helper()
		if err := SetRepositoryCacheRoot(workspace); err != nil {
			t.Fatal(err)
		}
		return gitwork.RepositoryCacheFrom(WithRepositoryCacheFor(t.Context(), domain.SandboxDriverDocker))
	}
	root := configure(workspace)
	rel, err := filepath.Rel(data, root)
	if err != nil || !filepath.IsLocal(rel) {
		t.Fatalf("cache outside persistent data directory: %q (%v)", root, err)
	}
	if rel, err := filepath.Rel(workspace, root); err == nil && filepath.IsLocal(rel) {
		t.Fatalf("cache is exposed in workspace: %q", root)
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(root, "fixture")
	if err := os.WriteFile(fixture, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := configure(workspace); got != root {
		t.Fatalf("cache moved after restart: %q, want %q", got, root)
	}
	if data, err := os.ReadFile(fixture); err != nil || string(data) != "keep" {
		t.Fatalf("cache lost after reconfiguration: %q, %v", data, err)
	}
	if got := configure(filepath.Join(data, "other-workspaces")); got == root {
		t.Fatal("workspace roots share repository IDs")
	}
	if err := SetRepositoryCacheRoot(""); err != nil {
		t.Fatal(err)
	}
	if got := gitwork.RepositoryCacheFrom(WithRepositoryCacheFor(t.Context(), domain.SandboxDriverDocker)); got != "" {
		t.Fatalf("cache remains enabled: %q", got)
	}
}

func TestDockerRepositoryCacheCreatesIndependentRuns(t *testing.T) {
	preserveRepositoryCacheRoots(t)
	data := t.TempDir()
	if err := SetRepositoryCacheRoot(filepath.Join(data, "workspaces")); err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	origin := t.TempDir()
	git(origin, "init", "-q", "-b", "main")
	commit := func(message string) string {
		git(origin, "-c", "user.name=fixture", "-c", "user.email=fixture@example.com", "commit", "--allow-empty", "-qm", message)
		return git(origin, "rev-parse", "HEAD")
	}
	first := commit("first")
	sb := &dockerSandbox{workspace: filepath.Join(data, "workspaces", "run-1")}
	ctx := WithRepositoryCacheIn(t.Context(), sb)
	root := gitwork.RepositoryCacheFrom(ctx)
	clone := func(workspace string) {
		t.Helper()
		if err := gitwork.CloneFromRepositoryCache(ctx, root, "service", "file://"+origin, "main", workspace, gitwork.CloneOptions{SingleBranch: true}, procwatch.Options{}); err != nil {
			t.Fatal(err)
		}
	}
	run1, run2 := t.TempDir(), t.TempDir()
	clone(run1)
	next := commit("next")
	clone(run2)
	if git(run1, "rev-parse", "HEAD") != first || git(run2, "rev-parse", "HEAD") != next {
		t.Fatal("runs did not keep independent revisions or cache was stale")
	}
	for _, workspace := range []string{run1, run2} {
		if _, err := os.Stat(filepath.Join(workspace, ".git", "objects", "info", "alternates")); !os.IsNotExist(err) {
			t.Fatalf("run depends on shared objects: %v", err)
		}
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	git(run1, "fsck", "--full")
	git(run2, "fsck", "--full")
}

func TestNativeSandboxesHidePersistentRepositoryCache(t *testing.T) {
	preserveRepositoryCacheRoots(t)
	workspace := t.TempDir()
	if err := SetRepositoryCacheRoot(workspace); err != nil {
		t.Fatal(err)
	}
	root, _ := dockerRepositoryCacheRoot.Load().(string)
	parent := filepath.Dir(root)
	profile, err := seatbeltProfileCommand(workspace, SandboxRequirements{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(profile, parent) {
		t.Fatal("seatbelt does not hide persistent cache")
	}
	args, err := bwrapArgsCommand(workspace, SandboxRequirements{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(args, "\n"), "--tmpfs\n"+parent+"\n--remount-ro\n"+parent) {
		t.Fatal("bwrap does not hide persistent cache")
	}
}

func TestPrivateRepositoryCacheDirectoryRejectsUnsafePaths(t *testing.T) {
	for _, kind := range []string{"public", "symlink", "file"} {
		t.Run(kind, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "cache")
			var err error
			switch kind {
			case "public":
				err = os.Mkdir(dir, 0o700)
				if err == nil {
					err = os.Chmod(dir, 0o755)
				}
			case "symlink":
				err = os.Symlink(t.TempDir(), dir)
			case "file":
				err = os.WriteFile(dir, nil, 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := privateRepositoryCacheDirectory(dir); err == nil {
				t.Fatal("unsafe cache directory accepted")
			}
		})
	}
}

// Seatbelt allows ordinary host temporary files, but Git caches are host-only.
func TestSeatbeltHidesRepositoryCache(t *testing.T) {
	binary, err := exec.LookPath("sandbox-exec")
	if err != nil {
		t.Skip("seatbelt unavailable")
	}
	preserveRepositoryCacheRoots(t)
	workspace := t.TempDir()
	if err := SetRepositoryCacheRoot(workspace); err != nil {
		t.Fatal(err)
	}
	root := RepositoryCacheRoot()
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	fixture := filepath.Join(root, "fixture")
	if err := os.WriteFile(fixture, []byte("repository cache fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	profile, err := seatbeltProfileCommand(workspace, SandboxRequirements{})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := exec.Command(binary, "-p", profile, "/bin/cat", "/dev/null").CombinedOutput(); err != nil {
		t.Fatalf("seatbelt profile does not start: %v (%s)", err, result)
	}
	if err := exec.Command(binary, "-p", profile, "/bin/cat", fixture).Run(); err == nil {
		t.Fatal("sandbox could read host repository cache")
	}
}
