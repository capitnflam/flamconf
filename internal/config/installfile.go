package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"

	"gopkg.in/yaml.v3"
)

// InstallFile is a file the user writes to say which modules a machine gets
// and, optionally, the answers to their variables, so the same setup can be
// installed again, here or on another machine. Variables it leaves out are
// asked as usual.
//
//	modules:
//	  git:
//	    vars:
//	      email: me@example.com
//	  nvim:
type InstallFile struct {
	// Modules maps a module name to its answers. A module with nothing to
	// answer can be listed with an empty value.
	Modules map[string]ModuleConfig `yaml:"modules"`
}

// ModuleNames returns the file's module names, sorted.
func (f *InstallFile) ModuleNames() []string {
	names := make([]string, 0, len(f.Modules))
	for n := range f.Modules {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// LoadInstallFile reads an install file. Unknown fields are an error, so a
// typo doesn't silently drop an answer, and so is a variable whose value is a
// list or a map.
func LoadInstallFile(path string) (*InstallFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f InstallFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s: file is empty", path)
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(f.Modules) == 0 {
		return nil, fmt.Errorf("%s: no modules listed", path)
	}
	for _, mod := range f.ModuleNames() {
		vars := f.Modules[mod].Vars
		names := make([]string, 0, len(vars))
		for n := range vars {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			switch vars[n].(type) {
			case map[string]any, []any:
				return nil, fmt.Errorf("%s: %s variable %q must be a single value, not a list or map", path, mod, n)
			case nil:
				return nil, fmt.Errorf("%s: %s variable %q has no value; leave it out to be asked", path, mod, n)
			}
		}
	}
	return &f, nil
}
