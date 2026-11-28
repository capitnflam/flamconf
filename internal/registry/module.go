package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Platforms flamconf knows about, named as Go's runtime.GOOS reports them.
var Platforms = []string{"linux", "darwin", "windows"}

// IsPlatform reports whether p is a supported platform name.
func IsPlatform(p string) bool {
	for _, k := range Platforms {
		if k == p {
			return true
		}
	}
	return false
}

// File modes.
const (
	// ModeManaged files are symlinked on install, tracked, updated and removed by flamconf.
	ModeManaged = "managed"
	// ModeOnce files are copied only when missing and never tracked afterwards,
	// for user-owned files such as a .zshrc.user sourced by a managed .zshrc.
	ModeOnce = "once"
)

// Install methods: how a managed file reaches its destination.
const (
	// InstallLink installs a symlink to the registry file, or to the rendered
	// copy of a template. It is the default for managed files.
	InstallLink = "link"
	// InstallCopy installs a real copy, for software that does not handle
	// symlinks well. ModeOnce files are always copies.
	InstallCopy = "copy"
)

var moduleNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Module is one installable unit in a registry.
type Module struct {
	// Dir is the absolute path of the module folder.
	Dir         string `yaml:"-"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	// Platforms lists the OSes the module supports. Empty means all.
	Platforms []string            `yaml:"platforms"`
	Requires  []string            `yaml:"requires"`
	Variables map[string]Variable `yaml:"variables"`
	Files     []File              `yaml:"files"`
	// Tools lists the programs the module's files are for, such as nvim,
	// each the same on every platform or set per platform. `flamconf doctor`
	// reports the ones not found on PATH.
	Tools    []PerOS   `yaml:"tools"`
	Commands []Command `yaml:"commands"`
}

// Variable is a value a module's templates need, asked of the user on first install.
type Variable struct {
	Prompt  string `yaml:"prompt"`
	Default any    `yaml:"default"`
}

// File maps a source inside the module folder to a destination on the machine.
// A source that is a folder is installed as a whole tree.
type File struct {
	Src     string `yaml:"src"`
	Dest    PerOS  `yaml:"dest"`
	Mode    string `yaml:"mode"`
	Install string `yaml:"install"`
}

// EffectiveMode returns the file's mode, defaulting to ModeManaged.
func (f File) EffectiveMode() string {
	if f.Mode == "" {
		return ModeManaged
	}
	return f.Mode
}

// EffectiveInstall returns how the file is installed: InstallCopy for
// ModeOnce files, otherwise the file's install method, defaulting to
// InstallLink.
func (f File) EffectiveInstall() string {
	if f.EffectiveMode() == ModeOnce {
		return InstallCopy
	}
	if f.Install == "" {
		return InstallLink
	}
	return f.Install
}

// Command is a shell command the module suggests to the user. flamconf only
// prints it; it never runs it.
type Command struct {
	Description string `yaml:"description"`
	Run         PerOS  `yaml:"run"`
}

// ToolsFor returns the programs the module expects on goos.
func (m *Module) ToolsFor(goos string) []string {
	var out []string
	for _, t := range m.Tools {
		if name, ok := t.For(goos); ok {
			out = append(out, name)
		}
	}
	return out
}

// SupportsOS reports whether the module can be installed on goos.
func (m *Module) SupportsOS(goos string) bool {
	if len(m.Platforms) == 0 {
		return true
	}
	for _, p := range m.Platforms {
		if p == goos {
			return true
		}
	}
	return false
}

// SourcePath returns the absolute path of a file entry's source.
func (m *Module) SourcePath(f File) string {
	return filepath.Join(m.Dir, filepath.FromSlash(strings.TrimSuffix(f.Src, "/")))
}

func (m *Module) validate() []string {
	var p []string
	switch {
	case m.Name == "":
		p = append(p, "name is required")
	case !moduleNameRe.MatchString(m.Name):
		p = append(p, fmt.Sprintf("name %q must be lowercase letters, digits, '.', '_' or '-'", m.Name))
	}
	for _, plat := range m.Platforms {
		if !IsPlatform(plat) {
			p = append(p, fmt.Sprintf("unknown platform %q (expected one of %s)", plat, strings.Join(Platforms, ", ")))
		}
	}
	for _, dep := range m.Requires {
		if dep == m.Name {
			p = append(p, "module cannot require itself")
		}
	}
	for name, v := range m.Variables {
		if v.Prompt == "" {
			p = append(p, fmt.Sprintf("variables.%s: prompt is required", name))
		}
	}
	if len(m.Files) == 0 {
		p = append(p, "files: at least one file is required")
	}
	for i, f := range m.Files {
		where := fmt.Sprintf("files[%d]", i)
		p = append(p, m.validateFile(where, f)...)
	}
	for i, t := range m.Tools {
		where := fmt.Sprintf("tools[%d]", i)
		if t.IsZero() {
			p = append(p, where+": a program name is required")
		}
		p = append(p, t.validate(where)...)
	}
	for i, c := range m.Commands {
		where := fmt.Sprintf("commands[%d]", i)
		if c.Run.IsZero() {
			p = append(p, where+": run is required")
		}
		p = append(p, c.Run.validate(where+".run")...)
	}
	return p
}

func (m *Module) validateFile(where string, f File) []string {
	var p []string
	switch f.EffectiveMode() {
	case ModeManaged, ModeOnce:
	default:
		p = append(p, fmt.Sprintf("%s: unknown mode %q (expected %q or %q)", where, f.Mode, ModeManaged, ModeOnce))
	}
	switch f.Install {
	case "", InstallCopy:
	case InstallLink:
		if f.EffectiveMode() == ModeOnce {
			p = append(p, fmt.Sprintf("%s: install %q is not allowed with mode %q (once files are always copies)", where, InstallLink, ModeOnce))
		}
	default:
		p = append(p, fmt.Sprintf("%s: unknown install %q (expected %q or %q)", where, f.Install, InstallLink, InstallCopy))
	}
	if f.Dest.IsZero() {
		p = append(p, where+": dest is required")
	}
	p = append(p, f.Dest.validate(where+".dest")...)

	if f.Src == "" {
		return append(p, where+": src is required")
	}
	clean := filepath.Clean(filepath.FromSlash(f.Src))
	if filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return append(p, fmt.Sprintf("%s: src %q must stay inside the module folder", where, f.Src))
	}
	// A folder source is allowed in either mode: in "once" mode each file of the
	// tree is created only if missing.
	if _, err := os.Stat(m.SourcePath(f)); err != nil {
		return append(p, fmt.Sprintf("%s: src %q not found in module folder", where, f.Src))
	}
	return p
}

// PerOS is a value that is either the same on every platform (a YAML string)
// or set per platform (a YAML map keyed by platform). A platform missing from
// the map means "not on this platform".
type PerOS struct {
	All   string
	ByOS  map[string]string
	isSet bool
}

// UnmarshalYAML accepts a string or a platform-keyed map.
func (v *PerOS) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		v.All = n.Value
		v.isSet = n.Value != ""
		return nil
	case yaml.MappingNode:
		m := map[string]string{}
		if err := n.Decode(&m); err != nil {
			return err
		}
		v.ByOS = m
		v.isSet = len(m) > 0
		return nil
	default:
		return fmt.Errorf("line %d: expected a string or a map of platform to string", n.Line)
	}
}

// For returns the value for goos and whether the entry applies there.
func (v PerOS) For(goos string) (string, bool) {
	if v.ByOS == nil {
		return v.All, v.All != ""
	}
	s, ok := v.ByOS[goos]
	return s, ok && s != ""
}

// IsZero reports whether no value was given.
func (v PerOS) IsZero() bool { return !v.isSet }

func (v PerOS) validate(where string) []string {
	var p []string
	for k := range v.ByOS {
		if !IsPlatform(k) {
			p = append(p, fmt.Sprintf("%s: unknown platform %q (expected one of %s)", where, k, strings.Join(Platforms, ", ")))
		}
	}
	return p
}
