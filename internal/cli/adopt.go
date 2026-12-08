package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

func newAdoptCmd(opts *rootOptions) *cobra.Command {
	var (
		module string
		copied bool
		dryRun bool
	)
	cmd := &cobra.Command{
		Use:   "adopt <path>...",
		Short: "Move existing files into the registry and install them back",
		Long: `Adopt files or folders already on this machine: copy them into a module of
the registry, add them to its module.yaml, then install them back from it,
so each one becomes a link to the registry (or a tracked copy with --copy).

The module is named after the first path (~/.vimrc goes into a new module
called vimrc), or set with --module. Naming a module that exists adds the
files to it. Each file is kept in the module under its own name without
leading dots, and its destination is written for this platform only (for
example dest: {linux: ~/.vimrc}); add the others in module.yaml when the
file belongs there too.

Folders are adopted as trees, file by file. Links inside them are left where
they are. Nothing is lost: a file is only replaced once its copy is in the
registry, and if anything stops the install, the registry is put back as it
was. Files ending in .tmpl can't be adopted; rename them first.

A registry that is a git repository is not committed to: commit and push the
new files yourself.`,
		Example: `  flamconf adopt ~/.vimrc
  flamconf adopt ~/.config/nvim --module nvim
  flamconf adopt ~/.tmux.conf ~/.tmux --module tmux
  flamconf adopt ~/.config/app/settings.json --copy
  flamconf adopt ~/.vimrc --dry-run`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			unlock, lerr := lockConfig(cmd)
			if lerr != nil {
				return lerr
			}
			defer unlock()
			return runAdopt(cmd, opts, args, module, copied, dryRun)
		},
	}
	cmd.Flags().StringVarP(&module, "module", "m", "", "add the files to this module, creating it if needed (default: named after the first path)")
	cmd.Flags().BoolVar(&copied, "copy", false, "install the files back as copies instead of links (install: copy)")
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would change without changing anything")
	_ = cmd.RegisterFlagCompletionFunc("module", completeModules(opts, false))
	return cmd
}

func runAdopt(cmd *cobra.Command, opts *rootOptions, args []string, module string, copied, dryRun bool) error {
	out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
	reg, err := opts.loadRegistry()
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if errors.Is(err, config.ErrNotInitialized) {
		cfg = &config.Config{} // --registry on a machine without init
	} else if err != nil {
		return err
	}
	goos := runtime.GOOS
	facts, err := render.MachineFacts(goos, runtime.GOARCH)
	if err != nil {
		return err
	}
	st, err := config.LoadState()
	if err != nil {
		return err
	}
	cfgDir, err := config.Dir()
	if err != nil {
		return err
	}

	paths := make([]string, 0, len(args))
	for _, a := range args {
		p, err := filepath.Abs(expandHome(a, facts.Home))
		if err != nil {
			return err
		}
		if err := install.CheckAdoptable(p, st, facts.Home, append(reg.Roots(), cfgDir)...); err != nil {
			return err
		}
		paths = append(paths, p)
	}

	if module == "" {
		base := filepath.Base(paths[0])
		module = registry.SuggestModuleName(base)
		if module == "" {
			return fmt.Errorf("can't make a module name from %q; pick one with --module", base)
		}
		if _, ok := reg.Modules[module]; ok {
			return fmt.Errorf("the registry already has a module %s; pass --module %s to add to it, or --module with another name", module, module)
		}
	}
	existing, isExisting := reg.Modules[module]
	if isExisting && !existing.SupportsOS(goos) {
		return fmt.Errorf("module %s does not support %s", module, goos)
	}

	method := ""
	if copied {
		method = registry.InstallCopy
	}
	var files []registry.NewFile
	for _, p := range paths {
		dest := destFor(p, facts.Home)
		if strings.Contains(dest, "{{") {
			return fmt.Errorf("%s: a path holding {{ can't be written as a dest, which is a template", p)
		}
		files = append(files, registry.NewFile{
			From: p, Src: registry.SuggestSrc(filepath.Base(p)), Dest: dest, GOOS: goos, Install: method,
		})
	}

	// A new module goes into the top layer; files added to a module go
	// where it is, whichever layer that is.
	moduleDir, moduleRoot := filepath.Join(reg.Root, module), reg.Root
	if isExisting {
		moduleDir, moduleRoot = existing.Dir, existing.Root
	}
	if dryRun {
		fmt.Fprintln(out, "Dry run: nothing is changed.")
		what := "new module"
		if isExisting {
			what = "module"
		}
		fmt.Fprintf(out, "Would add to %s %s, in %s:\n", what, module, tilde(moduleDir, facts.Home))
		for _, f := range files {
			fmt.Fprintf(out, "  %s -> %s (dest for %s: %s)\n", tilde(f.From, facts.Home), f.Src, goos, f.Dest)
		}
		how := "a link to its copy in the registry"
		if copied {
			how = "a tracked copy"
		}
		fmt.Fprintf(out, "then replace each one with %s.\n", how)
		return nil
	}

	description := ""
	if !isExisting {
		description = "Adopted from " + files[0].Dest
	}
	added, err := reg.AddFiles(module, description, files)
	if err != nil {
		return err
	}
	ap, err := planAdopt(cmd, opts, module, cfg, st, facts, goos)
	if err != nil {
		return undoAdopt(added, err)
	}
	plan := ap.plan
	if len(plan.Conflicts) > 0 {
		fmt.Fprintln(errOut, "These files of the module are in the way, so nothing was adopted:")
		for _, c := range plan.Conflicts {
			fmt.Fprintf(errOut, "  %s: %s\n", tilde(c.Dest, facts.Home), c.Reason)
		}
		fmt.Fprintf(errOut, "Move them away, or run `flamconf install %s --backup` first.\n", module)
		return undoAdopt(added, fmt.Errorf("%s in the way", count(len(plan.Conflicts), "file is", "files are")))
	}

	applyErr := install.Apply(plan, st, ap.opts)
	if err := config.SaveState(st); err != nil && applyErr == nil {
		applyErr = err
	}
	if applyErr != nil {
		return fmt.Errorf("%w\nThe adopted files are in %s.", applyErr, added.Dir)
	}
	if cfg.Modules == nil {
		cfg.Modules = map[string]config.ModuleConfig{}
	}
	cfg.Modules[module] = config.ModuleConfig{Vars: ap.vars}
	for n, v := range ap.shared {
		if cfg.Vars == nil {
			cfg.Vars = map[string]any{}
		}
		cfg.Vars[n] = v
	}
	if err := config.Save(cfg); err != nil {
		return err
	}

	what := "module"
	if added.Created {
		what = "new module"
	}
	fmt.Fprintf(out, "Adopted into %s %s, in %s:\n", what, module, tilde(added.Dir, facts.Home))
	printPlanAdopting(out, plan, facts.Home, true, func(dest string) bool {
		for _, p := range paths {
			if dest == p || isUnder(dest, p) {
				return true
			}
		}
		return false
	})
	warnFallback(errOut, plan, ap.linkErr, true)
	printSkipped(out, added.Skipped, facts.Home)
	if _, err := os.Stat(filepath.Join(moduleRoot, ".git")); err == nil {
		fmt.Fprintf(out, "\nThe registry is a git repository: commit and push the new files in %s to keep them.\n", tilde(added.Dir, facts.Home))
	}
	return nil
}

