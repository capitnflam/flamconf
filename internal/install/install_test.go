package install

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/backup"
	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

// env is a registry, a home folder and a rendered folder, all temporary.
type env struct {
	t        *testing.T
	reg      string
	home     string
	rendered string
	st       *config.State
	vars     map[string]any
	backup   bool
	backups  string
	goarch   string
}

const demoModule = `name: demo
variables:
  editor: {prompt: Editor, default: nvim}
files:
  - src: rc.tmpl
    dest: ~/.demorc
  - src: plain.conf
    dest: ~/.config/demo/plain.conf
  - src: tree/
    dest: ~/.config/demo/tree
  - src: copied.conf
    dest: ~/.copied.conf
    install: copy
  - src: user.conf
    dest: ~/.demo.user
    mode: once
`

func newEnv(t *testing.T, module string) *env {
	t.Helper()
	requireSymlinks(t)
	e := &env{
		t:        t,
		reg:      t.TempDir(),
		home:     t.TempDir(),
		rendered: filepath.Join(t.TempDir(), "rendered"),
		backups:  filepath.Join(t.TempDir(), "backups"),
		st:       &config.State{Modules: map[string][]config.InstalledFile{}},
		vars:     map[string]any{"editor": "nvim"},
		goarch:   "amd64",
	}
	writeFiles(t, e.reg, map[string]string{
		"registry.yaml":        "name: r\n",
		"demo/module.yaml":     module,
		"demo/rc.tmpl":         "EDITOR={{ .Vars.editor }} on {{ .OS }}\n",
		"demo/plain.conf":      "plain\n",
		"demo/tree/a.conf":     "a\n",
		"demo/tree/sub/b.tmpl": "b for {{ .User }}\n",
		"demo/copied.conf":     "copied\n",
		"demo/user.conf":       "# yours\n",
		"other/module.yaml":    "name: other\nfiles: [{src: x, dest: ~/.demorc}]\n",
		"other/x":              "x\n",
		"winonly/module.yaml":  "name: winonly\nplatforms: [windows]\nfiles: [{src: x, dest: ~/x}]\n",
		"winonly/x":            "x\n",
	})
	return e
}

