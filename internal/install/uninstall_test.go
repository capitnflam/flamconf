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

func TestPlanClear(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	writeFiles(t, e.home, map[string]string{
		".copied.conf": "edited\n",
		".unmanaged":   "mine\n",
	})
	link, edited, unmanaged, free := e.path(".demorc"), e.path(".copied.conf"), e.path(".unmanaged"), e.path(".nothing")

	p, err := PlanClear([]string{link, edited, unmanaged, free}, e.st)
	if err != nil {
		t.Fatal(err)
	}
	if k := kinds(p); len(k) != 1 || k[link] != Remove {
		t.Errorf("actions = %v, want only %s removed", k, link)
	}
	conflicts := map[string]string{}
	for _, c := range p.Conflicts {
		conflicts[c.Dest] = c.Reason
	}
	if len(conflicts) != 2 || conflicts[edited] == "" || conflicts[unmanaged] == "" {
		t.Errorf("conflicts = %v", conflicts)
	}

	p, _ = PlanClear([]string{link}, e.st)
	if err := Apply(p, e.st, e.opts()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Errorf("%s should be gone: %v", link, err)
	}
	if _, _, owned := e.st.Owner(link); owned {
		t.Error("the cleared file should no longer be tracked")
	}
}
