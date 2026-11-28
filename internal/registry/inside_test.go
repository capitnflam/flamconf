package registry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckInside(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	write := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, path string) {
		t.Helper()
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	mod := filepath.Join(root, "shell")
	write(filepath.Join(mod, "plain"))
	write(filepath.Join(root, "common", "shared"))
	write(filepath.Join(outside, "id_ed25519"))
	link(filepath.Join(root, "common", "shared"), filepath.Join(mod, "shared"))
	link(filepath.Join("..", "common", "shared"), filepath.Join(mod, "relative"))
	link(filepath.Join(outside, "id_ed25519"), filepath.Join(mod, "key"))
	link(outside, filepath.Join(mod, "dir"))

	m := &Module{Name: "shell", Dir: mod, Root: root}
	for _, tc := range []struct {
		name, path string
		outside    bool
	}{
		{name: "plain file", path: "plain"},
		{name: "link to another module", path: "shared"},
		{name: "relative link inside", path: "relative"},
		{name: "link out of the registry", path: "key", outside: true},
		{name: "folder link out of the registry", path: "dir", outside: true},
		{name: "file through a folder link", path: filepath.Join("dir", "id_ed25519"), outside: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := m.CheckInside(filepath.Join(mod, tc.path))
			switch {
			case tc.outside && (err == nil || !strings.Contains(err.Error(), "outside the registry")):
				t.Errorf("error = %v, want it to say the file is outside the registry", err)
			case !tc.outside && err != nil:
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestSourceFilesRefusesLinksOut(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	mod := filepath.Join(root, "ssh")
	if err := os.MkdirAll(filepath.Join(mod, "tree"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "id_ed25519"), []byte("key\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "id_ed25519"), filepath.Join(mod, "tree", "key")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	m := &Module{Name: "ssh", Dir: mod, Root: root, Files: []File{{Src: "tree/", Dest: PerOS{All: "~/.ssh", isSet: true}}}}
	if _, err := m.SourceFiles("linux", "amd64"); err == nil || !strings.Contains(err.Error(), "outside the registry") {
		t.Errorf("SourceFiles error = %v, want it to refuse the link out of the registry", err)
	}
}
