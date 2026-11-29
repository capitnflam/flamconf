package install

import (
	"fmt"
	"sort"

	"github.com/capitnflam/flamconf/internal/registry"
)

// Asker asks the user for a variable's value. ok is false when there is no
// answer (an empty line, or no input left), so the default is used. module
// is "" for a shared variable.
type Asker func(module, name string, v registry.Variable) (answer string, ok bool, err error)

// ResolveVars works out the value of each of a module's variables: a value
// given on the command line (set) wins, then one from an install file
// (given), then the value saved for this machine, then the user's answer to
// ask, then the variable's default. Only the module's own variables are
// returned.
func ResolveVars(m *registry.Module, saved, given map[string]any, set map[string]string, ask Asker) (map[string]any, error) {
	names := make([]string, 0, len(m.Variables))
	for n := range m.Variables {
		names = append(names, n)
	}
	sort.Strings(names)

	vars := map[string]any{}
	for _, n := range names {
		v := m.Variables[n]
		if s, ok := set[n]; ok {
			vars[n] = s
			continue
		}
		if g, ok := given[n]; ok {
			vars[n] = g
			continue
		}
		if s, ok := saved[n]; ok {
			vars[n] = s
			continue
		}
		if ask != nil {
			answer, ok, err := ask(m.Name, n, v)
			if err != nil {
				return nil, err
			}
			if ok && answer != "" {
				vars[n] = answer
				continue
			}
		}
		if v.Default != nil {
			vars[n] = v.Default
			continue
		}
		return nil, fmt.Errorf("no value for %s variable %q (%s); pass --set %s.%s=VALUE", m.Name, n, v.Prompt, m.Name, n)
	}
	return vars, nil
}

// Shared resolves the registry's shared variables (registry.yaml
// variables, which modules list in uses), each once however many modules
// use it, in the same order as ResolveVars: Set, then Given, then Saved,
// then Ask, then the default.
type Shared struct {
	Saved, Given map[string]any
	Set          map[string]string
	Ask          Asker
	// Resolved holds the answers worked out so far, which are saved in the
	// machine config.
	Resolved map[string]any
}

// For returns the values of the shared variables m uses.
func (s *Shared) For(m *registry.Module) (map[string]any, error) {
	if s.Resolved == nil {
		s.Resolved = map[string]any{}
	}
	out := map[string]any{}
	for _, n := range m.Uses {
		if v, ok := s.Resolved[n]; ok {
			out[n] = v
			continue
		}
		v, err := s.resolve(n, m.Shared[n])
		if err != nil {
			return nil, err
		}
		s.Resolved[n] = v
		out[n] = v
	}
	return out, nil
}

func (s *Shared) resolve(n string, v registry.Variable) (any, error) {
	if x, ok := s.Set[n]; ok {
		return x, nil
	}
	if x, ok := s.Given[n]; ok {
		return x, nil
	}
	if x, ok := s.Saved[n]; ok {
		return x, nil
	}
	if s.Ask != nil {
		answer, ok, err := s.Ask("", n, v)
		if err != nil {
			return nil, err
		}
		if ok && answer != "" {
			return answer, nil
		}
	}
	if v.Default != nil {
		return v.Default, nil
	}
	return nil, fmt.Errorf("no value for shared variable %q (%s); pass --set %s=VALUE", n, v.Prompt, n)
}

// WithShared returns the module's own variables and the shared ones it
// uses, as its templates see them in .Vars.
func WithShared(own, shared map[string]any) map[string]any {
	out := make(map[string]any, len(own)+len(shared))
	for k, v := range shared {
		out[k] = v
	}
	for k, v := range own {
		out[k] = v
	}
	return out
}

// CheckVars reports an error naming source if vars holds a variable the
// module does not declare, so a typo doesn't silently drop an answer.
func CheckVars(m *registry.Module, vars map[string]any, source string) error {
	names := make([]string, 0, len(vars))
	for n := range vars {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if _, ok := m.Variables[n]; !ok {
			if _, shared := m.Shared[n]; shared {
				return fmt.Errorf("%s: %s is a shared variable; answer it under vars: at the top of the file", source, n)
			}
			return fmt.Errorf("%s: module %s has no variable %q", source, m.Name, n)
		}
	}
	return nil
}
