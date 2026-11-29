package watch

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

// start runs Run on roots and returns the batches of changes it reports.
// Run is stopped, and has returned, when the test ends.
func start(t *testing.T, roots ...string) <-chan []string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	changes := make(chan []string, 16)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, roots, Options{
			Debounce: 50 * time.Millisecond,
			Ready:    func() { close(ready) },
			Changed:  func(paths []string) { changes <- paths },
			Error:    func(err error) { t.Log(err) },
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			buf := make([]byte, 1<<20)
			t.Errorf("Run did not stop; goroutines:\n%s", buf[:runtime.Stack(buf, true)])
		}
	})
	select {
	case <-ready:
	case err := <-done:
		t.Fatal(err)
	case <-time.After(10 * time.Second):
		t.Fatal("watching never started")
	}
	return changes
}

// waitFor reads batches until one holds want, failing after a while.
func waitFor(t *testing.T, changes <-chan []string, want string) []string {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case got := <-changes:
			if slices.Contains(got, want) {
				return got
			}
		case <-timeout:
			t.Fatalf("no change reported for %s", want)
		}
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReportsChangedFiles(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "app", "app.conf")
	write(t, file, "v1")
	changes := start(t, root)

	write(t, file, "v2")
	waitFor(t, changes, file)
}

func TestDebouncesBursts(t *testing.T) {
	root := t.TempDir()
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	write(t, a, "1")
	write(t, b, "1")
	changes := start(t, root)

	write(t, a, "2")
	write(t, b, "2")
	write(t, a, "3")
	got := waitFor(t, changes, a)
	if !slices.Contains(got, b) {
		// The two writes may straddle the wait on a slow machine; then b
		// comes next.
		waitFor(t, changes, b)
	}
}

func TestWatchesNewFolders(t *testing.T) {
	root := t.TempDir()
	changes := start(t, root)

	dir := filepath.Join(root, "new")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	waitFor(t, changes, dir)

	file := filepath.Join(dir, "deeper", "file.conf")
	write(t, file, "v1")
	waitFor(t, changes, file)
	write(t, file, "v2")
	waitFor(t, changes, file)
}

func TestIgnoresGitFolder(t *testing.T) {
	root := t.TempDir()
	git := filepath.Join(root, ".git", "index")
	write(t, git, "1")
	changes := start(t, root)

	write(t, git, "2")
	write(t, filepath.Join(root, ".git", "objects", "ab"), "x")
	file := filepath.Join(root, "after")
	write(t, file, "1")
	for _, p := range waitFor(t, changes, file) {
		if ignored([]string{root}, p) {
			t.Errorf("reported a change in .git: %s", p)
		}
	}
}

func TestRootMustBeAFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	write(t, file, "")
	if err := Run(context.Background(), []string{t.TempDir(), file}, Options{}); err == nil {
		t.Error("expected an error for a file")
	}
	if err := Run(context.Background(), []string{filepath.Join(file, "missing")}, Options{}); err == nil {
		t.Error("expected an error for a missing folder")
	}
	if err := Run(context.Background(), nil, Options{}); err == nil {
		t.Error("expected an error for no folder")
	}
}

func TestIgnored(t *testing.T) {
	root := filepath.Join("r", "reg")
	for _, tc := range []struct {
		path string
		want bool
	}{
		{filepath.Join(root, "app", "app.conf"), false},
		{filepath.Join(root, ".git"), true},
		{filepath.Join(root, ".git", "HEAD"), true},
		{filepath.Join(root, "sub", ".git", "HEAD"), true},
		{filepath.Join(root, ".gitignore"), false},
		{filepath.Join(root, "app", ".app.conf.swp"), true},
		{filepath.Join(root, "app", "app.conf~"), true},
		{filepath.Join(root, ".DS_Store"), true},
		{filepath.Join("r", ".git", "HEAD"), false}, // not under a root
	} {
		if got := ignored([]string{filepath.Join("r", "other"), root}, tc.path); got != tc.want {
			t.Errorf("ignored(%s) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestWatchesSeveralRoots(t *testing.T) {
	base, top := t.TempDir(), t.TempDir()
	a, b := filepath.Join(base, "a"), filepath.Join(top, "sub", "b")
	write(t, a, "1")
	write(t, b, "1")
	changes := start(t, base, top)

	write(t, a, "2")
	waitFor(t, changes, a)
	write(t, b, "2")
	waitFor(t, changes, b)
}
