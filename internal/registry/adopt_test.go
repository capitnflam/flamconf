package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSuggestModuleName(t *testing.T) {
	for _, tc := range []struct{ base, want string }{
		{".vimrc", "vimrc"},
		{"nvim", "nvim"},
		{"starship.toml", "starship"},
		{".gitconfig", "gitconfig"},
		{"My Config", "my-config"},
		{".config", "config"},
		{"...", ""},
		{"日本", ""},
	} {
		if got := SuggestModuleName(tc.base); got != tc.want {
			t.Errorf("SuggestModuleName(%q) = %q, want %q", tc.base, got, tc.want)
		}
	}
}

func TestSuggestSrc(t *testing.T) {
	for _, tc := range []struct{ base, want string }{
		{".vimrc", "vimrc"},
		{"nvim", "nvim"},
		{"..x", "x"},
	} {
		if got := SuggestSrc(tc.base); got != tc.want {
			t.Errorf("SuggestSrc(%q) = %q, want %q", tc.base, got, tc.want)
		}
	}
}

// newRegistry makes a registry with one module, tools, holding one file.
func newRegistry(t *testing.T) *Registry {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ManifestFile), "name: test\n")
	write(t, filepath.Join(root, "tools", ModuleFile), `# My tools.
name: tools
description: Small tools
files:
  - src: toolrc
    dest: ~/.toolrc # keep this comment
`)
	write(t, filepath.Join(root, "tools", "toolrc"), "tool\n")
	reg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAddFilesNewModule(t *testing.T) {
	reg := newRegistry(t)
	home := t.TempDir()
	write(t, filepath.Join(home, ".vimrc"), "set nu\n")
	write(t, filepath.Join(home, ".vim", "colors", "dark.vim"), "hi\n")

	a, err := reg.AddFiles("vim", "Vim", []NewFile{
		{From: filepath.Join(home, ".vimrc"), Src: "vimrc", Dest: "~/.vimrc", GOOS: "linux"},
		{From: filepath.Join(home, ".vim"), Src: "vim", Dest: "~/.vim", GOOS: "linux", Install: InstallCopy},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !a.Created || a.Dir != filepath.Join(reg.Root, "vim") {
		t.Errorf("Added = %+v", a)
	}
	reg2, err := Load(reg.Root)
	if err != nil {
		t.Fatal(err)
	}
	m, err := reg2.Module("vim")
	if err != nil {
		t.Fatal(err)
	}
	if m.Description != "Vim" || len(m.Files) != 2 {
		t.Fatalf("module = %+v", m)
	}
	if m.Files[0].Src != "vimrc" || m.Files[1].Src != "vim/" || m.Files[1].EffectiveInstall() != InstallCopy {
		t.Errorf("files = %+v", m.Files)
	}
	if d, ok := m.Files[0].Dest.For("linux"); !ok || d != "~/.vimrc" {
		t.Errorf("linux dest = %q, %v", d, ok)
	}
	if _, ok := m.Files[0].Dest.For("darwin"); ok {
		t.Error("dest should only be set for the platform it was adopted on")
	}
	if got := read(t, filepath.Join(a.Dir, "vim", "colors", "dark.vim")); got != "hi\n" {
		t.Errorf("copied tree file = %q", got)
	}
	// The originals stay where they are.
	if got := read(t, filepath.Join(home, ".vimrc")); got != "set nu\n" {
		t.Errorf("original = %q", got)
	}

	if err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a.Dir); !os.IsNotExist(err) {
		t.Errorf("Undo left %s: %v", a.Dir, err)
	}
}

func TestAddFilesExistingModule(t *testing.T) {
	reg := newRegistry(t)
	home := t.TempDir()
	write(t, filepath.Join(home, ".tool2rc"), "two\n")
	mf := filepath.Join(reg.Root, "tools", ModuleFile)
	before := read(t, mf)

	a, err := reg.AddFiles("tools", "", []NewFile{
		{From: filepath.Join(home, ".tool2rc"), Src: "tool2rc", Dest: "~/.tool2rc", GOOS: "darwin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if a.Created {
		t.Error("Created should be false for an existing module")
	}
	after := read(t, mf)
	for _, want := range []string{"# My tools.", "# keep this comment", "src: tool2rc", "darwin: ~/.tool2rc"} {
		if !strings.Contains(after, want) {
			t.Errorf("module.yaml lacks %q:\n%s", want, after)
		}
	}
	reg2, err := Load(reg.Root)
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := reg2.Module("tools"); len(m.Files) != 2 {
		t.Errorf("tools has %d files, want 2", len(m.Files))
	}

	if err := a.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := read(t, mf); got != before {
		t.Errorf("Undo left module.yaml as:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(reg.Root, "tools", "tool2rc")); !os.IsNotExist(err) {
		t.Errorf("Undo left the copied file: %v", err)
	}
}

func TestAddFilesRefuses(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".toolrc"), "x\n")
	write(t, filepath.Join(home, "a.tmpl"), "x\n")
	write(t, filepath.Join(home, "tree", "b.tmpl"), "x\n")
	if err := os.MkdirAll(filepath.Join(home, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	f := func(name, src string) NewFile {
		return NewFile{From: filepath.Join(home, name), Src: src, Dest: "~/" + name, GOOS: "linux"}
	}
	for _, tc := range []struct {
		name   string
		module string
		files  []NewFile
		want   string
	}{
		{"src already there", "tools", []NewFile{f(".toolrc", "toolrc")}, "already has a toolrc"},
		{"bad module name", "Tools!", []NewFile{f(".toolrc", "x")}, "must be lowercase"},
		{"template file", "new", []NewFile{f("a.tmpl", "a.tmpl")}, "ends in .tmpl"},
		{"template in tree", "new", []NewFile{f("tree", "tree")}, "ends in .tmpl"},
		{"empty folder", "new", []NewFile{f("empty", "empty")}, "holds no files"},
		{"same src twice", "new", []NewFile{f(".toolrc", "x"), f("a.tmpl", "x")}, "two files"},
		{"src outside", "new", []NewFile{f(".toolrc", "../x")}, "inside the module folder"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg := newRegistry(t)
			_, err := reg.AddFiles(tc.module, "", tc.files)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if _, err := os.Stat(filepath.Join(reg.Root, "new")); !os.IsNotExist(err) {
				t.Errorf("a failed AddFiles left the module folder: %v", err)
			}
		})
	}
}

func TestAddFilesFolderWithoutModule(t *testing.T) {
	reg := newRegistry(t)
	write(t, filepath.Join(reg.Root, "vim", "notes.txt"), "mine\n")
	home := t.TempDir()
	write(t, filepath.Join(home, ".vimrc"), "x\n")
	_, err := reg.AddFiles("vim", "", []NewFile{{From: filepath.Join(home, ".vimrc"), Src: "vimrc", Dest: "~/.vimrc", GOOS: "linux"}})
	if err == nil || !strings.Contains(err.Error(), "holds no module") {
		t.Fatalf("err = %v", err)
	}
	if got := read(t, filepath.Join(reg.Root, "vim", "notes.txt")); got != "mine\n" {
		t.Errorf("folder was changed: %q", got)
	}
}
