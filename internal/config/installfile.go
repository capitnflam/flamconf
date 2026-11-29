package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// InstallFile is a file the user writes to say which modules a machine gets
// and, optionally, the answers to their variables, so the same setup can be
// installed again, here or on another machine. Variables it leaves out are
// asked as usual.
//
// Profiles let one file serve several kinds of machine: each adds modules
// and answers on top of the top-level ones, and is picked by name or by the
// machine's hostname. A machine can use several.
//
//	modules:
//	  git:
//	    vars:
//	      email: me@example.com
//	  nvim:
//	profiles:
//	  work:
//	    hosts: [WORK-LAPTOP, build-*]
//	    modules:
//	      git:
//	        vars:
//	          email: me@work.example.com
type InstallFile struct {
	// Vars answers the registry's shared variables, which modules list in
	// uses.
	Vars map[string]any `yaml:"vars"`
	// Modules maps a module name to its answers. A module with nothing to
	// answer can be listed with an empty value. Every machine gets them.
	Modules map[string]ModuleConfig `yaml:"modules"`
	// Profiles maps a profile name to the modules it adds.
	Profiles map[string]Profile `yaml:"profiles"`
}

// Profile is a set of modules and answers for one kind of machine.
type Profile struct {
	// Hosts are hostname patterns (`*` and `?` wildcards, any case) that pick
	// this profile when no profile is named.
	Hosts []string `yaml:"hosts"`
	// Vars answers shared variables, replacing the top-level answers.
	Vars map[string]any `yaml:"vars"`
	// Modules are installed along with the file's top-level modules. An
	// answer here replaces the top-level answer to the same variable.
	Modules map[string]ModuleConfig `yaml:"modules"`
}

// Selection is what an install file gives one machine.
type Selection struct {
	// Profiles are the profiles used, in the order they were applied, or
	// none.
	Profiles []UsedProfile
	// Modules are the top-level modules merged with the profiles'.
	Modules map[string]ModuleConfig
	// Vars are the answers to shared variables, the profiles' on top of
	// the top-level ones.
	Vars map[string]any
}

// UsedProfile is a profile a selection applied.
type UsedProfile struct {
	Name string
	// Host is the hostname pattern that picked the profile, or "" if it was
	// named.
	Host string
}

// ModuleNames returns the selection's module names, sorted.
func (s *Selection) ModuleNames() []string {
	return sortedKeys(s.Modules)
}

// ProfileNames returns the file's profile names, sorted.
func (f *InstallFile) ProfileNames() []string {
	return sortedKeys(f.Profiles)
}

// Select picks the modules and answers for a machine: the top-level ones,
// then each profile's on top.
//
// Named profiles are applied in the order given, so a later one's answer to
// a variable replaces an earlier one's. With none named, every profile whose
// hosts match hostname is applied; as nothing says which of them comes
// first, two of them answering the same variable differently is an error
// (naming them with --profile settles the order). Ending with no modules is
// an error too.
func (f *InstallFile) Select(profiles []string, hostname string) (*Selection, error) {
	sel := &Selection{}
	if len(profiles) > 0 {
		seen := map[string]bool{}
		for _, name := range profiles {
			if _, ok := f.Profiles[name]; !ok {
				if len(f.Profiles) == 0 {
					return nil, fmt.Errorf("no profile %q: the file has no profiles", name)
				}
				return nil, fmt.Errorf("no profile %q; the file has %s", name, strings.Join(f.ProfileNames(), ", "))
			}
			if seen[name] {
				return nil, fmt.Errorf("profile %s is named twice", name)
			}
			seen[name] = true
			sel.Profiles = append(sel.Profiles, UsedProfile{Name: name})
		}
	} else {
		for _, name := range f.ProfileNames() {
			if host, ok := f.Profiles[name].matches(hostname); ok {
				sel.Profiles = append(sel.Profiles, UsedProfile{Name: name, Host: host})
			}
		}
		if err := f.checkConflicts(sel.Profiles, hostname); err != nil {
			return nil, err
		}
	}

	sel.Vars = copyVars(f.Vars)
	for _, p := range sel.Profiles {
		for k, v := range f.Profiles[p.Name].Vars {
			if sel.Vars == nil {
				sel.Vars = map[string]any{}
			}
			sel.Vars[k] = v
		}
	}
	sel.Modules = map[string]ModuleConfig{}
	for name, mc := range f.Modules {
		sel.Modules[name] = ModuleConfig{Vars: copyVars(mc.Vars)}
	}
	for _, p := range sel.Profiles {
		for name, mc := range f.Profiles[p.Name].Modules {
			merged := sel.Modules[name]
			if merged.Vars == nil && len(mc.Vars) > 0 {
				merged.Vars = map[string]any{}
			}
			for k, v := range mc.Vars {
				merged.Vars[k] = v
			}
			sel.Modules[name] = merged
		}
	}
	if len(sel.Modules) == 0 {
		if len(f.Profiles) > 0 {
			return nil, fmt.Errorf("no profile matches host %q and the file lists no modules for every machine; pick one with --profile (%s)", hostname, strings.Join(f.ProfileNames(), ", "))
		}
		return nil, errors.New("no modules listed")
	}
	return sel, nil
}

