package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
)

func newSaveCmd(opts *rootOptions) *cobra.Command {
	var dryRun, force bool
	cmd := &cobra.Command{
		Use:   "save [module...]",
		Short: "Copy changes made to installed files back into the registry",
		Long: `Copy the changes made in place to installed files of the installed modules
(or of the modules named) back into the registry, so they are kept there and
reach your other machines.

That covers copies changed since install (files installed with install: copy,
or as copies because symlinks can't be created) and links an app replaced
with a plain file when it saved. Each one's content is written over its file
in the registry, and the copy is in sync again. A replaced link stays a plain
file until the next ` + "`flamconf install`" + ` links it again.

A file rendered from a template can't be saved, as its output can't be
turned back into the template: copy your changes into the template by hand,
using ` + "`flamconf diff`" + ` to see them. A copy whose registry file changed too
since install is not saved either, so that change isn't lost, unless --force
is given.

A registry that is a git repository is not committed to: commit and push the
changes yourself.`,
		Example: `  flamconf save
  flamconf save --dry-run
  flamconf save nvim --force`,
		ValidArgsFunction: completeModules(opts, false),
		RunE: func(cmd *cobra.Command, args []string) error {
			unlock, lerr := lockConfig(cmd)
			if lerr != nil {
				return lerr
			}
			defer unlock()
			return runSave(cmd, opts, args, dryRun, force)
		},
	}
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would be saved without changing anything")
	cmd.Flags().BoolVar(&force, "force", false, "save copies even when their registry file changed too since install")
	return cmd
}

func runSave(cmd *cobra.Command, opts *rootOptions, args []string, dryRun, force bool) error {
	out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
	reports, home, err := checkModules(cmd, opts, args)
	if errors.Is(err, errNothingInstalled) {
		fmt.Fprintln(out, "Nothing is installed yet, so there is nothing to save.")
		return nil
	}
	if err != nil {
		return err
	}
	reg, err := opts.loadRegistry()
	if err != nil {
		return err
	}
	st, err := config.LoadState()
	if err != nil {
		return err
	}

	var saved, relink []install.Change
	type refusal struct {
		c      install.Change
		reason string
	}
	var refused []refusal
	failed := 0
	for _, r := range reports {
		if r.err != nil {
			fmt.Fprintf(errOut, "%s: can't check: %v\n", r.name, r.err)
			failed++
			continue
		}
		changes, err := install.Changes(r.files, st)
		if err != nil {
			return err
		}
		for _, c := range changes {
			switch {
			case c.Template:
				reason := "rendered from the template " + tilde(c.Src, home) + "; copy your changes into it by hand"
				if !c.Secret {
					reason += " (see `flamconf diff " + c.Module + "`)"
				}
				refused = append(refused, refusal{c, reason})
				continue
			case c.RegistryChanged && !force:
				refused = append(refused, refusal{c, "its registry file changed too since install; see `flamconf diff " +
					c.Module + "`, then save with --force to keep your version"})
				continue
			}
			if !dryRun {
				if err := install.Save(c, st, force); err != nil {
					refused = append(refused, refusal{c, err.Error()})
					continue
				}
			}
			saved = append(saved, c)
			if c.State == install.Replaced {
				relink = append(relink, c)
			}
		}
	}
	if !dryRun && len(saved) > 0 {
		if err := config.SaveState(st); err != nil {
			return err
		}
	}

	if dryRun {
		fmt.Fprintln(out, "Dry run: nothing is changed.")
	}
	if len(saved) == 0 && len(refused) == 0 {
		fmt.Fprintln(out, "No installed file was changed in place; nothing to save.")
	}
	if len(saved) > 0 {
		head := "Saved into the registry:"
		if dryRun {
			head = "Would save into the registry:"
		}
		fmt.Fprintln(out, head)
		printSaved(out, saved, home)
	}
	if len(refused) > 0 {
		if len(saved) > 0 {
			fmt.Fprintln(out)
		}
		fmt.Fprintln(out, "Not saved:")
		for _, r := range refused {
			fmt.Fprintf(out, "  %s (%s): %s\n", tilde(r.c.Dest, home), r.c.Module, r.reason)
		}
	}
	if len(relink) > 0 && !dryRun {
		fmt.Fprintf(out, "\nRun `flamconf install` to link %s again.\n", count(len(relink), "replaced file", "replaced files"))
	}
	if len(saved) > 0 && !dryRun {
		for _, root := range savedRoots(reg, saved) {
			if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
				fmt.Fprintf(out, "\nThe registry is a git repository: commit and push the changes in %s to keep them.\n", tilde(root, home))
			}
		}
	}
	switch {
	case len(refused) > 0:
		return fmt.Errorf("%s not saved", count(len(refused), "file was", "files were"))
	case failed > 0:
		return fmt.Errorf("%s can't be checked", count(failed, "module", "modules"))
	}
	return nil
}

func printSaved(w io.Writer, changes []install.Change, home string) {
	for _, c := range changes {
		note := ""
		if c.State == install.Replaced {
			note = " (a link replaced by a plain file)"
		}
		fmt.Fprintf(w, "  %s -> %s%s\n", tilde(c.Dest, home), tilde(c.Src, home), note)
	}
}

// savedRoots returns the registry folders, of the layers if there are
// several, that the saved changes went to, bottom layer first.
func savedRoots(reg *registry.Registry, saved []install.Change) []string {
	touched := map[string]bool{}
	for _, c := range saved {
		if m, ok := reg.Modules[c.Module]; ok {
			touched[m.Root] = true
		}
	}
	var roots []string
	for _, root := range reg.Roots() {
		if touched[root] {
			roots = append(roots, root)
		}
	}
	return roots
}
