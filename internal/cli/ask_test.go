package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAskAgain(t *testing.T) {
	home := isolateHome(t)
	reg := sharedRegistry(t)
	if out, err := run(t, "--registry", reg, "install", "git", "jj", "--set", "email=old@example.com", "--set", "git.name=Ada"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	// The saved answers are shown.
	out, err := run(t, "--registry", reg, "show", "git")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"name: Name (default: Ada)\n      saved on this machine: Ada", "email: Your email\n      saved on this machine: old@example.com"} {
		if !strings.Contains(out, want) {
			t.Errorf("show: missing %q in:\n%s", want, out)
		}
	}

	// --ask a shared variable: asked once, for both modules.
	out, err = runWithInput(t, "new@example.com\n", "--registry", reg, "install", "--ask", "email")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Count(out, "Your email (email): ") != 1 || strings.Contains(out, "Name (git.name)") {
		t.Errorf("output:\n%s", out)
	}
	if got := readFile(t, filepath.Join(home, ".gitconfig")); got != "Ada <new@example.com>\n" {
		t.Errorf(".gitconfig = %q", got)
	}

	// --ask a module: its own variables, not the shared ones.
	out, err = runWithInput(t, "Grace\n", "--registry", reg, "install", "--ask", "git")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Name (git.name) [Ada]: ") || strings.Contains(out, "Your email") {
		t.Errorf("output:\n%s", out)
	}
	if got := readFile(t, filepath.Join(home, ".gitconfig")); got != "Grace <new@example.com>\n" {
		t.Errorf(".gitconfig = %q", got)
	}

	// --ask module.variable.
	out, err = runWithInput(t, "Hopper\n", "--registry", reg, "install", "git", "--ask", "git.name")
	if err != nil || !strings.Contains(out, "Name (git.name)") {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestInstallAskErrors(t *testing.T) {
	isolateHome(t)
	reg := sharedRegistry(t)
	for _, tc := range []struct{ ask, want string }{
		{"nope", "no module being installed is called nope or uses a shared variable nope"},
		{"jj.x", "module jj is not being installed"},
		{"git.x", `module git has no variable "x"`},
		{"git.email", "email is a shared variable; pass --ask email"},
	} {
		_, err := run(t, "--registry", reg, "install", "git", "--set", "email=a@b", "--ask", tc.ask)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("--ask %s: err = %v, want %q", tc.ask, err, tc.want)
		}
	}
}
