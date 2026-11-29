package cli

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

func newShowCmd(opts *rootOptions) *cobra.Command {
	var goos, goarch string
	cmd := &cobra.Command{
		Use:               "show <module>",
		Short:             "Show a module's files, variables and suggested commands",
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeModules(opts, true),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkOS(goos); err != nil {
				return err
			}
			if !registry.IsArch(goarch) {
				return fmt.Errorf("unknown architecture %q (expected Go's name, such as amd64 or arm64)", goarch)
			}
			reg, err := opts.loadRegistry()
			if err != nil {
				return err
			}
			m, err := reg.Module(args[0])
			if err != nil {
				return err
			}
			facts, _ := render.MachineFacts(goos) // only the distro is needed
			printModule(cmd.OutOrStdout(), m, len(reg.Layers) > 1, goos, goarch, distros(facts))
			return nil
		},
	}
	addOSFlag(cmd, &goos)
	cmd.Flags().StringVar(&goarch, "arch", runtime.GOARCH, "show the view for this CPU architecture (such as amd64, arm64)")
	_ = cmd.RegisterFlagCompletionFunc("arch", completeArch)
	return cmd
}

func printModule(w io.Writer, m *registry.Module, layered bool, goos, goarch string, distros []string) {
	fmt.Fprintf(w, "%s", m.Name)
	if m.Description != "" {
		fmt.Fprintf(w, ": %s", m.Description)
	}
	fmt.Fprintln(w)
	if layered {
		fmt.Fprintf(w, "Layer: %s", m.Layer)
		if len(m.Overrides) > 0 {
			fmt.Fprintf(w, " (overrides the module in %s)", strings.Join(m.Overrides, ", "))
		}
		fmt.Fprintln(w)
	}

	plats := "all"
	if len(m.Platforms) > 0 {
		plats = strings.Join(m.Platforms, ", ")
	}
	fmt.Fprintf(w, "Platforms: %s\n", plats)
	if !m.SupportsOS(goos) {
		fmt.Fprintf(w, "This module does not support %s.\n", goos)
		return
	}
	if len(m.Requires) > 0 {
		fmt.Fprintf(w, "Requires: %s\n", strings.Join(m.Requires, ", "))
	}
	if tools := m.ToolsFor(goos); len(tools) > 0 {
		fmt.Fprintf(w, "Tools: %s\n", strings.Join(tools, ", "))
	}

	if len(m.Variables) > 0 {
		fmt.Fprintln(w, "\nVariables:")
		names := make([]string, 0, len(m.Variables))
		for n := range m.Variables {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			v := m.Variables[n]
			line := fmt.Sprintf("  %s: %s", n, v.Prompt)
			if v.Default != nil {
				line += fmt.Sprintf(" (default: %v)", v.Default)
			}
			fmt.Fprintln(w, line)
		}
	}

	if len(m.Uses) > 0 {
		fmt.Fprintln(w, "\nShared variables (asked once for every module that uses them):")
		for _, n := range m.Uses {
			v := m.Shared[n]
			line := fmt.Sprintf("  %s: %s", n, v.Prompt)
			if v.Default != nil {
				line += fmt.Sprintf(" (default: %v)", v.Default)
			}
			fmt.Fprintln(w, line)
		}
	}

	fmt.Fprintf(w, "\nFiles on %s/%s:\n", goos, goarch)
	shown := 0
	for _, f := range m.Files {
		dest, ok := f.DestFor(goos, goarch)
		if !ok {
			continue
		}
		shown++
		var notes []string
		if !f.When.IsZero() {
			notes = append(notes, "when "+f.When.String())
		}
		if info, err := os.Stat(m.SourcePath(f)); err == nil && info.IsDir() {
			notes = append(notes, "folder")
		}
		if strings.HasSuffix(f.Src, ".tmpl") {
			notes = append(notes, "template")
		}
		switch {
		case f.EffectiveMode() == registry.ModeOnce:
			notes = append(notes, "copied only if missing, not tracked")
		case f.EffectiveInstall() == registry.InstallCopy:
			notes = append(notes, "copied")
		default:
			notes = append(notes, "linked")
		}
		line := fmt.Sprintf("  %s -> %s", f.Src, dest)
		if len(notes) > 0 {
			line += " [" + strings.Join(notes, ", ") + "]"
		}
		fmt.Fprintln(w, line)
	}
	if shown == 0 {
		fmt.Fprintln(w, "  (none)")
	}

	if cmds := suggestedCommands(m, goos, distros); len(cmds) > 0 {
		fmt.Fprintln(w, "\nSuggested commands (flamconf does not run these):")
		for _, c := range cmds {
			fmt.Fprintln(w, c)
		}
	}
}

// distros returns the machine's Linux distribution and those it is like,
// in the order suggested commands try them.
func distros(f render.Facts) []string {
	if f.Distro == "" {
		return f.DistroLike
	}
	return append([]string{f.Distro}, f.DistroLike...)
}

// suggestedCommands returns a module's commands for goos (and, on Linux,
// the distros), formatted as indented lines ready to print.
func suggestedCommands(m *registry.Module, goos string, distros []string) []string {
	var cmds []string
	for _, c := range m.Commands {
		run, ok := c.RunFor(goos, distros)
		if !ok {
			continue
		}
		line := "  " + run
		if c.Description != "" {
			line = fmt.Sprintf("  %s\n    %s", c.Description, run)
		}
		cmds = append(cmds, line)
	}
	return cmds
}
