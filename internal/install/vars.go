package install

import (
	"fmt"
	"sort"

	"github.com/capitnflam/flamconf/internal/registry"
)

// Asker asks the user for a variable's value. ok is false when there is no
// answer (an empty line, or no input left), so the default is used.
type Asker func(module, name string, v registry.Variable) (answer string, ok bool, err error)

// ResolveVars works out the value of each of a module's variables: a value
// given on the command line (set) wins, then the value saved for this
// machine, then the user's answer to ask, then the variable's default.
// Only the module's own variables are returned.
func ResolveVars(m *registry.Module, saved map[string]any, set map[string]string, ask Asker) (map[string]any, error) {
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
