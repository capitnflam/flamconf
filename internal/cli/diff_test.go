package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiff(t *testing.T) {
	home := isolateHome(t)
	if out, err := run(t, "--registry", exampleRegistry, "install", "git", "nvim",
		"--set", "git.email=me@example.com", "--set", "git.name=Flam"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := run(t, "--registry", exampleRegistry, "diff"); err != nil || out != "No differences.\n" {
		t.Errorf("diff after install: %v\n%s", err, out)
	}

	gitconfig := filepath.Join(home, ".gitconfig")
	b, err := os.ReadFile(gitconfig)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(b), "email = me@example.com", "email = other@example.com", 1)
	if err := os.WriteFile(gitconfig, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(nvimDir(home), "init.lua")); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "--registry", exampleRegistry, "diff")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	name := filepath.Join("~", ".gitconfig")
	for _, want := range []string{
		"# git: edited; install won't overwrite it\n",
		"--- " + name + " (installed)\n+++ " + name + " (after install)\n",
		"-  email = other@example.com\n+  email = me@example.com\n",
		"# nvim: missing\n--- /dev/null\n",
		"+vim.opt.number = true\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	// Naming a module diffs only that one, and nothing was changed.
	out, err = run(t, "--registry", exampleRegistry, "diff", "nvim")
	if err != nil || strings.Contains(out, "gitconfig") || !strings.Contains(out, "init.lua") {
		t.Errorf("diff nvim: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(gitconfig); string(b) != edited {
		t.Error("diff must not change files")
	}
}

func TestDiffModulesThatCantBeChecked(t *testing.T) {
	isolateHome(t)
	out, err := run(t, "--registry", exampleRegistry, "diff", "emacs")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, `emacs: can't check: no module "emacs"`) || !strings.Contains(out, "No differences.") {
		t.Errorf("output:\n%s", out)
	}
}
