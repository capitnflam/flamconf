package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (e *env) status(names ...string) map[string]FileStatus {
	e.t.Helper()
	list, err := Status(e.modules(names...), e.st, e.opts())
	if err != nil {
		e.t.Fatal(err)
	}
	m := map[string]FileStatus{}
	for _, s := range list {
		m[s.Dest] = s
	}
	return m
}

func TestStatusFresh(t *testing.T) {
	e := newEnv(t, demoModule)
	got := e.status("demo")
	if len(got) != 6 {
		t.Fatalf("got %d files, want 6: %+v", len(got), got)
	}
	for dest, s := range got {
		if s.State != Missing {
			t.Errorf("%s: %v, want missing", dest, s.State)
		}
	}

	e.install("demo")
	for dest, s := range e.status("demo") {
		want := InSync
		if dest == e.path(".demo.user") {
			want = Kept
		}
		if s.State != want {
			t.Errorf("after install %s: %v (%s), want %v", dest, s.State, s.Detail, want)
		}
	}
}

func TestStatusStates(t *testing.T) {
	for _, tc := range []struct {
		name   string
		file   string // the file looked at, relative to home
		change func(e *env)
		want   State
		detail string
	}{
		{
			name:   "template variables changed",
			file:   ".demorc",
			change: func(e *env) { e.vars = map[string]any{"editor": "vim"} },
			want:   Outdated, detail: "template's output changed",
		},
		{
			name:   "template source changed",
			file:   ".config/demo/tree/sub/b",
			change: func(e *env) { writeFiles(t, e.reg, map[string]string{"demo/tree/sub/b.tmpl": "new\n"}) },
			want:   Outdated, detail: "template's output changed",
		},
		{
			name:   "copy source changed",
			file:   ".copied.conf",
			change: func(e *env) { writeFiles(t, e.reg, map[string]string{"demo/copied.conf": "v2\n"}) },
			want:   Outdated, detail: "registry file changed",
		},
		{
			name:   "copy edited",
			file:   ".copied.conf",
			change: func(e *env) { writeFiles(t, e.home, map[string]string{".copied.conf": "mine\n"}) },
			want:   Edited,
		},
		{
			name: "link replaced by a file",
			file: ".config/demo/plain.conf",
			change: func(e *env) {
				os.Remove(e.path(".config/demo/plain.conf"))
				writeFiles(t, e.home, map[string]string{".config/demo/plain.conf": "saved by an app\n"})
			},
			want: Replaced,
		},
		{
			name: "link retargeted",
			file: ".config/demo/plain.conf",
			change: func(e *env) {
				other := filepath.Join(e.home, "elsewhere")
				writeFiles(t, e.home, map[string]string{"elsewhere": "x\n"})
				os.Remove(e.path(".config/demo/plain.conf"))
				if err := os.Symlink(other, e.path(".config/demo/plain.conf")); err != nil {
					t.Fatal(err)
				}
			},
			want: Retargeted, detail: "elsewhere",
		},
		{
			name:   "rendered copy gone",
			file:   ".demorc",
			change: func(e *env) { os.Remove(filepath.Join(e.rendered, "demo", "rc")) },
			want:   Broken, detail: "missing",
		},
		{
			name:   "file deleted",
			file:   ".config/demo/tree/a.conf",
			change: func(e *env) { os.Remove(e.path(".config/demo/tree/a.conf")) },
			want:   Missing,
		},
		{
			name: "now a copy",
			file: ".config/demo/plain.conf",
			change: func(e *env) {
				m := strings.Replace(demoModule, "dest: ~/.config/demo/plain.conf\n", "dest: ~/.config/demo/plain.conf\n    install: copy\n", 1)
				writeFiles(t, e.reg, map[string]string{"demo/module.yaml": m})
			},
			want: Outdated, detail: "as a copy",
		},
		{
			name: "dropped from the module",
			file: ".copied.conf",
			change: func(e *env) {
				m := strings.Replace(demoModule, "  - src: copied.conf\n    dest: ~/.copied.conf\n    install: copy\n", "", 1)
				writeFiles(t, e.reg, map[string]string{"demo/module.yaml": m})
			},
			want: Dropped, detail: "install removes it",
		},
		{
			name: "dropped and edited",
			file: ".copied.conf",
			change: func(e *env) {
				m := strings.Replace(demoModule, "  - src: copied.conf\n    dest: ~/.copied.conf\n    install: copy\n", "", 1)
				writeFiles(t, e.reg, map[string]string{"demo/module.yaml": m})
				writeFiles(t, e.home, map[string]string{".copied.conf": "mine\n"})
			},
			want: Dropped, detail: "stops tracking",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, demoModule)
			e.install("demo")
			tc.change(e)
			s, ok := e.status("demo")[e.path(tc.file)]
			if !ok {
				t.Fatalf("%s not reported", tc.file)
			}
			if s.State != tc.want || !strings.Contains(s.Detail, tc.detail) {
				t.Errorf("state = %v (%q), want %v (%q)", s.State, s.Detail, tc.want, tc.detail)
			}
			// Status agrees with what install would do.
			p := e.plan("demo")
			conflict := false
			for _, c := range p.Conflicts {
				conflict = conflict || c.Dest == e.path(tc.file)
			}
			wantConflict := tc.want == Edited || tc.want == Replaced || tc.want == Retargeted
			if conflict != wantConflict {
				t.Errorf("install conflict = %v, want %v", conflict, wantConflict)
			}
		})
	}
}

