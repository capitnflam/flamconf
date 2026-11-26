// Package render fills in templates and destination paths with a machine's
// facts and a module's variables.
//
// Templates use Go's text/template. The data they see is a Data value:
//
//	{{ .OS }} {{ .Arch }} {{ .Hostname }} {{ .User }} {{ .Home }}
//	{{ .Module }} {{ .Vars.editor }} {{ env "LOCALAPPDATA" }}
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
	"runtime"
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
}

// MachineFacts gathers the facts of this machine, reported as running goos.
func MachineFacts(goos string) (Facts, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Facts{}, fmt.Errorf("finding your home folder: %w", err)
	}
	host, err := os.Hostname()
	if err != nil {
		host = ""
	}
	return Facts{
		OS:       goos,
		Arch:     runtime.GOARCH,
		Hostname: host,
		User:     userName(),
		Home:     home,
	}, nil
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
}

var funcs = template.FuncMap{
	"env": os.Getenv,
}

// destFuncs is funcs with a strict env: in a destination, an unset variable
// would silently turn "{{ env "X" }}/nvim" into "/nvim".
var destFuncs = template.FuncMap{
	"env": func(name string) (string, error) {
		if v := os.Getenv(name); v != "" {
			return v, nil
		}
		return "", fmt.Errorf("environment variable %s is not set", name)
	},
}

// Text renders a template. name is used in error messages.
func Text(name, text string, data Data) ([]byte, error) {
	return execute(name, text, data, funcs)
}

func execute(name, text string, data Data, fm template.FuncMap) ([]byte, error) {
	if data.Vars == nil {
		data.Vars = map[string]any{}
	}
	t, err := template.New(name).Funcs(fm).Option("missingkey=error").Parse(text)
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
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Text(filepath.Base(path), string(text), data)
}

// Dest turns a destination from module.yaml into an absolute path on this
// machine: it renders it as a template, expands a leading "~" to data.Home,
// and converts slashes to the platform separator. Unlike in file templates,
// env fails on a variable that is not set.
func Dest(raw string, data Data) (string, error) {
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
