// Package registry loads and validates a flamconf registry: a folder holding a
// registry.yaml manifest and one sub-folder per module, each with a module.yaml.
package registry

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// ManifestFile is the registry-level manifest at the registry root.
	ManifestFile = "registry.yaml"
	// ModuleFile is the per-module manifest inside each module folder.
	ModuleFile = "module.yaml"
)

// Registry is a loaded registry.
type Registry struct {
	// Root is the absolute path of the registry folder.
	Root        string `yaml:"-"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	// Variables are shared by the modules that list them in uses: asked
	// once per machine, whichever modules need them. With layers, a
	// higher layer's declaration replaces a lower one's.
	Variables map[string]Variable `yaml:"variables"`
	Modules   map[string]*Module  `yaml:"-"`
	// Layers holds each registry of a layered load, bottom first, as
	// loaded on its own. It is empty when a single registry is loaded.
	Layers []*Registry `yaml:"-"`
}

// ModuleNames returns the module names in sorted order.
func (r *Registry) ModuleNames() []string {
	names := make([]string, 0, len(r.Modules))
	for n := range r.Modules {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Module returns the named module, or an error naming the available ones.
func (r *Registry) Module(name string) (*Module, error) {
	m, ok := r.Modules[name]
	if !ok {
		return nil, fmt.Errorf("no module %q in registry %q (available: %s)",
			name, r.Name, strings.Join(r.ModuleNames(), ", "))
	}
	return m, nil
}

// Load reads and validates the registry at root. All validation problems are
// reported together so a registry author can fix them in one pass.
func Load(root string) (*Registry, error) {
	return LoadLayers([]string{root})
}

// LoadLayers reads the registries at roots and stacks them as layers, the
// first one at the bottom: a module in a higher layer replaces the module of
// the same name in every layer below it, as a whole. A module may require
// modules of any layer, and requirements are checked once the layers are
// stacked, so a personal layer can build on a team one.
//
// The result's Root and Name are the top layer's, so new modules go there,
// and Layers holds each layer as loaded on its own.
func LoadLayers(roots []string) (*Registry, error) {
	if len(roots) == 0 {
		return nil, errors.New("no registry to load")
	}
	merged := &Registry{Modules: map[string]*Module{}, Variables: map[string]Variable{}}
	names := map[string]string{} // layer name -> root
	// A single registry's problems are all reported together, with those of
	// its requirements; with layers, the first invalid layer is reported.
	var problems []string
	for _, root := range roots {
		layer, layerProblems, err := loadLayer(root)
		if err != nil {
			return nil, err
		}
		if len(roots) == 1 {
			problems = layerProblems
		} else if len(layerProblems) > 0 {
			problems = layerProblems
			sort.Strings(problems)
			return nil, &ValidationError{Root: layer.Root, Problems: problems}
		}
		if prev, dup := names[layer.Name]; dup {
			if prev == layer.Root {
				return nil, fmt.Errorf("registry %s is layered twice", layer.Root)
			}
			return nil, fmt.Errorf("registries %s and %s are both named %q; layered registries need names of their own (the name in %s)",
				prev, layer.Root, layer.Name, ManifestFile)
		}
		names[layer.Name] = layer.Root
		merged.Layers = append(merged.Layers, layer)
		for name, v := range layer.Variables {
			merged.Variables[name] = v
		}
		for name, m := range layer.Modules {
			if below, ok := merged.Modules[name]; ok {
				m.Overrides = append(append([]string{}, below.Overrides...), below.Layer)
			}
			merged.Modules[name] = m
		}
	}
	top := merged.Layers[len(merged.Layers)-1]
	merged.Root, merged.Name, merged.Description = top.Root, top.Name, top.Description
	if len(roots) == 1 {
		merged.Layers = nil
		top.Layers = nil
	}

	// Requirements are checked on the stacked modules, with each problem
	// naming the layer of the module when there is more than one.
	where := func(m *Module) string {
		rel := filepath.Base(m.Dir) + "/" + ModuleFile
		if len(merged.Layers) > 1 {
			return m.Layer + ": " + rel
		}
		return rel
	}
	for _, name := range merged.ModuleNames() {
		m := merged.Modules[name]
		for _, dep := range m.Requires {
			if _, ok := merged.Modules[dep]; !ok {
				problems = append(problems, fmt.Sprintf("%s: requires unknown module %q", where(m), dep))
			}
		}
		m.Shared = map[string]Variable{}
		for i, u := range m.Uses {
			v, ok := merged.Variables[u]
			switch {
			case !ok:
				problems = append(problems, fmt.Sprintf("%s: uses[%d]: no shared variable %q in %s", where(m), i, u, ManifestFile))
			case hasKey(m.Variables, u):
				problems = append(problems, fmt.Sprintf("%s: variable %q is both the module's own and a shared one it uses; rename one", where(m), u))
			default:
				m.Shared[u] = v
			}
		}
	}
	problems = append(problems, merged.requireLoops()...)
	if len(problems) > 0 {
		sort.Strings(problems)
		root := merged.Root
		if len(merged.Layers) > 1 {
			root = merged.LayerNames()
		}
		return nil, &ValidationError{Root: root, Problems: problems}
	}
	return merged, nil
}

// LayerNames describes the layers, bottom first, as "team + personal".
func (r *Registry) LayerNames() string {
	if len(r.Layers) == 0 {
		return r.Name
	}
	names := make([]string, len(r.Layers))
	for i, l := range r.Layers {
		names[i] = l.Name
	}
	return strings.Join(names, " + ")
}

// Roots returns the folder of each layer, bottom first.
func (r *Registry) Roots() []string {
	if len(r.Layers) == 0 {
		return []string{r.Root}
	}
	roots := make([]string, len(r.Layers))
	for i, l := range r.Layers {
		roots[i] = l.Root
	}
	return roots
}

// loadLayer reads the registry at root on its own, checking everything but
// what its modules require, which may be in another layer.
func loadLayer(root string) (*Registry, []string, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, nil, err
	}
	reg := &Registry{Root: abs, Modules: map[string]*Module{}}
	if err := readYAML(filepath.Join(abs, ManifestFile), reg); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("%s is not a flamconf registry: missing %s", abs, ManifestFile)
		}
		return nil, nil, err
	}
	reg.Root = abs

	var problems []string
	if strings.TrimSpace(reg.Name) == "" {
		problems = append(problems, fmt.Sprintf("%s: name is required", ManifestFile))
	}
	for _, name := range sortedNames(reg.Variables) {
		for _, p := range reg.Variables[name].validate("variables." + name) {
			problems = append(problems, ManifestFile+": "+p)
		}
	}

	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(abs, e.Name())
		mf := filepath.Join(dir, ModuleFile)
		if _, err := os.Stat(mf); errors.Is(err, os.ErrNotExist) {
			continue // not a module folder
		}
		m := &Module{}
		if err := readYAML(mf, m); err != nil {
			problems = append(problems, err.Error())
			continue
		}
		m.Dir, m.Root, m.Layer = dir, abs, reg.Name
		rel := filepath.ToSlash(filepath.Join(e.Name(), ModuleFile))
		for _, p := range m.validate() {
			problems = append(problems, rel+": "+p)
		}
		if m.Name == "" {
			continue
		}
		if prev, dup := reg.Modules[m.Name]; dup {
			problems = append(problems, fmt.Sprintf("%s: module name %q already used by %s",
				rel, m.Name, filepath.Base(prev.Dir)))
			continue
		}
		reg.Modules[m.Name] = m
	}
	return reg, problems, nil
}

// ValidationError lists every problem found in a registry.
type ValidationError struct {
	Root     string
	Problems []string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("registry %s is invalid:\n  - %s", e.Root, strings.Join(e.Problems, "\n  - "))
}

func readYAML(path string, out any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(out); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s: file is empty", path)
		}
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// requireLoops reports each loop of modules that require each other once,
// starting from its alphabetically first module. A module requiring itself
// and unknown modules are reported elsewhere.
func (r *Registry) requireLoops() []string {
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	seen := map[string]bool{}
	var problems []string
	var stack []string
	var visit func(name string)
	visit = func(name string) {
		state[name] = visiting
		stack = append(stack, name)
		for _, dep := range r.Modules[name].Requires {
			if dep == name || r.Modules[dep] == nil {
				continue
			}
			switch state[dep] {
			case visiting:
				for i, n := range stack {
					if n == dep {
						loop := rotateToMin(stack[i:])
						key := strings.Join(loop, " -> ")
						if !seen[key] {
							seen[key] = true
							problems = append(problems, "modules require each other in a loop: "+key+" -> "+loop[0])
						}
						break
					}
				}
			case 0:
				visit(dep)
			}
		}
		stack = stack[:len(stack)-1]
		state[name] = done
	}
	for _, name := range r.ModuleNames() {
		if state[name] == 0 {
			visit(name)
		}
	}
	return problems
}

// rotateToMin returns loop rotated to start at its smallest name.
func rotateToMin(loop []string) []string {
	first := 0
	for i, n := range loop {
		if n < loop[first] {
			first = i
		}
	}
	return append(append([]string{}, loop[first:]...), loop[:first]...)
}

// InstallOrder returns the named modules and every module they require,
// each listed after the modules it requires and only once.
func (r *Registry) InstallOrder(names []string) ([]*Module, error) {
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var order []*Module
	var visit func(name string, path []string) error
	visit = func(name string, path []string) error {
		switch state[name] {
		case done:
			return nil
		case visiting:
			return fmt.Errorf("modules require each other in a loop: %s", strings.Join(append(path, name), " -> "))
		}
		m, err := r.Module(name)
		if err != nil {
			return err
		}
		state[name] = visiting
		for _, dep := range m.Requires {
			if err := visit(dep, append(path, name)); err != nil {
				return err
			}
		}
		state[name] = done
		order = append(order, m)
		return nil
	}
	for _, n := range names {
		if err := visit(n, nil); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func hasKey[V any](m map[string]V, k string) bool {
	_, ok := m[k]
	return ok
}