func requireSymlinks(t *testing.T) {
	t.Helper()
	if err := CheckSymlinks(t.TempDir(), runtime.GOOS); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func (e *env) opts() Options {
	return Options{GOOS: "linux", GOARCH: e.goarch, RenderedDir: e.rendered, Backup: e.backup, BackupsDir: e.backups}
}

func (e *env) modules(names ...string) []Module {
	e.t.Helper()
	reg, err := registry.Load(e.reg)
	if err != nil {
		e.t.Fatal(err)
	}
	var mods []Module
	for _, n := range names {
		m, err := reg.Module(n)
		if err != nil {
			e.t.Fatal(err)
		}
		mods = append(mods, Module{Module: m, Data: render.Data{
			Facts:  render.Facts{OS: "linux", User: "flam", Home: e.home},
			Module: n,
			Vars:   e.vars,
		}})
	}
	return mods
}

func (e *env) plan(names ...string) *Plan {
	e.t.Helper()
	p, err := Build(e.modules(names...), e.st, e.opts())
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *env) install(names ...string) *Plan {
	e.t.Helper()
	p := e.plan(names...)
	if err := Apply(p, e.st, e.opts()); err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *env) path(rel string) string { return filepath.Join(e.home, filepath.FromSlash(rel)) }

func kinds(p *Plan) map[string]Kind {
	m := map[string]Kind{}
	for _, a := range p.Actions {
		m[a.Dest] = a.Kind
	}
	return m
}

func TestInstallFresh(t *testing.T) {
	e := newEnv(t, demoModule)
	p := e.install("demo")
	if len(p.Conflicts) != 0 {
		t.Fatalf("conflicts: %+v", p.Conflicts)
	}
	for dest, k := range kinds(p) {
		if k != Create {
			t.Errorf("%s: kind %v, want Create", dest, k)
		}
	}

	rcRendered := filepath.Join(e.rendered, "demo", "rc")
	bRendered := filepath.Join(e.rendered, "demo", "tree", "sub", "b")
	for _, tc := range []struct {
		dest, target, content string
	}{
		{".demorc", rcRendered, "EDITOR=nvim on linux\n"},
		{".config/demo/plain.conf", filepath.Join(e.reg, "demo", "plain.conf"), "plain\n"},
		{".config/demo/tree/a.conf", filepath.Join(e.reg, "demo", "tree", "a.conf"), "a\n"},
		{".config/demo/tree/sub/b", bRendered, "b for flam\n"},
		{".copied.conf", "", "copied\n"},
		{".demo.user", "", "# yours\n"},
	} {
		dest := e.path(tc.dest)
		fi, err := os.Lstat(dest)
		if err != nil {
			t.Errorf("%s: %v", tc.dest, err)
			continue
		}
		isLink := fi.Mode()&os.ModeSymlink != 0
		if tc.target != "" {
			got, _ := os.Readlink(dest)
			if !isLink || !samePath(got, tc.target) {
				t.Errorf("%s: link to %q, want %q", tc.dest, got, tc.target)
			}
		} else if isLink {
			t.Errorf("%s: is a link, want a copy", tc.dest)
		}
		if got, _ := os.ReadFile(dest); string(got) != tc.content {
			t.Errorf("%s: content %q, want %q", tc.dest, got, tc.content)
		}
	}
	if fi, err := os.Lstat(e.path(".config/demo/tree")); err != nil || !fi.IsDir() {
		t.Errorf("tree root should be a real folder: %v", err)
	}

	if _, rec, ok := e.st.Owner(e.path(".copied.conf")); !ok || rec.Install != "copy" || rec.SHA256 == "" {
		t.Errorf("copy record = %+v, %v", rec, ok)
	}
	if _, _, ok := e.st.Owner(e.path(".demo.user")); ok {
		t.Error("once file should not be tracked")
	}
	if got := len(e.st.Modules["demo"]); got != 5 {
		t.Errorf("tracked %d files, want 5", got)
	}

	again := e.plan("demo")
	for dest, k := range kinds(again) {
		want := Unchanged
		if dest == e.path(".demo.user") {
			want = Skip
		}
		if k != want {
			t.Errorf("second run %s: kind %v, want %v", dest, k, want)
		}
	}
}

func TestTemplateChangeUpdatesRenderedCopy(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	e.vars = map[string]any{"editor": "vim"}
	p := e.install("demo")
	if k := kinds(p)[e.path(".demorc")]; k != Update {
		t.Errorf("kind = %v, want Update", k)
	}
	if got, _ := os.ReadFile(e.path(".demorc")); string(got) != "EDITOR=vim on linux\n" {
		t.Errorf("content = %q", got)
	}
}

func TestConflictAndBackup(t *testing.T) {
	e := newEnv(t, demoModule)
	writeFiles(t, e.home, map[string]string{".demorc": "mine\n"})
	p := e.plan("demo")
	if len(p.Conflicts) != 1 || p.Conflicts[0].Dest != e.path(".demorc") ||
		!strings.Contains(p.Conflicts[0].Reason, "did not create") {
		t.Fatalf("conflicts = %+v", p.Conflicts)
	}
	if err := Apply(p, e.st, e.opts()); err == nil {
		t.Fatal("a plan with conflicts must not apply")
	}
	if _, err := os.Lstat(e.path(".copied.conf")); err == nil {
		t.Error("nothing should be installed when there are conflicts")
	}

	e.backup = true
	p = e.install("demo")
	if k := kinds(p)[e.path(".demorc")]; k != Replace {
		t.Errorf("kind = %v, want Replace", k)
	}
	first := checkBackup(t, e, p, ".demorc", "mine\n")

	// Backing up the same path again keeps both.
	os.Remove(e.path(".demorc"))
	writeFiles(t, e.home, map[string]string{".demorc": "mine again\n"})
	p = e.install("demo")
	if p.BackupID == first {
		t.Errorf("second backup reused %s", first)
	}
	checkBackup(t, e, p, ".demorc", "mine again\n")
	if all, _ := backup.List(e.backups); len(all) != 2 {
		t.Errorf("backups = %d, want 2", len(all))
	}
}

// checkBackup makes sure the plan backed up home's rel, holding want, and
// returns the backup's ID.
func checkBackup(t *testing.T, e *env, p *Plan, rel, want string) string {
	t.Helper()
	b, err := backup.Open(e.backups, p.BackupID)
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := b.Find(e.path(rel))
	if !ok || entry.Module != "demo" {
		t.Fatalf("backup %s entries = %+v", b.ID, b.Entries)
	}
	if got, _ := os.ReadFile(b.Path(entry)); string(got) != want {
		t.Errorf("backup holds %q, want %q", got, want)
	}
	for _, a := range p.Actions {
		if a.Dest == e.path(rel) && a.Backup != b.Path(entry) {
			t.Errorf("action Backup = %q, want %q", a.Backup, b.Path(entry))
		}
	}
	return b.ID
}

func TestAdoptIdenticalFile(t *testing.T) {
	e := newEnv(t, demoModule)
	writeFiles(t, e.home, map[string]string{
		".config/demo/plain.conf": "plain\n",
		".copied.conf":            "copied\n",
	})
	p := e.install("demo")
	k := kinds(p)
	if k[e.path(".config/demo/plain.conf")] != Adopt || k[e.path(".copied.conf")] != Unchanged {
		t.Errorf("kinds = %v", k)
	}
	if fi, _ := os.Lstat(e.path(".config/demo/plain.conf")); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("adopted file should now be a link")
	}
	if _, _, ok := e.st.Owner(e.path(".copied.conf")); !ok {
		t.Error("identical copy should be tracked")
	}
}

