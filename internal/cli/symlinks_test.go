package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// noSymlinks makes flamconf act as on a machine where symlinks can't be
// created, until the test ends.
func noSymlinks(t *testing.T) {
	t.Helper()
	saved := symlinksWork
	symlinksWork = func(dir, goos string) error { return errors.New("can't create symlinks: not allowed") }
	t.Cleanup(func() { symlinksWork = saved })
}

func TestInstallFallsBackToCopies(t *testing.T) {
	home := isolateHome(t)
	noSymlinks(t)
	initLua := filepath.Join(nvimDir(home), "init.lua")

	out, err := run(t, "--registry", exampleRegistry, "install", "nvim")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"(copy, as symlinks can't be created)",
		"warning: can't create symlinks: not allowed",
		"So 1 file that should be a link was installed as a copy",
		"turns them back into links",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if fi, err := os.Lstat(initLua); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("init.lua should be a copy: %v", err)
	}

	out, err = run(t, "--registry", exampleRegistry, "status")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "in sync") || !strings.Contains(out, "(copy, as symlinks can't be created)") {
		t.Errorf("status:\n%s", out)
	}

	// Again without symlinks: nothing changes, so no warning.
	out, err = run(t, "--registry", exampleRegistry, "install")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(out, "warning") {
		t.Errorf("nothing changed, so no warning:\n%s", out)
	}
}

func TestInstallTurnsFallbackCopiesIntoLinks(t *testing.T) {
	home := isolateHome(t)
	restore := symlinksWork
	noSymlinks(t)
	if out, err := run(t, "--registry", exampleRegistry, "install", "nvim"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	symlinksWork = restore

	out, err := run(t, "--registry", exampleRegistry, "install")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "updated") || strings.Contains(out, "warning") {
		t.Errorf("output:\n%s", out)
	}
	if fi, err := os.Lstat(filepath.Join(nvimDir(home), "init.lua")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("init.lua should be a link now: %v", err)
	}
}
