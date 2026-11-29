package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
)

func TestInstallPrune(t *testing.T) {
	home := isolateHome(t)
	reg := sharedRegistry(t)
	if out, err := run(t, "--registry", reg, "install", "git", "jj", "--set", "email=me@example.com"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	file := filepath.Join(t.TempDir(), "machine.yaml")
	if err := os.WriteFile(file, []byte("modules:\n  git:\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Without --prune, modules the file doesn't list stay.
	if out, err := run(t, "--registry", reg, "install", "--file", file); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Lstat(filepath.Join(home, ".jjconfig.toml")); err != nil {
		t.Errorf("jj should stay without --prune: %v", err)
	}

	// A dry run says what --prune would remove, and removes nothing.
	out, err := run(t, "--registry", reg, "install", "--file", file, "--prune", "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "no longer lists these modules, so --prune would uninstall them:") || !strings.Contains(out, ".jjconfig.toml") {
		t.Errorf("dry run output:\n%s", out)
	}
	if _, err := os.Lstat(filepath.Join(home, ".jjconfig.toml")); err != nil {
		t.Errorf("a dry run should remove nothing: %v", err)
	}

	out, err = run(t, "--registry", reg, "install", "--file", file, "--prune")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "no longer lists these modules, so they are uninstalled:") {
		t.Errorf("output:\n%s", out)
	}
	if _, err := os.Lstat(filepath.Join(home, ".jjconfig.toml")); !os.IsNotExist(err) {
		t.Errorf("jj should be uninstalled: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".gitconfig")); err != nil {
		t.Errorf("git should stay: %v", err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Modules["jj"]; ok {
		t.Errorf("jj still in config: %v", cfg.Modules)
	}

	if _, err := run(t, "--registry", reg, "install", "--prune"); err == nil || !strings.Contains(err.Error(), "pass the file with --file") {
		t.Errorf("--prune without --file: %v", err)
	}
}

func TestExport(t *testing.T) {
	isolateHome(t)
	reg := sharedRegistry(t)

	if _, err := run(t, "--registry", reg, "export"); err == nil || !strings.Contains(err.Error(), "nothing installed yet") {
		t.Errorf("export with nothing installed: %v", err)
	}

	if out, err := run(t, "--registry", reg, "install", "git", "jj", "--set", "email=me@example.com"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	// git.name is Ada, its default, so it is left out.
	out, err := run(t, "--registry", reg, "export")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := "vars:\n  email: me@example.com\nmodules:\n  git:\n  jj:\n"; out != want {
		t.Errorf("export =\n%s\nwant\n%s", out, want)
	}

	out, err = run(t, "--registry", reg, "export", "--all")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "git:\n    vars:\n      name: Ada\n") {
		t.Errorf("export --all:\n%s", out)
	}

	// The exported file sets up another machine the same way.
	file := filepath.Join(t.TempDir(), "machine.yaml")
	if out, err := run(t, "--registry", reg, "export", "-o", file); err != nil || !strings.Contains(out, "Wrote "+file) {
		t.Fatalf("%v\n%s", err, out)
	}
	isolateHome(t)
	out, err = run(t, "--registry", reg, "install", "--file", file)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Vars["email"] != "me@example.com" || cfg.Modules["git"].Vars["name"] != "Ada" {
		t.Errorf("config after install --file: vars %v, git %v", cfg.Vars, cfg.Modules["git"].Vars)
	}
}
