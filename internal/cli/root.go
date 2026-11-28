// Package cli wires flamconf's commands together.
package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

type rootOptions struct {
	registryPath string
}

// NewRootCmd builds the flamconf command tree.
func NewRootCmd(version string) *cobra.Command {
	opts := &rootOptions{}
	cmd := &cobra.Command{
		Use:           "flamconf",
		Short:         "Install and manage dotfiles from a registry, on Linux, macOS and Windows",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.PersistentFlags().StringVar(&opts.registryPath, "registry", "",
		// Backticks in a flag's usage name its value in help, so the
		// placeholder is `folder`, not a command name.
		"use the registry in `folder` instead of the one set by flamconf init")
	_ = cmd.MarkPersistentFlagDirname("registry")

	cmd.AddCommand(
		newInitCmd(),
		newListCmd(opts),
		newShowCmd(opts),
		newInstallCmd(opts),
		newStatusCmd(opts),
		newDiffCmd(opts),
		newDoctorCmd(opts),
		newLintCmd(opts),
		newUninstallCmd(opts),
		newEditCmd(opts),
		newUpdateCmd(opts),
		newRestoreCmd(),
		newAdoptCmd(opts),
		newSaveCmd(opts),
		newWatchCmd(opts),
	)
	return cmd
}

// loadRegistry returns the registry named by --registry, or the one in the machine config.
func (o *rootOptions) loadRegistry() (*registry.Registry, error) {
	root, err := o.registryRoot()
	if err != nil {
		return nil, err
	}
	return registry.Load(root)
}

// registryRoot returns the folder named by --registry, or the registry
// folder in the machine config.
func (o *rootOptions) registryRoot() (string, error) {
	if o.registryPath != "" {
		return o.registryPath, nil
	}
	cfg, err := config.Load()
	if err != nil {
		return "", err
	}
	if cfg.Registry.Path == "" {
		// The config was written by an install run with --registry.
		return "", config.ErrNotInitialized
	}
	if cfg.Registry.Git {
		if _, err := os.Stat(cfg.Registry.Path); errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("the registry clone at %s is missing; run `flamconf update` to clone it again", cfg.Registry.Path)
		}
	}
	return cfg.Registry.Path, nil
}

func addOSFlag(cmd *cobra.Command, target *string) {
	cmd.Flags().StringVar(target, "os", runtime.GOOS, "show the view for this platform (linux, darwin, windows)")
	_ = cmd.RegisterFlagCompletionFunc("os", completeOS)
}

func checkOS(goos string) error {
	if !registry.IsPlatform(goos) {
		return fmt.Errorf("unknown platform %q (expected one of %s)", goos, strings.Join(registry.Platforms, ", "))
	}
	return nil
}
