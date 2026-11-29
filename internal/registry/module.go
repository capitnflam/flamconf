package registry

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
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

// Architectures flamconf knows about, named as Go's runtime.GOARCH reports
// them. A `when.arch` rule must name one of these, so a typo such as x86_64
// is caught instead of silently never matching.
var Architectures = []string{
	"386", "amd64", "arm", "arm64", "loong64", "mips", "mips64", "mips64le",
	"mipsle", "ppc64", "ppc64le", "riscv64", "s390x", "wasm",
}

// IsArch reports whether a is a known architecture name.
func IsArch(a string) bool {
	for _, k := range Architectures {
		if k == a {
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
	Dir string `yaml:"-"`
	// Root is the absolute path of the registry the module comes from:
	// with layered registries, the layer that provides it.
	Root string `yaml:"-"`
	// Layer is the name of the registry the module comes from.
	Layer string `yaml:"-"`
	// Overrides names the lower layers that also have a module of this
	// name, lowest first. This module replaces theirs as a whole.
	Overrides   []string `yaml:"-"`
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	// Platforms lists the OSes the module supports. Empty means all.
	Platforms []string            `yaml:"platforms"`
	Requires  []string            `yaml:"requires"`
	Variables map[string]Variable `yaml:"variables"`
	// Uses names the registry's shared variables the module's templates
	// read, as {{ .Vars.name }} like its own.
	Uses []string `yaml:"uses"`
	// Shared holds the registry's declaration of each variable in Uses,
	// filled in when the registry is loaded.
	Shared map[string]Variable `yaml:"-"`
	Files  []File              `yaml:"files"`
	// Tools lists the programs the module's files are for, such as nvim,
	// each the same on every platform or set per platform. `flamconf doctor`
	// reports the ones not found on PATH.
	Tools    []PerOS   `yaml:"tools"`
	Commands []Command `yaml:"commands"`
}

// Variable is a value a module's templates need, asked of the user on first
// install. See variable.go for its types and checks.
type Variable struct {
	Prompt string `yaml:"prompt"`
	// Type is VarString (the default), VarBool or VarInt. Answers are
	// converted to it, so templates get a real bool or int.
	Type string `yaml:"type"`
	// Choices, if set, are the only answers allowed.
	Choices []any `yaml:"choices"`
	// Pattern, if set, is a regular expression a string answer must match
	// as a whole.
	Pattern string `yaml:"pattern"`
	// Default is used when the answer is empty: a value, a template using
	// the machine's facts and env (a string holding "{{"), or a map of
	// either by platform.
	Default any `yaml:"default"`
}

// File maps a source inside the module folder to a destination on the machine.
// A source that is a folder is installed as a whole tree.
type File struct {
	Src     string `yaml:"src"`
	Dest    PerOS  `yaml:"dest"`
	Mode    string `yaml:"mode"`
	Install string `yaml:"install"`
	// When limits the entry to some platforms or CPU architectures.
	When When `yaml:"when"`
	// Ignore leaves files and folders out of a folder tree, on top of
	// DefaultIgnore.
	Ignore []string `yaml:"ignore"`
}

// When limits a file entry to the machines it matches. Each rule lists the
// values it accepts, and an empty rule accepts any value. An entry is
// installed only where every rule matches.
type When struct {
	OS   StringList `yaml:"os"`
	Arch StringList `yaml:"arch"`
}

// Matches reports whether a machine running goos on goarch meets every rule.
func (w When) Matches(goos, goarch string) bool {
	return w.OS.accepts(goos) && w.Arch.accepts(goarch)
}

// IsZero reports whether no rule was given.
func (w When) IsZero() bool { return len(w.OS) == 0 && len(w.Arch) == 0 }

// String describes the rules, such as "os darwin, arch arm64".
func (w When) String() string {
	var parts []string
	if len(w.OS) > 0 {
		parts = append(parts, "os "+strings.Join(w.OS, "/"))
	}
	if len(w.Arch) > 0 {
		parts = append(parts, "arch "+strings.Join(w.Arch, "/"))
	}
	return strings.Join(parts, ", ")
}

func (w When) validate(where string) []string {
	var p []string
	for _, o := range w.OS {
		if !IsPlatform(o) {
			p = append(p, fmt.Sprintf("%s.os: unknown platform %q (expected one of %s)", where, o, strings.Join(Platforms, ", ")))
		}
	}
	for _, a := range w.Arch {
		if !IsArch(a) {
			p = append(p, fmt.Sprintf("%s.arch: unknown architecture %q (expected Go's name, such as amd64 or arm64)", where, a))
		}
	}
	return p
}

// StringList is a list of strings, written in YAML as a list or as a single
// string.
type StringList []string

// UnmarshalYAML accepts a string or a list of strings.
func (l *StringList) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Value == "" {
			*l = nil
		} else {
			*l = StringList{n.Value}
		}
		return nil
	case yaml.SequenceNode:
		var s []string
		if err := n.Decode(&s); err != nil {
			return err
		}
		*l = s
		return nil
	default:
		return fmt.Errorf("line %d: expected a string or a list of strings", n.Line)
	}
}

