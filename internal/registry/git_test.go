package registry

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	args = append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "init.defaultBranch=main"}, args...)
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func commitFiles(t *testing.T, dir, msg string, files map[string]string) {
	t.Helper()
	for p, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", msg)
}

// newClone makes an upstream repo and a clone of it.
func newClone(t *testing.T) (upstream, clone string) {
	t.Helper()
	requireGit(t)
	upstream = t.TempDir()
	runGit(t, upstream, "init", "-q")
	commitFiles(t, upstream, "first", map[string]string{"registry.yaml": "name: r\n", "a/x": "1\n"})
	clone = filepath.Join(t.TempDir(), "clone")
	runGit(t, t.TempDir(), "clone", "-q", upstream, clone)
	return upstream, clone
}

func TestPull(t *testing.T) {
	upstream, clone := newClone(t)

	c, err := Pull(clone)
	if err != nil {
		t.Fatal(err)
	}
	if !c.UpToDate() {
		t.Errorf("nothing to pull, got %+v", c)
	}

	commitFiles(t, upstream, "change x, add y", map[string]string{"a/x": "2\n", "b/y": "y\n"})
	in, err := Incoming(clone)
	if err != nil {
		t.Fatal(err)
	}
	if in.UpToDate() || len(in.Commits) != 1 {
		t.Errorf("incoming = %+v", in)
	}
	if b, _ := os.ReadFile(filepath.Join(clone, "a", "x")); strings.TrimSpace(string(b)) != "1" {
		t.Errorf("Incoming must not change files, a/x = %q", b)
	}

	c, err = Pull(clone)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Commits) != 1 || c.Commits[0].Subject != "change x, add y" {
		t.Errorf("commits = %+v", c.Commits)
	}
	want := []ChangedFile{{"M", "a/x"}, {"A", "b/y"}}
	if len(c.Files) != len(want) || c.Files[0] != want[0] || c.Files[1] != want[1] {
		t.Errorf("files = %+v, want %+v", c.Files, want)
	}
	if b, _ := os.ReadFile(filepath.Join(clone, "a", "x")); strings.TrimSpace(string(b)) != "2" { // CRLF on Windows
		t.Errorf("a/x = %q after pull", b)
	}
}

func TestPullRefusesToOverwriteLocalEdits(t *testing.T) {
	upstream, clone := newClone(t)
	commitFiles(t, upstream, "change x", map[string]string{"a/x": "2\n"})
	if err := os.WriteFile(filepath.Join(clone, "a", "x"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Pull(clone)
	if err == nil || !strings.Contains(err.Error(), "commit and push") {
		t.Fatalf("error = %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(clone, "a", "x")); string(b) != "mine\n" {
		t.Errorf("local edit lost: a/x = %q", b)
	}
}

func TestClone(t *testing.T) {
	upstream, _ := newClone(t)
	dest := filepath.Join(t.TempDir(), "flamconf", "registry")
	if err := Clone(upstream, "", dest, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "registry.yaml")); err != nil {
		t.Errorf("clone is missing files: %v", err)
	}

	// Replacing it with a clone that fails keeps the old clone.
	if err := Clone(filepath.Join(t.TempDir(), "missing"), "", dest, io.Discard); err == nil {
		t.Fatal("expected an error for a repo that doesn't exist")
	}
	if _, err := os.Stat(filepath.Join(dest, "registry.yaml")); err != nil {
		t.Errorf("a failed clone must keep the old one: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(dest))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("a failed clone left files behind: %v", entries)
	}

	// Replacing it with one that works swaps it.
	commitFiles(t, upstream, "add b", map[string]string{"b/y": "y\n"})
	if err := Clone(upstream, "", dest, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "b", "y")); err != nil {
		t.Errorf("replaced clone should have the new commit: %v", err)
	}
}

func TestCloneBranch(t *testing.T) {
	upstream, _ := newClone(t)
	runGit(t, upstream, "checkout", "-q", "-b", "work")
	commitFiles(t, upstream, "work only", map[string]string{"w": "w\n"})
	runGit(t, upstream, "checkout", "-q", "main")

	dest := filepath.Join(t.TempDir(), "registry")
	if err := Clone(upstream, "work", dest, io.Discard); err != nil {
		t.Fatal(err)
	}
	if b, err := CurrentBranch(dest); err != nil || b != "work" {
		t.Errorf("CurrentBranch = %q, %v; want work", b, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "w")); err != nil {
		t.Errorf("clone should have the branch's files: %v", err)
	}
	if got, err := OriginURL(dest); err != nil || got != upstream {
		t.Errorf("OriginURL = %q, %v; want %s", got, err, upstream)
	}
	// Pull follows the branch, not the default one.
	commitFiles(t, upstream, "on main", map[string]string{"m": "m\n"})
	runGit(t, upstream, "checkout", "-q", "work")
	commitFiles(t, upstream, "on work", map[string]string{"w2": "w\n"})
	c, err := Pull(dest)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Commits) != 1 || c.Commits[0].Subject != "on work" {
		t.Errorf("pulled %+v, want only the work commit", c.Commits)
	}
	if err := Clone(upstream, "nope", filepath.Join(t.TempDir(), "r"), io.Discard); err == nil {
		t.Error("expected an error for a branch that doesn't exist")
	}
}
