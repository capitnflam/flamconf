package registry

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const exampleRegistry = "../../examples/registry"

func TestLoadExample(t *testing.T) {
	reg, err := Load(exampleRegistry)
	if err != nil {
		t.Fatal(err)
	}
	if reg.Name != "example" {
		t.Errorf("Name = %q, want example", reg.Name)
	}
	if got, want := strings.Join(reg.ModuleNames(), ","), "git,nvim,zsh"; got != want {
		t.Errorf("ModuleNames = %s, want %s", got, want)
	}

	zsh, err := reg.Module("zsh")
	if err != nil {
		t.Fatal(err)
	}
	if !zsh.SupportsOS("linux") || zsh.SupportsOS("windows") {
		t.Errorf("zsh platforms = %v", zsh.Platforms)
	}
	if len(zsh.Files) != 3 {
		t.Fatalf("zsh has %d files, want 3", len(zsh.Files))
	}
	if zsh.Files[0].EffectiveMode() != ModeManaged || zsh.Files[2].EffectiveMode() != ModeOnce {
		t.Errorf("modes = %q, %q", zsh.Files[0].EffectiveMode(), zsh.Files[2].EffectiveMode())
	}
	if info, err := os.Stat(zsh.SourcePath(zsh.Files[1])); err != nil || !info.IsDir() {
		t.Errorf("zsh.d should resolve to a folder: %v", err)
	}
	if run, ok := zsh.Commands[0].Run.For("darwin"); !ok || run != "brew install zsh" {
		t.Errorf("darwin command = %q, %v", run, ok)
	}
	if _, ok := zsh.Commands[0].Run.For("windows"); ok {
		t.Error("zsh command should not apply on windows")
	}

	nvim, _ := reg.Module("nvim")
	if d, ok := nvim.Files[0].Dest.For("windows"); !ok || !strings.Contains(d, "LOCALAPPDATA") {
		t.Errorf("nvim windows dest = %q, %v", d, ok)
	}
	git, _ := reg.Module("git")
	for _, goos := range Platforms {
		if d, ok := git.Files[0].Dest.For(goos); !ok || d != "~/.gitconfig" {
			t.Errorf("git dest on %s = %q, %v", goos, d, ok)
		}
	}
}

func TestModuleNotFound(t *testing.T) {
	reg, err := Load(exampleRegistry)
	if err != nil {
		t.Fatal(err)
	}
	_, err = reg.Module("emacs")
	if err == nil || !strings.Contains(err.Error(), "git, nvim, zsh") {
		t.Errorf("error = %v, want it to list available modules", err)
	}
}

func TestLoadNotARegistry(t *testing.T) {
	_, err := Load(t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "not a flamconf registry") {
		t.Errorf("error = %v", err)
	}
}

// writeRegistry builds a registry in a temp folder from a map of
// slash-separated paths to file contents.
func writeRegistry(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for p, content := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestValidationReportsEveryProblem(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml": "description: no name\n",
		"bad/module.yaml": `name: Bad Name
platforms: [linux, beos]
requires: [ghost]
variables:
  x: {}
files:
  - src: missing.txt
    dest: ~/x
    mode: sometimes
  - src: ../escape
    dest:
      plan9: /x
commands:
  - description: nothing to run
`,
		"dup1/module.yaml":  "name: same\nfiles: [{src: a, dest: ~/a}]\n",
		"dup1/a":            "a",
		"dup2/module.yaml":  "name: same\nfiles: [{src: a, dest: ~/a}]\n",
		"dup2/a":            "a",
		"empty/module.yaml": "name: empty\n",
	})
	_, err := Load(root)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("error = %v, want ValidationError", err)
	}
	msg := err.Error()
	for _, want := range []string{
		"registry.yaml: name is required",
		`name "Bad Name" must be lowercase`,
		`unknown platform "beos"`,
		"variables.x: prompt is required",
		`src "missing.txt" not found`,
		`unknown mode "sometimes"`,
		`src "../escape" must stay inside`,
		`files[1].dest: unknown platform "plan9"`,
		"commands[0]: run is required",
		`module name "same" already used`,
		"empty/module.yaml: files: at least one file is required",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("missing problem %q in:\n%s", want, msg)
		}
	}
}

func TestUnknownRequirement(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": "name: a\nrequires: [ghost]\nfiles: [{src: f, dest: ~/f}]\n",
		"a/f":           "",
	})
	_, err := Load(root)
	if err == nil || !strings.Contains(err.Error(), `requires unknown module "ghost"`) {
		t.Errorf("error = %v", err)
	}
}

func TestUnknownFieldIsRejected(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": "name: a\nfiels: []\n",
	})
	_, err := Load(root)
	if err == nil || !strings.Contains(err.Error(), "fiels") {
		t.Errorf("error = %v, want unknown field reported", err)
	}
}

func TestFoldersWithoutManifestAreIgnored(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml":  "name: r\n",
		"docs/README.md": "not a module",
		".git/config":    "",
		"a/module.yaml":  "name: a\nfiles: [{src: f, dest: ~/f}]\n",
		"a/f":            "",
	})
	reg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(reg.ModuleNames(), ","); got != "a" {
		t.Errorf("modules = %s, want a", got)
	}
}
