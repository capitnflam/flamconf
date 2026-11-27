package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdate(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	home := isolateHome(t)
	upstream := t.TempDir()
	if err := os.CopyFS(upstream, os.DirFS(exampleRegistry)); err != nil {
		t.Fatal(err)
	}
	gitCommitAll(t, upstream)
	if out, err := run(t, "init", fileURL(upstream)); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := run(t, "install", "nvim"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out, err := run(t, "update")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "already up to date") || !strings.Contains(out, "unchanged") {
		t.Errorf("update with nothing new:\n%s", out)
	}

	writeFiles(t, upstream, map[string]string{"nvim/nvim/lua/keys.lua": "-- keys\n"})
	git(t, upstream, "add", ".")
	git(t, upstream, "commit", "-q", "-m", "nvim: add keys")
	keys := filepath.Join(nvimDir(home), "lua", "keys.lua")

	out, err = run(t, "update", "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "would pull 1 commit") || !strings.Contains(out, "nvim: add keys") {
		t.Errorf("dry run:\n%s", out)
	}
	if _, err := os.Lstat(keys); err == nil {
		t.Error("dry run must not install anything")
	}

	out, err = run(t, "update")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"Registry pulled 1 commit:",
		"nvim: add keys",
		"added    nvim/nvim/lua/keys.lua",
		"created   ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if fi, err := os.Lstat(keys); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("keys.lua should be installed as a link: %v", err)
	}
}

func TestUpdateLocalFolder(t *testing.T) {
	isolate(t)
	if out, err := run(t, "init", exampleRegistry); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out, err := run(t, "update")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "local folder") || !strings.Contains(out, "nothing to install again") {
		t.Errorf("output:\n%s", out)
	}
}

func TestUpdateNotInitialized(t *testing.T) {
	isolate(t)
	if _, err := run(t, "update"); err == nil {
		t.Error("expected an error before init")
	}
}
