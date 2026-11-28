package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

func newInitCmd() *cobra.Command {
	var force, scaffold bool
	cmd := &cobra.Command{
		Use:   "init <git-url | path>",
		Short: "Point this machine at a registry, or start a new one",
		Long: `Point this machine at a registry, or start a new one.

A local folder is used where it is. Anything else is treated as a git URL and
cloned, with its submodules, into flamconf's config folder. The registry is
validated before the machine config is written.

With --new, the folder is a new registry to create: flamconf writes a
registry.yaml and an example git module into it (it must be missing or
empty), then uses it.`,
		Example: `  flamconf init https://github.com/you/dotfiles
  flamconf init ~/dotfiles
  flamconf init --new ~/dotfiles`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			source := args[0]
			ref := config.RegistryRef{Source: source}

			if scaffold {
				path, err := registry.Scaffold(source)
				if err != nil {
					return err
				}
				ref.Source, ref.Path = path, path
				fmt.Fprintf(cmd.OutOrStdout(), "Created a new registry in %s with an example module, %s.\n",
					path, registry.ScaffoldModule)
			} else if info, err := os.Stat(source); err == nil && info.IsDir() {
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
			if scaffold {
				printScaffoldNextSteps(cmd, ref.Path)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "replace an existing cloned registry")
	cmd.Flags().BoolVar(&scaffold, "new", false, "create a new registry with an example module in the folder, then use it")
	cmd.MarkFlagsMutuallyExclusive("new", "force")
	return cmd
}

func printScaffoldNextSteps(cmd *cobra.Command, path string) {
	fmt.Fprintf(cmd.OutOrStdout(), `
Next:
  flamconf show %[1]s       see what the example module installs
  flamconf install %[1]s    install it, answering its questions once
The registry is in %[2]s. Edit or add modules there,
then make it a git repo and push it, so other machines can use its URL with
flamconf init.
`, registry.ScaffoldModule, path)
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
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	git := exec.Command("git", "clone", "--recurse-submodules", "--", url, dest)
	git.Stdout = cmd.ErrOrStderr()
	git.Stderr = cmd.ErrOrStderr()
	if err := git.Run(); err != nil {
		return "", fmt.Errorf("cloning %s: %w (is it a folder that exists, or a git URL?)", url, err)
	}
	return dest, nil
}
