// Package cli wires flamconf's commands together.
package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

type rootOptions struct {
	// registryPaths are the --registry folders, stacked as layers in the
	// order given.
	registryPaths []string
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
	cmd.PersistentFlags().StringArrayVar(&opts.registryPaths, "registry", nil,
		// Backticks in a flag's usage name its value in help, so the
		// placeholder is `folder`, not a command name.
		"use the registry in `folder` instead of the ones set by flamconf init (repeat to layer them, the last on top)")
	_ = cmd.MarkPersistentFlagDirname("registry")

	cmd.AddCommand(
		newInitCmd(),
		newLayerCmd(),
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
		newExportCmd(opts),
	)
	return cmd
}

// loadRegistry returns the registries named by --registry, or the ones in
// the machine config, stacked as layers.
func (o *rootOptions) loadRegistry() (*registry.Registry, error) {
	roots, err := o.registryRoots()
	if err != nil {
		return nil, err
	}
	return registry.LoadLayers(roots)
}

// registryRoots returns the folders named by --registry, or the base
// registry and layer folders in the machine config, bottom first.
func (o *rootOptions) registryRoots() ([]string, error) {
	if len(o.registryPaths) > 0 {
		return uniquePaths(o.registryPaths), nil
	}
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	refs := cfg.RegistryRefs()
	if len(refs) == 0 {
		// The config was written by an install run with --registry.
		return nil, config.ErrNotInitialized
	}
	roots := make([]string, len(refs))
	for i, ref := range refs {
		if ref.Git {
			if _, err := os.Stat(ref.Path); errors.Is(err, fs.ErrNotExist) {
				what := "registry clone"
				if ref.Name != "" {
					what = "clone of layer " + ref.Name
				}
				return nil, fmt.Errorf("the %s at %s is missing; run `flamconf update` to clone it again", what, ref.Path)
			}
		}
		roots[i] = ref.Path
	}
	return roots, nil
}

// uniquePaths returns paths without the ones already named, so a folder
// given twice to --registry is used once. (Shell completion also parses
// the flags twice, repeating each one.)
func uniquePaths(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		key := p
		if abs, err := filepath.Abs(p); err == nil {
			key = abs
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, p)
		}
	}
	return out
}

// refLabel names a registry of the machine config in messages.
func refLabel(ref config.RegistryRef) string {
	if ref.Name != "" {
		return "layer " + ref.Name
	}
	return "registry"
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
