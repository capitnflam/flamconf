package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

// adoptRegistry makes a writable registry with one module, tools, that
// installs ~/.toolrc.
func adoptRegistry(t *testing.T) string {
	t.Helper()
	reg := t.TempDir()
	writeFiles(t, reg, map[string]string{
		"registry.yaml":     "name: mine\n",
		"tools/module.yaml": "name: tools\nfiles:\n  - src: toolrc\n    dest: ~/.toolrc\n",
		"tools/toolrc":      "tool\n",
	})
	return reg
}

func isLinkTo(t *testing.T, path, target string) {
	t.Helper()
	got, err := os.Readlink(path)
	if err != nil {
		t.Fatalf("%s should be a link: %v", path, err)
	}
	if filepath.Clean(got) != filepath.Clean(target) {
		t.Errorf("%s links to %s, want %s", path, got, target)
	}
}

func TestAdoptFile(t *testing.T) {
	home := isolateHome(t)
	reg := adoptRegistry(t)
	writeFiles(t, home, map[string]string{".vimrc": "set number\n"})
	vimrc := filepath.Join(home, ".vimrc")

	out, err := run(t, "--registry", reg, "adopt", vimrc)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"Adopted into new module vimrc",
		"adopted   " + filepath.Join("~", ".vimrc") + " -> ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "git repository") {
		t.Errorf("the registry is not a git repository:\n%s", out)
	}
	kept := filepath.Join(reg, "vimrc", "vimrc")
	isLinkTo(t, vimrc, kept)
	if data, err := os.ReadFile(vimrc); err != nil || string(data) != "set number\n" {
		t.Errorf("content through the link = %q, %v", data, err)
	}

	r, err := registry.Load(reg)
	if err != nil {
		t.Fatal(err)
	}
	m, err := r.Module("vimrc")
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := m.Files[0].Dest.For(runtime.GOOS); !ok || d != "~/.vimrc" {
		t.Errorf("dest for %s = %q, %v", runtime.GOOS, d, ok)
	}
	if m.Description != "Adopted from ~/.vimrc" {
		t.Errorf("description = %q", m.Description)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Modules["vimrc"]; !ok {
		t.Error("vimrc should be recorded as installed")
	}
	out, err = run(t, "--registry", reg, "status")
	if err != nil || !strings.Contains(out, "in sync") {
		t.Errorf("status: %v\n%s", err, out)
	}

	// Adopting it again is refused: flamconf installs it now.
	if out, err := run(t, "--registry", reg, "adopt", vimrc); err == nil || !strings.Contains(err.Error(), "already installed by module vimrc") {
		t.Errorf("err = %v\n%s", err, out)
	}
}

func TestAdoptTreeIntoExistingModule(t *testing.T) {
	home := isolateHome(t)
	reg := adoptRegistry(t)
	app := filepath.Join(home, ".config", "app")
	writeFiles(t, home, map[string]string{
		".config/app/settings.ini":  "a=1\n",
		".config/app/themes/dark":   "dark\n",
		".config/app/other/plain.x": "x\n",
	})
	if err := os.Symlink(filepath.Join(app, "settings.ini"), filepath.Join(app, "current")); err != nil {
		t.Fatal(err)
	}
	git(t, reg, "init", "-q")

	out, err := run(t, "--registry", reg, "adopt", "--module", "tools", app)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"Adopted into module tools",
		"created   " + filepath.Join("~", ".toolrc"),
		"Left in place, as they are not files",
		filepath.Join("~", ".config", "app", "current"),
		"commit and push the new files",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	isLinkTo(t, filepath.Join(app, "themes", "dark"), filepath.Join(reg, "tools", "app", "themes", "dark"))
	isLinkTo(t, filepath.Join(app, "settings.ini"), filepath.Join(reg, "tools", "app", "settings.ini"))
	if fi, err := os.Lstat(filepath.Join(app, "themes")); err != nil || !fi.IsDir() {
		t.Errorf("folders stay real folders: %v", err)
	}
	isLinkTo(t, filepath.Join(app, "current"), filepath.Join(app, "settings.ini"))

	data, err := os.ReadFile(filepath.Join(reg, "tools", "module.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"src: app/", runtime.GOOS + ": ~/.config/app"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("module.yaml lacks %q:\n%s", want, data)
		}
	}
}

