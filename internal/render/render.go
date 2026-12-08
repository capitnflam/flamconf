// Package render fills in templates and destination paths with a machine's
// facts and a module's variables.
//
// Templates use Go's text/template. The data they see is a Data value:
//
//	{{ .OS }} {{ .Arch }} {{ .Hostname }} {{ .User }} {{ .Home }}
//	{{ .ConfigDir }} {{ .Distro }} {{ .DistroLike }}
//	{{ .Module }} {{ .Vars.editor }} {{ env "LOCALAPPDATA" }}
//	{{ .Vars.name | lower }} {{ include "shared/header.tmpl" . }}
//
// A reference to a variable the module does not define is an error, so a
// typo in a template stops the install instead of writing "<no value>".
package render

import (
	"bytes"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
)

// TemplateSuffix marks registry files that are rendered before install.
const TemplateSuffix = ".tmpl"

// IsTemplate reports whether a registry file name is a template.
func IsTemplate(name string) bool { return strings.HasSuffix(name, TemplateSuffix) }

// Facts describe the machine flamconf runs on.
type Facts struct {
	// OS is the platform, named as Go's runtime.GOOS reports it.
	OS string
	// Arch is the CPU architecture, named as Go's runtime.GOARCH reports it.
	Arch     string
	Hostname string
	// User is the login name, without any Windows domain prefix.
	User string
	// Home is the user's home folder; "~" in destinations expands to it.
	Home string
	// ConfigDir is the folder where programs keep their settings on OS:
	// $XDG_CONFIG_HOME or ~/.config on Linux, ~/Library/Application Support
	// on macOS, %AppData% on Windows.
	ConfigDir string
	// Distro is the Linux distribution's ID from /etc/os-release, such as
	// "ubuntu" or "arch", and DistroLike the IDs it is like (ID_LIKE, such
	// as ["debian"]). Both are empty on other platforms.
	Distro     string
	DistroLike []string
}

// MachineFacts gathers the facts of this machine, reported as running goos
// on goarch.
func MachineFacts(goos, goarch string) (Facts, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Facts{}, fmt.Errorf("finding your home folder: %w", err)
	}
	host, err := os.Hostname()
	if err != nil {
		host = ""
	}
	f := Facts{
		OS:        goos,
		Arch:      goarch,
		Hostname:  host,
		User:      userName(),
		Home:      home,
		ConfigDir: ConfigDirFor(goos, home, os.Getenv),
	}
	if goos == "linux" {
		f.Distro, f.DistroLike = readOSRelease(osReleasePaths)
	}
	return f, nil
}

// ConfigDirFor returns the folder programs keep their settings in on goos,
// for a user whose home folder is home. It follows os.UserConfigDir, but for
// any platform, so `--os` previews work.
func ConfigDirFor(goos, home string, getenv func(string) string) string {
	switch goos {
	case "windows":
		if d := getenv("APPDATA"); d != "" {
			return d
		}
		return filepath.Join(home, "AppData", "Roaming")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support")
	default:
		if d := getenv("XDG_CONFIG_HOME"); d != "" && filepath.IsAbs(d) {
			return d
		}
		return filepath.Join(home, ".config")
	}
}

// osReleasePaths are where Linux keeps os-release, in the order to look.
var osReleasePaths = []string{"/etc/os-release", "/usr/lib/os-release"}

// readOSRelease reads ID and ID_LIKE from the first os-release file found,
// or nothing if there is none.
func readOSRelease(paths []string) (id string, like []string) {
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				continue
			}
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			switch k {
			case "ID":
				id = strings.ToLower(v)
			case "ID_LIKE":
				like = strings.Fields(strings.ToLower(v))
			}
		}
		return id, like
	}
	return "", nil
}

