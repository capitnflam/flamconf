package registry

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestIgnored(t *testing.T) {
	f := File{Ignore: []string{"README.md", "*.bak", "spell/*.add", "cache/"}}
	tests := []struct {
		rel  string
		want bool
	}{
		{"init.lua", false},
		{".DS_Store", true},
		{"lua/.DS_Store", true},
		{"._init.lua", true},
		{"Thumbs.db", true},
		{".init.lua.swp", true},
		{"init.lua~", true},
		{".git", true},
		{"README.md", true},
		{"lua/README.md", true},
		{"old.bak", true},
		{"spell/en.utf-8.add", true},
		{"lua/spell/en.add", false}, // a path pattern matches from the root
		{"cache", true},
		{"lua/plugins.lua", false},
	}
	for _, tt := range tests {
		if got := f.Ignored(filepath.FromSlash(tt.rel)); got != tt.want {
			t.Errorf("Ignored(%q) = %v, want %v", tt.rel, got, tt.want)
		}
	}
}

func TestWalkTreeLeavesOutIgnored(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"init.lua", ".DS_Store", "README.md", "lua/a.lua", "lua/.a.lua.swp", "cache/x", "cache/y/z"} {
		full := filepath.Join(dir, "nvim", filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m := &Module{Name: "nvim", Dir: dir, Root: dir}
	f := File{Src: "nvim/", Ignore: []string{"README.md", "cache"}}
	var got []string
	err := m.WalkTree(f, m.SourcePath(f), func(_, rel string, _ fs.FileInfo) error {
		got = append(got, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"init.lua", "lua/a.lua"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}

func TestValidateIgnore(t *testing.T) {
	tests := []struct {
		name   string
		ignore []string
		isDir  bool
		want   string
	}{
		{"ok", []string{"README.md", "a/*.b"}, true, ""},
		{"on a file", []string{"x"}, false, "ignore only applies to a folder tree"},
		{"bad pattern", []string{"[a"}, true, "is not a valid pattern"},
		{"absolute", []string{"/x"}, true, "must be a name or a path inside the tree"},
		{"empty", []string{""}, true, "must be a name or a path inside the tree"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := validateIgnore("files[0]", File{Src: "x", Ignore: tt.ignore}, tt.isDir)
			got := strings.Join(p, "\n")
			if tt.want == "" && got != "" || !strings.Contains(got, tt.want) {
				t.Errorf("problems = %q, want %q", got, tt.want)
			}
		})
	}
}
