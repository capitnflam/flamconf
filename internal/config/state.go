package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// StateFileName is the file, inside the config folder, that records what
// flamconf installed. flamconf writes it; people should not need to.
const StateFileName = "state.yaml"

// State records the managed files flamconf installed, so it can update and
// remove them later and tell them apart from files it did not create.
type State struct {
	// Modules maps a module name to the managed files installed for it.
	Modules map[string][]InstalledFile `yaml:"modules,omitempty"`
}

// InstalledFile is one managed file flamconf installed.
type InstalledFile struct {
	// Dest is the absolute path of the installed file.
	Dest string `yaml:"dest"`
	// Install is "link" or "copy".
	Install string `yaml:"install"`
	// Target is what a link points to.
	Target string `yaml:"target,omitempty"`
	// SHA256 is the hex digest of a copy's content when flamconf wrote it,
	// to notice when someone edits the copy.
	SHA256 string `yaml:"sha256,omitempty"`
}

// Owner returns the module that installed dest and its record, if any.
func (s *State) Owner(dest string) (string, InstalledFile, bool) {
	for mod, files := range s.Modules {
		for _, f := range files {
			if f.Dest == dest {
				return mod, f, true
			}
		}
	}
	return "", InstalledFile{}, false
}

// LoadState reads the install state. A machine with nothing installed has
// an empty state.
func LoadState() (*State, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, StateFileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &State{Modules: map[string][]InstalledFile{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := yaml.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if s.Modules == nil {
		s.Modules = map[string][]InstalledFile{}
	}
	return &s, nil
}

// SaveState writes the install state, creating the config folder if needed.
func SaveState(s *State) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, StateFileName), data, 0o644)
}
