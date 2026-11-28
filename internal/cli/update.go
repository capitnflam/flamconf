package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
)

func newUpdateCmd(opts *rootOptions) *cobra.Command {
	var backup, dryRun bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Pull the latest registry and install it again",
		Long: `Pull the latest version of the registry, show what changed, then install
the modules on this machine again so they match it.

A git registry cloned by ` + "`flamconf init`" + ` is fast-forwarded to its upstream, with
its submodules. flamconf never merges: if the clone has commits or edits of
its own that the update would overwrite, nothing is pulled and you are told
what to do. If the clone's folder was deleted, it is cloned again from the
URL (and branch) given to ` + "`flamconf init`" + `. A registry in a local folder is yours to update, so it is used as
it is.

Installing works as for ` + "`flamconf install`" + `: a new variable is asked, and a
file in the way stops it unless --backup is given. --dry-run shows the
commits that would be pulled, without pulling them.`,
		Example: `  flamconf update
  flamconf update --dry-run`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runUpdate(cmd, opts, backup, dryRun)
		},
	}
	cmd.Flags().BoolVar(&backup, "backup", false, "move files that are in the way aside to <name>"+install.BackupSuffix)
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would be pulled without changing anything")
	return cmd
}

func runUpdate(cmd *cobra.Command, opts *rootOptions, backup, dryRun bool) error {
	out := cmd.OutOrStdout()
	cfg, err := config.Load()
	if errors.Is(err, config.ErrNotInitialized) && opts.registryPath != "" {
		cfg = &config.Config{}
	} else if err != nil {
		return err
	}

	if opts.registryPath == "" && cfg.Registry.Path == "" {
		return config.ErrNotInitialized
	}

	missing := false
	if opts.registryPath == "" && cfg.Registry.Git {
		_, err := os.Stat(cfg.Registry.Path)
		missing = errors.Is(err, fs.ErrNotExist)
	}

	switch {
	case opts.registryPath != "":
		fmt.Fprintf(out, "Using the registry in %s as it is (--registry folders are not pulled).\n", opts.registryPath)
	case !cfg.Registry.Git:
		fmt.Fprintf(out, "The registry in %s is a local folder; flamconf does not pull it.\n", cfg.Registry.Path)
	case missing && dryRun:
		fmt.Fprintln(out, "Dry run: nothing is changed.")
		fmt.Fprintf(out, "The registry clone at %s is missing; update would clone %s again.\n", cfg.Registry.Path, cfg.Registry.Source)
		return nil
	case missing:
		if err := registry.Clone(cfg.Registry.Source, cfg.Registry.Branch, cfg.Registry.Path, cmd.ErrOrStderr()); err != nil {
			return err
		}
		fmt.Fprintf(out, "The registry clone at %s was missing, so it was cloned again from %s.\n", cfg.Registry.Path, cfg.Registry.Source)
	case dryRun:
		c, err := registry.Incoming(cfg.Registry.Path)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "Dry run: nothing is changed.")
		if printChanges(out, c, "would pull") {
			fmt.Fprintln(out, "\nRun `flamconf update` to pull them and install the modules again.")
		}
		return nil
	default:
		c, err := registry.Pull(cfg.Registry.Path)
		if err != nil {
			return err
		}
		printChanges(out, c, "pulled")
	}

	if len(cfg.Modules) == 0 {
		fmt.Fprintln(out, "No modules are installed, so there is nothing to install again.")
		return nil
	}
	fmt.Fprintln(out)
	if err := runInstall(cmd, opts, nil, nil, "", "", backup, dryRun); err != nil {
		return fmt.Errorf("the registry is updated, but installing failed: %w (fix it, then run `flamconf install`)", err)
	}
	return nil
}

// printChanges shows the commits and files an update brings, and reports
// whether there were any.
func printChanges(w io.Writer, c *registry.Changes, verb string) bool {
	if c.UpToDate() {
		fmt.Fprintln(w, "The registry is already up to date.")
		return false
	}
	fmt.Fprintf(w, "Registry %s %s:\n", verb, count(len(c.Commits), "commit", "commits"))
	for _, cm := range c.Commits {
		fmt.Fprintf(w, "  %s %s\n", cm.Hash, cm.Subject)
	}
	if len(c.Files) > 0 {
		fmt.Fprintln(w, "Files changed:")
		for _, f := range c.Files {
			fmt.Fprintf(w, "  %s %s\n", fileStatusWord(f.Status), f.Path)
		}
	}
	return true
}

func fileStatusWord(s string) string {
	switch {
	case s == "A":
		return "added   "
	case s == "D":
		return "removed "
	default:
		return "changed "
	}
}