// adoptPlan is the install of the module files were adopted into.
type adoptPlan struct {
	plan    *install.Plan
	opts    install.Options
	linkErr error // why symlinks can't be created, or nil
	vars    map[string]any
	shared  map[string]any // the shared variables the module uses
}

// planAdopt loads the registry again, with the adopted files, and plans
// installing the module they were added to.
func planAdopt(cmd *cobra.Command, opts *rootOptions, module string, cfg *config.Config, st *config.State, facts render.Facts, goos string) (*adoptPlan, error) {
	reg, err := opts.loadRegistry()
	if err != nil {
		return nil, err
	}
	m, err := reg.Module(module)
	if err != nil {
		return nil, err
	}
	ap := &adoptPlan{}
	ask := prompter(cmd.InOrStdin(), cmd.OutOrStdout())
	ap.vars, err = install.ResolveVars(m, facts, cfg.Modules[module].Vars, nil, nil, ask)
	if err != nil {
		return nil, err
	}
	shared := &install.Shared{Facts: facts, Saved: cfg.Vars, Ask: ask}
	if ap.shared, err = shared.For(m); err != nil {
		return nil, err
	}
	renderedDir, err := config.RenderedDir()
	if err != nil {
		return nil, err
	}
	backupsDir, err := config.BackupsDir()
	if err != nil {
		return nil, err
	}
	ap.opts = install.Options{GOOS: goos, RenderedDir: renderedDir, BackupsDir: backupsDir}
	ap.linkErr = setLinkFallback(&ap.opts)
	lookup := secretLookup(cfg, cmd.InOrStdin(), cmd.ErrOrStderr())
	ap.plan, err = install.Build([]install.Module{{
		Module: m,
		Data:   render.Data{Facts: facts, Module: m.Name, Vars: install.WithShared(ap.vars, ap.shared), Secrets: lookup},
	}}, st, ap.opts)
	if err != nil {
		return nil, err
	}
	return ap, nil
}

// undoAdopt takes the adopted files back out of the registry after err.
func undoAdopt(added *registry.Added, err error) error {
	if uerr := added.Undo(); uerr != nil {
		return fmt.Errorf("%w\nputting the registry back as it was also failed: %v", err, uerr)
	}
	return err
}

func printSkipped(w io.Writer, skipped []string, home string) {
	if len(skipped) == 0 {
		return
	}
	fmt.Fprintln(w, "\nLeft in place, as they are not files (links, for example):")
	for _, s := range skipped {
		fmt.Fprintf(w, "  %s\n", tilde(s, home))
	}
}

// expandHome expands a leading ~ in a path typed by the user, for shells
// that don't (such as PowerShell, or a quoted path).
func expandHome(p, home string) string {
	if home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~"+string(filepath.Separator)) {
		return filepath.Join(home, p[2:])
	}
	return p
}

// destFor writes path as a module.yaml dest: from ~ when it is in home,
// with forward slashes.
func destFor(path, home string) string {
	if home != "" {
		if isUnder(path, home) {
			rel, _ := filepath.Rel(home, path)
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(path)
}

// isUnder reports whether p is inside dir.
func isUnder(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
