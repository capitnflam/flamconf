package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newListCmd(opts *rootOptions) *cobra.Command {
	var goos string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the registry's modules",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := checkOS(goos); err != nil {
				return err
			}
			reg, err := opts.loadRegistry()
			if err != nil {
				return err
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			fmt.Fprintln(w, "MODULE\tPLATFORMS\tDESCRIPTION")
			for _, name := range reg.ModuleNames() {
				m := reg.Modules[name]
				plats := "all"
				if len(m.Platforms) > 0 {
					plats = strings.Join(m.Platforms, ",")
				}
				desc := m.Description
				if !m.SupportsOS(goos) {
					desc = fmt.Sprintf("(not for %s) %s", goos, desc)
				}
				fmt.Fprintf(w, "%s\t%s\t%s\n", name, plats, desc)
			}
			return w.Flush()
		},
	}
	addOSFlag(cmd, &goos)
	return cmd
}
