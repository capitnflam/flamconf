package install

import (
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
