package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncBuffer is a bytes.Buffer safe to read while a command writes to it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// startWatch runs `flamconf watch` with args until the test ends, and
// returns its output once it is watching.
func startWatch(t *testing.T, args ...string) *syncBuffer {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	out := &syncBuffer{}
	cmd := NewRootCmd("test")
	cmd.SetIn(strings.NewReader(""))
	cmd.SetOut(out)
	cmd.SetErr(out)
	cmd.SetArgs(append(args, "watch", "--debounce", "50ms"))
	done := make(chan error, 1)
	go func() { done <- cmd.ExecuteContext(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("watch: %v\n%s", err, out)
			}
		case <-time.After(15 * time.Second):
			buf := make([]byte, 1<<20)
			t.Errorf("watch did not stop; output:\n%s\ngoroutines:\n%s", out, buf[:runtime.Stack(buf, true)])
		}
	})
	eventually(t, func() bool { return strings.Contains(out.String(), "Watching ") }, "watch to start", out)
	return out
}

// eventually waits for cond, failing after a while.
func eventually(t *testing.T, cond func() bool, what string, out *syncBuffer) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; output:\n%s", what, out)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func fileHolds(path, want string) func() bool {
	return func() bool {
		b, err := os.ReadFile(path)
		return err == nil && string(b) == want
	}
}

func TestWatch(t *testing.T) {
	home := isolateHome(t)
	reg := t.TempDir()
	writeFiles(t, reg, map[string]string{
		"registry.yaml": "name: w\n",
		"app/module.yaml": `name: app
variables:
  color: {prompt: Color, default: blue}
files:
  - src: app.conf.tmpl
    dest: ~/.app.conf
  - src: copied.conf
    dest: ~/.copied.conf
    install: copy
  - src: edited.conf
    dest: ~/.edited.conf
    install: copy
`,
		"app/app.conf.tmpl": "color = {{ .Vars.color }} v1\n",
		"app/copied.conf":   "copied v1\n",
		"app/edited.conf":   "edited v1\n",
	})
	if out, err := run(t, "--registry", reg, "install", "app"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// Changed before watching starts: the first round catches up.
	writeFiles(t, reg, map[string]string{"app/copied.conf": "copied v2\n"})

	out := startWatch(t, "--registry", reg)
	appConf, copied, edited := filepath.Join(home, ".app.conf"), filepath.Join(home, ".copied.conf"), filepath.Join(home, ".edited.conf")
	if !fileHolds(copied, "copied v2\n")() {
		t.Errorf("the first round did not update the copy:\n%s", out)
	}

	// The template changes: its rendered copy, which the link points to,
	// follows.
	writeFiles(t, reg, map[string]string{"app/app.conf.tmpl": "color = {{ .Vars.color }} v2\n"})
	eventually(t, fileHolds(appConf, "color = blue v2\n"), "the template to render again", out)
	if fi, err := os.Lstat(appConf); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("%s should still be a link: %v", appConf, err)
	}

	// The user edits an installed copy; then both its registry file and
	// another one change. The edited copy is left alone, the other updated.
	writeFiles(t, home, map[string]string{".edited.conf": "mine\n"})
	writeFiles(t, reg, map[string]string{"app/edited.conf": "edited v2\n", "app/copied.conf": "copied v3\n"})
	eventually(t, fileHolds(copied, "copied v3\n"), "the copy to update", out)
	eventually(t, func() bool { return strings.Contains(out.String(), "Left alone") }, "the edited copy to be reported", out)
	if !fileHolds(edited, "mine\n")() {
		t.Errorf("the edited copy was overwritten")
	}

	// Another change reports the edited copy no more, and a broken
	// registry is reported without stopping the watch.
	writeFiles(t, reg, map[string]string{"app/module.yaml": "name: [broken\n"})
	eventually(t, func() bool { return strings.Contains(out.String(), "flamconf keeps watching") }, "the error", out)
	writeFiles(t, reg, map[string]string{"app/module.yaml": `name: app
variables:
  color: {prompt: Color, default: blue}
files:
  - src: app.conf.tmpl
    dest: ~/.app.conf
  - src: copied.conf
    dest: ~/.copied.conf
    install: copy
  - src: edited.conf
    dest: ~/.edited.conf
    install: copy
`, "app/copied.conf": "copied v4\n"})
	eventually(t, fileHolds(copied, "copied v4\n"), "the copy to update after the fix", out)
	if n := strings.Count(out.String(), "Left alone"); n != 1 {
		t.Errorf("reported the edited copy %d times, want once:\n%s", n, out)
	}
	if !fileHolds(edited, "mine\n")() {
		t.Errorf("the edited copy was overwritten")
	}
}

func TestWatchErrors(t *testing.T) {
	isolate(t)
	if _, err := run(t, "--registry", exampleRegistry, "watch"); err == nil || !strings.Contains(err.Error(), "nothing installed") {
		t.Errorf("with nothing installed: err = %v", err)
	}
	if _, err := run(t, "--registry", exampleRegistry, "watch", "--debounce", "0s"); err == nil {
		t.Error("expected an error for --debounce 0s")
	}
}

func TestWatchLayers(t *testing.T) {
	home := isolateHome(t)
	team, personal := t.TempDir(), t.TempDir()
	writeFiles(t, team, map[string]string{
		"registry.yaml":    "name: team\n",
		"base/module.yaml": "name: base\nfiles: [{src: base.conf, dest: ~/.base.conf, install: copy}]\n",
		"base/base.conf":   "base v1\n",
	})
	writeFiles(t, personal, map[string]string{
		"registry.yaml":       "name: personal\n",
		"mine/module.yaml":    "name: mine\nrequires: [base]\nfiles: [{src: mine.conf.tmpl, dest: ~/.mine.conf, install: copy}]\n",
		"mine/mine.conf.tmpl": "mine v1 on {{ .OS }}\n",
	})
	layers := []string{"--registry", team, "--registry", personal}
	if out, err := run(t, append(layers, "install", "mine")...); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out := startWatch(t, layers...)
	if !strings.Contains(out.String(), team) || !strings.Contains(out.String(), personal) {
		t.Errorf("should say it watches both layers:\n%s", out)
	}
	// A change in the bottom layer, then in the top one.
	writeFiles(t, team, map[string]string{"base/base.conf": "base v2\n"})
	eventually(t, fileHolds(filepath.Join(home, ".base.conf"), "base v2\n"), "the bottom layer's copy to update", out)
	writeFiles(t, personal, map[string]string{"mine/mine.conf.tmpl": "mine v2\n"})
	eventually(t, fileHolds(filepath.Join(home, ".mine.conf"), "mine v2\n"), "the top layer's template to render again", out)
}
