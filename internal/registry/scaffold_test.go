package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScaffoldMakesValidRegistry(t *testing.T) {
	for _, tc := range []struct {
		name, folder, wantName string
		prepare                func(t *testing.T, dir string)
	}{
		{name: "new folder", folder: "dotfiles", wantName: "dotfiles"},
		{name: "nested new folder", folder: filepath.Join("a", "b", "my-conf"), wantName: "my-conf"},
		{name: "existing empty folder", folder: "empty", wantName: "empty",
			prepare: func(t *testing.T, dir string) {
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "name needing quotes", folder: "my dotfiles #1", wantName: "my dotfiles #1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), tc.folder)
			if tc.prepare != nil {
				tc.prepare(t, dir)
			}
			got, err := Scaffold(dir)
			if err != nil {
				t.Fatal(err)
			}
			if !filepath.IsAbs(got) {
				t.Errorf("Scaffold returned %q, want an absolute path", got)
			}
			reg, err := Load(got)
			if err != nil {
				t.Fatal(err)
			}
			if reg.Name != tc.wantName {
				t.Errorf("name = %q, want %q", reg.Name, tc.wantName)
			}
			m, err := reg.Module(ScaffoldModule)
			if err != nil {
				t.Fatal(err)
			}
			if len(m.Files) == 0 || len(m.Variables) == 0 {
				t.Errorf("example module has no files or variables: %+v", m)
			}
			if _, err := os.Stat(filepath.Join(got, "README.md")); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestScaffoldRefusesNonEmptyFolder(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(keep, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Scaffold(dir)
	if err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("error = %v, want a not-empty error", err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("folder was changed: %v", entries)
	}
}

func TestScaffoldRefusesFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Scaffold(file); err == nil {
		t.Fatal("expected an error for a file")
	}
}