func (l StringList) accepts(v string) bool {
	if len(l) == 0 {
		return true
	}
	for _, s := range l {
		if s == v {
			return true
		}
	}
	return false
}

// DestFor returns the entry's destination on a machine running goos on
// goarch, and whether the entry is installed there at all: its dest must
// have a value for goos and its when rules must match.
func (f File) DestFor(goos, goarch string) (string, bool) {
	if !f.When.Matches(goos, goarch) {
		return "", false
	}
	return f.Dest.For(goos)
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
	// Run is the command, the same everywhere or by platform. On Linux, a
	// key can also name a distribution, as linux/arch or linux/debian.
	Run PerOS `yaml:"run"`
}

// RunFor returns the command for goos. On Linux, distros are the machine's
// distribution and those it is like (os-release ID, then ID_LIKE): the
// first with a linux/<distro> key wins, then plain linux.
func (c Command) RunFor(goos string, distros []string) (string, bool) {
	if c.Run.ByOS != nil && goos == "linux" {
		for _, d := range distros {
			if d == "" {
				continue
			}
			if run, ok := c.Run.ByOS["linux/"+d]; ok && run != "" {
				return run, true
			}
		}
	}
	return c.Run.For(goos)
}

var distroRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// validateRun checks a command's run map, which takes linux/<distro> keys
// besides platforms.
func validateRun(v PerOS, where string) []string {
	keys := make([]string, 0, len(v.ByOS))
	for k := range v.ByOS {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var p []string
	for _, k := range keys {
		if d, ok := strings.CutPrefix(k, "linux/"); ok {
			if !distroRe.MatchString(d) {
				p = append(p, fmt.Sprintf("%s: %q: a distribution is named as in /etc/os-release, such as linux/debian", where, k))
			}
			continue
		}
		if !IsPlatform(k) {
			p = append(p, fmt.Sprintf("%s: unknown platform %q (expected one of %s, or linux/<distribution>)", where, k, strings.Join(Platforms, ", ")))
		}
	}
	return p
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

// CheckInside makes sure the registry file at path, once its links are
// followed, is inside the registry the module comes from. A link in a
// registry may point to another file of that registry, but not out of it:
// installing would then copy or link a file from anywhere on the machine,
// such as a key in ~/.ssh, and save and edit would write to it.
func (m *Module) CheckInside(path string) error {
	root := m.Root
	if root == "" {
		root = m.Dir
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(realRoot, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("%s links outside the registry, to %s", path, real)
	}
	return nil
}

// SourceFiles returns the registry files of the entries the module installs
// on goos and goarch, as absolute paths in the order of module.yaml, with
// the regular files inside a folder tree in name order. A file shared by
// several entries is listed once.
func (m *Module) SourceFiles(goos, goarch string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, f := range m.Files {
		if _, ok := f.DestFor(goos, goarch); !ok {
			continue
		}
		src := m.SourcePath(f)
		info, err := os.Stat(src)
		if err != nil {
			return nil, err
		}
		if err := m.CheckInside(src); err != nil {
			return nil, err
		}
		if !info.IsDir() {
			add(src)
			continue
		}
		err = m.WalkTree(f, src, func(path, _ string, _ fs.FileInfo) error {
			add(path)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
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
	for _, name := range sortedNames(m.Variables) {
		p = append(p, m.Variables[name].validate("variables."+name)...)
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
		p = append(p, validateRun(c.Run, where+".run")...)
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
	p = append(p, f.When.validate(where+".when")...)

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
	info, err := os.Stat(m.SourcePath(f))
	if err != nil {
		return append(p, fmt.Sprintf("%s: src %q not found in module folder", where, f.Src))
	}
	return append(p, validateIgnore(where, f, info.IsDir())...)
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
