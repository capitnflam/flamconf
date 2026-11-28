package cli

import (
	"fmt"
	"io"

	"github.com/capitnflam/flamconf/internal/install"
)

// symlinksWork reports why symlinks can't be created in dir, or nil. Tests
// replace it to act as a machine without symlinks.
var symlinksWork = install.CheckSymlinks

// setLinkFallback makes opts install copies instead of links when symlinks
// can't be created here, and returns why, or nil when they can.
func setLinkFallback(opts *install.Options) error {
	err := symlinksWork(opts.RenderedDir, opts.GOOS)
	opts.CopyInsteadOfLinks = err != nil
	return err
}

// warnFallback says which files are copies only because symlinks can't be
// created, if any.
func warnFallback(w io.Writer, plan *install.Plan, why error, done bool) {
	n := 0
	for _, a := range plan.Actions {
		if a.Fallback && a.Kind != install.Unchanged {
			n++
		}
	}
	if n == 0 {
		return
	}
	what := count(n, "file that should be a link", "files that should be links")
	switch {
	case !done && n == 1:
		what += " would be installed as a copy"
	case !done:
		what += " would be installed as copies"
	case n == 1:
		what += " was installed as a copy"
	default:
		what += " were installed as copies"
	}
	fmt.Fprintf(w, "\nwarning: %v\n", why)
	fmt.Fprintf(w, "So %s (marked above). Edits to them don't reach the registry until you run `flamconf save`. Once symlinks work, `flamconf install` turns them back into links.\n", what)
}

// NoSymlinks makes every command act as on a machine where symlinks can't be
// created, failing with why. It is for the end-to-end tests, which run the
// flamconf binary and can't replace symlinksWork from a test.
func NoSymlinks(why error) {
	symlinksWork = func(string, string) error { return why }
}
