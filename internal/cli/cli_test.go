package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
)

const exampleRegistry = "../../examples/registry"

// run executes flamconf with args.
func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	return runWithInput(t, "", args...)
}

// runWithInput executes flamconf with args, reading input as stdin.
func runWithInput(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := NewRootCmd("test")
	cmd.SetIn(strings.NewReader(input))
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func isolate(t *testing.T) {
	t.Helper()
	t.Setenv(config.EnvConfigDir, filepath.Join(t.TempDir(), "config"))
}

func TestListWithRegistryFlag(t *testing.T) {
	isolate(t)
	out, err := run(t, "--registry", exampleRegistry, "list", "--os", "windows")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"git", "nvim", "zsh", "(not for windows) Zsh shell config"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestShowModule(t *testing.T) {
	isolate(t)
	out, err := run(t, "--registry", exampleRegistry, "show", "zsh", "--os", "darwin")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Requires: git",
		"Tools: zsh",
		"editor: Default editor (default: nvim)",
		"zshrc.tmpl -> ~/.zshrc [template, linked]",
		"zsh.d/ -> ~/.config/zsh [folder, linked]",
		"zshrc.user -> ~/.zshrc.user [copied only if missing, not tracked]",
		"brew install zsh",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestShowCopiedFile(t *testing.T) {
	isolate(t)
	out, err := run(t, "--registry", exampleRegistry, "show", "git")
	if err != nil {
		t.Fatal(err)
	}
	if want := "gitconfig.tmpl -> ~/.gitconfig [template, copied]"; !strings.Contains(out, want) {
		t.Errorf("missing %q in:\n%s", want, out)
	}
}

func TestShowUnsupportedOS(t *testing.T) {
	isolate(t)
	out, err := run(t, "--registry", exampleRegistry, "show", "zsh", "--os", "windows")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "does not support windows") {
		t.Errorf("output:\n%s", out)
	}
}

func TestBadOSFlag(t *testing.T) {
	isolate(t)
	if _, err := run(t, "--registry", exampleRegistry, "list", "--os", "beos"); err == nil {
		t.Error("expected an error for an unknown platform")
	}
}

func TestHelpShowsRegistryFlag(t *testing.T) {
	isolate(t)
	out, err := run(t, "--help")
	if err != nil {
		t.Fatal(err)
	}
	want := "--registry folder   use the registry in folder instead of the one set by flamconf init"
	if !strings.Contains(out, want) {
		t.Errorf("help does not contain %q:\n%s", want, out)
	}
}
