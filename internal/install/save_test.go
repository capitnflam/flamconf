package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (e *env) changes(names ...string) map[string]Change {
	e.t.Helper()
	list, err := Status(e.modules(names...), e.st, e.opts())
	if err != nil {
		e.t.Fatal(err)
	}
	cs, err := Changes(list, e.st)
	if err != nil {
		e.t.Fatal(err)
	}
	m := map[string]Change{}
	for _, c := range cs {
		m[c.Dest] = c
	}
	return m
}

func readString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestChangesNoneAfterInstall(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	if got := e.changes("demo"); len(got) != 0 {
		t.Errorf("changes right after install: %+v", got)
	}
}

func TestSaveEditedCopy(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	writeFiles(t, e.home, map[string]string{".copied.conf": "mine\n"})

	got := e.changes("demo")
	c, ok := got[e.path(".copied.conf")]
	if len(got) != 1 || !ok {
		t.Fatalf("changes: %+v", got)
	}
	if c.State != Edited || c.Template || c.RegistryChanged || !c.Saveable() {
		t.Fatalf("change: %+v", c)
	}
	if err := Save(c, e.st, false); err != nil {
		t.Fatal(err)
	}
	if s := readString(t, filepath.Join(e.reg, "demo", "copied.conf")); s != "mine\n" {
		t.Errorf("registry file holds %q", s)
	}
	if s := e.status("demo")[c.Dest]; s.State != InSync {
		t.Errorf("after save: %v (%s), want in sync", s.State, s.Detail)
	}
	// A later change in the registry is an update again, not an edit.
	writeFiles(t, e.reg, map[string]string{"demo/copied.conf": "v3\n"})
	if s := e.status("demo")[c.Dest]; s.State != Outdated {
		t.Errorf("after a registry change: %v, want out of date", s.State)
	}
}

func TestSaveReplacedLink(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	dest := e.path(".config/demo/tree/a.conf")
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, e.home, map[string]string{".config/demo/tree/a.conf": "saved by an app\n"})

	c, ok := e.changes("demo")[dest]
	if !ok || c.State != Replaced || c.RegistryChanged {
		t.Fatalf("change: %+v (found %v)", c, ok)
	}
	if err := Save(c, e.st, false); err != nil {
		t.Fatal(err)
	}
	if s := readString(t, filepath.Join(e.reg, "demo", "tree", "a.conf")); s != "saved by an app\n" {
		t.Errorf("registry file holds %q", s)
	}
	if s := e.status("demo")[dest]; s.State != Outdated {
		t.Errorf("after save: %v, want out of date (not a link yet)", s.State)
	}
	if k := kinds(e.install("demo"))[dest]; k != Adopt {
		t.Errorf("install after save: %v, want Adopt", k)
	}
	if fi, err := os.Lstat(dest); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("not linked again after install: %v", err)
	}
}

func TestSaveRefusesTemplate(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	dest := e.path(".demorc")
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, e.home, map[string]string{".demorc": "EDITOR=vim\n"})

	c, ok := e.changes("demo")[dest]
	if !ok || !c.Template || c.Saveable() {
		t.Fatalf("change: %+v (found %v)", c, ok)
	}
	err := Save(c, e.st, true)
	if err == nil || !strings.Contains(err.Error(), "template") {
		t.Errorf("error = %v", err)
	}
	if s := readString(t, filepath.Join(e.reg, "demo", "rc.tmpl")); !strings.Contains(s, "{{ .Vars.editor }}") {
		t.Errorf("template was changed: %q", s)
	}
}

func TestSaveBothChanged(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	writeFiles(t, e.home, map[string]string{".copied.conf": "mine\n"})
	writeFiles(t, e.reg, map[string]string{"demo/copied.conf": "theirs\n"})
	src := filepath.Join(e.reg, "demo", "copied.conf")

	c := e.changes("demo")[e.path(".copied.conf")]
	if !c.RegistryChanged {
		t.Fatalf("change: %+v, want RegistryChanged", c)
	}
	if err := Save(c, e.st, false); err == nil || !strings.Contains(err.Error(), "changed too") {
		t.Errorf("error = %v", err)
	}
	if s := readString(t, src); s != "theirs\n" {
		t.Errorf("registry file overwritten without force: %q", s)
	}
	if err := Save(c, e.st, true); err != nil {
		t.Fatal(err)
	}
	if s := readString(t, src); s != "mine\n" {
		t.Errorf("registry file holds %q after force", s)
	}
}

func TestSaveFallbackCopy(t *testing.T) {
	e := newEnv(t, demoModule)
	opts := e.opts()
	opts.CopyInsteadOfLinks = true
	p, err := Build(e.modules("demo"), e.st, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(p, e.st, opts); err != nil {
		t.Fatal(err)
	}
	dest := e.path(".config/demo/plain.conf")
	writeFiles(t, e.home, map[string]string{".config/demo/plain.conf": "edited\n"})

	list, err := Status(e.modules("demo"), e.st, opts)
	if err != nil {
		t.Fatal(err)
	}
	cs, err := Changes(list, e.st)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].Dest != dest || cs[0].State != Edited {
		t.Fatalf("changes: %+v", cs)
	}
	if err := Save(cs[0], e.st, false); err != nil {
		t.Fatal(err)
	}
	if s := readString(t, filepath.Join(e.reg, "demo", "plain.conf")); s != "edited\n" {
		t.Errorf("registry file holds %q", s)
	}
	list, err = Status(e.modules("demo"), e.st, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range list {
		if s.Dest == dest && s.State != InSync {
			t.Errorf("after save: %v (%s), want in sync", s.State, s.Detail)
		}
	}
}
