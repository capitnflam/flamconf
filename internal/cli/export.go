package cli

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

func newExportCmd(opts *rootOptions) *cobra.Command {
	var output string
	var all bool
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Write an install file that sets up another machine like this one",
		Long: `Print an install file listing the modules installed on this machine and
their answers, to set up another machine the same way with
` + "`flamconf install --file`" + `.

Answers equal to the variable's default are left out, so the other machine
gets its own defaults (such as its own hostname); --all keeps them. Secrets
are never in it: they aren't answers.`,
		Example: `  flamconf export > machine.yaml
  flamconf export -o machine.yaml
  flamconf install --file machine.yaml   # on the other machine`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load()
			if errors.Is(err, config.ErrNotInitialized) {
				cfg = &config.Config{} // --registry on a machine without init
			} else if err != nil {
				return err
			}
			if len(cfg.Modules) == 0 {
				return errors.New("nothing installed yet, so there is nothing to export")
			}
			keep := func(string, string, any) bool { return true }
			if !all {
				// The registry gives the defaults. Without it, every answer
				// is kept.
				if reg, err := opts.loadRegistry(); err == nil {
					facts, err := render.MachineFacts(runtime.GOOS, runtime.GOARCH)
					if err != nil {
						return err
					}
					keep = func(module, name string, value any) bool {
						return !isDefault(reg, module, name, value, facts)
					}
				} else {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v\nAll answers are exported, as the defaults can't be checked.\n", err)
				}
			}
			data, err := cfg.Export(keep).Marshal()
			if err != nil {
				return err
			}
			if output == "" {
				_, err = cmd.OutOrStdout().Write(data)
				return err
			}
			if err := os.WriteFile(output, data, 0o644); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s; run `flamconf install --file %s` on the other machine.\n", output, output)
			return nil
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "write the install file here instead of printing it")
	cmd.Flags().BoolVar(&all, "all", false, "keep answers equal to the variable's default")
	_ = cmd.MarkFlagFilename("output", "yaml", "yml")
	return cmd
}

// isDefault reports whether value is the default of a module's variable
// (or, with module "", of a shared variable) on this machine.
func isDefault(reg *registry.Registry, module, name string, value any, facts render.Facts) bool {
	var v registry.Variable
	if module == "" {
		var ok bool
		if v, ok = reg.Variables[name]; !ok {
			return false
		}
	} else {
		m, ok := reg.Modules[module]
		if !ok {
			return false
		}
		if v, ok = m.Variables[name]; !ok {
			return false
		}
	}
	d, ok, err := install.DefaultValue(module, name, v, facts)
	return err == nil && ok && reflect.DeepEqual(d, value)
}
