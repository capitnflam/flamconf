package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

func newInstallCmd(opts *rootOptions) *cobra.Command {
	var (
		sets     []string
		file     string
		profiles []string
		backup   bool
		dryRun   bool
		reask    []string
		prune    bool
	)
	cmd := &cobra.Command{
		Use:   "install [module...]",
		Short: "Install modules, or bring installed ones up to date",
		Long: `Install modules from the registry, with the modules they require.

With no module named, the modules already installed on this machine are
installed again, which brings them up to date with the registry.

Templates are filled with this machine's details and the module's variables.
A variable is asked once and its answer saved; --set gives or changes one,
and --ask asks it again.

--file reads the modules to install, and answers to their variables, from a
YAML file, so the same setup can be installed again on any machine. Variables
the file leaves out are asked as usual. A file can hold profiles, each adding
modules and answers for one kind of machine: --profile picks one or more, in
order (a later profile's answers win), otherwise every profile whose hosts
match this machine's hostname is used.

flamconf never overwrites a file it did not create. If one is in the way,
nothing is installed; --backup moves such files into flamconf's backups
folder first, and ` + "`flamconf restore`" + ` puts them back.`,
		Example: `  flamconf install zsh nvim
  flamconf install git --set git.email=me@example.com
  flamconf install --ask git.email
  flamconf install --file machine.yaml
  flamconf install --file machine.yaml --profile work
  flamconf install --file machine.yaml --profile work,server
  flamconf install --dry-run`,
		ValidArgsFunction: completeModules(opts, false),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInstall(cmd, opts, args, sets, reask, file, profiles, backup, prune, dryRun)
		},
	}
	cmd.Flags().StringArrayVar(&sets, "set", nil, "set a variable, as module.variable=value (repeatable)")
	cmd.Flags().StringSliceVar(&reask, "ask", nil, "ask these variables again, ignoring their saved answers: module.variable, a module for all of its own, or a shared variable (comma-separated or repeated)")
	cmd.Flags().StringVarP(&file, "file", "f", "", "install the modules listed in this file, with its variable answers")
	cmd.Flags().StringSliceVarP(&profiles, "profile", "p", nil, "use these profiles of the --file, in order, comma-separated or repeated (default: those matching this hostname)")
	cmd.Flags().BoolVar(&backup, "backup", false, backupUsage)
	cmd.Flags().BoolVar(&prune, "prune", false, "with --file: uninstall the installed modules the file (with its profiles) no longer lists")
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would change without changing anything")
	_ = cmd.MarkFlagFilename("file", "yaml", "yml")
	_ = cmd.RegisterFlagCompletionFunc("profile", completeProfiles)
	return cmd
}

