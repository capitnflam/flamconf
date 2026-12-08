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
		"editor: Default editor (one of nvim, vim, nano, code; default: nvim)",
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

func TestShowFilesForArch(t *testing.T) {
	isolate(t)
	for _, tc := range []struct {
		goos, goarch, want, not string
	}{
		{"darwin", "arm64", "brew/arm64.zsh -> ~/.config/zsh/brew.zsh [when os darwin, arch arm64, linked]", "brew/amd64.zsh"},
		{"darwin", "amd64", "brew/amd64.zsh -> ~/.config/zsh/brew.zsh [when os darwin, arch amd64, linked]", "brew/arm64.zsh"},
		{"linux", "arm64", "Files on linux/arm64:", "brew/"},
	} {
		out, err := run(t, "--registry", exampleRegistry, "show", "zsh", "--os", tc.goos, "--arch", tc.goarch)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, tc.want) || strings.Contains(out, tc.not) {
			t.Errorf("%s/%s: want %q and no %q in:\n%s", tc.goos, tc.goarch, tc.want, tc.not, out)
		}
	}
	if _, err := run(t, "--registry", exampleRegistry, "show", "zsh", "--arch", "x86_64"); err == nil {
		t.Error("expected an error for an unknown architecture")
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
	want := "--registry folder   use the registry in folder instead of the ones set by flamconf init (repeat to layer them, the last on top)"
	if !strings.Contains(out, want) {
		t.Errorf("help does not contain %q:\n%s", want, out)
	}
}
