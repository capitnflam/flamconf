package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

func newLayerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "layer",
		Short: "Stack more registries on top of the one set by flamconf init",
		Long: `Stack registries on top of the base one set by ` + "`flamconf init`" + `, for example a
personal registry on top of a shared team one.

A module in a higher layer replaces the module of the same name in every
layer below it, as a whole: its files, variables and requirements are the
only ones used. A module can require modules of any layer. Every other
module of every layer can be installed as usual.

Layers are listed in the machine config (config.yaml, under layers:), lowest
first; edit that list to reorder them.`,
		Args: cobra.NoArgs,
	}
	cmd.AddCommand(newLayerAddCmd(), newLayerRemoveCmd(), newLayerListCmd())
	return cmd
}

func newLayerAddCmd() *cobra.Command {
	var branch string
	cmd := &cobra.Command{
		Use:   "add <git-url | path>",
		Short: "Add a registry on top of the others",
		Long: `Add a registry on top of the base registry and the layers already added.

As with ` + "`flamconf init`" + `, a local folder is used where it is, and anything else is
cloned as a git URL, with its submodules, into flamconf's config folder,
where ` + "`flamconf update`" + ` pulls it. The registries are checked together before
the layer is added: each needs a name of its own (the name in
registry.yaml), which the other layer commands take.

Nothing is installed: run ` + "`flamconf install`" + ` to install the modules the new
layer overrides from it.`,
		Example: `  flamconf layer add ~/dotfiles
  flamconf layer add https://github.com/you/dotfiles --branch laptop`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			unlock, lerr := lockConfig(cmd)
			if lerr != nil {
				return lerr
			}
			defer unlock()
			return runLayerAdd(cmd, args[0], branch)
		},
	}
	cmd.Flags().StringVar(&branch, "branch", "", "clone and follow this branch instead of the repository's default one")
	return cmd
}

func runLayerAdd(cmd *cobra.Command, source, branch string) error {
	out := cmd.OutOrStdout()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.Registry.Path == "" {
		return errors.New("there is no base registry to add a layer on; run `flamconf init <registry>` first")
	}
	ref := config.RegistryRef{Source: source, Branch: branch}
	local := false
	if info, err := os.Stat(source); err == nil && info.IsDir() {
		if branch != "" {
			return fmt.Errorf("--branch is for git URLs; %s is a local folder, so check out the branch there", source)
		}
		if ref.Path, err = filepath.Abs(source); err != nil {
			return err
		}
		ref.Source, local = ref.Path, true
	}
	for _, r := range cfg.RegistryRefs() {
		if r.Source == ref.Source || (local && filepath.Clean(r.Path) == filepath.Clean(ref.Path)) {
			return fmt.Errorf("%s is already used as %s", source, refLabel(r))
		}
	}

	var roots []string
	for _, r := range cfg.RegistryRefs() {
		roots = append(roots, r.Path)
	}
	if !local {
		layers, err := config.LayersDir()
		if err != nil {
			return err
		}
		// Clone under a temporary name: the folder is named after the
		// registry, which is only known once it is cloned.
		tmp := filepath.Join(layers, ".adding")
		if err := registry.Clone(source, branch, tmp, cmd.ErrOrStderr()); err != nil {
			return err
		}
		defer os.RemoveAll(tmp) // gone once renamed; left over on failure
		ref.Path, ref.Git = tmp, true
	}
	reg, err := registry.LoadLayers(append(roots, ref.Path))
	if err != nil {
		return err
	}
	layer := reg.Layers[len(reg.Layers)-1]
	ref.Name = layer.Name
	if ref.Git {
		dest, err := config.LayerCloneDir(ref.Name)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(dest); err == nil {
			return fmt.Errorf("%s already exists; remove it, or the layer using it, then add the layer again", dest)
		}
		if err := os.Rename(ref.Path, dest); err != nil {
			return err
		}
		ref.Path = dest
	}
	cfg.Layers = append(cfg.Layers, ref)
	if err := config.Save(cfg); err != nil {
		return err
	}

	below := reg.Layers[len(reg.Layers)-2].Name
	fmt.Fprintf(out, "Added layer %q from %s (%s), on top of %s.\n",
		ref.Name, ref.Path, count(len(layer.Modules), "module", "modules"), below)
	var overrides, installed []string
	for _, name := range layer.ModuleNames() {
		if m := reg.Modules[name]; len(m.Overrides) > 0 {
			overrides = append(overrides, fmt.Sprintf("%s (from %s)", name, m.Overrides[len(m.Overrides)-1]))
			if _, ok := cfg.Modules[name]; ok {
				installed = append(installed, name)
			}
		}
	}
	if len(overrides) > 0 {
		fmt.Fprintf(out, "It overrides %s.\n", strings.Join(overrides, ", "))
	}
	if len(installed) > 0 {
		fmt.Fprintf(out, "Run `flamconf install` to install %s from it.\n", strings.Join(installed, ", "))
	}
	return nil
}

func newLayerRemoveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "remove <layer>",
		Short: "Remove a layer added by flamconf layer add",
		Long: `Remove a layer, named as in registry.yaml (see ` + "`flamconf layer list`" + `). A layer
cloned by flamconf is deleted; a local folder is left as it is.

Installed modules that come from the layer would lose their files, so the
layer is only removed once none is installed: uninstall them first, then
install them again once the layer is gone to get them from the layers below.`,
		Example:           `  flamconf layer remove personal`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completeLayers,
		RunE: func(cmd *cobra.Command, args []string) error {
			unlock, lerr := lockConfig(cmd)
			if lerr != nil {
				return lerr
			}
			defer unlock()
			return runLayerRemove(cmd, args[0])
		},
	}
	return cmd
}

func runLayerRemove(cmd *cobra.Command, name string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(cfg.Layers, func(r config.RegistryRef) bool { return r.Name == name })
	if i < 0 {
		names := layerNames(cfg.Layers)
		if len(names) == 0 {
			return fmt.Errorf("there is no layer %q: no layers were added", name)
		}
		return fmt.Errorf("there is no layer %q (layers: %s); the base registry is changed with flamconf init", name, strings.Join(names, ", "))
	}
	ref := cfg.Layers[i]

	inUse, err := modulesFromLayer(cfg, ref)
	if err != nil {
		return err
	}
	if len(inUse) > 0 {
		return fmt.Errorf("layer %s provides installed %s: %s; run `flamconf uninstall %s` first, then remove the layer (and install %s again to get %s from the layers below)",
			name, plural(len(inUse), "module", "modules"), strings.Join(inUse, ", "), strings.Join(inUse, " "),
			plural(len(inUse), "it", "them"), plural(len(inUse), "it", "them"))
	}

	cfg.Layers = append(cfg.Layers[:i:i], cfg.Layers[i+1:]...)
	if err := config.Save(cfg); err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if ref.Git {
		if err := removeLayerClone(ref.Path); err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed layer %s and deleted its clone in %s.\n", name, ref.Path)
		return nil
	}
	fmt.Fprintf(out, "Removed layer %s; its folder, %s, is left as it is.\n", name, ref.Path)
	return nil
}

// modulesFromLayer returns the installed modules that come from the layer
// ref, as the layers are stacked now. If they can't be loaded, it falls back
// on the installed files that link into the layer's folder.
func modulesFromLayer(cfg *config.Config, ref config.RegistryRef) ([]string, error) {
	st, err := config.LoadState()
	if err != nil {
		return nil, err
	}
	installed := map[string]bool{}
	for n := range cfg.Modules {
		installed[n] = true
	}
	for n := range st.Modules {
		installed[n] = true
	}
	var roots []string
	for _, r := range cfg.RegistryRefs() {
		roots = append(roots, r.Path)
	}
	var inUse []string
	if reg, err := registry.LoadLayers(roots); err == nil {
		for n := range installed {
			if m, ok := reg.Modules[n]; ok && m.Layer == ref.Name {
				inUse = append(inUse, n)
			}
		}
	} else {
		for n, files := range st.Modules {
			for _, f := range files {
				if f.Target != "" && isUnder(f.Target, ref.Path) {
					inUse = append(inUse, n)
					break
				}
			}
		}
	}
	sort.Strings(inUse)
	return inUse, nil
}

// removeLayerClone deletes a layer's clone, which must be in flamconf's
// layers folder: anything else was not cloned by flamconf.
func removeLayerClone(path string) error {
	layers, err := config.LayersDir()
	if err != nil {
		return err
	}
	if !isUnder(path, layers) {
		return fmt.Errorf("the layer's clone, %s, is not in %s, so it is left there; delete it yourself", path, layers)
	}
	return os.RemoveAll(path)
}

func newLayerListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the registries in use, from the top layer down",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := config.Load()
			if err != nil {
				return err
			}
			refs := cfg.RegistryRefs()
			if len(refs) == 0 {
				return config.ErrNotInitialized
			}
			return printLayers(cmd.OutOrStdout(), refs)
		},
	}
}

// printLayers lists refs from the top layer down, with each one's module
// count when the layers load.
func printLayers(w io.Writer, refs []config.RegistryRef) error {
	roots := make([]string, len(refs))
	for i, r := range refs {
		roots[i] = r.Path
	}
	reg, loadErr := registry.LoadLayers(roots)
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "LAYER\tMODULES\tSOURCE")
	for i := len(refs) - 1; i >= 0; i-- {
		r := refs[i]
		name, modules := r.Name, "?"
		if loadErr == nil {
			l := reg
			if len(reg.Layers) > 0 {
				l = reg.Layers[i]
			}
			name, modules = l.Name, fmt.Sprint(len(l.Modules))
		}
		if i == 0 {
			name += " (base)"
		}
		source := r.Source
		if r.Branch != "" {
			source += " (branch " + r.Branch + ")"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", name, modules, source)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	if loadErr != nil {
		return fmt.Errorf("the layers don't load together: %w", loadErr)
	}
	return nil
}

// completeLayers completes the names of the layers added to this machine.
func completeLayers(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var names []string
	if cfg, err := config.Load(); err == nil {
		for _, r := range cfg.Layers {
			names = append(names, r.Name+"\t"+r.Source)
		}
	}
	return filterNames(names, args, toComplete), cobra.ShellCompDirectiveNoFileComp
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// layerNames returns the names of layers, in their order.
func layerNames(layers []config.RegistryRef) []string {
	names := make([]string, len(layers))
	for i, r := range layers {
		names[i] = r.Name
	}
	return names
}