func TestCopies(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	dest := e.path(".copied.conf")

	// The registry changes: the copy is updated in place, also while another
	// program has it open (which, on Windows, stops it being removed).
	before, err := os.Stat(dest)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	writeFiles(t, e.reg, map[string]string{"demo/copied.conf": "copied v2\n"})
	if k := kinds(e.install("demo"))[dest]; k != Update {
		t.Errorf("kind = %v, want Update", k)
	}
	if got, _ := os.ReadFile(dest); string(got) != "copied v2\n" {
		t.Errorf("content = %q", got)
	}
	if after, err := os.Stat(dest); err != nil || !os.SameFile(before, after) {
		t.Errorf("the copy should be written in place: %v", err)
	}
	reader.Close()

	// The user edits the copy: flamconf won't overwrite it.
	writeFiles(t, e.home, map[string]string{".copied.conf": "edited\n"})
	writeFiles(t, e.reg, map[string]string{"demo/copied.conf": "copied v3\n"})
	p := e.plan("demo")
	if len(p.Conflicts) != 1 || !strings.Contains(p.Conflicts[0].Reason, "edited since") {
		t.Errorf("conflicts = %+v", p.Conflicts)
	}
}

func TestSwitchInstallMethod(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	dest := e.path(".config/demo/plain.conf")

	toCopy := strings.Replace(demoModule, "dest: ~/.config/demo/plain.conf\n", "dest: ~/.config/demo/plain.conf\n    install: copy\n", 1)
	writeFiles(t, e.reg, map[string]string{"demo/module.yaml": toCopy})
	if k := kinds(e.install("demo"))[dest]; k != Update {
		t.Errorf("link to copy: kind = %v, want Update", k)
	}
	if fi, _ := os.Lstat(dest); fi.Mode()&os.ModeSymlink != 0 {
		t.Error("should now be a copy")
	}
	if got, err := os.ReadFile(filepath.Join(e.reg, "demo", "plain.conf")); err != nil || string(got) != "plain\n" {
		t.Errorf("the registry file should be untouched: %q, %v", got, err)
	}

	writeFiles(t, e.reg, map[string]string{"demo/module.yaml": demoModule})
	if k := kinds(e.install("demo"))[dest]; k != Update {
		t.Errorf("copy to link: kind = %v, want Update", k)
	}
	if fi, _ := os.Lstat(dest); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("should now be a link")
	}
}

func TestDroppedFiles(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")
	// Drop the plain file and the copy from the module.
	dropped := strings.Replace(demoModule, "  - src: plain.conf\n    dest: ~/.config/demo/plain.conf\n", "", 1)
	dropped = strings.Replace(dropped, "  - src: copied.conf\n    dest: ~/.copied.conf\n    install: copy\n", "", 1)
	writeFiles(t, e.reg, map[string]string{"demo/module.yaml": dropped})
	// The copy was edited, so it is left in place.
	writeFiles(t, e.home, map[string]string{".copied.conf": "edited\n"})

	p := e.install("demo")
	k := kinds(p)
	if k[e.path(".config/demo/plain.conf")] != Remove || k[e.path(".copied.conf")] != Untrack {
		t.Errorf("kinds = %v", k)
	}
	if _, err := os.Lstat(e.path(".config/demo/plain.conf")); err == nil {
		t.Error("dropped link should be removed")
	}
	if got, _ := os.ReadFile(e.path(".copied.conf")); string(got) != "edited\n" {
		t.Errorf("edited copy should stay, got %q", got)
	}
	for _, f := range []string{".config/demo/plain.conf", ".copied.conf"} {
		if _, _, ok := e.st.Owner(e.path(f)); ok {
			t.Errorf("%s should no longer be tracked", f)
		}
	}
}

