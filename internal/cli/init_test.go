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
	if !strings.Contains(out, `Using registry "example"`) || !strings.Contains(out, "4 modules") {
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
	gitCommitAll(t, repo)
	url := fileURL(repo)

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
	out, err := run(t, "init", url)
	if err != nil || !strings.Contains(out, "already cloned") {
		t.Errorf("second init with the same URL should reuse the clone: %v\n%s", err, out)
	}
	other := t.TempDir()
	if err := os.CopyFS(other, os.DirFS(exampleRegistry)); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, other)
	if _, err := run(t, "init", fileURL(other)); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("init with another URL without --force: error = %v", err)
	}
	if cfg, _ := config.Load(); cfg.Registry.Source != url {
		t.Errorf("refused init must keep the config, source = %s", cfg.Registry.Source)
	}
	if _, err := run(t, "init", "--force", url); err != nil {
		t.Errorf("init --force: %v", err)
	}

	// A replacement that can't be cloned keeps the clone and the config.
	if _, err := run(t, "init", "--force", fileURL(filepath.Join(t.TempDir(), "missing"))); err == nil {
		t.Fatal("expected an error cloning a repo that doesn't exist")
	}
	if _, err := os.Stat(filepath.Join(cfg.Registry.Path, "registry.yaml")); err != nil {
		t.Errorf("failed init --force must keep the old clone: %v", err)
	}
	if out, err := run(t, "list"); err != nil || !strings.Contains(out, "nvim") {
		t.Errorf("list after failed init --force: %v\n%s", err, out)
	}
}

func TestInitWarnsAboutEmptySubmodule(t *testing.T) {
	isolate(t)
	reg := t.TempDir()
	if err := os.CopyFS(reg, os.DirFS(exampleRegistry)); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, reg, map[string]string{
		".gitmodules": "[submodule \"tmux\"]\n\tpath = tmux\n\turl = https://example.com/tmux\n",
	})
	if err := os.Mkdir(filepath.Join(reg, "tmux"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "init", reg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "warning: submodule tmux is empty") {
		t.Errorf("init output:\n%s", out)
	}
}

func TestInitWarnsAboutEmptySubmoduleEvenWhenInvalid(t *testing.T) {
	isolate(t)
	reg := t.TempDir()
	writeFiles(t, reg, map[string]string{
		"registry.yaml":   "name: r\n",
		".gitmodules":     "[submodule \"zsh/plugins\"]\n\tpath = zsh/plugins\n",
		"zsh/module.yaml": "name: zsh\nfiles: [{src: plugins/init.zsh, dest: ~/.zsh/init.zsh}]\n",
	})
	if err := os.Mkdir(filepath.Join(reg, "zsh", "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "init", reg)
	if err == nil {
		t.Fatal("expected a validation error")
	}
	if !strings.Contains(out, "warning: submodule zsh/plugins is empty") {
		t.Errorf("init output:\n%s", out)
	}
}

func TestInitClonesSubmodules(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	isolate(t)
	// Git refuses file:// submodules unless allowed; the env config reaches
	// the git processes flamconf starts.
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "protocol.file.allow")
	t.Setenv("GIT_CONFIG_VALUE_0", "always")

	// A module kept in its own repo, added to the registry as a submodule.
	sub := t.TempDir()
	writeFiles(t, sub, map[string]string{
		"module.yaml": "name: tmux\nfiles: [{src: tmux.conf, dest: ~/.tmux.conf}]\n",
		"tmux.conf":   "set -g mouse on\n",
	})
	gitCommitAll(t, sub)

	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(exampleRegistry)); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, repo)
	git(t, repo, "submodule", "add", "-q", fileURL(sub), "tmux")
	gitCommitAll(t, repo)

	out, err := run(t, "init", fileURL(repo))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "5 modules") || strings.Contains(out, "warning") {
		t.Errorf("init output:\n%s", out)
	}
	out, err = run(t, "show", "tmux")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "tmux.conf -> ~/.tmux.conf") {
		t.Errorf("show tmux:\n%s", out)
	}
}

