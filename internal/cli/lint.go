package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/doctor"
)

func newLintCmd(opts *rootOptions) *cobra.Command {
	var strict bool
	cmd := &cobra.Command{
		Use:   "lint [folder]...",
		Short: "Check a registry for mistakes, for registry authors",
		Long: `Check a registry (the folder given, or the --registry folder, or the
registry set by flamconf init) without installing anything, and report:

  - everything that makes the registry invalid, as every command reports it
  - templates and dests that don't parse
  - templates and dests that use a variable the module doesn't declare, or a
    field templates don't have, such as .Hostnme
  - variables no template or dest uses (a warning)
  - file entries with no dest for a platform the module supports, and
    entries whose when.os leaves no platform to install on (warnings)

A dest map that leaves a platform out skips the entry there on purpose
(adopt writes dests for the current platform only), so that is a warning.
List the platforms in when.os, or in the module's platforms, to say so.

Several folders are checked as layers, the last one on top, as flamconf
uses them; with no folder, the layers set up on this machine are. Only the
module that wins for each name is checked, and requirements can be met by
any layer, so a personal layer is checked on top of the team one it builds
on.

Exits with status 1 when it finds a problem, or with --strict a warning.`,
		Example: `  flamconf lint .
  flamconf lint --strict ~/dotfiles
  flamconf lint ~/team-dotfiles ~/dotfiles`,
		Args: cobra.ArbitraryArgs,
		ValidArgsFunction: func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
			return nil, cobra.ShellCompDirectiveFilterDirs
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
			roots := args
			if len(roots) == 0 {
				var err error
				if roots, err = opts.registryRoots(); err != nil {
					return err
				}
			}
			groups, err := doctor.Lint(roots...)
			if err != nil {
				return err
			}
			var all []doctor.Finding
			for _, g := range groups {
				printFindings(out, g.Name, g.Findings, "")
				all = append(all, g.Findings...)
			}
			problems, warnings := doctor.Count(all)
			fmt.Fprintln(out)
			found := count(warnings, "warning", "warnings")
			if problems > 0 {
				found = count(problems, "problem", "problems")
				if warnings > 0 {
					found += " and " + count(warnings, "warning", "warnings")
				}
			}
			switch {
			case problems > 0 || (strict && warnings > 0):
				return fmt.Errorf("found %s", found)
			case warnings > 0:
				fmt.Fprintf(out, "No problems found, %s.\n", count(warnings, "warning", "warnings"))
			default:
				fmt.Fprintln(out, "No problems found.")
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&strict, "strict", false, "fail on warnings too")
	return cmd
}
