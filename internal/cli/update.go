package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

func newUpdateCmd(opts *rootOptions) *cobra.Command {
	var backup, dryRun bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Pull the latest registry and install it again",
		Long: `Pull the latest version of the registry, and of each layer added with
` + "`flamconf layer add`" + `, show what changed, then install the modules on this
machine again so they match it.

A git registry cloned by ` + "`flamconf init`" + ` or ` + "`flamconf layer add`" + ` is fast-forwarded to its upstream, with
its submodules. flamconf never merges: if the clone has commits or edits of
its own that the update would overwrite, nothing is pulled and you are told
what to do. If the clone's folder was deleted, it is cloned again from the
URL (and branch) it was cloned from. A registry in a local folder is yours to update, so it is used as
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
	cmd.Flags().BoolVar(&backup, "backup", false, backupUsage)
	cmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "show what would be pulled without changing anything")
	return cmd
}

func runUpdate(cmd *cobra.Command, opts *rootOptions, backup, dryRun bool) error {
	out := cmd.OutOrStdout()
	cfg, err := config.Load()
	if errors.Is(err, config.ErrNotInitialized) && len(opts.registryPaths) > 0 {
		cfg = &config.Config{}
	} else if err != nil {
		return err
	}

	if len(opts.registryPaths) == 0 && cfg.Registry.Path == "" {
		return config.ErrNotInitialized
	}

	if len(opts.registryPaths) > 0 {
		fmt.Fprintf(out, "Using the registry in %s as it is (--registry folders are not pulled).\n", strings.Join(opts.registryPaths, ", "))
	} else {
		refs := cfg.RegistryRefs()
		anyGit := slices.ContainsFunc(refs, func(r config.RegistryRef) bool { return r.Git })
		if dryRun && anyGit {
			fmt.Fprintln(out, "Dry run: nothing is changed.")
		}
		pending := false
		for i, ref := range refs {
			if len(refs) > 1 {
				if i > 0 {
					fmt.Fprintln(out)
				}
				fmt.Fprintf(out, "%s:\n", layerTitle(ref))
			}
			p, err := updateRef(cmd, ref, dryRun)
			if err != nil {
				return err
			}
			pending = pending || p
		}
		// A dry run stops at what would be pulled, as installing depends on
		// it; with local folders only, it shows what install would do.
		if dryRun && anyGit {
			if pending {
				fmt.Fprintln(out, "\nRun `flamconf update` to pull them and install the modules again.")
			}
			return nil
		}
	}

	if len(cfg.Modules) == 0 {
		fmt.Fprintln(out, "No modules are installed, so there is nothing to install again.")
		return nil
	}
	fmt.Fprintln(out)
	if err := runInstall(cmd, opts, nil, nil, nil, "", nil, backup, false, dryRun); err != nil {
		return fmt.Errorf("the registry is updated, but installing failed: %w (fix it, then run `flamconf install`)", err)
	}
	return nil
}

// layerTitle names a registry of the machine config in update's output.
func layerTitle(ref config.RegistryRef) string {
	if ref.Name == "" {
		return "Base registry"
	}
	return "Layer " + ref.Name
}

// updateRef pulls one registry of the machine config, or with dryRun shows
// what would be pulled, and reports whether a dry run found anything.
func updateRef(cmd *cobra.Command, ref config.RegistryRef, dryRun bool) (bool, error) {
	out := cmd.OutOrStdout()
	if !ref.Git {
		fmt.Fprintf(out, "The registry in %s is a local folder; flamconf does not pull it.\n", ref.Path)
		return false, nil
	}
	_, err := os.Stat(ref.Path)
	missing := errors.Is(err, fs.ErrNotExist)
	switch {
	case missing && dryRun:
		fmt.Fprintf(out, "The registry clone at %s is missing; update would clone %s again.\n", ref.Path, ref.Source)
		return false, nil
	case missing:
		if err := registry.Clone(ref.Source, ref.Branch, ref.Path, cmd.ErrOrStderr()); err != nil {
			return false, err
		}
		fmt.Fprintf(out, "The registry clone at %s was missing, so it was cloned again from %s.\n", ref.Path, ref.Source)
	case dryRun:
		c, err := registry.Incoming(ref.Path)
		if err != nil {
			return false, err
		}
		return printChanges(out, c, "would pull"), nil
	default:
		c, err := registry.Pull(ref.Path)
		if err != nil {
			return false, err
		}
		printChanges(out, c, "pulled")
	}
	return false, nil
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