// git runs a git command in dir and fails the test if it fails.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	args = append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// gitCommitAll makes dir a git repo if needed and commits everything in it.
func gitCommitAll(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		git(t, dir, "init", "-q")
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "commit")
}

// fileURL returns a file:// URL for a local folder, on any OS.
func fileURL(dir string) string {
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		return "file:///" + p // Windows drive path
	}
	return "file://" + p
}

// writeFiles writes slash-separated paths and contents under root.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, content := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInitBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	isolate(t)
	repo := t.TempDir()
	if err := os.CopyFS(repo, os.DirFS(exampleRegistry)); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, repo)
	git(t, repo, "checkout", "-q", "-b", "work")
	writeFiles(t, repo, map[string]string{"tmux/module.yaml": "name: tmux\nfiles: [{src: tmux.conf, dest: ~/.tmux.conf}]\n", "tmux/tmux.conf": "\n"})
	gitCommitAll(t, repo)
	git(t, repo, "checkout", "-q", "-")
	url := fileURL(repo)

	out, err := run(t, "init", url, "--branch", "work")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "5 modules") {
		t.Errorf("init --branch should use the branch's modules:\n%s", out)
	}
	if cfg, _ := config.Load(); cfg.Registry.Branch != "work" {
		t.Errorf("branch = %q, want work", cfg.Registry.Branch)
	}

	// Init again without --branch keeps following it.
	if out, err := run(t, "init", url); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if cfg, _ := config.Load(); cfg.Registry.Branch != "work" {
		t.Errorf("after init without --branch, branch = %q, want work", cfg.Registry.Branch)
	}

	// Another branch needs --force.
	git(t, repo, "branch", "other")
	if _, err := run(t, "init", url, "--branch", "other"); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Errorf("init with another branch: error = %v", err)
	}
	if out, err := run(t, "init", url, "--branch", "other", "--force"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if cfg, _ := config.Load(); cfg.Registry.Branch != "other" {
		t.Errorf("branch = %q, want other", cfg.Registry.Branch)
	}

	if _, err := run(t, "init", exampleRegistry, "--branch", "work"); err == nil {
		t.Error("--branch with a local folder should fail")
	}
}

func TestInitNewScaffoldsRegistryReadyToInstall(t *testing.T) {
	home := isolateHome(t)
	dir := filepath.Join(t.TempDir(), "dotfiles")
	out, err := run(t, "init", "--new", dir)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"Created a new registry in " + dir + " with an example module, git.",
		`Using registry "dotfiles"`,
		"1 modules",
		"flamconf install git",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Registry.Git || cfg.Registry.Path != dir {
		t.Errorf("config = %+v, want local registry %s", cfg.Registry, dir)
	}

	// The example module installs as is, using the saved registry.
	if out, err := run(t, "install", "git", "--set", "git.email=me@example.com", "--set", "git.name=Me"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	b, err := os.ReadFile(filepath.Join(home, ".gitconfig"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "email = me@example.com") || !strings.Contains(string(b), "name = Me") {
		t.Errorf(".gitconfig:\n%s", b)
	}
}

func TestInitNewRefusesNonEmptyFolder(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"notes.txt": "mine"})
	if _, err := run(t, "init", "--new", dir); err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Errorf("error = %v, want a not-empty error", err)
	}
	if _, err := config.Load(); err != config.ErrNotInitialized {
		t.Errorf("config should not be written; Load error = %v", err)
	}
	if _, err := run(t, "init", "--new", "--force", filepath.Join(dir, "x")); err == nil {
		t.Error("--new with --force should be refused")
	}
	if _, err := run(t, "init", "--new", "--branch", "work", filepath.Join(dir, "y")); err == nil {
		t.Error("--new with --branch should be refused")
	}
}
