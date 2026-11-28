package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/backup"
	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

// Shell completion. Cobra provides the `completion` command (bash, zsh, fish,
// powershell); the functions here complete flamconf's own arguments.

// completeFunc completes a command's arguments or a flag's value.
type completeFunc = func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective)

// completeModules completes the registry's module names, leaving out those
// already on the command line. With single set, only the first argument is
// completed.
func completeModules(opts *rootOptions, single bool) completeFunc {
	return func(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if single && len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		reg, err := opts.loadRegistry()
		if err != nil {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		names := make([]string, 0, len(reg.Modules))
		for _, n := range reg.ModuleNames() {
			names = append(names, n+"\t"+reg.Modules[n].Description)
		}
		return filterNames(names, args, toComplete), cobra.ShellCompDirectiveNoFileComp
	}
}

// completeInstalledModules completes the names of the installed modules,
// leaving out those already on the command line.
func completeInstalledModules(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	seen := map[string]bool{}
	if cfg, err := config.Load(); err == nil {
		for n := range cfg.Modules {
			seen[n] = true
		}
	}
	if st, err := config.LoadState(); err == nil {
		for n := range st.Modules {
			seen[n] = true
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return filterNames(names, args, toComplete), cobra.ShellCompDirectiveNoFileComp
}

// completeBackups completes restore's arguments: a backup's ID (or
// "latest"), then the files in that backup not yet named.
func completeBackups(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	root, err := config.BackupsDir()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	if len(args) == 0 {
		all, err := backup.List(root)
		if err != nil || len(all) == 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		names := []string{backup.Latest + "\tthe newest backup"}
		for i := len(all) - 1; i >= 0; i-- {
			names = append(names, fmt.Sprintf("%s\t%d file(s)", all[i].ID, len(all[i].Entries)))
		}
		return filterNames(names, nil, toComplete), cobra.ShellCompDirectiveNoFileComp
	}
	b, err := backup.Open(root, args[0])
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	for _, e := range b.Entries {
		names = append(names, e.Dest)
	}
	return filterNames(names, args[1:], toComplete), cobra.ShellCompDirectiveNoFileComp
}

// completeOS completes the --os flag with the platform names.
func completeOS(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	return registry.Platforms, cobra.ShellCompDirectiveNoFileComp
}

// completeArch completes the --arch flag with the architecture names.
func completeArch(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
	return registry.Architectures, cobra.ShellCompDirectiveNoFileComp
}

// filterNames keeps the candidates (each "name" or "name\tdescription") that
// start with toComplete and are not already in args.
func filterNames(candidates, args []string, toComplete string) []string {
	used := map[string]bool{}
	for _, a := range args {
		used[a] = true
	}
	var out []string
	for _, c := range candidates {
		name, _, _ := strings.Cut(c, "\t")
		if !used[name] && strings.HasPrefix(name, toComplete) {
			out = append(out, c)
		}
	}
	return out
}
