package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

func newInitCmd() *cobra.Command {
	var (
		force  bool
		branch string
	)
	cmd := &cobra.Command{
		Use:   "init <git-url | path>",
		Short: "Point this machine at a registry",
		Long: `Point this machine at a registry.

A local folder is used where it is. Anything else is treated as a git URL and
cloned, with its submodules, into flamconf's config folder. The registry is
validated before the machine config is written. The clone follows the
repository's default branch, or the one named with --branch; ` + "`flamconf update`" + `
pulls that branch.

Running init again with the URL already cloned uses that clone as it is
(` + "`flamconf update`" + ` pulls it). Another URL needs --force, which replaces the
clone once the new one is cloned.`,
		Example: `  flamconf init https://github.com/you/dotfiles
  flamconf init https://github.com/you/dotfiles --branch work
  flamconf init ~/dotfiles`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			source := args[0]
			ref := config.RegistryRef{Source: source, Branch: branch}
			cfg, err := config.Load()
			if errors.Is(err, config.ErrNotInitialized) {
				cfg = &config.Config{}
			} else if err != nil {
				return err
			}

			if info, err := os.Stat(source); err == nil && info.IsDir() {
				if branch != "" {
					return fmt.Errorf("--branch is for git URLs; %s is a local folder, so check out the branch there", source)
				}
				abs, err := filepath.Abs(source)
				if err != nil {
					return err
				}
				ref.Path = abs
			} else {
				path, reused, err := cloneRegistry(cmd, source, branch, force)
				if err != nil {
					return err
				}
				ref.Path, ref.Git = path, true
				if reused && branch == "" && cfg.Registry.Git && cfg.Registry.Source == source {
					ref.Branch = cfg.Registry.Branch // the clone still follows it
				}
			}

			// Warn before validating: an empty submodule can be why it fails.
			empty, err := registry.EmptySubmodules(ref.Path)
			if err != nil {
				return err
			}
			for _, p := range empty {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: submodule %s is empty; modules inside it are missing (run `git submodule update --init --recursive` in %s)\n", p, ref.Path)
			}
			reg, err := registry.Load(ref.Path)
			if err != nil {
				return err
			}
			cfg.Registry = ref // keep the installed modules and their answers
			if err := config.Save(cfg); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Using registry %q from %s (%d modules).\n",
				reg.Name, ref.Path, len(reg.Modules))
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "replace a registry cloned from another URL or branch, or clone it again")
	cmd.Flags().StringVar(&branch, "branch", "", "clone and follow this branch instead of the repository's default one")
	return cmd
}

// cloneRegistry clones url into flamconf's registry folder, or reuses the
// clone already there when it was cloned from url (and follows branch, if
// one is named), and reports which.
func cloneRegistry(cmd *cobra.Command, url, branch string, force bool) (dest string, reused bool, err error) {
	dest, err = config.RegistryCloneDir()
	if err != nil {
		return "", false, err
	}
	if _, err := os.Stat(dest); err == nil && !force {
		origin, err := registry.OriginURL(dest)
		if err != nil || origin != url {
			return "", false, fmt.Errorf("another registry is already cloned at %s; pass --force to replace it", dest)
		}
		if branch != "" {
			current, err := registry.CurrentBranch(dest)
			if err != nil {
				return "", false, err
			}
			if current != branch {
				return "", false, fmt.Errorf("the registry cloned at %s follows branch %s, not %s; pass --force to clone it again", dest, current, branch)
			}
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "%s is already cloned at %s; using that clone (run `flamconf update` to pull it).\n", url, dest)
		return dest, true, nil
	}
	if err := registry.Clone(url, branch, dest, cmd.ErrOrStderr()); err != nil {
		return "", false, err
	}
	return dest, false, nil
}
