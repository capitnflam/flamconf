package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goneRegistry installs modules a and b from a registry, then removes b
// from it, as when a registry renames or drops a module.
func goneRegistry(t *testing.T) (reg, home string) {
	t.Helper()
	home = isolateHome(t)
	reg = writeTree(t, map[string]string{
		"registry.yaml": "name: gone\n",
		"a/module.yaml": "name: a\nfiles:\n  - src: a.conf\n    dest: ~/.a.conf\n    install: copy\n",
		"a/a.conf":      "a\n",
		"b/module.yaml": "name: b\nfiles:\n  - src: b.conf\n    dest: ~/.b.conf\n",
		"b/b.conf":      "b\n",
	})
	if out, err := run(t, "--registry", reg, "install", "a", "b"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := os.RemoveAll(filepath.Join(reg, "b")); err != nil {
		t.Fatal(err)
	}
	return reg, home
}

func TestInstallSkipsModulesGoneFromRegistry(t *testing.T) {
	reg, home := goneRegistry(t)
	if err := os.WriteFile(filepath.Join(reg, "a", "a.conf"), []byte("a2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "--registry", reg, "install")
	if err != nil {
		t.Fatalf("install should go on without b: %v\n%s", err, out)
	}
	for _, want := range []string{
		"warning: b is installed but no longer in the registry",
		"`flamconf uninstall b`",
		"a\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// b's file is left as it is, and still tracked, so uninstall removes it.
	if _, err := os.Lstat(filepath.Join(home, ".b.conf")); err != nil {
		t.Errorf("b's file should be left alone: %v", err)
	}
	if out, err := run(t, "--registry", reg, "uninstall", "b"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Lstat(filepath.Join(home, ".b.conf")); !os.IsNotExist(err) {
		t.Errorf("uninstall b should remove its file: %v", err)
	}
}

func TestInstallOnlyGoneModules(t *testing.T) {
	reg, _ := goneRegistry(t)
	if out, err := run(t, "--registry", reg, "uninstall", "a"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out, err := run(t, "--registry", reg, "install")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "b is installed but no longer in the registry") {
		t.Errorf("output:\n%s", out)
	}
}

func TestInstallNamedGoneModuleFails(t *testing.T) {
	reg, _ := goneRegistry(t)
	if _, err := run(t, "--registry", reg, "install", "b"); err == nil || !strings.Contains(err.Error(), `no module "b"`) {
		t.Errorf("err = %v", err)
	}
}

func TestStatusAndDoctorNameGoneModules(t *testing.T) {
	reg, _ := goneRegistry(t)
	out, _ := run(t, "--registry", reg, "status")
	if !strings.Contains(out, "can't check: no longer in the registry; run `flamconf uninstall b`") {
		t.Errorf("status:\n%s", out)
	}
	out, err := run(t, "--registry", reg, "doctor")
	if err == nil {
		t.Error("doctor should report a problem")
	}
	for _, want := range []string{"problem: installed, but no longer in the registry", "fix: run `flamconf uninstall b`"} {
		if !strings.Contains(out, want) {
			t.Errorf("doctor: missing %q in:\n%s", want, out)
		}
	}
	// A module that was never installed is still just unknown.
	out, _ = run(t, "--registry", reg, "status", "emacs")
	if !strings.Contains(out, `no module "emacs"`) {
		t.Errorf("status emacs:\n%s", out)
	}
}

func TestWatchSkipsModulesGoneFromRegistry(t *testing.T) {
	reg, home := goneRegistry(t)
	out := startWatch(t, "--registry", reg)
	writeFiles(t, reg, map[string]string{"a/a.conf": "a2\n"})
	eventually(t, fileHolds(filepath.Join(home, ".a.conf"), "a2\n"), "a to follow the registry", out)
	if n := strings.Count(out.String(), "b is installed but no longer in the registry"); n != 1 {
		t.Errorf("b should be reported once, got %d:\n%s", n, out)
	}
}
