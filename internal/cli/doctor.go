package cli

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/doctor"
	"github.com/capitnflam/flamconf/internal/render"
)

// lookPath finds a program on PATH. Tests replace it.
var lookPath doctor.LookPath = exec.LookPath

func newDoctorCmd(opts *rootOptions) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "doctor [module...]",
		Short: "Find problems with the installed modules",
		Long: `Check the installed modules (or the modules named) and report what needs
fixing, with what to do about each:

  - files that drifted from the registry: missing, out of date, broken links,
    edited copies, links replaced or retargeted, files in the way (as in
    ` + "`flamconf status`" + `)
  - files installed as copies because symlinks can't be created (a warning)
  - tools a module lists that are not on PATH, with the commands the module
    suggests to install them

Nothing is changed. Exits with status 1 when it finds a problem; warnings
alone don't fail.`,
		Example: `  flamconf doctor
  flamconf doctor nvim`,
		ValidArgsFunction: completeModules(opts, false),
		RunE: func(cmd *cobra.Command, args []string) error {
			out := cmd.OutOrStdout()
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
			var all, general []doctor.Finding
			facts, err := render.MachineFacts(runtime.GOOS, runtime.GOARCH)
			if err != nil {
				return err
			}
			if renderedDir, err := config.RenderedDir(); err == nil {
				if why := symlinksWork(renderedDir, runtime.GOOS); why != nil {
					if !asJSON {
						fmt.Fprintf(out, "warning: %v\n  Files that should be links are installed as copies.\n\n", why)
					}
					general = append(general, doctor.Finding{Severity: doctor.Warning, Message: why.Error()})
				}
			}
			all = append(all, general...)
			var modules []jsonFindings
			for _, r := range reports {
				var fs []doctor.Finding
				var gone goneError
				if errors.As(r.err, &gone) {
					fs = append(fs, doctor.Finding{Severity: doctor.Problem, Message: "installed, but no longer in the registry", Fix: goneFix(r.name)})
				} else if r.err != nil {
					fs = append(fs, doctor.Finding{Severity: doctor.Problem, Message: fmt.Sprintf("can't check: %v", r.err)})
				} else {
					fs = append(fs, doctor.Files(r.name, r.files)...)
				}
				if r.module != nil && r.module.SupportsOS(runtime.GOOS) {
					fs = append(fs, doctor.Tools(r.module, runtime.GOOS, distros(facts), lookPath)...)
				}
				if asJSON {
					modules = append(modules, jsonFindings{Name: r.name, Findings: findingsJSON(fs)})
				} else {
					printFindings(out, r.name, fs, home)
				}
				all = append(all, fs...)
			}
			problems, warnings := doctor.Count(all)
			if asJSON {
				if modules == nil {
					modules = []jsonFindings{}
				}
				err := writeJSON(out, struct {
					General  []jsonFinding  `json:"general"`
					Modules  []jsonFindings `json:"modules"`
					Problems int            `json:"problems"`
					Warnings int            `json:"warnings"`
				}{findingsJSON(general), modules, problems, warnings})
				if err == nil && problems > 0 {
					err = fmt.Errorf("found %s", count(problems, "problem", "problems"))
				}
				return err
			}
			fmt.Fprintln(out)
			switch {
			case problems == 0 && warnings == 0:
				fmt.Fprintln(out, "No problems found.")
			case problems == 0:
				fmt.Fprintf(out, "No problems found, %s.\n", count(warnings, "warning", "warnings"))
			default:
				msg := count(problems, "problem", "problems")
				if warnings > 0 {
					msg += " and " + count(warnings, "warning", "warnings")
				}
				return fmt.Errorf("found %s", msg)
			}
			return nil
		},
	}
	addJSONFlag(cmd, &asJSON)
	return cmd
}

func printFindings(w io.Writer, module string, fs []doctor.Finding, home string) {
	if len(fs) == 0 {
		fmt.Fprintf(w, "%s: ok\n", module)
		return
	}
	fmt.Fprintln(w, module)
	for _, f := range fs {
		msg := f.Message
		if f.Path != "" {
			msg = tilde(f.Path, home) + ": " + msg
		}
		fmt.Fprintf(w, "  %s: %s\n", f.Severity, msg)
		if f.Fix != "" {
			fmt.Fprintf(w, "    fix: %s\n", f.Fix)
		}
		for _, c := range f.Commands {
			fmt.Fprintf(w, "      %s\n", c)
		}
	}
}
