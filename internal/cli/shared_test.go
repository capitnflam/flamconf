package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
)

// sharedRegistry has two modules using the shared variable email.
func sharedRegistry(t *testing.T) string {
	t.Helper()
	return writeTree(t, map[string]string{
		"registry.yaml":       "name: shared\nvariables:\n  email:\n    prompt: Your email\n",
		"git/module.yaml":     "name: git\nuses: [email]\nvariables:\n  name: {prompt: Name, default: Ada}\nfiles:\n  - src: gitconfig.tmpl\n    dest: ~/.gitconfig\n",
		"git/gitconfig.tmpl":  "{{ .Vars.name }} <{{ .Vars.email }}>\n",
		"jj/module.yaml":      "name: jj\nuses: [email]\nfiles:\n  - src: config.toml.tmpl\n    dest: ~/.jjconfig.toml\n",
		"jj/config.toml.tmpl": "email = {{ .Vars.email }}\n",
	})
}

func TestSharedVariableAskedOnce(t *testing.T) {
	home := isolateHome(t)
	reg := sharedRegistry(t)
	out, err := runWithInput(t, "\nme@example.com\n", "--registry", reg, "install", "git", "jj")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if n := strings.Count(out, "Your email (email): "); n != 1 {
		t.Errorf("email asked %d times:\n%s", n, out)
	}
	if got := readFile(t, filepath.Join(home, ".gitconfig")); got != "Ada <me@example.com>\n" {
		t.Errorf(".gitconfig = %q", got)
	}
	if got := readFile(t, filepath.Join(home, ".jjconfig.toml")); got != "email = me@example.com\n" {
		t.Errorf(".jjconfig.toml = %q", got)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Vars["email"] != "me@example.com" {
		t.Errorf("saved shared vars = %v", cfg.Vars)
	}
	if _, ok := cfg.Modules["git"].Vars["email"]; ok {
		t.Error("the shared answer should not be saved with the module")
	}

	// Saved: not asked again, and status can check it.
	if out, err := run(t, "--registry", reg, "install"); err != nil || strings.Contains(out, "Your email") {
		t.Errorf("second install: %v\n%s", err, out)
	}
	if out, err := run(t, "--registry", reg, "status"); err != nil || !strings.Contains(out, "All 2 files are in sync.") {
		t.Errorf("status: %v\n%s", err, out)
	}

	// --set changes it for every module.
	if out, err := run(t, "--registry", reg, "install", "--set", "email=new@example.com"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := readFile(t, filepath.Join(home, ".jjconfig.toml")); got != "email = new@example.com\n" {
		t.Errorf(".jjconfig.toml after --set = %q", got)
	}
}

func TestSharedVariableSetErrors(t *testing.T) {
	isolateHome(t)
	reg := sharedRegistry(t)
	_, err := run(t, "--registry", reg, "install", "git", "--set", "git.email=x")
	if err == nil || !strings.Contains(err.Error(), "email is a shared variable; pass --set email=x") {
		t.Errorf("err = %v", err)
	}
	_, err = run(t, "--registry", reg, "install", "git", "--set", "nosuch=x")
	if err == nil || !strings.Contains(err.Error(), `no module being installed uses a shared variable "nosuch"`) {
		t.Errorf("err = %v", err)
	}
}

func TestSharedVariableFromInstallFile(t *testing.T) {
	home := isolateHome(t)
	reg := sharedRegistry(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	if err := os.WriteFile(good, []byte("vars:\n  email: file@example.com\nmodules:\n  jj:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "--registry", reg, "install", "--file", good); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := readFile(t, filepath.Join(home, ".jjconfig.toml")); got != "email = file@example.com\n" {
		t.Errorf(".jjconfig.toml = %q", got)
	}

	for name, content := range map[string]string{
		"unknown.yaml":  "vars:\n  emial: x\nmodules:\n  jj:\n",
		"inmodule.yaml": "modules:\n  jj:\n    vars:\n      email: x\n",
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := run(t, "--registry", reg, "install", "--file", p)
		want := map[string]string{
			"unknown.yaml":  `vars: the registry has no shared variable "emial"`,
			"inmodule.yaml": "email is a shared variable; answer it under vars: at the top of the file",
		}[name]
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
	}
}

func TestShowSharedVariables(t *testing.T) {
	isolate(t)
	out, err := run(t, "--registry", sharedRegistry(t), "show", "jj")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Shared variables (asked once for every module that uses them):\n  email: Your email\n") {
		t.Errorf("show:\n%s", out)
	}
}
