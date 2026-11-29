package install

import (
	"fmt"
	"sort"

	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

// Question is what an Asker asks about.
type Question struct {
	// Module is the module asking, or "" for a shared variable.
	Module, Name string
	Var          registry.Variable
	// Default is the answer an empty line gives, worked out for this
	// machine, or nil if there is none.
	Default any
	// Problem is why the last answer was refused, when asking again.
	Problem error
}

// Asker asks the user for a variable's value. ok is false when there is no
// answer (an empty line, or no input left), so the default is used.
type Asker func(q Question) (answer string, ok bool, err error)

// ResolveVars works out the value of each of a module's variables: a value
// given on the command line (set) wins, then one from an install file
// (given), then the value saved for this machine, then the user's answer to
// ask, then the variable's default. Each value is converted to the
// variable's type and checked against its choices and pattern: a bad
// answer is asked again, and a bad saved one is ignored. Only the module's
// own variables are returned.
func ResolveVars(m *registry.Module, facts render.Facts, saved, given map[string]any, set map[string]string, ask Asker) (map[string]any, error) {
	names := make([]string, 0, len(m.Variables))
	for n := range m.Variables {
		names = append(names, n)
	}
	sort.Strings(names)

	vars := map[string]any{}
	for _, n := range names {
		r := resolver{
			module: m.Name, name: n, v: m.Variables[n], facts: facts, ask: ask,
			setHint: m.Name + "." + n,
		}
		val, err := r.resolve(set, given, saved)
		if err != nil {
			return nil, err
		}
		vars[n] = val
	}
	return vars, nil
}

// resolver works out one variable's value.
type resolver struct {
	module, name string // module is "" for a shared variable
	v            registry.Variable
	facts        render.Facts
	ask          Asker
	setHint      string // what --set takes for it
}

func (r resolver) what() string {
	if r.module == "" {
		return fmt.Sprintf("shared variable %q", r.name)
	}
	return fmt.Sprintf("%s variable %q", r.module, r.name)
}

func (r resolver) resolve(set map[string]string, given, saved map[string]any) (any, error) {
	if s, ok := set[r.name]; ok {
		val, err := r.v.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("--set %s: %w", r.setHint, err)
		}
		return val, nil
	}
	if g, ok := given[r.name]; ok {
		val, err := r.v.Parse(g)
		if err != nil {
			return nil, fmt.Errorf("install file: %s: %w", r.what(), err)
		}
		return val, nil
	}
	if s, ok := saved[r.name]; ok {
		if val, err := r.v.Parse(s); err == nil {
			return val, nil
		}
		// The registry changed the variable's type or choices since: ask
		// again, as for a new variable.
	}
	def, hasDef, err := r.defaultValue()
	if err != nil {
		return nil, err
	}
	if r.ask != nil {
		q := Question{Module: r.module, Name: r.name, Var: r.v}
		if hasDef {
			q.Default = def
		}
		for {
			answer, ok, err := r.ask(q)
			if err != nil {
				return nil, err
			}
			if !ok || answer == "" {
				break
			}
			val, err := r.v.Parse(answer)
			if err == nil {
				return val, nil
			}
			q.Problem = err
		}
	}
	if hasDef {
		return def, nil
	}
	return nil, fmt.Errorf("no value for %s (%s); pass --set %s=VALUE", r.what(), r.v.Prompt, r.setHint)
}

// defaultValue works out the variable's default on this machine: the
// default for its platform, filled in if it is a template.
func (r resolver) defaultValue() (any, bool, error) {
	d, ok := r.v.DefaultFor(r.facts.OS)
	if !ok {
		return nil, false, nil
	}
	if registry.IsTemplateDefault(d) {
		out, err := render.Text("default", d.(string), render.Data{Facts: r.facts, Module: r.module})
		if err != nil {
			return nil, false, fmt.Errorf("%s: default: %w", r.what(), err)
		}
		if len(out) == 0 {
			return nil, false, nil // such as an unset environment variable
		}
		d = string(out)
	}
	val, err := r.v.Parse(d)
	if err != nil {
		return nil, false, fmt.Errorf("%s: default: %w", r.what(), err)
	}
	return val, true, nil
}

// Shared resolves the registry's shared variables (registry.yaml
// variables, which modules list in uses), each once however many modules
// use it, in the same order as ResolveVars: Set, then Given, then Saved,
// then Ask, then the default.
type Shared struct {
	Facts        render.Facts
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
		r := resolver{name: n, v: m.Shared[n], facts: s.Facts, ask: s.Ask, setHint: n}
		v, err := r.resolve(s.Set, s.Given, s.Saved)
		if err != nil {
			return nil, err
		}
		s.Resolved[n] = v
		out[n] = v
	}
	return out, nil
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

// DefaultValue returns a variable's default on the machine facts describe
// (module is "" for a shared variable), and whether it has one.
func DefaultValue(module, name string, v registry.Variable, facts render.Facts) (any, bool, error) {
	return resolver{module: module, name: name, v: v, facts: facts}.defaultValue()
}