func runInstall(cmd *cobra.Command, opts *rootOptions, args, sets, reask []string, file string, profiles []string, backup, prune, dryRun bool) error {
	out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
	unlock, err := lockConfig(cmd)
	if err != nil {
		return err
	}
	defer unlock()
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

	var inFile *config.Selection
	if file != "" {
		f, err := config.LoadInstallFile(file)
		if err != nil {
			return err
		}
		if inFile, err = f.Select(profiles, facts.Hostname); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		for _, p := range inFile.Profiles {
			if p.Host != "" {
				fmt.Fprintf(out, "Using profile %s (host %s matches %s).\n", p.Name, facts.Hostname, p.Host)
			} else {
				fmt.Fprintf(out, "Using profile %s.\n", p.Name)
			}
		}
	} else if len(profiles) > 0 {
		return errors.New("--profile picks a profile of an install file; pass the file with --file")
	} else if prune {
		return errors.New("--prune uninstalls the modules an install file no longer lists; pass the file with --file")
	}

	names := args
	if inFile != nil {
		names = append(inFile.ModuleNames(), args...)
	}
	if len(names) == 0 {
		for n := range cfg.Modules {
			names = append(names, n)
		}
		sort.Strings(names)
		if len(names) == 0 {
			return errors.New("nothing installed yet; name the modules to install (see `flamconf list`)")
		}
		var gone []string
		names, gone = splitGone(reg, names)
		warnGone(errOut, gone)
		if len(names) == 0 {
			return nil
		}
	}
	mods, err := reg.InstallOrder(names)
	if err != nil {
		return err
	}
	overrides, sharedSets, err := parseSets(sets, mods)
	if err != nil {
		return err
	}
	savedVars, savedShared, err := forgetAnswers(reask, mods, cfg)
	if err != nil {
		return err
	}
	given := map[string]map[string]any{}
	if inFile != nil {
		for _, m := range mods {
			vars := inFile.Modules[m.Name].Vars
			if err := install.CheckVars(m, vars, file); err != nil {
				return err
			}
			given[m.Name] = vars
		}
		for _, n := range sortedKeys(inFile.Vars) {
			if _, ok := reg.Variables[n]; !ok {
				return fmt.Errorf("%s: vars: the registry has no shared variable %q", file, n)
			}
		}
	}

	renderedDir, err := config.RenderedDir()
	if err != nil {
		return err
	}
	st, err := config.LoadState()
	if err != nil {
		return err
	}
	var pruned []string
	if prune {
		pruned = toPrune(cfg, st, mods)
	}

	ask := prompter(cmd.InOrStdin(), out)
	lookup := secretLookup(cfg, cmd.InOrStdin(), errOut)
	shared := &install.Shared{Facts: facts, Saved: savedShared, Set: sharedSets, Ask: ask}
	if inFile != nil {
		shared.Given = inFile.Vars
	}
	var inputs []install.Module
	newCfg := map[string]config.ModuleConfig{}
	for _, m := range mods {
		vars, err := install.ResolveVars(m, facts, savedVars[m.Name], given[m.Name], overrides[m.Name], ask)
		if err != nil {
			return err
		}
		used, err := shared.For(m)
		if err != nil {
			return err
		}
		newCfg[m.Name] = config.ModuleConfig{Vars: vars}
		inputs = append(inputs, install.Module{
			Module: m,
			Data:   render.Data{Facts: facts, Module: m.Name, Vars: install.WithShared(vars, used), Secrets: lookup},
		})
	}

	backupsDir, err := config.BackupsDir()
	if err != nil {
		return err
	}
	iopts := install.Options{GOOS: goos, GOARCH: runtime.GOARCH, RenderedDir: renderedDir, Backup: backup, BackupsDir: backupsDir}
	linkErr := setLinkFallback(&iopts)
	plan, err := install.Build(inputs, st, iopts)
	if err != nil {
		return err
	}
	if len(plan.Conflicts) > 0 {
		fmt.Fprintln(errOut, "These files are in the way, so nothing was installed:")
		for _, c := range plan.Conflicts {
			fmt.Fprintf(errOut, "  %s: %s\n", tilde(c.Dest, facts.Home), c.Reason)
		}
		fmt.Fprintln(errOut, "Move them away, or pass --backup to have flamconf move them into its backups folder (`flamconf restore` puts them back).")
		return fmt.Errorf("%s in the way", count(len(plan.Conflicts), "file is", "files are"))
	}

	if dryRun {
		fmt.Fprintln(out, "Dry run: nothing is changed.")
		printPlan(out, plan, facts.Home, false)
		warnFallback(errOut, plan, linkErr, false)
		if len(pruned) > 0 {
			fmt.Fprintf(out, "\n%s no longer lists these modules, so --prune would uninstall them:\n", file)
			return runUninstall(cmd, opts, pruned, true)
		}
		return nil
	}

	applyErr := install.Apply(plan, st, iopts)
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
	printPlan(out, plan, facts.Home, true)
	warnFallback(errOut, plan, linkErr, true)
	if plan.BackupID != "" {
		fmt.Fprintf(out, "\nFiles that were in the way are in backup %s, in %s; `flamconf restore %s` puts them back.\n",
			plan.BackupID, tilde(filepath.Join(backupsDir, plan.BackupID), facts.Home), plan.BackupID)
	}

	var lines []string
	for _, m := range mods {
		for _, c := range suggestedCommands(m, goos, distros(facts)) {
			lines = append(lines, fmt.Sprintf("  [%s]%s", m.Name, c[1:]))
		}
	}
	if len(lines) > 0 {
		fmt.Fprintln(out, "\nSuggested commands (flamconf does not run these):")
		for _, l := range lines {
			fmt.Fprintln(out, l)
		}
	}
	if len(pruned) > 0 {
		fmt.Fprintf(out, "\n%s no longer lists these modules, so they are uninstalled:\n", file)
		return runUninstall(cmd, opts, pruned, false)
	}
	return nil
}