func TestWhenPicksFilesForTheMachine(t *testing.T) {
	e := newEnv(t, `name: demo
files:
  - src: plain.conf
    dest: ~/.conf
    when: {arch: amd64}
  - src: copied.conf
    dest: ~/.conf
    when: {arch: [arm64]}
  - src: user.conf
    dest: ~/.mac
    when: {os: darwin}
`)
	e.install("demo")
	if got, _ := os.ReadFile(e.path(".conf")); string(got) != "plain\n" {
		t.Errorf("on amd64, .conf = %q, want the amd64 file", got)
	}
	if _, err := os.Lstat(e.path(".mac")); err == nil {
		t.Error("a darwin-only file was installed on linux")
	}

	// The same machine moved to arm64: the link is replaced by the arm64 file.
	e.goarch = "arm64"
	e.install("demo")
	if got, _ := os.ReadFile(e.path(".conf")); string(got) != "copied\n" {
		t.Errorf("on arm64, .conf = %q, want the arm64 file", got)
	}
	if target, err := os.Readlink(e.path(".conf")); err != nil || !strings.HasSuffix(target, "copied.conf") {
		t.Errorf("link target = %q, %v", target, err)
	}

	// No entry matches riscv64, so the tracked file is removed.
	e.goarch = "riscv64"
	p := e.install("demo")
	if k := kinds(p); k[e.path(".conf")] != Remove {
		t.Errorf("kinds = %v", k)
	}
	if _, err := os.Lstat(e.path(".conf")); err == nil {
		t.Error(".conf should be removed when no entry matches")
	}
}

func TestOnceFileKept(t *testing.T) {
	e := newEnv(t, demoModule)
	writeFiles(t, e.home, map[string]string{".demo.user": "my settings\n"})
	p := e.install("demo")
	if k := kinds(p)[e.path(".demo.user")]; k != Skip {
		t.Errorf("kind = %v, want Skip", k)
	}
	if got, _ := os.ReadFile(e.path(".demo.user")); string(got) != "my settings\n" {
		t.Errorf("content = %q", got)
	}
}

func TestBuildErrors(t *testing.T) {
	e := newEnv(t, demoModule)
	for _, tc := range []struct {
		names   []string
		wantErr string
	}{
		{[]string{"demo", "other"}, "installed by both demo and other"},
		{[]string{"winonly"}, "does not support linux"},
	} {
		_, err := Build(e.modules(tc.names...), e.st, e.opts())
		if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%v: error = %v, want %q", tc.names, err, tc.wantErr)
		}
	}

	bad := newEnv(t, demoModule)
	writeFiles(t, bad.reg, map[string]string{"demo/rc.tmpl": "{{ .Vars.nope }}"})
	if _, err := Build(bad.modules("demo"), bad.st, bad.opts()); err == nil || !strings.Contains(err.Error(), "rc.tmpl") {
		t.Errorf("template error = %v, want it to name the file", err)
	}
}

// writeFiles writes slash-separated paths and contents under root.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, content := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestApplyAroundLeavesConflictsAlone(t *testing.T) {
	e := newEnv(t, demoModule)
	e.install("demo")

	// The user edits the installed copy and replaces the template's link
	// with a file of their own, then the registry changes.
	writeFiles(t, e.home, map[string]string{".copied.conf": "edited\n"})
	os.Remove(e.path(".demorc"))
	writeFiles(t, e.home, map[string]string{".demorc": "mine\n"})
	writeFiles(t, e.reg, map[string]string{
		"demo/copied.conf":     "copied v2\n",
		"demo/rc.tmpl":         "EDITOR={{ .Vars.editor }} v2\n",
		"demo/tree/sub/b.tmpl": "b v2 for {{ .User }}\n",
	})

	p := e.plan("demo")
	if len(p.Conflicts) != 2 {
		t.Fatalf("conflicts = %+v", p.Conflicts)
	}
	if err := ApplyAround(p, e.st, e.opts()); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{
		".copied.conf":            "edited\n",
		".demorc":                 "mine\n",
		".config/demo/tree/sub/b": "b v2 for flam\n",
	} {
		if got, _ := os.ReadFile(e.path(rel)); string(got) != want {
			t.Errorf("%s holds %q, want %q", rel, got, want)
		}
	}
	// The rendered copy of the template whose link was replaced is not
	// updated either: nothing installed points to it.
	if got, _ := os.ReadFile(filepath.Join(e.rendered, "demo", "rc")); string(got) != "EDITOR=nvim on linux\n" {
		t.Errorf("rendered rc = %q", got)
	}
	// The edited copy keeps its record, so it still shows as edited.
	if _, rec, ok := e.st.Owner(e.path(".copied.conf")); !ok || rec.SHA256 != digest([]byte("copied\n")) {
		t.Errorf("copy record = %+v, %v", rec, ok)
	}
}