func TestAdoptDryRun(t *testing.T) {
	home := isolateHome(t)
	reg := adoptRegistry(t)
	writeFiles(t, home, map[string]string{".tmux.conf": "set -g mouse on\n"})
	conf := filepath.Join(home, ".tmux.conf")

	out, err := run(t, "--registry", reg, "adopt", "--dry-run", conf)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"Dry run: nothing is changed.",
		"Would add to new module tmux",
		"-> tmux.conf (dest for " + runtime.GOOS + ": ~/.tmux.conf)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if fi, err := os.Lstat(conf); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("dry run changed %s: %v", conf, err)
	}
	if _, err := os.Stat(filepath.Join(reg, "tmux")); !os.IsNotExist(err) {
		t.Errorf("dry run created the module: %v", err)
	}
}

func TestAdoptCopy(t *testing.T) {
	home := isolateHome(t)
	reg := adoptRegistry(t)
	writeFiles(t, home, map[string]string{"app.json": "{}\n"})
	file := filepath.Join(home, "app.json")

	out, err := run(t, "--registry", reg, "adopt", "--copy", file)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if fi, err := os.Lstat(file); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("%s should stay a copy: %v", file, err)
	}
	st, err := config.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if mod, rec, ok := st.Owner(file); !ok || mod != "app" || rec.Install != registry.InstallCopy {
		t.Errorf("state = %s %+v %v", mod, rec, ok)
	}
}

func TestAdoptWithoutSymlinksTracksCopies(t *testing.T) {
	isolate(t)
	noSymlinks(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	reg := adoptRegistry(t)
	writeFiles(t, home, map[string]string{".vimrc": "x\n"})
	vimrc := filepath.Join(home, ".vimrc")

	out, err := run(t, "--registry", reg, "adopt", vimrc)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "(copy, as symlinks can't be created)") {
		t.Errorf("output:\n%s", out)
	}
	st, err := config.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if _, rec, ok := st.Owner(vimrc); !ok || rec.Install != registry.InstallCopy {
		t.Errorf("%s should be tracked as a copy: %+v %v", vimrc, rec, ok)
	}
}

func TestAdoptConflictPutsRegistryBack(t *testing.T) {
	home := isolateHome(t)
	reg := adoptRegistry(t)
	writeFiles(t, home, map[string]string{
		".toolrc":  "mine\n", // in the way of the tools module's own file
		".tool2rc": "two\n",
	})
	manifest := filepath.Join(reg, "tools", "module.yaml")
	before, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "--registry", reg, "adopt", "-m", "tools", filepath.Join(home, ".tool2rc"))
	if err == nil || !strings.Contains(err.Error(), "1 file is in the way") {
		t.Fatalf("err = %v\n%s", err, out)
	}
	if !strings.Contains(out, "nothing was adopted") {
		t.Errorf("output:\n%s", out)
	}
	after, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("module.yaml was not put back:\n%s", after)
	}
	if _, err := os.Stat(filepath.Join(reg, "tools", "tool2rc")); !os.IsNotExist(err) {
		t.Errorf("the copy was left in the registry: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(home, ".tool2rc")); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("the original was touched: %v", err)
	}
}

func TestAdoptErrors(t *testing.T) {
	home := isolateHome(t)
	reg := adoptRegistry(t)
	writeFiles(t, home, map[string]string{"tools.conf": "x\n", "日本.txt": "x\n"})
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"name taken", []string{filepath.Join(home, "tools.conf")}, "pass --module tools"},
		{"missing", []string{filepath.Join(home, "nope")}, "does not exist"},
		{"no name", []string{filepath.Join(home, "日本.txt")}, "pick one with --module"},
		{"registry itself", []string{reg}, "flamconf uses itself"},
		{"bad module", []string{"-m", "Bad!", filepath.Join(home, "tools.conf")}, "must be lowercase"},
		{"no args", nil, "requires at least 1 arg"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := run(t, append([]string{"--registry", reg, "adopt"}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q\n%s", err, tc.want, out)
			}
		})
	}
	if fi, err := os.Lstat(filepath.Join(home, "tools.conf")); err != nil || !fi.Mode().IsRegular() {
		t.Errorf("a refused adopt touched the file: %v", err)
	}
}

func TestExpandHomeAndDestFor(t *testing.T) {
	home := filepath.Join(t.TempDir(), "me")
	if got := expandHome("~/x/y", home); got != filepath.Join(home, "x", "y") {
		t.Errorf("expandHome = %q", got)
	}
	if got := expandHome("~", home); got != home {
		t.Errorf("expandHome(~) = %q", got)
	}
	if got := destFor(filepath.Join(home, ".config", "a"), home); got != "~/.config/a" {
		t.Errorf("destFor in home = %q", got)
	}
	other := filepath.Join(t.TempDir(), "etc", "a.conf")
	if got := destFor(other, home); got != filepath.ToSlash(other) {
		t.Errorf("destFor outside home = %q", got)
	}
}
