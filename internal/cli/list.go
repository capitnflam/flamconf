package cli

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newListCmd(opts *rootOptions) *cobra.Command {
	var goos string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the registry's modules",
		Long: `List the registry's modules. With layered registries, each module is the
one from the highest layer that has it, and the LAYER column says which
layer that is and which lower ones it overrides.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := checkOS(goos); err != nil {
				return err
			}
			reg, err := opts.loadRegistry()
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), listJSON(reg, goos))
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			layered := len(reg.Layers) > 1
			if layered {
				fmt.Fprintln(w, "MODULE\tLAYER\tPLATFORMS\tDESCRIPTION")
			} else {
				fmt.Fprintln(w, "MODULE\tPLATFORMS\tDESCRIPTION")
			}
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
				if layered {
					layer := m.Layer
					if len(m.Overrides) > 0 {
						layer += " (overrides " + strings.Join(m.Overrides, ", ") + ")"
					}
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", name, layer, plats, desc)
				} else {
					fmt.Fprintf(w, "%s\t%s\t%s\n", name, plats, desc)
				}
			}
			return w.Flush()
		},
	}
	addOSFlag(cmd, &goos)
	addJSONFlag(cmd, &asJSON)
	return cmd
}
