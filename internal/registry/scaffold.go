package registry

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// scaffold holds the files of a new registry, apart from its registry.yaml.
//
//go:embed all:scaffold
var scaffold embed.FS

// ScaffoldModule is the example module a new registry starts with.
const ScaffoldModule = "git"

// Scaffold creates a new registry in dir: a registry.yaml named after dir, a
// README and the example module ScaffoldModule. dir may exist but must be
// empty, so nothing is ever overwritten. It returns dir's absolute path.
func Scaffold(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(abs)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return "", err
	case len(entries) > 0:
		return "", fmt.Errorf("%s is not empty; pick a new or empty folder for the registry", abs)
	}

	files, err := fs.Sub(scaffold, "scaffold")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return "", err
	}
	if err := os.CopyFS(abs, files); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(abs, ManifestFile), manifest(filepath.Base(abs)), 0o644); err != nil {
		return "", err
	}
	return abs, nil
}

// manifest returns the registry.yaml of a new registry called name.
func manifest(name string) []byte {
	quoted, err := yaml.Marshal(name)
	if err != nil { // a string always marshals
		panic(err)
	}
	return []byte("# The registry's name, shown by flamconf. Each sub-folder with a\n" +
		"# module.yaml is a module.\n" +
		"name: " + strings.TrimSpace(string(quoted)) + "\n" +
		"description: My dotfiles\n")
}
