package cli

import (
	"os"
	"os/exec"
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

func TestLayerAddListRemove(t *testing.T) {
	home := isolateHome(t)
	team, personal := teamAndPersonal(t)
	if out, err := run(t, "layer", "add", personal); err == nil || !strings.Contains(err.Error(), "flamconf init") {
		t.Errorf("layer add before init: %v\n%s", err, out)
	}
	if out, err := run(t, "init", team); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := run(t, "install", "zsh"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out, err := run(t, "layer", "add", personal)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		`Added layer "personal" from ` + personal + ` (2 modules), on top of team.`,
		"It overrides zsh (from team).",
		"Run `flamconf install` to install zsh from it.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	// Nothing changed on disk yet.
	isLinkTo(t, filepath.Join(home, ".zshrc"), filepath.Join(team, "zsh", "zshrc"))
	if out, err := run(t, "install"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	isLinkTo(t, filepath.Join(home, ".zshrc"), filepath.Join(personal, "zsh", "zshrc"))

	out, err = run(t, "layer", "list")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if i, j := strings.Index(out, "personal  "), strings.Index(out, "team (base)"); i < 0 || j < i {
		t.Errorf("layer list, want personal above team (base):\n%s", out)
	}

	if _, err := run(t, "layer", "add", personal); err == nil || !strings.Contains(err.Error(), "already used as layer personal") {
		t.Errorf("adding it twice: %v", err)
	}
	if _, err := run(t, "layer", "add", team); err == nil || !strings.Contains(err.Error(), "already used as registry") {
		t.Errorf("adding the base: %v", err)
	}
	if _, err := run(t, "layer", "remove", "team"); err == nil || !strings.Contains(err.Error(), "flamconf init") {
		t.Errorf("removing the base: %v", err)
	}

	// zsh comes from the layer, so it can't go while zsh is installed.
	_, err = run(t, "layer", "remove", "personal")
	if err == nil || !strings.Contains(err.Error(), "provides installed module: zsh") || !strings.Contains(err.Error(), "flamconf uninstall zsh") {
		t.Errorf("removing a layer in use: %v", err)
	}
	if out, err := run(t, "uninstall", "zsh", "git"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out, err = run(t, "layer", "remove", "personal")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "is left as it is") {
		t.Errorf("remove:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(personal, "registry.yaml")); err != nil {
		t.Errorf("a local layer's folder must be kept: %v", err)
	}
	cfg, err := config.Load()
	if err != nil || len(cfg.Layers) != 0 {
		t.Errorf("layers after remove: %v, %v", cfg.Layers, err)
	}
}

func TestLayerAddChecksTheLayersTogether(t *testing.T) {
	isolate(t)
	team, personal := teamAndPersonal(t)
	if out, err := run(t, "init", team); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	clash := t.TempDir()
	writeFiles(t, clash, map[string]string{
		"registry.yaml": "name: team\n",
	})
	if _, err := run(t, "layer", "add", clash); err == nil || !strings.Contains(err.Error(), `both named "team"`) {
		t.Errorf("same name: %v", err)
	}
	broken := t.TempDir()
	writeFiles(t, broken, map[string]string{
		"registry.yaml":   "name: broken\n",
		"vim/module.yaml": "name: vim\nrequires: [emacs]\nfiles:\n  - src: vimrc\n    dest: ~/.vimrc\n",
		"vim/vimrc":       "",
	})
	if _, err := run(t, "layer", "add", broken); err == nil || !strings.Contains(err.Error(), `requires unknown module "emacs"`) {
		t.Errorf("unknown requirement: %v", err)
	}
	if out, err := run(t, "layer", "add", personal); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// A new base registry must still hold what the layer requires.
	other := t.TempDir()
	writeFiles(t, other, map[string]string{"registry.yaml": "name: other\n"})
	if _, err := run(t, "init", other); err == nil || !strings.Contains(err.Error(), `requires unknown module "git"`) {
		t.Errorf("init under a layer needing git: %v", err)
	}
	if cfg, _ := config.Load(); cfg.Registry.Path != team {
		t.Errorf("the failed init changed the base registry to %s", cfg.Registry.Path)
	}
	out, err := run(t, "init", team)
	if err != nil || !strings.Contains(out, "Layers on top of it: personal.") {
		t.Errorf("init again: %v\n%s", err, out)
	}
}

func TestLayerAddGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	home := isolateHome(t)
	team, personal := teamAndPersonal(t)
	gitCommitAll(t, personal)
	if out, err := run(t, "init", team); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := run(t, "layer", "add", team, "--branch", "x"); err == nil || !strings.Contains(err.Error(), "--branch is for git URLs") {
		t.Errorf("--branch on a folder: %v", err)
	}
	out, err := run(t, "layer", "add", fileURL(personal))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	clone, err := config.LayerCloneDir("personal")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Layers) != 1 || !cfg.Layers[0].Git || cfg.Layers[0].Path != clone || cfg.Layers[0].Source != fileURL(personal) {
		t.Fatalf("layers = %+v, want a git layer cloned to %s", cfg.Layers, clone)
	}
	if out, err := run(t, "install", "nvim"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	isLinkTo(t, filepath.Join(home, ".nvim.lua"), filepath.Join(clone, "nvim", "init.lua"))
	if out, err := run(t, "uninstall", "nvim"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out, err = run(t, "layer", "remove", "personal")
	if err != nil || !strings.Contains(out, "deleted its clone") {
		t.Fatalf("remove: %v\n%s", err, out)
	}
	if _, err := os.Stat(clone); !os.IsNotExist(err) {
		t.Errorf("the clone is still there: %v", err)
	}
}

func TestCompleteLayers(t *testing.T) {
	isolate(t)
	team, personal := teamAndPersonal(t)
	if got := complete(t, "layer", "remove", ""); len(got) != 0 {
		t.Errorf("no layers: %v", got)
	}
	if out, err := run(t, "init", team); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := run(t, "layer", "add", personal); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := complete(t, "layer", "remove", "p"); len(got) != 1 || got[0] != "personal" {
		t.Errorf("completions = %v, want [personal]", got)
	}
}

func TestUpdatePullsLayers(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	home := isolateHome(t)
	team, personal := teamAndPersonal(t)
	gitCommitAll(t, team)
	gitCommitAll(t, personal)
	for _, args := range [][]string{
		{"init", fileURL(team)},
		{"layer", "add", fileURL(personal)},
		{"install", "zsh"},
	} {
		if out, err := run(t, args...); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	zshrc := filepath.Join(home, ".zshrc")
	if got := readFile(t, zshrc); got != "mine\n" {
		t.Fatalf(".zshrc = %q", got)
	}

	writeFiles(t, team, map[string]string{"git/gitconfig": "[user]\n\tname = team\n"})
	git(t, team, "commit", "-q", "-am", "git: set a name")
	writeFiles(t, personal, map[string]string{"zsh/zshrc": "mine, v2\n"})
	git(t, personal, "commit", "-q", "-am", "zsh: v2")

	out, err := run(t, "update", "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{"Base registry:", "git: set a name", "Layer personal:", "zsh: v2", "Run `flamconf update`"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run: missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "Dry run: nothing is changed.") != 1 {
		t.Errorf("dry run says so once:\n%s", out)
	}
	if got := readFile(t, zshrc); got != "mine\n" {
		t.Errorf("dry run changed .zshrc to %q", got)
	}

	out, err = run(t, "update")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Registry pulled 1 commit") || strings.Count(out, "pulled 1 commit") != 2 {
		t.Errorf("update:\n%s", out)
	}
	if got := readFile(t, zshrc); got != "mine, v2\n" {
		t.Errorf(".zshrc = %q after update", got)
	}
	if got := readFile(t, filepath.Join(home, ".gitconfig")); !strings.Contains(got, "name = team") {
		t.Errorf(".gitconfig = %q after update", got)
	}

	// A deleted layer clone is cloned again.
	clone, _ := config.LayerCloneDir("personal")
	if err := os.RemoveAll(clone); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "list"); err == nil || !strings.Contains(err.Error(), "the clone of layer personal at") {
		t.Errorf("list with the clone gone: %v", err)
	}
	out, err = run(t, "update")
	if err != nil || !strings.Contains(out, "was missing, so it was cloned again") {
		t.Errorf("update with the clone gone: %v\n%s", err, out)
	}
}
