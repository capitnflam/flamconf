package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
)

func TestInitWithLocalFolderThenList(t *testing.T) {
	isolate(t)
	if _, err := run(t, "list"); err != config.ErrNotInitialized {
		t.Fatalf("before init: error = %v, want ErrNotInitialized", err)
	}
	out, err := run(t, "init", exampleRegistry)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `Using registry "example"`) || !strings.Contains(out, "3 modules") {
		t.Errorf("init output:\n%s", out)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Registry.Git || !filepath.IsAbs(cfg.Registry.Path) {
		t.Errorf("config = %+v", cfg.Registry)
	}
	out, err = run(t, "list")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "nvim") {
		t.Errorf("list after init:\n%s", out)
	}
}

func TestInitRejectsInvalidRegistry(t *testing.T) {
	isolate(t)
	if _, err := run(t, "init", t.TempDir()); err == nil {
		t.Fatal("expected an error for a folder that is not a registry")
	}
	if _, err := config.Load(); err != config.ErrNotInitialized {
		t.Errorf("config should not be written; Load error = %v", err)
	}
}

func TestInitClonesGitRegistry(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	isolate(t)

	// Make a git repo holding a copy of the example registry.
	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(exampleRegistry)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "init"},
	} {
		git := exec.Command("git", args...)
		git.Dir = repo
		if out, err := git.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	url := "file://" + filepath.ToSlash(repo)
	if !strings.HasPrefix(filepath.ToSlash(repo), "/") {
		url = "file:///" + filepath.ToSlash(repo) // Windows drive path
	}

	if _, err := run(t, "init", url); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Registry.Git || cfg.Registry.Source != url {
		t.Errorf("config = %+v", cfg.Registry)
	}
	if want, _ := config.RegistryCloneDir(); cfg.Registry.Path != want {
		t.Errorf("clone path = %s, want %s", cfg.Registry.Path, want)
	}
	if _, err := run(t, "init", url); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("second init without --force: error = %v", err)
	}
	if _, err := run(t, "init", "--force", url); err != nil {
		t.Errorf("init --force: %v", err)
	}
}
