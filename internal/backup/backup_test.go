package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 28, 15, 4, 5, 0, time.UTC)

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
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSaveListRestore(t *testing.T) {
	root := filepath.Join(t.TempDir(), "backups")
	home := t.TempDir()
	rc := filepath.Join(home, ".zshrc")
	tree := filepath.Join(home, ".config", "nvim")
	write(t, rc, "mine\n")
	write(t, filepath.Join(tree, "init.lua"), "-- mine\n")

	if all, err := List(root); err != nil || len(all) != 0 {
		t.Fatalf("List before any backup = %v, %v", all, err)
	}

	b := New(root, t0)
	if b.ID != "20261128-150405" {
		t.Errorf("ID = %q", b.ID)
	}
	if _, err := b.Save(rc, "zsh"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Save(tree, "nvim"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(rc); !os.IsNotExist(err) {
		t.Errorf("%s should be moved away: %v", rc, err)
	}
	if got := read(t, filepath.Join(b.Path(b.Entries[1]), "init.lua")); got != "-- mine\n" {
		t.Errorf("backed-up folder holds %q", got)
	}

	all, err := List(root)
	if err != nil || len(all) != 1 {
		t.Fatalf("List = %v, %v", all, err)
	}
	got := all[0]
	if got.ID != b.ID || !got.Created.Equal(t0) || len(got.Entries) != 2 ||
		got.Entries[0].Dest != rc || got.Entries[0].Module != "zsh" {
		t.Errorf("listed backup = %+v", got)
	}

	e, ok := got.Find(rc)
	if !ok {
		t.Fatal("Find did not find the file")
	}
	write(t, rc, "flamconf's\n")
	if err := got.Restore(e); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("restoring over a file: err = %v", err)
	}
	os.Remove(rc)
	if err := got.Restore(e); err != nil {
		t.Fatal(err)
	}
	if read(t, rc) != "mine\n" {
		t.Error("file not restored")
	}
	if again, _ := Open(root, b.ID); len(again.Entries) != 1 {
		t.Errorf("entries left = %+v", again.Entries)
	}

	e, _ = got.Find(tree)
	if err := got.Restore(e); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(tree, "init.lua")) != "-- mine\n" {
		t.Error("folder not restored")
	}
	if _, err := os.Stat(b.Dir); !os.IsNotExist(err) {
		t.Errorf("an empty backup should be deleted: %v", err)
	}
}

func TestIDsAreUniqueAndOpenLatest(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	var ids []string
	for i, at := range []time.Time{t0, t0, t0.Add(time.Hour)} {
		p := filepath.Join(home, "f")
		write(t, p, string(rune('a'+i)))
		b := New(root, at)
		if _, err := b.Save(p, "m"); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, b.ID)
	}
	if ids[0] == ids[1] || ids[1] != "20261128-150405-2" {
		t.Errorf("ids = %v", ids)
	}
	latest, err := Open(root, Latest)
	if err != nil || latest.ID != ids[2] {
		t.Errorf("latest = %v, %v", latest, err)
	}
	all, _ := List(root)
	if len(all) != 3 || all[0].ID != ids[0] || all[1].ID != ids[1] {
		t.Errorf("order = %v", all)
	}
}

func TestOpenErrors(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{Latest, "nope", "..", "../x", ""} {
		if _, err := Open(root, id); err == nil {
			t.Errorf("Open(%q) should fail", id)
		}
	}
}

func TestCopyTreeKeepsLinks(t *testing.T) {
	src := t.TempDir()
	write(t, filepath.Join(src, "sub", "a"), "a\n")
	target := filepath.Join("sub", "a")
	if err := os.Symlink(target, filepath.Join(src, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	dst := filepath.Join(t.TempDir(), "copy")
	if err := copyTree(src, dst); err != nil {
		t.Fatal(err)
	}
	if read(t, filepath.Join(dst, "sub", "a")) != "a\n" {
		t.Error("file not copied")
	}
	if got, err := os.Readlink(filepath.Join(dst, "link")); err != nil || got != target {
		t.Errorf("link = %q, %v", got, err)
	}
}
