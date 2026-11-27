package install

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUninstall(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	// Change the copy, so it must be kept.
	writeFiles(t, e.home, map[string]string{".copied.conf": "edited\n"})

	p := PlanUninstall([]string{"demo"}, e.st)
	want := map[string]Kind{
		e.path(".demorc"):                  Remove,
		e.path(".config/demo/plain.conf"):  Remove,
		e.path(".config/demo/tree/a.conf"): Remove,
		e.path(".config/demo/tree/sub/b"):  Remove,
		e.path(".copied.conf"):             Untrack,
	}
	got := kinds(p)
	if len(got) != len(want) {
		t.Errorf("actions = %v, want %v", got, want)
	}
	for dest, k := range want {
		if got[dest] != k {
			t.Errorf("%s: kind = %v, want %v", dest, got[dest], k)
		}
	}
	if _, ok := got[e.path(".demo.user")]; ok {
		t.Error("the once file must not be in the plan")
	}

	if err := Apply(p, e.st, e.opts()); err != nil {
		t.Fatal(err)
	}
	if err := RemoveRendered(e.rendered, "demo"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{".demorc", ".config/demo/plain.conf", ".config/demo/tree/a.conf"} {
		if _, err := os.Lstat(e.path(f)); !os.IsNotExist(err) {
			t.Errorf("%s should be gone: %v", f, err)
		}
	}
	if b, _ := os.ReadFile(e.path(".copied.conf")); string(b) != "edited\n" {
		t.Errorf("edited copy = %q, should be kept", b)
	}
	if b, _ := os.ReadFile(e.path(".demo.user")); string(b) != "# yours\n" {
		t.Errorf("once file = %q, should be kept", b)
	}
	if len(e.st.Modules) != 0 {
		t.Errorf("state should be empty: %+v", e.st.Modules)
	}
	if _, err := os.Stat(filepath.Join(e.rendered, "demo")); !os.IsNotExist(err) {
		t.Errorf("rendered copies should be gone: %v", err)
	}
}

func TestUninstallKeepsReplacedLink(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	dest := e.path(".config/demo/plain.conf")
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, e.home, map[string]string{".config/demo/plain.conf": "saved by an app\n"})
	if k := kinds(PlanUninstall([]string{"demo"}, e.st))[dest]; k != Untrack {
		t.Errorf("kind = %v, want Untrack", k)
	}
}

func TestRemoveRenderedRejectsPaths(t *testing.T) {
	for _, name := range []string{"", ".", "..", "a/b"} {
		if err := RemoveRendered(t.TempDir(), name); err == nil {
			t.Errorf("%q: expected an error", name)
		}
	}
}