func TestStatusNotInstalledFiles(t *testing.T) {
	e := newEnv(t, demoModule)
	writeFiles(t, e.home, map[string]string{
		".demorc":                 "mine\n",
		".config/demo/plain.conf": "plain\n",
		".demo.user":              "my settings\n",
	})
	got := e.status("demo")
	for _, tc := range []struct {
		file   string
		want   State
		detail string
	}{
		{".demorc", Blocked, "did not create"},
		{".config/demo/plain.conf", Outdated, "same content"},
		{".demo.user", Kept, ""},
	} {
		s := got[e.path(tc.file)]
		if s.State != tc.want || !strings.Contains(s.Detail, tc.detail) {
			t.Errorf("%s: %v (%q), want %v (%q)", tc.file, s.State, s.Detail, tc.want, tc.detail)
		}
	}
}

func TestStatusContents(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	writeFiles(t, e.home, map[string]string{".copied.conf": "mine\n"})
	os.Remove(e.path(".config/demo/tree/a.conf"))
	e.vars = map[string]any{"editor": "vim"}
	dropped := strings.Replace(demoModule, "  - src: plain.conf\n    dest: ~/.config/demo/plain.conf\n", "", 1)
	writeFiles(t, e.reg, map[string]string{"demo/module.yaml": dropped})

	got := e.status("demo")
	for _, tc := range []struct {
		file            string
		installed, want string // "<nil>" for a side that doesn't exist
	}{
		{".copied.conf", "mine\n", "copied\n"},
		{".config/demo/tree/a.conf", "<nil>", "a\n"},
		{".demorc", "EDITOR=nvim on linux\n", "EDITOR=vim on linux\n"},
		{".config/demo/plain.conf", "plain\n", "<nil>"},
		{".demo.user", "# yours\n", "# yours\n"},
		{".config/demo/tree/sub/b", "b for flam\n", "b for flam\n"},
	} {
		s, ok := got[e.path(tc.file)]
		if !ok {
			t.Errorf("%s not reported", tc.file)
			continue
		}
		installed, want, err := s.Contents()
		if err != nil {
			t.Errorf("%s: %v", tc.file, err)
			continue
		}
		show := func(b []byte) string {
			if b == nil {
				return "<nil>"
			}
			return string(b)
		}
		if show(installed) != tc.installed || show(want) != tc.want {
			t.Errorf("%s: contents %q -> %q, want %q -> %q", tc.file, show(installed), show(want), tc.installed, tc.want)
		}
	}
}
