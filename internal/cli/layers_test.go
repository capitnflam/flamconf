package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
)

// teamAndPersonal makes two registries to layer: team has git and zsh,
// personal has its own zsh, which requires team's git, and nvim.
func teamAndPersonal(t *testing.T) (team, personal string) {
	t.Helper()
	team, personal = t.TempDir(), t.TempDir()
	writeFiles(t, team, map[string]string{
		"registry.yaml":   "name: team\n",
		"git/module.yaml": "name: git\ndescription: team git\nfiles:\n  - src: gitconfig\n    dest: ~/.gitconfig\n",
		"git/gitconfig":   "[user]\n",
		"zsh/module.yaml": "name: zsh\ndescription: team zsh\nfiles:\n  - src: zshrc\n    dest: ~/.zshrc\n",
		"zsh/zshrc":       "team\n",
	})
	writeFiles(t, personal, map[string]string{
		"registry.yaml":    "name: personal\n",
		"zsh/module.yaml":  "name: zsh\ndescription: my zsh\nrequires: [git]\nfiles:\n  - src: zshrc\n    dest: ~/.zshrc\n",
		"zsh/zshrc":        "mine\n",
		"nvim/module.yaml": "name: nvim\nfiles:\n  - src: init.lua\n    dest: ~/.nvim.lua\n",
		"nvim/init.lua":    "-- mine\n",
	})
	return team, personal
}

func TestListAndShowLayers(t *testing.T) {
	isolate(t)
	team, personal := teamAndPersonal(t)
	out, err := run(t, "--registry", team, "--registry", personal, "list")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"LAYER", "git     team", "nvim    personal", "zsh     personal (overrides team)", "my zsh"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "team zsh") {
		t.Errorf("the overridden module is listed:\n%s", out)
	}

	out, err = run(t, "--registry", team, "--registry", personal, "show", "zsh")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"zsh: my zsh", "Layer: personal (overrides the module in team)", "Requires: git"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	// One registry shows no layers.
	out, err = run(t, "--registry", team, "list")
	if err != nil || strings.Contains(out, "LAYER") {
		t.Errorf("one registry: %v\n%s", err, out)
	}
	// The order decides: team on top wins.
	out, err = run(t, "--registry", personal, "--registry", team, "show", "zsh")
	if err != nil || !strings.Contains(out, "Layer: team (overrides the module in personal)") {
		t.Errorf("team on top: %v\n%s", err, out)
	}
}

func TestInstallFromLayers(t *testing.T) {
	home := isolateHome(t)
	team, personal := teamAndPersonal(t)
	out, err := run(t, "--registry", team, "--registry", personal, "install", "zsh")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	isLinkTo(t, filepath.Join(home, ".zshrc"), filepath.Join(personal, "zsh", "zshrc"))
	// zsh's requirement comes from the team layer.
	isLinkTo(t, filepath.Join(home, ".gitconfig"), filepath.Join(team, "git", "gitconfig"))

	// Without the personal layer, install switches zsh back to team's.
	out, err = run(t, "--registry", team, "install")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	isLinkTo(t, filepath.Join(home, ".zshrc"), filepath.Join(team, "zsh", "zshrc"))
}

func TestPersonalLayerAloneIsInvalid(t *testing.T) {
	isolate(t)
	_, personal := teamAndPersonal(t)
	_, err := run(t, "--registry", personal, "list")
	if err == nil || !strings.Contains(err.Error(), `requires unknown module "git"`) {
		t.Errorf("err = %v", err)
	}
}

func TestLintLayers(t *testing.T) {
	isolate(t)
	team, personal := teamAndPersonal(t)
	out, err := run(t, "lint", team, personal)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"git (team): ok", "zsh (personal): ok", "nvim (personal): ok", "No problems found."} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if _, err := run(t, "lint", personal); err == nil {
		t.Error("linting the personal layer alone should fail: git is in the team one")
	}
}

func TestAdoptIntoLayers(t *testing.T) {
	home := isolateHome(t)
	team, personal := teamAndPersonal(t)
	writeFiles(t, home, map[string]string{".vimrc": "set number\n", ".gitignore": "*.o\n"})

	// A new module goes into the top layer.
	out, err := run(t, "--registry", team, "--registry", personal, "adopt", filepath.Join(home, ".vimrc"))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	isLinkTo(t, filepath.Join(home, ".vimrc"), filepath.Join(personal, "vimrc", "vimrc"))

	// Files added to a module go to the layer it is in.
	out, err = run(t, "--registry", team, "--registry", personal, "adopt", filepath.Join(home, ".gitignore"), "--module", "git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	isLinkTo(t, filepath.Join(home, ".gitignore"), filepath.Join(team, "git", "gitignore"))

	// Nothing inside a layer can be adopted.
	_, err = run(t, "--registry", team, "--registry", personal, "adopt", filepath.Join(team, "zsh", "zshrc"))
	if err == nil {
		t.Error("adopting a file of the lower layer should fail")
	}
	if _, err := os.Stat(filepath.Join(personal, "zshrc")); err == nil {
		t.Error("a module was made from a layer's file")
	}
}

func TestLayersFromMachineConfig(t *testing.T) {
	isolate(t)
	team, personal := teamAndPersonal(t)
	if out, err := run(t, "init", team); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Layers = []config.RegistryRef{{Name: "personal", Source: personal, Path: personal}}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "list")
	if err != nil || !strings.Contains(out, "personal (overrides team)") {
		t.Errorf("list: %v\n%s", err, out)
	}
	// --registry replaces the layers of the machine config.
	out, err = run(t, "--registry", team, "show", "zsh")
	if err != nil || !strings.Contains(out, "team zsh") {
		t.Errorf("--registry: %v\n%s", err, out)
	}
}
