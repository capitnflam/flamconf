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
	Root        string             `yaml:"-"`
	Name        string             `yaml:"name"`
	Description string             `yaml:"description"`
	Modules     map[string]*Module `yaml:"-"`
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
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	reg := &Registry{Root: abs, Modules: map[string]*Module{}}
	if err := readYAML(filepath.Join(abs, ManifestFile), reg); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%s is not a flamconf registry: missing %s", abs, ManifestFile)
		}
		return nil, err
	}
	reg.Root = abs

	var problems []string
	if strings.TrimSpace(reg.Name) == "" {
		problems = append(problems, fmt.Sprintf("%s: name is required", ManifestFile))
	}

	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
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
		m.Dir = dir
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

	for _, name := range reg.ModuleNames() {
		m := reg.Modules[name]
		for _, dep := range m.Requires {
			if _, ok := reg.Modules[dep]; !ok {
				problems = append(problems, fmt.Sprintf("%s/%s: requires unknown module %q",
					filepath.Base(m.Dir), ModuleFile, dep))
			}
		}
	}

	problems = append(problems, reg.requireLoops()...)

	if len(problems) > 0 {
		sort.Strings(problems)
		return nil, &ValidationError{Root: abs, Problems: problems}
	}
	return reg, nil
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
