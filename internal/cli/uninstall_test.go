package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
)

func TestUninstall(t *testing.T) {
	home := isolateHome(t)
	if out, err := run(t, "--registry", exampleRegistry, "install", "git", "nvim",
		"--set", "git.email=me@example.com", "--set", "git.name=Flam"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	initLua := filepath.Join(nvimDir(home), "init.lua")

	out, err := run(t, "--registry", exampleRegistry, "uninstall", "nvim", "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Dry run") || !strings.Contains(out, "remove ") {
		t.Errorf("dry run:\n%s", out)
	}
	if _, err := os.Lstat(initLua); err != nil {
		t.Errorf("dry run must not remove anything: %v", err)
	}

	out, err = run(t, "--registry", exampleRegistry, "uninstall", "nvim")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "nvim\n  removed   ") {
		t.Errorf("output:\n%s", out)
	}
	if _, err := os.Lstat(initLua); !os.IsNotExist(err) {
		t.Errorf("init.lua should be gone: %v", err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Modules["nvim"]; ok {
		t.Error("nvim should no longer be installed")
	}
	if _, ok := cfg.Modules["git"]; !ok {
		t.Error("git should still be installed")
	}

	// An edited copy stays, untracked.
	gitconfig := filepath.Join(home, ".gitconfig")
	writeFiles(t, home, map[string]string{".gitconfig": "mine\n"})
	out, err = run(t, "--registry", exampleRegistry, "uninstall", "git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "untracked") || !strings.Contains(out, "left in place") {
		t.Errorf("output:\n%s", out)
	}
	if b, _ := os.ReadFile(gitconfig); string(b) != "mine\n" {
		t.Errorf(".gitconfig = %q, should be kept", b)
	}
	st, err := config.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Modules) != 0 {
		t.Errorf("state should be empty: %+v", st.Modules)
	}
}

func TestUninstallKeepsOnceFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the example zsh module is not for windows")
	}
	home := isolateHome(t)
	if out, err := run(t, "--registry", exampleRegistry, "install", "zsh",
		"--set", "git.email=e", "--set", "git.name=n"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	// git is required by zsh, so it can't go alone.
	if _, err := run(t, "--registry", exampleRegistry, "uninstall", "git"); err == nil ||
		!strings.Contains(err.Error(), "zsh requires git") {
		t.Errorf("error = %v, want it to name zsh", err)
	}

	out, err := run(t, "--registry", exampleRegistry, "uninstall", "zsh", "git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "(mode: once) are yours and stay") {
		t.Errorf("output:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(home, ".zshrc.user")); err != nil {
		t.Errorf(".zshrc.user should stay: %v", err)
	}
	for _, f := range []string{".zshrc", ".gitconfig"} {
		if _, err := os.Lstat(filepath.Join(home, f)); !os.IsNotExist(err) {
			t.Errorf("%s should be gone: %v", f, err)
		}
	}
	rendered, err := config.RenderedDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(rendered, "zsh")); !os.IsNotExist(err) {
		t.Errorf("zsh's rendered copies should be gone: %v", err)
	}
}

func TestUninstallNotInstalled(t *testing.T) {
	isolate(t)
	if _, err := run(t, "--registry", exampleRegistry, "uninstall", "nvim"); err == nil ||
		!strings.Contains(err.Error(), "not installed") {
		t.Errorf("error = %v", err)
	}
	if _, err := run(t, "--registry", exampleRegistry, "uninstall"); err == nil {
		t.Error("expected an error with no module named")
	}
}
