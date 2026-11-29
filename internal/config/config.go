// Package config reads and writes the per-machine flamconf configuration:
// which registry this machine uses, the modules chosen for it and the answers
// to their variables, and the state of the files flamconf installed. It lives
// outside the registry so one registry can serve many machines.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// EnvConfigDir overrides the default flamconf folder (used by tests and by
// people who keep flamconf's files somewhere else).
const EnvConfigDir = "FLAMCONF_CONFIG_DIR"

// FileName is the machine config file inside the config folder.
const FileName = "config.yaml"

// Config is the machine config.
type Config struct {
	// Registry is the base registry, set by `flamconf init`.
	Registry RegistryRef `yaml:"registry,omitempty"`
	// Layers are registries stacked on top of the base one, lowest first,
	// added by `flamconf layer add`. A module in a higher layer replaces the
	// module of the same name below it.
	Layers []RegistryRef `yaml:"layers,omitempty"`
	// Vars holds the answers to the registry's shared variables, which
	// modules list in uses, so each is asked once per machine.
	Vars map[string]any `yaml:"vars,omitempty"`
	// Modules are the modules installed on this machine, by name.
	Modules map[string]ModuleConfig `yaml:"modules,omitempty"`
	// Secrets says where this machine's secrets come from, besides the
	// secrets file and environment variables.
	Secrets SecretsConfig `yaml:"secrets,omitempty"`
}

// SecretsConfig configures how {{ secret "name" }} is looked up on this
// machine.
type SecretsConfig struct {
	// Command, if set, is run for a secret found neither in the environment
	// nor in the secrets file: the program and its arguments, with {name}
	// replaced by the secret's name (or the name added at the end if no
	// argument has {name}). Its output is the secret. It is never run
	// through a shell.
	Command []string `yaml:"command,omitempty"`
}

// SecretsFileName is the file, inside the config folder, holding secrets
// for templates as name: value pairs. Only its owner should read it.
const SecretsFileName = "secrets.yaml"

// ModuleConfig is this machine's settings for one installed module.
type ModuleConfig struct {
	// Vars holds the values of the module's variables, so they are asked once.
	Vars map[string]any `yaml:"vars,omitempty"`
}

// RegistryRef records where the registry came from and where it is on disk.
type RegistryRef struct {
	// Name is a layer's registry name, which `flamconf layer` commands
	// take. The base registry leaves it out.
	Name string `yaml:"name,omitempty"`
	// Source is what the user passed to `flamconf init`: a git URL or a local path.
	Source string `yaml:"source"`
	// Path is the local folder flamconf reads the registry from.
	Path string `yaml:"path"`
	// Git is true when Path is a clone flamconf manages.
	Git bool `yaml:"git,omitempty"`
	// Branch is the branch a git registry follows, if not its default one.
	Branch string `yaml:"branch,omitempty"`
}

// Dir returns the flamconf config folder.
func Dir() (string, error) {
	if d := os.Getenv(EnvConfigDir); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "flamconf"), nil
}

// RegistryCloneDir returns the folder a git registry is cloned into.
//
// Installed files are symlinks into the registry, so the clone lives in the
// config folder rather than a cache folder the OS or the user may clear.
func RegistryCloneDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "registry"), nil
}

// RegistryRefs returns the base registry and the layers on top of it,
// bottom first, or nothing when there is no base registry.
func (c *Config) RegistryRefs() []RegistryRef {
	if c.Registry.Path == "" {
		return nil
	}
	return append([]RegistryRef{c.Registry}, c.Layers...)
}

// LayersDir returns the folder git layers are cloned into, one folder each.
// Like the registry clone, it is in the config folder, not a cache folder.
func LayersDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "layers"), nil
}

// LayerCloneDir returns the folder a git layer named name is cloned into.
func LayerCloneDir(name string) (string, error) {
	dir, err := LayersDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, folderName(name)), nil
}

// folderName turns a registry name into a folder name that is safe on
// every OS: lowercase letters, digits, '.', '_' and '-', with anything
// else replaced by '-'.
func folderName(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	s := strings.Trim(b.String(), "-.")
	if s == "" {
		return "layer"
	}
	return s
}

// RenderedDir returns the folder rendered templates are written to.
// Installed templated files are symlinks to the rendered copies there.
func RenderedDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "rendered"), nil
}

// BackupsDir returns the folder that files moved out of the way by
// `install --backup` are kept in, until `flamconf restore` puts them back.
func BackupsDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "backups"), nil
}

// ErrNotInitialized means this machine has no config yet.
var ErrNotInitialized = errors.New("flamconf is not set up on this machine; run `flamconf init <registry>` or pass --registry")

// Load reads the machine config.
func Load() (*Config, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotInitialized
	}
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, FileName), err)
	}
	return &c, nil
}

// Save writes the machine config, creating the folder if needed.
func Save(c *Config) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, FileName), data, 0o644)
}
