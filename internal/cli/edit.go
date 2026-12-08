package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/editor"
	"github.com/capitnflam/flamconf/internal/render"
)

func newEditCmd(opts *rootOptions) *cobra.Command {
	var noInstall bool
	cmd := &cobra.Command{
		Use:   "edit <module>",
		Short: "Edit a module's files in the registry, then install it again",
		Long: `Open the registry files a module installs on this machine in your editor,
then, once the editor exits, install the module again so templates are
rendered and copies updated with your changes. (Linked files already show
your edits, as they point into the registry.)

The editor is $VISUAL, or $EDITOR, which may hold arguments, such as
"code --wait" (a graphical editor must wait until its files are closed).
They are never run through a shell. Without either, flamconf uses nano or vi
on Linux and macOS, and Notepad on Windows, one file after another.

Nothing is installed if the editor exits with an error, if the module isn't
installed on this machine, or with --no-install. Files that are ` + "`mode: once`" + `
are opened too, but your copy of them is never changed.

The registry is changed in place. For a git registry, commit and push your
changes to keep them; ` + "`flamconf update`" + ` doesn't pull over changes you haven't
committed.`,
		Example: `  flamconf edit zsh
  EDITOR="code --wait" flamconf edit nvim
  flamconf edit git --no-install`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeModules(opts, true),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runEdit(cmd, opts, args[0], noInstall)
		},
	}
	cmd.Flags().BoolVar(&noInstall, "no-install", false, "only edit the files; don't install the module again")
	return cmd
}

func runEdit(cmd *cobra.Command, opts *rootOptions, name string, noInstall bool) error {
	out := cmd.OutOrStdout()
	reg, err := opts.loadRegistry()
	if err != nil {
		return err
	}
	m, err := reg.Module(name)
	if err != nil {
		return err
	}
	goos, goarch := runtime.GOOS, runtime.GOARCH
	if !m.SupportsOS(goos) {
		return fmt.Errorf("module %s does not support %s", name, goos)
	}
	files, err := m.SourceFiles(goos, goarch)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("module %s installs no files on %s/%s", name, goos, goarch)
	}
	ed, err := editor.Find(goos, os.Getenv, exec.LookPath)
	if err != nil {
		return err
	}
	facts, err := render.MachineFacts(goos, goarch)
	if err != nil {
		return err
	}

	from := "$" + ed.From
	if ed.From == "default" {
		from = "no $VISUAL or $EDITOR set"
	}
	fmt.Fprintf(out, "Editing %s of %s with %s (%s):\n", count(len(files), "file", "files"), name, ed, from)
	for _, f := range files {
		fmt.Fprintf(out, "  %s\n", tilde(f, facts.Home))
	}
	if err := ed.Open(files, cmd.InOrStdin(), out, cmd.ErrOrStderr()); err != nil {
		return fmt.Errorf("%w; nothing was installed", err)
	}

	isGit := false
	if _, err := os.Stat(filepath.Join(m.Root, ".git")); err == nil {
		isGit = true
	}
	defer func() {
		if isGit {
			fmt.Fprintf(out, "\nThe registry is a git repository: commit and push your changes in %s to keep them.\n", tilde(m.Root, facts.Home))
		}
	}()

	if noInstall {
		fmt.Fprintf(out, "\nNot installed again (--no-install); `flamconf install %s` does it.\n", name)
		return nil
	}
	cfg, err := config.Load()
	if err != nil && !errors.Is(err, config.ErrNotInitialized) {
		return err
	}
	installed := false
	if cfg != nil {
		_, installed = cfg.Modules[name]
	}
	if !installed {
		fmt.Fprintf(out, "\n%s is not installed on this machine; `flamconf install %s` installs it.\n", name, name)
		return nil
	}
	fmt.Fprintf(out, "\nInstalling %s again:\n", name)
	return runInstall(cmd, opts, []string{name}, nil, nil, "", nil, false, false, false)
}
