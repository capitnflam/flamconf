package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatus(t *testing.T) {
	home := isolateHome(t)
	if out, err := run(t, "--registry", exampleRegistry, "install", "git", "nvim",
		"--set", "git.email=me@example.com", "--set", "git.name=Flam"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out, err := run(t, "--registry", exampleRegistry, "status")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"git\n",
		"in sync     " + filepath.Join("~", ".gitconfig") + " (copy)",
		"nvim\n",
		"All 2 files are in sync.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	writeFiles(t, home, map[string]string{".gitconfig": "[user]\n  name = mine\n"})
	if err := os.Remove(filepath.Join(nvimDir(home), "init.lua")); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "--registry", exampleRegistry, "status")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"edited      " + filepath.Join("~", ".gitconfig") + " (a copy changed since install; install won't overwrite it)",
		"missing     ",
		"init.lua (install creates it)",
		"2 of 2 files need attention.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	// Naming a module checks only that one.
	out, err = run(t, "--registry", exampleRegistry, "status", "nvim")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(out, "git") || !strings.Contains(out, "1 of 1 file needs attention.") {
		t.Errorf("status nvim:\n%s", out)
	}
}

func TestStatusChangesNothing(t *testing.T) {
	home := isolateHome(t)
	out, err := run(t, "--registry", exampleRegistry, "status", "nvim")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "missing") {
		t.Errorf("output:\n%s", out)
	}
	if _, err := os.Lstat(nvimDir(home)); err == nil {
		t.Error("status must not install anything")
	}
}

func TestStatusModulesThatCantBeChecked(t *testing.T) {
	isolateHome(t)
	out, err := run(t, "--registry", exampleRegistry, "status", "emacs", "git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		`can't check: no module "emacs"`,
		`can't check: no value for git variable "email"`,
		"flamconf install git",
		"2 modules can't be checked.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestNothingInstalled(t *testing.T) {
	isolate(t)
	// Not an error: nothing is wrong, there is just nothing to look at.
	for _, tc := range []struct {
		cmd  string
		want string
	}{
		{"status", "Nothing is installed yet, so there is nothing to check."},
		{"diff", "Nothing is installed yet, so there is nothing to check."},
		{"doctor", "Nothing is installed yet, so there is nothing to check."},
		{"save", "Nothing is installed yet, so there is nothing to save."},
	} {
		out, err := run(t, "--registry", exampleRegistry, tc.cmd)
		if err != nil || !strings.Contains(out, tc.want) {
			t.Errorf("%s: %v\n%s", tc.cmd, err, out)
		}
	}
}
