package cli

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

func newUninstallCmd(opts *rootOptions) *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "uninstall <module>...",
		Short: "Remove the files of installed modules",
		Long: `Remove the files flamconf installed for the named modules, and forget them.

Links and copies that are still what flamconf put there are removed. A file
changed since (an edited copy, a link an app replaced) is left where it is
and no longer tracked, so nothing you changed is lost. Files a module creates
only if missing (mode: once) are yours, and are never touched.

The module's saved variable answers are forgotten too. A module that another
installed module requires can only be uninstalled together with it.`,
		Example: `  flamconf uninstall nvim
  flamconf uninstall zsh --dry-run`,
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: completeInstalledModules,
		RunE: func(cmd *cobra.Command, args []string) error {
			unlock, lerr := lockConfig(cmd)
			if lerr != nil {
				return lerr
			}
			defer unlock()
			return runUninstall(cmd, opts, args, dryRun)
		},
	}
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would change without changing anything")
	return cmd
}

func runUninstall(cmd *cobra.Command, opts *rootOptions, args []string, dryRun bool) error {
	out := cmd.OutOrStdout()
	cfg, err := config.Load()
	if errors.Is(err, config.ErrNotInitialized) {
		cfg = &config.Config{}
	} else if err != nil {
		return err
	}
	st, err := config.LoadState()
	if err != nil {
		return err
	}

	names := dedupe(args)
	removing := map[string]bool{}
	for _, n := range names {
		_, inCfg := cfg.Modules[n]
		_, inState := st.Modules[n]
		if !inCfg && !inState {
			return fmt.Errorf("module %s is not installed", n)
		}
		removing[n] = true
	}

	// The registry says which modules require which, and which have files
	// kept as yours. It is optional: a module may have left the registry.
	reg, regErr := opts.loadRegistry()
	if regErr == nil {
		if err := checkDependents(reg, cfg, removing); err != nil {
			return err
		}
	}

	plan := install.PlanUninstall(names, st)
	facts, err := render.MachineFacts(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	if dryRun {
		fmt.Fprintln(out, "Dry run: nothing is changed.")
		printUninstall(out, names, plan, reg, facts.Home, false)
		return nil
	}

	renderedDir, err := config.RenderedDir()
	if err != nil {
		return err
	}
	iopts := install.Options{RenderedDir: renderedDir}
	applyErr := install.Apply(plan, st, iopts)
	if applyErr == nil {
		for _, n := range names {
			if err := install.RemoveRendered(renderedDir, n); err != nil {
				applyErr = err
				break
			}
		}
	}
	if err := config.SaveState(st); err != nil && applyErr == nil {
		applyErr = err
	}
	if applyErr != nil {
		return applyErr
	}
	for _, n := range names {
		delete(cfg.Modules, n)
	}
	if err := config.Save(cfg); err != nil {
		return err
	}
	printUninstall(out, names, plan, reg, facts.Home, true)
	return nil
}

// checkDependents refuses to uninstall a module that an installed module,
// not being uninstalled too, requires.
func checkDependents(reg *registry.Registry, cfg *config.Config, removing map[string]bool) error {
	var problems []string
	for _, name := range sortedKeys(cfg.Modules) {
		if removing[name] {
			continue
		}
		m, ok := reg.Modules[name]
		if !ok {
			continue
		}
		for _, dep := range m.Requires {
			if removing[dep] {
				problems = append(problems, fmt.Sprintf("%s requires %s", name, dep))
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%s; uninstall those modules too, by naming them", strings.Join(problems, ", "))
}

func printUninstall(w io.Writer, names []string, plan *install.Plan, reg *registry.Registry, home string, done bool) {
	tense := 0
	if done {
		tense = 1
	}
	byModule := map[string][]install.Action{}
	for _, a := range plan.Actions {
		byModule[a.Module] = append(byModule[a.Module], a)
	}
	for _, n := range names {
		fmt.Fprintln(w, n)
		for _, a := range byModule[n] {
			line := fmt.Sprintf("  %-9s %s", verbs[a.Kind][tense], tilde(a.Dest, home))
			if a.Kind == install.Untrack {
				line += " (changed since install: left in place)"
			}
			fmt.Fprintln(w, line)
		}
		if len(byModule[n]) == 0 {
			fmt.Fprintln(w, "  no managed files")
		}
		if reg != nil && hasOnceFiles(reg.Modules[n]) {
			fmt.Fprintln(w, "  files created only if missing (mode: once) are yours and stay")
		}
	}
}

func hasOnceFiles(m *registry.Module) bool {
	if m == nil {
		return false
	}
	for _, f := range m.Files {
		if f.EffectiveMode() == registry.ModeOnce {
			return true
		}
	}
	return false
}

// dedupe returns names without repeats, in their first order.
func dedupe(names []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range names {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
