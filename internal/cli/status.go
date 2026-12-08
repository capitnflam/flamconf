package cli

import (
	"errors"
	"fmt"
	"io"
	"runtime"
	"sort"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

func newStatusCmd(opts *rootOptions) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "status [module...]",
		Short: "Show whether installed files match the registry",
		Long: `Show each file of the installed modules (or of the modules named) and
whether it matches what ` + "`flamconf install`" + ` would put there.

A file can be in sync, missing, out of date (install updates it), edited or
replaced by you or an app, a link that points elsewhere or at nothing, or in
the way. Nothing is changed.`,
		Example: `  flamconf status
  flamconf status zsh`,
		ValidArgsFunction: completeModules(opts, false),
		RunE: func(cmd *cobra.Command, args []string) error {
			reports, home, err := checkModules(cmd, opts, args)
			if errors.Is(err, errNothingInstalled) {
				if !asJSON {
					fmt.Fprintln(cmd.OutOrStdout(), nothingInstalledNote)
					return nil
				}
				err = nil // JSON with no modules
			}
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), statusJSON(reports))
			}
			printStatus(cmd.OutOrStdout(), reports, home)
			return nil
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

// errNothingInstalled is checkModules' error when no module is named and
// none is installed. status, diff, doctor and save print
// nothingInstalledNote and succeed: nothing is wrong.
var errNothingInstalled = errors.New("nothing installed yet; name the modules to check (see `flamconf list`)")

const nothingInstalledNote = "Nothing is installed yet, so there is nothing to check. Install modules with `flamconf install` (see `flamconf list`)."

// moduleReport is the state of one module's files, or why they can't be
// checked.
type moduleReport struct {
	name   string
	module *registry.Module // nil when it isn't in the registry
	files  []install.FileStatus
	err    error
}

// checkModules works out the state of the files of the modules named, or of
// the installed modules if none is named, using the saved variable answers.
// It returns the home folder too, for printing.
func checkModules(cmd *cobra.Command, opts *rootOptions, names []string) ([]moduleReport, string, error) {
	reg, err := opts.loadRegistry()
	if err != nil {
		return nil, "", err
	}
	cfg, err := config.Load()
	if errors.Is(err, config.ErrNotInitialized) {
		cfg = &config.Config{} // --registry on a machine without init
	} else if err != nil {
		return nil, "", err
	}
	st, err := config.LoadState()
	if err != nil {
		return nil, "", err
	}
	if len(names) == 0 {
		seen := map[string]bool{}
		for n := range cfg.Modules {
			seen[n] = true
		}
		for n := range st.Modules {
			seen[n] = true
		}
		for n := range seen {
			names = append(names, n)
		}
		sort.Strings(names)
		if len(names) == 0 {
			return nil, "", errNothingInstalled
		}
	}

	goos := runtime.GOOS
	facts, err := render.MachineFacts(goos, runtime.GOARCH)
	if err != nil {
		return nil, "", err
	}
	renderedDir, err := config.RenderedDir()
	if err != nil {
		return nil, "", err
	}
	iopts := install.Options{GOOS: goos, GOARCH: runtime.GOARCH, RenderedDir: renderedDir}
	setLinkFallback(&iopts)

	lookup := secretLookup(cfg, cmd.InOrStdin(), cmd.ErrOrStderr())
	var reports []moduleReport
	for _, n := range names {
		r := moduleReport{name: n}
		r.module, r.files, r.err = checkModule(reg, n, cfg, st, facts, lookup, iopts)
		reports = append(reports, r)
	}
	return reports, facts.Home, nil
}

func checkModule(reg *registry.Registry, name string, cfg *config.Config, st *config.State, facts render.Facts, lookup render.SecretFunc, iopts install.Options) (*registry.Module, []install.FileStatus, error) {
	m, err := reg.Module(name)
	if err != nil {
		if _, ok := cfg.Modules[name]; ok {
			return nil, nil, goneError{name}
		}
		if _, ok := st.Modules[name]; ok {
			return nil, nil, goneError{name}
		}
		return nil, nil, err
	}
	if !m.SupportsOS(iopts.GOOS) {
		return m, nil, fmt.Errorf("not for %s", iopts.GOOS)
	}
	vars, err := install.ResolveVars(m, facts, cfg.Modules[name].Vars, nil, nil, nil)
	if err != nil {
		return m, nil, fmt.Errorf("%w (or run `flamconf install %s` to answer it)", err, name)
	}
	shared, err := (&install.Shared{Facts: facts, Saved: cfg.Vars}).For(m)
	if err != nil {
		return m, nil, fmt.Errorf("%w (or run `flamconf install %s` to answer it)", err, name)
	}
	in := install.Module{Module: m, Data: render.Data{Facts: facts, Module: name, Vars: install.WithShared(vars, shared), Secrets: lookup}}
	files, err := install.Status([]install.Module{in}, st, iopts)
	return m, files, err
}

// statusHint says what install does about a file in each state.
var statusHint = map[install.State]string{
	install.Missing:    "install creates it",
	install.Outdated:   "install updates it",
	install.Broken:     "install fixes it",
	install.Edited:     "a copy changed since install; install won't overwrite it",
	install.Replaced:   "install won't overwrite it",
	install.Retargeted: "install won't overwrite it",
	install.Blocked:    "install won't overwrite it without --backup",
}

func printStatus(w io.Writer, reports []moduleReport, home string) {
	total, off, failed := 0, 0, 0
	for _, r := range reports {
		fmt.Fprintln(w, r.name)
		if r.err != nil {
			fmt.Fprintf(w, "  can't check: %v\n", r.err)
			failed++
			continue
		}
		for _, f := range r.files {
			total++
			line := fmt.Sprintf("  %-11s %s", f.State, tilde(f.Dest, home))
			if f.State == install.InSync || f.State == install.Kept {
				switch {
				case f.Once:
					line += " (once; not managed)"
				case f.Fallback:
					line += " (copy, as symlinks can't be created)"
				case f.Install == registry.InstallLink:
					line += " (link)"
				default:
					line += " (copy)"
				}
				fmt.Fprintln(w, line)
				continue
			}
			off++
			note := f.Detail
			if h := statusHint[f.State]; h != "" {
				if note != "" {
					note += "; "
				}
				note += h
			}
			if (f.State == install.Edited || f.State == install.Replaced) && !f.Template {
				note += "; `flamconf save` keeps your changes"
			}
			fmt.Fprintf(w, "%s (%s)\n", line, note)
		}
	}
	fmt.Fprintln(w)
	switch {
	case total == 0:
		fmt.Fprintln(w, "No files to check.")
	case off == 0 && total == 1:
		fmt.Fprintln(w, "The file is in sync.")
	case off == 0:
		fmt.Fprintf(w, "All %d files are in sync.\n", total)
	default:
		verb := "need"
		if off == 1 {
			verb = "needs"
		}
		fmt.Fprintf(w, "%d of %s %s attention.\n", off, count(total, "file", "files"), verb)
	}
	if failed > 0 {
		fmt.Fprintf(w, "%s can't be checked.\n", count(failed, "module", "modules"))
	}
}