// checkConflicts makes sure no two of the profiles a hostname matched answer
// the same variable differently.
func (f *InstallFile) checkConflicts(used []UsedProfile, hostname string) error {
	type answer struct {
		profile string
		value   any
	}
	answers := map[string]answer{} // by module.variable
	for _, p := range used {
		vars := f.Profiles[p.Name].Vars
		for _, v := range sortedKeys(vars) {
			prev, ok := answers[v]
			if !ok {
				answers[v] = answer{p.Name, vars[v]}
				continue
			}
			if fmt.Sprint(prev.value) != fmt.Sprint(vars[v]) {
				return fmt.Errorf("host %q matches profiles %s and %s, which answer %s differently; pick their order with --profile %s,%s (the last one wins)",
					hostname, prev.profile, p.Name, v, prev.profile, p.Name)
			}
		}
		mods := f.Profiles[p.Name].Modules
		for _, mod := range sortedKeys(mods) {
			for _, v := range sortedKeys(mods[mod].Vars) {
				key, value := mod+"."+v, mods[mod].Vars[v]
				prev, ok := answers[key]
				if !ok {
					answers[key] = answer{p.Name, value}
					continue
				}
				if fmt.Sprint(prev.value) != fmt.Sprint(value) {
					return fmt.Errorf("host %q matches profiles %s and %s, which answer %s differently; pick their order with --profile %s,%s (the last one wins)",
						hostname, prev.profile, p.Name, key, prev.profile, p.Name)
				}
			}
		}
	}
	return nil
}

// matches reports whether hostname, or its first label (before any dot),
// matches one of the profile's host patterns, ignoring case, and which one.
func (p Profile) matches(hostname string) (string, bool) {
	if hostname == "" {
		return "", false
	}
	host := strings.ToLower(hostname)
	short, _, _ := strings.Cut(host, ".")
	for _, pattern := range p.Hosts {
		lp := strings.ToLower(pattern)
		for _, h := range []string{host, short} {
			if ok, _ := path.Match(lp, h); ok {
				return pattern, true
			}
		}
	}
	return "", false
}

// LoadInstallFile reads an install file. Unknown fields are an error, so a
// typo doesn't silently drop an answer, and so is a variable whose value is a
// list or a map, a profile with no modules, or a malformed host pattern.
func LoadInstallFile(file string) (*InstallFile, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var f InstallFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s: file is empty", file)
		}
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if len(f.Modules) == 0 && len(f.Profiles) == 0 {
		return nil, fmt.Errorf("%s: no modules listed", file)
	}
	if err := checkModules(f.Modules, ""); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if err := checkVars(f.Vars, ""); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	for _, name := range f.ProfileNames() {
		p := f.Profiles[name]
		if len(p.Modules) == 0 && len(p.Vars) == 0 {
			return nil, fmt.Errorf("%s: profile %s lists no modules or vars", file, name)
		}
		if err := checkVars(p.Vars, "profile "+name+": "); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		for _, h := range p.Hosts {
			if _, err := path.Match(strings.ToLower(h), ""); err != nil || h == "" {
				return nil, fmt.Errorf("%s: profile %s: bad host pattern %q", file, name, h)
			}
		}
		if err := checkModules(p.Modules, "profile "+name+": "); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	return &f, nil
}

// checkModules makes sure each answer is a single value.
func checkModules(mods map[string]ModuleConfig, where string) error {
	for _, mod := range sortedKeys(mods) {
		if err := checkVars(mods[mod].Vars, where+mod+" "); err != nil {
			return err
		}
	}
	return nil
}

// checkVars makes sure each answer is a single value. where prefixes the
// error, such as "profile work: git ".
func checkVars(vars map[string]any, where string) error {
	if where == "" || strings.HasSuffix(where, ": ") {
		where += "shared "
	}
	for _, n := range sortedKeys(vars) {
		switch vars[n].(type) {
		case map[string]any, []any:
			return fmt.Errorf("%svariable %q must be a single value, not a list or map", where, n)
		case nil:
			return fmt.Errorf("%svariable %q has no value; leave it out to be asked", where, n)
		}
	}
	return nil
}

func copyVars(vars map[string]any) map[string]any {
	if vars == nil {
		return nil
	}
	out := make(map[string]any, len(vars))
	for k, v := range vars {
		out[k] = v
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Export returns an install file that sets up another machine like this
// one: the installed modules, with their answers and the shared answers.
// Answers for which keep returns false, such as those equal to the
// variable's default, are left out (module is "" for a shared answer).
func (c *Config) Export(keep func(module, name string, value any) bool) *InstallFile {
	f := &InstallFile{Modules: map[string]ModuleConfig{}}
	for _, n := range sortedKeys(c.Vars) {
		if keep("", n, c.Vars[n]) {
			if f.Vars == nil {
				f.Vars = map[string]any{}
			}
			f.Vars[n] = c.Vars[n]
		}
	}
	for _, mod := range sortedKeys(c.Modules) {
		mc := ModuleConfig{}
		for _, n := range sortedKeys(c.Modules[mod].Vars) {
			v := c.Modules[mod].Vars[n]
			if keep(mod, n, v) {
				if mc.Vars == nil {
					mc.Vars = map[string]any{}
				}
				mc.Vars[n] = v
			}
		}
		f.Modules[mod] = mc
	}
	return f
}

// Marshal writes the install file as YAML, as LoadInstallFile reads it. A
// module with no answers is written as `name:`.
func (f *InstallFile) Marshal() ([]byte, error) {
	type module struct {
		Vars map[string]any `yaml:"vars,omitempty"`
	}
	out := struct {
		Vars    map[string]any `yaml:"vars,omitempty"`
		Modules map[string]any `yaml:"modules"`
	}{Vars: f.Vars, Modules: map[string]any{}}
	for name, mc := range f.Modules {
		if len(mc.Vars) == 0 {
			out.Modules[name] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
			continue
		}
		out.Modules[name] = module{Vars: mc.Vars}
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(out); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
