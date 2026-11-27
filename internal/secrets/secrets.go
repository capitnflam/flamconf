// Package secrets looks up the secrets templates ask for with
// {{ secret "name" }}. Secrets never live in the registry: they come from
// this machine's environment, a private secrets file in flamconf's config
// folder, or a command the machine config names (such as a password
// manager's CLI), in that order.
package secrets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// EnvPrefix starts the environment variable that holds a secret: secret
// "github.token" is FLAMCONF_SECRET_GITHUB_TOKEN.
const EnvPrefix = "FLAMCONF_SECRET_"

// Placeholder is replaced by the secret's name in Source.Command.
const Placeholder = "{name}"

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// Source finds secrets. The zero value finds none.
type Source struct {
	// Getenv reads the environment; nil means no environment.
	Getenv func(string) string
	// File holds the secrets file's values.
	File map[string]string
	// FilePath is where File was read from, for messages.
	FilePath string
	// Command is run for a secret found nowhere else (see
	// config.SecretsConfig).
	Command []string
	// Stdin and Stderr are given to Command, so a password manager can ask
	// to unlock.
	Stdin  io.Reader
	Stderr io.Writer

	cache map[string]string
}

// EnvName returns the environment variable that holds the named secret.
func EnvName(name string) string {
	r := strings.NewReplacer(".", "_", "-", "_")
	return EnvPrefix + strings.ToUpper(r.Replace(name))
}

// Lookup returns the named secret.
func (s *Source) Lookup(name string) (string, error) {
	if !nameRe.MatchString(name) {
		return "", fmt.Errorf("secret %q: a name is letters, digits, '.', '_' and '-'", name)
	}
	if v, ok := s.cache[name]; ok {
		return v, nil
	}
	v, err := s.find(name)
	if err != nil {
		return "", err
	}
	if s.cache == nil {
		s.cache = map[string]string{}
	}
	s.cache[name] = v
	return v, nil
}

func (s *Source) find(name string) (string, error) {
	if s.Getenv != nil {
		if v := s.Getenv(EnvName(name)); v != "" {
			return v, nil
		}
	}
	if v, ok := s.File[name]; ok {
		return v, nil
	}
	if len(s.Command) > 0 {
		return s.run(name)
	}
	where := "set " + EnvName(name)
	if s.FilePath != "" {
		where += ", add it to " + s.FilePath
	}
	return "", fmt.Errorf("secret %q not found: %s, or set secrets.command in the machine config", name, where)
}

func (s *Source) run(name string) (string, error) {
	args := make([]string, 0, len(s.Command)+1)
	placed := false
	for _, a := range s.Command {
		if strings.Contains(a, Placeholder) {
			placed = true
			a = strings.ReplaceAll(a, Placeholder, name)
		}
		args = append(args, a)
	}
	if !placed {
		args = append(args, name)
	}
	cmd := exec.Command(args[0], args[1:]...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stdin, cmd.Stderr = &out, s.Stdin, s.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("secret %q: %s failed: %w", name, args[0], err)
	}
	v := strings.TrimSuffix(out.String(), "\n")
	return strings.TrimSuffix(v, "\r"), nil
}

// LoadFile reads a secrets file of name: value pairs. A missing file holds
// no secrets. Unless goos is windows, a file other users can read is
// refused, as ssh does with keys.
func LoadFile(path, goos string) (map[string]string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if goos != "windows" && info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s can be read by other users; run `chmod 600 %s`", path, path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	out := map[string]string{}
	for k, v := range raw {
		switch v.(type) {
		case map[string]any, []any, nil:
			return nil, fmt.Errorf("%s: %s: a secret must be a single value", filepath.Base(path), k)
		}
		if !nameRe.MatchString(k) {
			return nil, fmt.Errorf("%s: %q: a name is letters, digits, '.', '_' and '-'", filepath.Base(path), k)
		}
		out[k] = fmt.Sprint(v)
	}
	return out, nil
}
