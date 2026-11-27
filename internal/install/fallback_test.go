package install

import (
	"os"
	"testing"
)

func TestCopyInsteadOfLinks(t *testing.T) {
	e := newEnv(t, demoModule)
	opts := e.opts()
	opts.CopyInsteadOfLinks = true

	p, err := Build(e.modules("demo"), e.st, opts)
	if err != nil {
		t.Fatal(err)
	}
	if p.NeedsSymlinks() {
		t.Error("a fallback plan must not need symlinks")
	}
	if err := Apply(p, e.st, opts); err != nil {
		t.Fatal(err)
	}
	links := []string{".demorc", ".config/demo/plain.conf", ".config/demo/tree/a.conf", ".config/demo/tree/sub/b"}
	for _, a := range p.Actions {
		wantFallback := a.Dest != e.path(".copied.conf") && a.Dest != e.path(".demo.user")
		if a.Fallback != wantFallback {
			t.Errorf("%s: Fallback = %v, want %v", a.Dest, a.Fallback, wantFallback)
		}
	}
	for _, f := range links {
		fi, err := os.Lstat(e.path(f))
		if err != nil || !fi.Mode().IsRegular() {
			t.Errorf("%s should be a plain copy: %v", f, err)
		}
	}
	if b, _ := os.ReadFile(e.path(".demorc")); string(b) != "EDITOR=nvim on linux\n" {
		t.Errorf(".demorc = %q", b)
	}

	// Still without symlinks: nothing to do, and status says in sync.
	p, err = Build(e.modules("demo"), e.st, opts)
	if err != nil {
		t.Fatal(err)
	}
	for dest, k := range kinds(p) {
		if k != Unchanged && dest != e.path(".demo.user") {
			t.Errorf("%s: kind = %v, want Unchanged", dest, k)
		}
	}
	sts, err := Status(e.modules("demo"), e.st, opts)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sts {
		if s.State != InSync && s.State != Kept {
			t.Errorf("%s: state = %v, want in sync", s.Dest, s.State)
		}
	}

	// A fallback copy you edited is not overwritten, as any copy.
	writeFiles(t, e.home, map[string]string{".config/demo/plain.conf": "edited\n"})
	p = e.plan("demo")
	if len(p.Conflicts) != 1 || p.Conflicts[0].Dest != e.path(".config/demo/plain.conf") {
		t.Errorf("conflicts = %+v, want the edited copy", p.Conflicts)
	}
	writeFiles(t, e.home, map[string]string{".config/demo/plain.conf": "plain\n"})

	// Symlinks work again: the copies turn back into links.
	k := kinds(e.install("demo"))
	for _, f := range links {
		if k[e.path(f)] != Update {
			t.Errorf("%s: kind = %v, want Update", f, k[e.path(f)])
		}
		if fi, _ := os.Lstat(e.path(f)); fi.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s should be a link again", f)
		}
	}
}
