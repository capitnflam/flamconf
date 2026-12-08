package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
	"github.com/capitnflam/flamconf/internal/watch"
)

func newWatchCmd(opts *rootOptions) *cobra.Command {
	var debounce time.Duration
	cmd := &cobra.Command{
		Use:   "watch",
		Short: "Keep installed modules up to date while you edit the registry",
		Long: `Watch the registry, and every layer stacked on it, for changes and install
the modules on this machine again each time a file in one of them changes:
templates are rendered again and copies updated, so they follow your edits as
linked files already do. It runs until you stop it with Ctrl+C.

It starts by bringing the installed modules up to date, then waits for
changes. Changes that come close together, as when an editor saves or git
checks out a branch, are handled once, after a short quiet time (--debounce).

Watching never overwrites a file changed in place since flamconf installed
it (an edited copy, a link replaced by a plain file or pointing elsewhere),
nor one flamconf did not create. It leaves such a file alone, says so once,
and keeps the others up to date: ` + "`flamconf diff`" + ` shows the differences, and
` + "`flamconf save`" + ` or ` + "`flamconf install --backup`" + ` settles them. It never asks
for anything: a module's new variable without a default stops that round
until ` + "`flamconf install`" + ` asks it.`,
		Example: `  flamconf watch
  flamconf watch --debounce 1s`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWatch(cmd, opts, debounce)
		},
	}
	cmd.Flags().DurationVar(&debounce, "debounce", watch.DefaultDebounce, "wait this long after a change for more changes before installing")
	return cmd
}

func runWatch(cmd *cobra.Command, opts *rootOptions, debounce time.Duration) error {
	if debounce <= 0 {
		return errors.New("--debounce must be more than 0")
	}
	roots, err := opts.registryRoots()
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if errors.Is(err, config.ErrNotInitialized) {
		cfg = &config.Config{} // --registry on a machine without init
	} else if err != nil {
		return err
	}
	if len(cfg.Modules) == 0 {
		return errors.New("nothing installed yet, so there is nothing to keep up to date; install modules first (see `flamconf list`)")
	}

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
	defer stop()
	w := &watcher{
		roots:  roots,
		in:     cmd.InOrStdin(),
		out:    cmd.OutOrStdout(),
		errOut: cmd.ErrOrStderr(),
		left:   map[string]string{},
		gone:   map[string]bool{},
	}
	return watch.Run(ctx, roots, watch.Options{
		Debounce: debounce,
		Ready: func() {
			w.sync()
			fmt.Fprintf(w.out, "Watching %s for changes (Ctrl+C to stop).\n", strings.Join(roots, ", "))
		},
		Changed: func(paths []string) {
			fmt.Fprintf(w.out, "\n[%s] %s in the registry\n", time.Now().Format("15:04:05"),
				count(len(paths), "change", "changes"))
			w.sync()
		},
		Error: func(err error) {
			fmt.Fprintf(w.errOut, "warning: %v\n", err)
		},
	})
}

// watcher installs the modules on this machine again each time the
// registry changes.
type watcher struct {
	roots       []string // the registry's layers, bottom first
	in          io.Reader
	out, errOut io.Writer
	// left holds the files left alone so far, with why, so each is
	// reported once rather than on every change.
	left map[string]string
	// gone holds the installed modules the registry no longer has that
	// were reported, so each is reported once.
	gone map[string]bool
}

// sync installs the installed modules again, leaving alone the files a
// plain install would refuse to touch, and reports what it did. A problem
// is reported, and watching goes on.
func (w *watcher) sync() {
	if err := w.install(); err != nil {
		fmt.Fprintf(w.errOut, "error: %v\n", err)
		fmt.Fprintln(w.errOut, "Nothing more was installed this time; flamconf keeps watching.")
	}
}

