// Package watch reports changes to the files of a folder tree, for
// `flamconf watch`.
//
// It uses fsnotify, which watches folders with inotify on Linux, kqueue on
// macOS and ReadDirectoryChangesW on Windows. None of them watches a whole
// tree on every OS, so Run watches each folder, and starts watching the
// folders created while it runs.
package watch

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// DefaultDebounce is how long Run waits after a change for more changes,
// when Options.Debounce is zero.
const DefaultDebounce = 300 * time.Millisecond

// Options control Run.
type Options struct {
	// Debounce is how long to wait after a change before reporting it, so
	// that a burst of changes (an editor saving, a git checkout) is
	// reported once. Each new change restarts the wait.
	Debounce time.Duration
	// Ready, if set, is called once every folder is watched.
	Ready func()
	// Changed is called with the files and folders that changed since the
	// last call, sorted. It runs on Run's goroutine: changes that happen
	// meanwhile are reported in the next call.
	Changed func(paths []string)
	// Error, if set, is called with errors that don't stop watching, such
	// as a folder that can't be watched or a full event queue.
	Error func(error)
}

// Run watches the trees under roots until ctx is done, calling opts.Changed
// with what changed in any of them. Folders named .git are left out: their changes are
// git's bookkeeping, and the files they check out show up where they land.
// Only changes of content, names and existence are reported, not of
// permissions or times alone.
func Run(ctx context.Context, roots []string, opts Options) error {
	if opts.Debounce <= 0 {
		opts.Debounce = DefaultDebounce
	}
	report := func(err error) {
		if opts.Error != nil && err != nil {
			opts.Error(err)
		}
	}

	// A buffer lets events wait while Changed runs, instead of holding up
	// the OS's queue of them.
	w, err := fsnotify.NewBufferedWatcher(1024)
	if err != nil {
		return err
	}
	defer w.Close()

	if len(roots) == 0 {
		return errors.New("no folder to watch")
	}
	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return errors.New(root + " is not a folder")
		}
		if err := addTree(w, root, nil); err != nil {
			return err
		}
	}
	if opts.Ready != nil {
		opts.Ready()
	}

	// New folders are watched from goroutines of their own: on Windows,
	// Add waits for fsnotify's event goroutine, which may itself be waiting
	// for this loop to take an event, so calling Add here can deadlock.
	type added struct {
		files map[string]bool
		err   error
	}
	addedc := make(chan added)
	stopped := make(chan struct{})
	defer close(stopped)
	watchNew := func(dir string) {
		go func() {
			files := map[string]bool{}
			err := addTree(w, dir, files)
			select {
			case addedc <- added{files, err}:
			case <-stopped:
			}
		}()
	}

	pending := map[string]bool{}
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			report(err)
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			if ignored(roots, ev.Name) || ev.Op == fsnotify.Chmod {
				continue
			}
			pending[ev.Name] = true
			if ev.Has(fsnotify.Create) {
				// A new folder, or one moved in: watch it, and count the
				// files already in it, which may have been written before
				// its watch started.
				if fi, err := os.Stat(ev.Name); err == nil && fi.IsDir() {
					watchNew(ev.Name)
				}
			}
			timer.Reset(opts.Debounce)
		case a := <-addedc:
			report(a.err)
			for f := range a.files {
				if !ignored(roots, f) {
					pending[f] = true
				}
			}
			if len(a.files) > 0 {
				timer.Reset(opts.Debounce)
			}
		case <-timer.C:
			if len(pending) == 0 {
				continue
			}
			paths := make([]string, 0, len(pending))
			for p := range pending {
				paths = append(paths, p)
			}
			sort.Strings(paths)
			pending = map[string]bool{}
			if opts.Changed != nil {
				opts.Changed(paths)
			}
		}
	}
}

// addTree watches dir and every folder under it, except .git folders. When
// found is not nil, the files under dir are added to it.
func addTree(w *fsnotify.Watcher, dir string, found map[string]bool) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path != dir && errors.Is(err, fs.ErrNotExist) {
				return nil // removed while walking
			}
			return err
		}
		if !d.IsDir() {
			if found != nil {
				found[path] = true
			}
			return nil
		}
		if d.Name() == ".git" {
			return filepath.SkipDir
		}
		return w.Add(path)
	})
}

// ignored reports whether path is inside a .git folder under one of roots.
func ignored(roots []string, path string) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
			if part == ".git" {
				return true
			}
		}
	}
	return false
}
