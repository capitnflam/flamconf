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
	var force bool
	cmd := &cobra.Command{
		Use:   "init <git-url | path>",
		Short: "Point this machine at a registry",
		Long: `Point this machine at a registry.

A local folder is used where it is. Anything else is treated as a git URL and
cloned, with its submodules, into flamconf's config folder. The registry is
validated before the machine config is written.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			source := args[0]
			ref := config.RegistryRef{Source: source}

			if info, err := os.Stat(source); err == nil && info.IsDir() {
				abs, err := filepath.Abs(source)
				if err != nil {
					return err
				}
				ref.Path = abs
			} else {
				path, err := cloneRegistry(cmd, source, force)
				if err != nil {
					return err
				}
				ref.Path, ref.Git = path, true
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
			cfg, err := config.Load()
			if errors.Is(err, config.ErrNotInitialized) {
				cfg = &config.Config{}
			} else if err != nil {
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
	cmd.Flags().BoolVar(&force, "force", false, "replace an existing cloned registry")
	return cmd
}

func cloneRegistry(cmd *cobra.Command, url string, force bool) (string, error) {
	dest, err := config.RegistryCloneDir()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(dest); err == nil {
		if !force {
			return "", fmt.Errorf("a registry is already cloned at %s; pass --force to replace it", dest)
		}
		if err := os.RemoveAll(dest); err != nil {
			return "", err
		}
	}
	if err := registry.Clone(url, dest, cmd.ErrOrStderr()); err != nil {
		return "", err
	}
	return dest, nil
}