func (w *watcher) install() error {
	// Read everything again each time: the registry is what changed, and
	// another flamconf command may have changed the config or state. Hold
	// the lock for the round only, so other commands can run in between.
	unlock, err := config.Lock(func() {
		fmt.Fprintln(w.errOut, "Waiting for another flamconf command to finish...")
	})
	if err != nil {
		return err
	}
	defer unlock()
	reg, err := registry.LoadLayers(w.roots)
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if errors.Is(err, config.ErrNotInitialized) {
		cfg = &config.Config{}
	} else if err != nil {
		return err
	}
	names := make([]string, 0, len(cfg.Modules))
	for n := range cfg.Modules {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) == 0 {
		fmt.Fprintln(w.out, "No modules are installed any more, so there is nothing to keep up to date.")
		return nil
	}
	names, gone := splitGone(reg, names)
	var fresh []string
	for _, n := range gone {
		if !w.gone[n] {
			w.gone[n] = true
			fresh = append(fresh, n)
		}
	}
	warnGone(w.errOut, fresh)
	if len(names) == 0 {
		return nil
	}
	mods, err := reg.InstallOrder(names)
	if err != nil {
		return err
	}

	goos := runtime.GOOS
	facts, err := render.MachineFacts(goos, runtime.GOARCH)
	if err != nil {
		return err
	}
	lookup := secretLookup(cfg, w.in, w.errOut)
	var inputs []install.Module
	newCfg := map[string]config.ModuleConfig{}
	shared := &install.Shared{Facts: facts, Saved: cfg.Vars}
	for _, m := range mods {
		vars, err := install.ResolveVars(m, facts, cfg.Modules[m.Name].Vars, nil, nil, nil)
		if err != nil {
			return fmt.Errorf("%w to `flamconf install`", err)
		}
		used, err := shared.For(m)
		if err != nil {
			return fmt.Errorf("%w to `flamconf install`", err)
		}
		newCfg[m.Name] = config.ModuleConfig{Vars: vars}
		inputs = append(inputs, install.Module{
			Module: m,
			Data:   render.Data{Facts: facts, Module: m.Name, Vars: install.WithShared(vars, used), Secrets: lookup},
		})
	}

	renderedDir, err := config.RenderedDir()
	if err != nil {
		return err
	}
	st, err := config.LoadState()
	if err != nil {
		return err
	}
	iopts := install.Options{GOOS: goos, GOARCH: runtime.GOARCH, RenderedDir: renderedDir}
	linkErr := setLinkFallback(&iopts)
	plan, err := install.Build(inputs, st, iopts)
	if err != nil {
		return err
	}

	applyErr := install.ApplyAround(plan, st, iopts)
	if err := config.SaveState(st); err != nil && applyErr == nil {
		applyErr = err
	}
	if applyErr != nil {
		return applyErr
	}
	if cfg.Modules == nil {
		cfg.Modules = map[string]config.ModuleConfig{}
	}
	for n, mc := range newCfg {
		cfg.Modules[n] = mc
	}
	for n, v := range shared.Resolved {
		if cfg.Vars == nil {
			cfg.Vars = map[string]any{}
		}
		cfg.Vars[n] = v
	}
	if err := config.Save(cfg); err != nil {
		return err
	}

	changed := &install.Plan{}
	for _, a := range plan.Actions {
		if a.Kind != install.Unchanged && a.Kind != install.Skip {
			changed.Actions = append(changed.Actions, a)
		}
	}
	printPlan(w.out, changed, facts.Home, true)
	warnFallback(w.errOut, changed, linkErr, true)
	newlyLeft := w.noteLeftAlone(plan.Conflicts)
	if len(newlyLeft) > 0 {
		fmt.Fprintln(w.out, "Left alone (`flamconf diff` shows how each differs from the registry):")
		for _, c := range newlyLeft {
			fmt.Fprintf(w.out, "  %s: %s\n", tilde(c.Dest, facts.Home), c.Reason)
		}
	}
	if len(changed.Actions) == 0 && len(newlyLeft) == 0 {
		fmt.Fprintln(w.out, "Installed files are up to date.")
	}
	return nil
}

// noteLeftAlone records the files left alone this time and returns those
// not reported before (or reported for another reason). A file no longer
// left alone is forgotten, so it is reported again if it comes back.
func (w *watcher) noteLeftAlone(conflicts []install.Conflict) []install.Conflict {
	now := map[string]string{}
	var fresh []install.Conflict
	for _, c := range conflicts {
		now[c.Dest] = c.Reason
		if w.left[c.Dest] != c.Reason {
			fresh = append(fresh, c)
		}
	}
	w.left = now
	return fresh
}