func userName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		name := u.Username
		if i := strings.LastIndex(name, `\`); i >= 0 {
			name = name[i+1:] // DOMAIN\name on Windows
		}
		return name
	}
	for _, k := range []string{"USER", "USERNAME"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

// Data is what a template sees: the machine facts, the module name and the
// module's variable values.
type Data struct {
	Facts
	Module string
	Vars   map[string]any
	// Secrets looks up the secrets of {{ secret "name" }}. Templates can't
	// read it directly. Nil means no secrets are available.
	Secrets SecretFunc
	// IncludeRoot is the registry folder {{ include "path" . }} reads
	// templates from: the layer the module comes from. Empty means include
	// isn't available.
	IncludeRoot string
}

// SecretFunc returns the value of the named secret.
type SecretFunc func(name string) (string, error)

// SecretEnvPrefix starts the environment variables that hold secrets (see
// package secrets). env refuses them: a secret is read with secret, so the
// file holding it is kept private.
const SecretEnvPrefix = "FLAMCONF_SECRET_"

// envValue reads the environment variable name for env, refusing the
// variables that hold secrets. Windows names ignore case, so the check does.
func envValue(name string) (string, error) {
	if strings.HasPrefix(strings.ToUpper(name), SecretEnvPrefix) {
		return "", fmt.Errorf("env %q: %s* variables hold secrets, read them with {{ secret \"name\" }}", name, SecretEnvPrefix)
	}
	return os.Getenv(name), nil
}

var funcs = template.FuncMap{
	"env": envValue,
}

// helpers are the string functions every template, destination and
// default has. Their last argument is the value they work on, so they
// read well in pipelines: {{ .Vars.name | lower }}, {{ .X | default "y" }}.
var helpers = template.FuncMap{
	"lower":     strings.ToLower,
	"upper":     strings.ToUpper,
	"trim":      strings.TrimSpace,
	"replace":   func(old, new, s string) string { return strings.ReplaceAll(s, old, new) },
	"split":     func(sep, s string) []string { return strings.Split(s, sep) },
	"join":      join,
	"contains":  func(sub, s string) bool { return strings.Contains(s, sub) },
	"hasPrefix": func(prefix, s string) bool { return strings.HasPrefix(s, prefix) },
	"hasSuffix": func(suffix, s string) bool { return strings.HasSuffix(s, suffix) },
	"default":   defaultValue,
	"quote":     func(v any) string { return strconv.Quote(fmt.Sprint(v)) },
}

// join joins a list's items, of any type, with sep.
func join(sep string, list any) (string, error) {
	switch l := list.(type) {
	case []string:
		return strings.Join(l, sep), nil
	case []any:
		parts := make([]string, len(l))
		for i, v := range l {
			parts[i] = fmt.Sprint(v)
		}
		return strings.Join(parts, sep), nil
	default:
		return "", fmt.Errorf("join: %v is not a list", list)
	}
}

// defaultValue returns v, or def when v is empty: nil, "", false, 0 or an
// empty list.
func defaultValue(def, v any) any {
	switch x := v.(type) {
	case nil:
		return def
	case string:
		if x == "" {
			return def
		}
	case bool:
		if !x {
			return def
		}
	case int:
		if x == 0 {
			return def
		}
	case []string:
		if len(x) == 0 {
			return def
		}
	case []any:
		if len(x) == 0 {
			return def
		}
	}
	return v
}

// withHelpers returns fm with the helpers added.
func withHelpers(fm template.FuncMap) template.FuncMap {
	out := template.FuncMap{}
	for k, v := range helpers {
		out[k] = v
	}
	for k, v := range fm {
		out[k] = v
	}
	return out
}

// maxIncludeDepth stops an include that includes itself.
const maxIncludeDepth = 10

// destFuncs is funcs with a strict env: in a destination, an unset variable
// would silently turn "{{ env "X" }}/nvim" into "/nvim".
var destFuncs = template.FuncMap{
	"env": func(name string) (string, error) {
		v, err := envValue(name)
		if err != nil {
			return "", err
		}
		if v != "" {
			return v, nil
		}
		return "", fmt.Errorf("environment variable %s is not set", name)
	},
}

// Text renders a template. name is used in error messages.
func Text(name, text string, data Data) ([]byte, error) {
	out, _, err := TextWithSecrets(name, text, data)
	return out, err
}

// TextWithSecrets renders a template like Text, and reports whether it used
// a secret, so whatever holds the output can be kept private. A value read
// with env counts as a secret: environment variables often hold tokens, and
// flamconf can't tell which.
func TextWithSecrets(name, text string, data Data) (out []byte, usedSecret bool, err error) {
	lookup := data.Secrets
	data.Secrets = nil // only through the secret function
	fm := template.FuncMap{}
	for k, v := range funcs {
		fm[k] = v
	}
	fm["env"] = func(name string) (string, error) {
		v, err := envValue(name)
		if v != "" {
			usedSecret = true
		}
		return v, err
	}
	fm["secret"] = func(name string) (string, error) {
		usedSecret = true
		if lookup == nil {
			return "", fmt.Errorf("secret %q: no secrets are available here", name)
		}
		return lookup(name)
	}
	depth := 0
	fm["include"] = func(path string, dot any) (string, error) {
		if data.IncludeRoot == "" {
			return "", fmt.Errorf("include %q: not available here", path)
		}
		if depth >= maxIncludeDepth {
			return "", fmt.Errorf("include %q: more than %d includes deep; does a template include itself?", path, maxIncludeDepth)
		}
		full, err := IncludePath(data.IncludeRoot, path)
		if err != nil {
			return "", err
		}
		text, err := os.ReadFile(full)
		if err != nil {
			return "", fmt.Errorf("include %q: %w", path, err)
		}
		t, err := template.New(path).Funcs(withHelpers(fm)).Option("missingkey=error").Parse(string(text))
		if err != nil {
			return "", err
		}
		depth++
		defer func() { depth-- }()
		var buf bytes.Buffer
		if err := t.Execute(&buf, dot); err != nil {
			return "", err
		}
		return buf.String(), nil
	}
	out, err = execute(name, text, data, fm)
	return out, usedSecret, err
}

// IncludePath returns where {{ include "path" . }} reads from: path, with
// slashes, inside root once links are followed. A path that leads out of
// root is an error, as a registry file that links out of the registry is.
func IncludePath(root, path string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(path))
	// A rooted path ("/etc/x", "\x") or one with a drive ("C:/x") is never
	// registry-relative, on any OS: the registry has to work on all of them.
	if path == "" || strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`) || hasDrive(path) ||
		filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" ||
		clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("include %q: the path must be inside the registry, with / between folders", path)
	}
	full := filepath.Join(root, clean)
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", fmt.Errorf("include %q: %w", path, err)
	}
	rel, err := filepath.Rel(realRoot, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("include %q links outside the registry, to %s", path, real)
	}
	return full, nil
}

