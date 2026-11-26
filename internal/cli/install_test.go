package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/install"
)

// isolateHome points the home folder (and LOCALAPPDATA, used by the example
// nvim module on Windows) at a temp folder, and skips the test if symlinks
// can't be created here.
func isolateHome(t *testing.T) string {
	t.Helper()
	isolate(t)
	if err := install.CheckSymlinks(t.TempDir(), runtime.GOOS); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "AppData", "Local"))
	return home
}

func nvimDir(home string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(home, "AppData", "Local", "nvim")
	}
	return filepath.Join(home, ".config", "nvim")
}

func TestInstallExampleModules(t *testing.T) {
	home := isolateHome(t)
	out, err := runWithInput(t, "me@example.com\nFlam\n",
		"--registry", exampleRegistry, "install", "git", "nvim")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"Git email (git.email): ",
		"created   " + filepath.Join("~", ".gitconfig") + " (copy)",
		"Suggested commands (flamconf does not run these):",
		"[nvim] Install Neovim",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	gitconfig, err := os.ReadFile(filepath.Join(home, ".gitconfig"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gitconfig), "email = me@example.com") {
		t.Errorf(".gitconfig:\n%s", gitconfig)
	}
	initLua := filepath.Join(nvimDir(home), "init.lua")
	if fi, err := os.Lstat(initLua); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("init.lua should be a link: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Modules["git"].Vars["email"]; got != "me@example.com" {
		t.Errorf("saved email = %v", got)
	}
	if _, ok := cfg.Modules["nvim"]; !ok {
		t.Error("nvim should be recorded as installed")
	}

	// Again, with no module named: the installed ones, nothing asked.
	out, err = run(t, "--registry", exampleRegistry, "install")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(out, "Git email") || strings.Contains(out, "created") || !strings.Contains(out, "unchanged") {
		t.Errorf("second install:\n%s", out)
	}

	// --set changes a saved answer.
	if _, err := run(t, "--registry", exampleRegistry, "install", "git", "--set", "git.email=new@example.com"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".gitconfig")); !strings.Contains(string(b), "new@example.com") {
		t.Errorf(".gitconfig after --set:\n%s", b)
	}
}

func TestInstallRequiredModulesFirst(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the example zsh module is not for windows")
	}
	isolateHome(t)
	out, err := run(t, "--registry", exampleRegistry, "install", "zsh",
		"--set", "git.email=me@example.com", "--set", "git.name=Flam")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	gitAt, zshAt := strings.Index(out, "git\n"), strings.Index(out, "zsh\n")
	if gitAt < 0 || zshAt < gitAt {
		t.Errorf("git should be installed before zsh:\n%s", out)
	}
	if !strings.Contains(out, "(copy; yours from now on)") {
		t.Errorf("once file not reported:\n%s", out)
	}
}

func TestInstallDryRun(t *testing.T) {
	home := isolateHome(t)
	out, err := run(t, "--registry", exampleRegistry, "install", "nvim", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Dry run") || !strings.Contains(out, "create ") {
		t.Errorf("output:\n%s", out)
	}
	if _, err := os.Lstat(nvimDir(home)); err == nil {
		t.Error("dry run must not install anything")
	}
	if _, err := config.Load(); err != config.ErrNotInitialized {
		t.Errorf("dry run must not write the config: %v", err)
	}
}

func TestInstallConflict(t *testing.T) {
	home := isolateHome(t)
	writeFiles(t, home, map[string]string{".gitconfig": "[user]\n  name = mine\n"})
	args := []string{"--registry", exampleRegistry, "install", "git", "--set", "git.email=e", "--set", "git.name=n"}
	out, err := run(t, args...)
	if err == nil || err.Error() != "1 file is in the way" {
		t.Fatalf("error = %v\n%s", err, out)
	}
	if !strings.Contains(out, "a file flamconf did not create") || !strings.Contains(out, "--backup") {
		t.Errorf("output:\n%s", out)
	}

	out, err = run(t, append(args, "--backup")...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".gitconfig"+install.BackupSuffix)); !strings.Contains(string(b), "mine") {
		t.Errorf("backup = %q", b)
	}
}

func TestInstallErrors(t *testing.T) {
	isolateHome(t)
	for _, tc := range []struct {
		args    []string
		wantErr string
	}{
		{[]string{"install"}, "nothing installed yet"},
		{[]string{"install", "emacs"}, `no module "emacs"`},
		{[]string{"install", "git", "--set", "email=x"}, "expected module.variable=value"},
		{[]string{"install", "git", "--set", "nvim.x=1"}, "nvim is not being installed"},
		{[]string{"install", "git", "--set", "git.mail=x"}, `no variable "mail"`},
		{[]string{"install", "git"}, "pass --set git.email=VALUE"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			_, err := run(t, append([]string{"--registry", exampleRegistry}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestInitKeepsInstalledModules(t *testing.T) {
	isolateHome(t)
	if _, err := run(t, "--registry", exampleRegistry, "install", "nvim"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "list"); err != config.ErrNotInitialized {
		t.Errorf("list without init: error = %v, want ErrNotInitialized", err)
	}
	if _, err := run(t, "init", exampleRegistry); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Modules["nvim"]; !ok || cfg.Registry.Path == "" {
		t.Errorf("config = %+v", cfg)
	}
	if out, err := run(t, "install"); err != nil || !strings.Contains(out, "unchanged") {
		t.Errorf("install after init: %v\n%s", err, out)
	}
}
