// Package cli wires flamconf's commands together.
package cli

import "github.com/spf13/cobra"

// NewRootCmd builds the flamconf command tree.
func NewRootCmd(version string) *cobra.Command {
	return &cobra.Command{
		Use:           "flamconf",
		Short:         "Install and manage dotfiles from a registry, on Linux, macOS and Windows",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
}