// hasDrive reports whether path starts with a Windows drive, such as "C:".
func hasDrive(path string) bool {
	return len(path) >= 2 && path[1] == ':' &&
		('a' <= path[0] && path[0] <= 'z' || 'A' <= path[0] && path[0] <= 'Z')
}

func execute(name, text string, data Data, fm template.FuncMap) ([]byte, error) {
	if data.Vars == nil {
		data.Vars = map[string]any{}
	}
	t, err := template.New(name).Funcs(withHelpers(fm)).Option("missingkey=error").Parse(text)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// File renders the template file at path.
func File(path string, data Data) ([]byte, error) {
	out, _, err := FileWithSecrets(path, data)
	return out, err
}

// FileWithSecrets renders the template file at path, and reports whether
// it used a secret.
func FileWithSecrets(path string, data Data) ([]byte, bool, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, false, err
	}
	return TextWithSecrets(filepath.Base(path), string(text), data)
}

// Dest turns a destination from module.yaml into an absolute path on this
// machine: it renders it as a template, expands a leading "~" to data.Home,
// and converts slashes to the platform separator. Unlike in file templates,
// env fails on a variable that is not set.
func Dest(raw string, data Data) (string, error) {
	data.Secrets = nil // a path is printed and saved, so it can't hold a secret
	out, err := execute("dest", raw, data, destFuncs)
	if err != nil {
		return "", fmt.Errorf("dest %q: %w", raw, err)
	}
	p := filepath.FromSlash(string(out))
	if p == "~" || strings.HasPrefix(p, "~"+string(filepath.Separator)) {
		if data.Home == "" {
			return "", fmt.Errorf("dest %q: no home folder to expand ~ to", raw)
		}
		p = filepath.Join(data.Home, p[1:])
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("dest %q must be an absolute path or start with ~ (got %q)", raw, p)
	}
	return filepath.Clean(p), nil
}
