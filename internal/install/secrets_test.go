package install

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const secretModule = `name: demo
files:
  - src: token.tmpl
    dest: ~/.token
  - src: token.tmpl
    dest: ~/.token-copy
    install: copy
  - src: rc.tmpl
    dest: ~/.demorc
`

func TestSecretFilesArePrivate(t *testing.T) {
	e := newEnv(t, secretModule)
	writeFiles(t, e.reg, map[string]string{"demo/token.tmpl": `token={{ secret "tok" }}` + "\n"})
	mods := e.modules("demo")
	mods[0].Data.Secrets = func(string) (string, error) { return "s3cret", nil }

	p, err := Build(mods, e.st, e.opts())
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range p.Actions {
		if want := a.Dest != e.path(".demorc"); a.Secret != want {
			t.Errorf("%s: Secret = %v, want %v", a.Dest, a.Secret, want)
		}
	}
	// A rendered copy left readable by an earlier version is fixed too.
	rendered := filepath.Join(e.rendered, "demo", "token")
	writeFiles(t, filepath.Dir(rendered), map[string]string{"token": "old\n"})
	if err := Apply(p, e.st, e.opts()); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{rendered, e.path(".token-copy")} {
		b, err := os.ReadFile(f)
		if err != nil || string(b) != "token=s3cret\n" {
			t.Errorf("%s = %q, %v", f, b, err)
		}
		if runtime.GOOS == "windows" {
			continue
		}
		if fi, _ := os.Stat(f); fi.Mode().Perm() != SecretPerm {
			t.Errorf("%s: mode %v, want %v", f, fi.Mode().Perm(), SecretPerm)
		}
	}

	sts, err := Status(mods, e.st, e.opts())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sts {
		if want := s.Dest != e.path(".demorc"); s.Secret != want || s.State != InSync {
			t.Errorf("%s: Secret = %v, state %v", s.Dest, s.Secret, s.State)
		}
	}
}

// A secret written over a file others can read is never readable by them,
// not even while it is being written.
func TestWriteFileNarrowsPermissionFirst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ignores Unix permissions")
	}
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	orig := writeContent
	t.Cleanup(func() { writeContent = orig })
	checked := false
	writeContent = func(name string, data []byte, perm os.FileMode) error {
		fi, err := os.Stat(name)
		if errors.Is(err, fs.ErrNotExist) {
			return orig(name, data, perm) // created with perm
		}
		if err != nil {
			t.Fatal(err)
		}
		checked = true
		if got := fi.Mode().Perm(); got != SecretPerm {
			t.Errorf("mode while writing = %v, want %v", got, SecretPerm)
		}
		return orig(name, data, perm)
	}
	if err := writeFile(path, []byte("token=s3cret\n"), SecretPerm); err != nil {
		t.Fatal(err)
	}
	if !checked {
		t.Fatal("writeFile didn't write through writeContent")
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != SecretPerm {
		t.Errorf("mode = %v, want %v", fi.Mode().Perm(), SecretPerm)
	}
	// A file that doesn't exist yet is created with perm.
	fresh := filepath.Join(t.TempDir(), "fresh")
	if err := writeFile(fresh, []byte("x\n"), SecretPerm); err != nil {
		t.Fatal(err)
	}
}
