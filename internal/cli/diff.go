package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/diff"
	"github.com/capitnflam/flamconf/internal/install"
)

func newDiffCmd(opts *rootOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "diff [module...]",
		Short: "Show how installed files differ from what install would produce",
		Long: `Show, as unified diffs, how each file of the installed modules (or of the
modules named) differs from what ` + "`flamconf install`" + ` would put there.

A missing file is shown as new, and a file install would remove as deleted.
Files install won't overwrite (edited copies, replaced or retargeted links,
files in the way) are shown too, with a note above the diff, so you can see
what you would lose or bring back into the registry. Nothing is changed.`,
		Example: `  flamconf diff
  flamconf diff git`,
		ValidArgsFunction: completeModules(opts, false),
		RunE: func(cmd *cobra.Command, args []string) error {
			out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
			reports, home, err := checkModules(cmd, opts, args)
			if errors.Is(err, errNothingInstalled) {
				fmt.Fprintln(cmd.OutOrStdout(), nothingInstalledNote)
				return nil
			}
			if err != nil {
				return err
			}
			shown := 0
			for _, r := range reports {
				if r.err != nil {
					fmt.Fprintf(errOut, "%s: can't check: %v\n", r.name, r.err)
					continue
				}
				for _, f := range r.files {
					if f.Secret {
						if f.State != install.InSync && f.State != install.Kept {
							if shown > 0 {
								fmt.Fprintln(out)
							}
							shown++
							fmt.Fprintf(out, "# %s: %s: %s (rendered with secrets, so not shown)\n", r.name, tilde(f.Dest, home), f.State)
						}
						continue
					}
					installed, wanted, err := f.Contents()
					if err != nil {
						fmt.Fprintf(errOut, "%s: %s: %s, can't compare: %v\n", r.name, tilde(f.Dest, home), f.State, err)
						continue
					}
					name := tilde(f.Dest, home)
					d := diff.Unified(name+" (installed)", name+" (after install)", installed, wanted)
					if d == "" {
						continue
					}
					if shown > 0 {
						fmt.Fprintln(out)
					}
					shown++
					note := ""
					switch f.State {
					case install.Edited, install.Replaced, install.Retargeted, install.Blocked:
						note = "; install won't overwrite it"
						if f.Detail != "" {
							note = "; " + f.Detail + note
						}
					}
					fmt.Fprintf(out, "# %s: %s%s\n%s", r.name, f.State, note, d)
				}
			}
			if shown == 0 {
				fmt.Fprintln(out, "No differences.")
			}
			return nil
		},
	}
}
