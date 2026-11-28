package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSave(t *testing.T) {
	home := isolateHome(t)
	reg := filepath.Join(t.TempDir(), "registry")
	if err := os.CopyFS(reg, os.DirFS(exampleRegistry)); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "--registry", reg, "install", "git", "nvim",
		"--set", "git.email=me@example.com", "--set", "git.name=Flam"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out, err := run(t, "--registry", reg, "save")
	if err != nil || !strings.Contains(out, "nothing to save") {
		t.Fatalf("save with no changes: %v\n%s", err, out)
	}

	// An app replaces the init.lua link with a plain file, and the
	// templated ~/.gitconfig copy is edited.
	initLua := filepath.Join(nvimDir(home), "init.lua")
	if err := os.Remove(initLua); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(initLua, []byte("-- saved by an app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, home, map[string]string{".gitconfig": "[user]\n  name = mine\n"})
	src := filepath.Join(reg, "nvim", "nvim", "init.lua")
	before, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}

	out, err = run(t, "--registry", reg, "save", "--dry-run")
	if err == nil {
		t.Errorf("dry run: expected an error for the template\n%s", out)
	}
	for _, want := range []string{"Dry run", "Would save into the registry:", "init.lua (a link replaced by a plain file)"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run: missing %q in:\n%s", want, out)
		}
	}
	if now, _ := os.ReadFile(src); string(now) != string(before) {
		t.Error("dry run changed the registry")
	}

	out, err = run(t, "--registry", reg, "save")
	if err == nil || !strings.Contains(err.Error(), "1 file was not saved") {
		t.Errorf("error = %v", err)
	}
	for _, want := range []string{
		"Saved into the registry:",
		"Not saved:",
		filepath.Join("~", ".gitconfig") + " (git): rendered from the template",
		"gitconfig.tmpl; copy your changes into it by hand (see `flamconf diff git`)",
		"Run `flamconf install` to link 1 replaced file again.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if now, _ := os.ReadFile(src); string(now) != "-- saved by an app\n" {
		t.Errorf("registry init.lua holds %q", now)
	}
	if now, _ := os.ReadFile(filepath.Join(reg, "git", "gitconfig.tmpl")); strings.Contains(string(now), "mine") {
		t.Error("the template was changed")
	}

	out, err = run(t, "--registry", reg, "install", "nvim")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if fi, err := os.Lstat(initLua); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("init.lua not linked again: %v", err)
	}
	out, err = run(t, "--registry", reg, "status", "nvim")
	if err != nil || strings.Contains(out, "attention") {
		t.Errorf("status after save and install: %v\n%s", err, out)
	}
}

func TestSaveRegistryChangedToo(t *testing.T) {
	home := isolateHome(t)
	reg := t.TempDir()
	writeFiles(t, reg, map[string]string{
		"registry.yaml":   "name: r\n",
		"app/module.yaml": "name: app\nfiles:\n  - src: app.conf\n    dest: ~/.app.conf\n    install: copy\n",
		"app/app.conf":    "v1\n",
	})
	if out, err := run(t, "--registry", reg, "install", "app"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	writeFiles(t, home, map[string]string{".app.conf": "mine\n"})
	writeFiles(t, reg, map[string]string{"app/app.conf": "v2\n"})
	src := filepath.Join(reg, "app", "app.conf")

	out, err := run(t, "--registry", reg, "status")
	if err != nil || !strings.Contains(out, "`flamconf save` keeps your changes") {
		t.Errorf("status doesn't offer save: %v\n%s", err, out)
	}

	out, err = run(t, "--registry", reg, "save")
	if err == nil || !strings.Contains(out, "registry file changed too since install") || !strings.Contains(out, "--force") {
		t.Errorf("save: %v\n%s", err, out)
	}
	if now, _ := os.ReadFile(src); string(now) != "v2\n" {
		t.Errorf("registry overwritten without --force: %q", now)
	}

	out, err = run(t, "--registry", reg, "save", "--force")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if now, _ := os.ReadFile(src); string(now) != "mine\n" {
		t.Errorf("registry file holds %q after --force", now)
	}
	out, err = run(t, "--registry", reg, "status")
	if err != nil || !strings.Contains(out, "All 1 file is in sync.") {
		t.Errorf("status after save: %v\n%s", err, out)
	}
}
