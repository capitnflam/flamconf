package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// toolsOnPath makes flamconf find only the programs named, until the test
// ends.
func toolsOnPath(t *testing.T, names ...string) {
	t.Helper()
	saved := lookPath
	lookPath = func(name string) (string, error) {
		for _, n := range names {
			if n == name {
				return filepath.Join("bin", name), nil
			}
		}
		return "", errors.New("not found")
	}
	t.Cleanup(func() { lookPath = saved })
}

func TestDoctor(t *testing.T) {
	home := isolateHome(t)
	toolsOnPath(t, "git", "nvim")
	if out, err := run(t, "--registry", exampleRegistry, "install", "git", "nvim",
		"--set", "git.email=me@example.com", "--set", "git.name=Flam"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out, err := run(t, "--registry", exampleRegistry, "doctor")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"git: ok\n", "nvim: ok\n", "No problems found."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	toolsOnPath(t, "git")
	writeFiles(t, home, map[string]string{".gitconfig": "[user]\n  name = mine\n"})
	if err := os.Remove(filepath.Join(nvimDir(home), "init.lua")); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "--registry", exampleRegistry, "doctor")
	if err == nil || err.Error() != "found 3 problems" {
		t.Errorf("error = %v, want found 3 problems", err)
	}
	for _, want := range []string{
		"problem: " + filepath.Join("~", ".gitconfig") + ": edited",
		"fix: bring your changes into the template by hand (see `flamconf diff`)",
		"init.lua: missing\n    fix: run `flamconf install nvim`",
		"problem: `nvim` is not on PATH\n    fix: install it; the module suggests:\n      ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	// Naming a module checks only that one.
	out, err = run(t, "--registry", exampleRegistry, "doctor", "git")
	if err == nil || strings.Contains(out, "nvim") {
		t.Errorf("doctor git: %v\n%s", err, out)
	}
}

func TestDoctorWarnsAboutFallbackCopies(t *testing.T) {
	isolateHome(t)
	toolsOnPath(t, "nvim")
	noSymlinks(t)
	if out, err := run(t, "--registry", exampleRegistry, "install", "nvim"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out, err := run(t, "--registry", exampleRegistry, "doctor")
	if err != nil {
		t.Fatalf("warnings alone should not fail: %v\n%s", err, out)
	}
	for _, want := range []string{
		"warning: can't create symlinks: not allowed",
		"init.lua: a copy, as symlinks can't be created",
		"No problems found, 2 warnings.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestDoctorReportsModulesItCantCheck(t *testing.T) {
	isolate(t)
	toolsOnPath(t)
	out, err := run(t, "--registry", exampleRegistry, "doctor", "ghost")
	if err == nil || !strings.Contains(out, "problem: can't check:") {
		t.Errorf("doctor ghost: %v\n%s", err, out)
	}
}
