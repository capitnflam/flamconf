package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/backup"
	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/render"
)

func newRestoreCmd() *cobra.Command {
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "restore [backup [file...]]",
		Short: "Put back files that install --backup moved out of the way",
		Long: `List the backups that ` + "`install --backup`" + ` made, or put a backup's files back
where they were.

With no argument, the backups are listed, newest last. Name a backup (or
"latest") to put all its files back, or add files to put back only those.

What flamconf installed in a file's place is removed first, and flamconf
stops tracking that file. If anything else is there (a file flamconf did not
install, or one changed since), nothing is restored: move it away first. A
module that still lists the file stops at it on the next install, unless
--backup is given again.`,
		Example: `  flamconf restore
  flamconf restore latest
  flamconf restore 20261128-150405 ~/.zshrc
  flamconf restore latest --dry-run`,
		ValidArgsFunction: completeBackups,
		RunE: func(cmd *cobra.Command, args []string) error {
			unlock, lerr := lockConfig(cmd)
			if lerr != nil {
				return lerr
			}
			defer unlock()
			return runRestore(cmd, args, dryRun)
		},
	}
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would be put back without changing anything")
	return cmd
}

func runRestore(cmd *cobra.Command, args []string, dryRun bool) error {
	out, errOut := cmd.OutOrStdout(), cmd.ErrOrStderr()
	root, err := config.BackupsDir()
	if err != nil {
		return err
	}
	facts, err := render.MachineFacts(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return listBackups(out, root, facts.Home)
	}

	b, err := backup.Open(root, args[0])
	if err != nil {
		return err
	}
	entries := b.Entries
	if len(args) > 1 {
		entries = nil
		for _, a := range dedupe(args[1:]) {
			p, err := absPath(a, facts.Home)
			if err != nil {
				return err
			}
			e, ok := b.Find(p)
			if !ok {
				return fmt.Errorf("backup %s has no %s", b.ID, a)
			}
			entries = append(entries, e)
		}
	}

	st, err := config.LoadState()
	if err != nil {
		return err
	}
	dests := make([]string, len(entries))
	for i, e := range entries {
		dests[i] = e.Dest
	}
	plan, err := install.PlanClear(dests, st)
	if err != nil {
		return err
	}
	if len(plan.Conflicts) > 0 {
		fmt.Fprintln(errOut, "These files are in the way, so nothing was restored:")
		for _, c := range plan.Conflicts {
			fmt.Fprintf(errOut, "  %s: %s\n", tilde(c.Dest, facts.Home), c.Reason)
		}
		fmt.Fprintln(errOut, "Move them away, then run restore again.")
		return fmt.Errorf("%s in the way", count(len(plan.Conflicts), "file is", "files are"))
	}

	if dryRun {
		fmt.Fprintln(out, "Dry run: nothing is changed.")
		printRestore(out, b, entries, plan, facts.Home, false)
		return nil
	}

	renderedDir, err := config.RenderedDir()
	if err != nil {
		return err
	}
	applyErr := install.Apply(plan, st, install.Options{GOOS: runtime.GOOS, RenderedDir: renderedDir})
	if err := config.SaveState(st); err != nil && applyErr == nil {
		applyErr = err
	}
	if applyErr != nil {
		return applyErr
	}
	for _, e := range entries {
		if err := b.Restore(e); err != nil {
			return fmt.Errorf("restoring %s: %w", tilde(e.Dest, facts.Home), err)
		}
	}
	printRestore(out, b, entries, plan, facts.Home, true)
	if cfg, err := config.Load(); err == nil {
		var again []string
		for _, m := range restoredFor(entries) {
			if _, ok := cfg.Modules[m]; ok {
				again = append(again, m)
			}
		}
		if len(again) > 0 {
			fmt.Fprintf(out, "\nInstalling %s again stops at these files, unless you pass --backup.\n", strings.Join(again, ", "))
		}
	}
	return nil
}

// restoredFor lists the modules the entries were moved aside for.
func restoredFor(entries []backup.Entry) []string {
	seen := map[string]bool{}
	for _, e := range entries {
		if e.Module != "" {
			seen[e.Module] = true
		}
	}
	return sortedKeys(seen)
}

func listBackups(w io.Writer, root, home string) error {
	all, err := backup.List(root)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		fmt.Fprintln(w, "No backups. `flamconf install --backup` makes one when it moves files out of the way.")
		return nil
	}
	for _, b := range all {
		fmt.Fprintf(w, "%s  (%s, %s)\n", b.ID, b.Created.Local().Format("2006-01-02 15:04"), count(len(b.Entries), "file", "files"))
		for _, e := range b.Entries {
			fmt.Fprintf(w, "  %s", tilde(e.Dest, home))
			if e.Module != "" {
				fmt.Fprintf(w, " (moved aside for %s)", e.Module)
			}
			fmt.Fprintln(w)
		}
	}
	fmt.Fprintln(w, "\nRun `flamconf restore <backup> [file...]` to put files back.")
	return nil
}

func printRestore(w io.Writer, b *backup.Backup, entries []backup.Entry, plan *install.Plan, home string, done bool) {
	verb, removed := "restore", "remove"
	if done {
		verb, removed = "restored", "removed"
	}
	replacing := map[string]bool{}
	for _, a := range plan.Actions {
		replacing[a.Dest] = true
	}
	fmt.Fprintf(w, "backup %s\n", b.ID)
	for _, e := range entries {
		line := fmt.Sprintf("  %-9s %s", verb, tilde(e.Dest, home))
		if replacing[e.Dest] {
			line += fmt.Sprintf(" [%s what flamconf installed there]", removed)
		}
		fmt.Fprintln(w, line)
	}
}

// absPath expands a leading ~ to home and makes p absolute.
func absPath(p, home string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~"+string(filepath.Separator)) {
		if home == "" {
			return "", errors.New("no home folder to expand ~ to")
		}
		p = filepath.Join(home, p[1:])
	}
	return filepath.Abs(p)
}