// toPrune returns the installed modules that aren't among mods (the
// modules an install file lists, with what they require), for --prune.
func toPrune(cfg *config.Config, st *config.State, mods []*registry.Module) []string {
	keep := map[string]bool{}
	for _, m := range mods {
		keep[m.Name] = true
	}
	seen := map[string]bool{}
	var out []string
	for _, names := range [][]string{sortedKeys(cfg.Modules), sortedKeys(st.Modules)} {
		for _, n := range names {
			if !keep[n] && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out
}

// backupUsage describes the --backup flag of install and update.
const backupUsage = "move files that are in the way into flamconf's backups folder (see flamconf restore)"

// completeProfiles completes --profile with the profiles of the --file
// given so far. After a comma, it completes the next profile of the list,
// leaving out the ones already named.
func completeProfiles(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	file, _ := cmd.Flags().GetString("file")
	if file == "" {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	f, err := config.LoadInstallFile(file)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	named := map[string]bool{}
	if done, err := cmd.Flags().GetStringSlice("profile"); err == nil {
		for _, n := range done {
			named[n] = true
		}
	}
	prefix := ""
	if i := strings.LastIndex(toComplete, ","); i >= 0 {
		prefix = toComplete[:i+1]
		for _, n := range strings.Split(toComplete[:i], ",") {
			named[n] = true
		}
	}
	var names []string
	for _, n := range f.ProfileNames() {
		if !named[n] {
			names = append(names, prefix+n)
		}
	}
	return names, cobra.ShellCompDirectiveNoFileComp
}

// parseSets reads --set module.variable=value flags. Each must name a
// variable of a module being installed.
func parseSets(sets []string, mods []*registry.Module) (map[string]map[string]string, map[string]string, error) {
	known := map[string]*registry.Module{}
	used := map[string]bool{}
	for _, m := range mods {
		known[m.Name] = m
		for _, u := range m.Uses {
			used[u] = true
		}
	}
	out := map[string]map[string]string{}
	shared := map[string]string{}
	for _, s := range sets {
		key, value, ok := strings.Cut(s, "=")
		mod, name, dotted := strings.Cut(key, ".")
		if ok && !dotted && key != "" {
			if !used[key] {
				return nil, nil, fmt.Errorf("--set %q: no module being installed uses a shared variable %q (a module's own variable is set as module.variable=value)", s, key)
			}
			shared[key] = value
			continue
		}
		if !ok || !dotted || mod == "" || name == "" {
			return nil, nil, fmt.Errorf("--set %q: expected module.variable=value, or variable=value for a shared variable", s)
		}
		m, ok := known[mod]
		if !ok {
			return nil, nil, fmt.Errorf("--set %q: module %s is not being installed", s, mod)
		}
		if _, ok := m.Variables[name]; !ok {
			if _, isShared := m.Shared[name]; isShared {
				return nil, nil, fmt.Errorf("--set %q: %s is a shared variable; pass --set %s=%s", s, name, name, value)
			}
			return nil, nil, fmt.Errorf("--set %q: module %s has no variable %q", s, mod, name)
		}
		if out[mod] == nil {
			out[mod] = map[string]string{}
		}
		out[mod][name] = value
	}
	return out, shared, nil
}

// prompter asks for variables on in, one line each.
func prompter(in io.Reader, out io.Writer) install.Asker {
	r := bufio.NewReader(in)
	return func(q install.Question) (string, bool, error) {
		if q.Problem != nil {
			fmt.Fprintf(out, "  %v; try again.\n", q.Problem)
		}
		label := fmt.Sprintf("%s (%s.%s)", q.Var.Prompt, q.Module, q.Name)
		if q.Module == "" {
			label = fmt.Sprintf("%s (%s)", q.Var.Prompt, q.Name)
		}
		switch {
		case len(q.Var.Choices) > 0:
			label += " {" + q.Var.ChoiceList() + "}"
		case q.Var.EffectiveType() == registry.VarBool:
			label += " {yes, no}"
		}
		if q.Default != nil {
			d := fmt.Sprint(q.Default)
			if b, ok := q.Default.(bool); ok {
				d = map[bool]string{true: "yes", false: "no"}[b]
			}
			label += fmt.Sprintf(" [%s]", d)
		}
		fmt.Fprint(out, label+": ")
		line, err := r.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", false, err
		}
		if errors.Is(err, io.EOF) {
			fmt.Fprintln(out) // keep the output tidy when input runs out
		}
		line = strings.TrimRight(line, "\r\n")
		return line, line != "", nil
	}
}

var verbs = map[install.Kind][2]string{
	install.Create:    {"create", "created"},
	install.Update:    {"update", "updated"},
	install.Adopt:     {"replace", "replaced"},
	install.Replace:   {"replace", "replaced"},
	install.Unchanged: {"unchanged", "unchanged"},
	install.Skip:      {"keep", "kept"},
	install.Remove:    {"remove", "removed"},
	install.Untrack:   {"untrack", "untracked"},
}

func printPlan(w io.Writer, plan *install.Plan, home string, done bool) {
	printPlanAdopting(w, plan, home, done, nil)
}

// printPlanAdopting prints a plan, showing the destinations adopted reports
// as adopted rather than replaced.
func printPlanAdopting(w io.Writer, plan *install.Plan, home string, done bool, adopted func(dest string) bool) {
	tense := 0
	if done {
		tense = 1
	}
	module := ""
	for _, a := range plan.Actions {
		if a.Module != module {
			module = a.Module
			fmt.Fprintln(w, module)
		}
		verb := verbs[a.Kind][tense]
		isAdopted := adopted != nil && adopted(a.Dest) && (a.Kind == install.Adopt || a.Kind == install.Unchanged)
		if isAdopted {
			verb = [2]string{"adopt", "adopted"}[tense]
		}
		line := fmt.Sprintf("  %-9s %s", verb, tilde(a.Dest, home))
		switch {
		case a.Kind == install.Skip:
			line += " (already there; yours, not managed)"
		case a.Kind == install.Untrack:
			line += " (no longer in the module, but changed since install: left in place)"
		case a.Kind == install.Remove:
			line += " (no longer in the module)"
		case a.Once:
			line += " (copy; yours from now on)"
		case a.Fallback:
			line += " (copy, as symlinks can't be created)"
		case a.Install == registry.InstallLink:
			line += " -> " + tilde(a.Target, home)
		default:
			line += " (copy)"
		}
		switch {
		case isAdopted:
		case a.Kind == install.Adopt:
			line += " [had the same content]"
		case a.Kind == install.Replace:
			if done {
				line += " [old one backed up]"
			} else {
				line += " [old one backed up first]"
			}
		}
		fmt.Fprintln(w, line)
	}
}

// count formats n with the singular or plural phrase.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// tilde shortens a path under home to start with ~.
func tilde(p, home string) string {
	if home == "" {
		return p
	}
	rel, err := filepath.Rel(home, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return p
	}
	if rel == "." {
		return "~"
	}
	return "~" + string(filepath.Separator) + rel
}

// forgetAnswers returns the saved answers of the modules being installed,
// and the saved shared answers, without the ones --ask names, so that those
// are asked again. Each --ask entry is module.variable, a module (all of
// its own variables), or a shared variable.
func forgetAnswers(reask []string, mods []*registry.Module, cfg *config.Config) (map[string]map[string]any, map[string]any, error) {
	saved := map[string]map[string]any{}
	byName := map[string]*registry.Module{}
	usedShared := map[string]bool{}
	for _, m := range mods {
		byName[m.Name] = m
		saved[m.Name] = copyAnswers(cfg.Modules[m.Name].Vars)
		for _, u := range m.Uses {
			usedShared[u] = true
		}
	}
	shared := copyAnswers(cfg.Vars)
	for _, a := range reask {
		mod, name, dotted := strings.Cut(a, ".")
		switch {
		case dotted:
			m, ok := byName[mod]
			if !ok {
				return nil, nil, fmt.Errorf("--ask %s: module %s is not being installed", a, mod)
			}
			if _, ok := m.Variables[name]; !ok {
				if _, isShared := m.Shared[name]; isShared {
					return nil, nil, fmt.Errorf("--ask %s: %s is a shared variable; pass --ask %s", a, name, name)
				}
				return nil, nil, fmt.Errorf("--ask %s: module %s has no variable %q", a, mod, name)
			}
			delete(saved[mod], name)
		case byName[a] != nil:
			saved[a] = map[string]any{}
		case usedShared[a]:
			delete(shared, a)
		default:
			return nil, nil, fmt.Errorf("--ask %s: no module being installed is called %s or uses a shared variable %s", a, a, a)
		}
	}
	return saved, shared, nil
}

func copyAnswers(vars map[string]any) map[string]any {
	out := make(map[string]any, len(vars))
	for k, v := range vars {
		out[k] = v
	}
	return out
}
