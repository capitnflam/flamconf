package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/backup"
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

	out, err = run(t, append(args, "--backup", "--dry-run")...)
	if err != nil || !strings.Contains(out, "[old one backed up first]") {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".gitconfig")); !strings.Contains(string(b), "mine") {
		t.Error("dry run must not move the file")
	}

	out, err = run(t, append(args, "--backup")...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "[old one backed up]") || !strings.Contains(out, "are in backup 2") {
		t.Errorf("output:\n%s", out)
	}
	backups, _ := config.BackupsDir()
	b, err := backup.Open(backups, backup.Latest)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := b.Find(filepath.Join(home, ".gitconfig")); !ok {
		t.Errorf("backup entries = %+v", b.Entries)
	} else if got, _ := os.ReadFile(b.Path(e)); !strings.Contains(string(got), "mine") {
		t.Errorf("backup = %q", got)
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
		{[]string{"install", "git", "--set", "email=x"}, "no module being installed uses a shared variable"},
		{[]string{"install", "git", "--set", "=x"}, "expected module.variable=value"},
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

const exampleInstallFile = "../../examples/machine.yaml"

func TestInstallFromFile(t *testing.T) {
	home := isolateHome(t)
	out, err := runWithInput(t, "Flam\n", "--registry", exampleRegistry, "install", "--file", exampleInstallFile)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(out, "Git email") || !strings.Contains(out, "Your full name (git.name): ") {
		t.Errorf("only the unanswered variable should be asked:\n%s", out)
	}
	gitconfig, err := os.ReadFile(filepath.Join(home, ".gitconfig"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gitconfig), "email = me@example.com") || !strings.Contains(string(gitconfig), "name = Flam") {
		t.Errorf(".gitconfig:\n%s", gitconfig)
	}
	if _, err := os.Stat(filepath.Join(nvimDir(home), "init.lua")); err != nil {
		t.Errorf("nvim should be installed: %v", err)
	}

	// The file's answer replaces a different saved one, and --set beats the file.
	if _, err := run(t, "--registry", exampleRegistry, "install", "git", "--set", "git.email=other@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, "--registry", exampleRegistry, "install", "-f", exampleInstallFile); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".gitconfig")); !strings.Contains(string(b), "email = me@example.com") {
		t.Errorf("install file should win over the saved answer:\n%s", b)
	}
	if _, err := run(t, "--registry", exampleRegistry, "install", "-f", exampleInstallFile, "--set", "git.email=set@example.com"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".gitconfig")); !strings.Contains(string(b), "email = set@example.com") {
		t.Errorf("--set should win over the install file:\n%s", b)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Modules["git"].Vars["name"]; got != "Flam" {
		t.Errorf("saved name = %v", got)
	}
}

func TestInstallFromFileErrors(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, tc := range []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"missing file", []string{"--file", filepath.Join(dir, "nope.yaml")}, "nope.yaml"},
		{"unknown module", []string{"--file", write("emacs.yaml", "modules:\n  emacs:\n")}, `no module "emacs"`},
		{"unknown variable", []string{"--file", write("typo.yaml", "modules:\n  git:\n    vars:\n      mail: x\n")}, `module git has no variable "mail"`},
		{"unanswered, no input", []string{"--file", write("partial.yaml", "modules:\n  git:\n    vars:\n      email: x\n")}, "pass --set git.name=VALUE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := run(t, append([]string{"--registry", exampleRegistry, "install"}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestInstallFromFileWithNamedModules(t *testing.T) {
	isolateHome(t)
	path := filepath.Join(t.TempDir(), "machine.yaml")
	if err := os.WriteFile(path, []byte("modules:\n  git:\n    vars:\n      email: e\n      name: n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "--registry", exampleRegistry, "install", "nvim", "--file", path, "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "git\n") || !strings.Contains(out, "nvim\n") {
		t.Errorf("both the file's and the named modules should be installed:\n%s", out)
	}
}

func TestInstallFromFileProfile(t *testing.T) {
	home := isolateHome(t)
	t.Setenv("FLAMCONF_SECRET_NPM_TOKEN", "tok")
	out, err := runWithInput(t, "Flam\n", "--registry", exampleRegistry, "install", "--file", exampleInstallFile, "--profile", "work")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Using profile work.") {
		t.Errorf("the profile should be named:\n%s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".gitconfig")); !strings.Contains(string(b), "email = me@work.example.com") {
		t.Errorf("the profile's answer should win:\n%s", b)
	}
	for _, p := range []string{filepath.Join(home, ".npmrc"), filepath.Join(nvimDir(home), "init.lua")} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("profile and top-level modules should both be installed: %v", err)
		}
	}
}

func TestInstallFromFileProfileByHostname(t *testing.T) {
	isolateHome(t)
	host, err := os.Hostname()
	if err != nil || host == "" {
		t.Skip("no hostname")
	}
	path := filepath.Join(t.TempDir(), "machine.yaml")
	content := "modules:\n  nvim:\n" +
		"profiles:\n" +
		"  here:\n    hosts: [\"" + strings.ToUpper(host) + "\"]\n    modules:\n      git:\n        vars: {email: e, name: n}\n" +
		"  elsewhere:\n    hosts: [no-such-host]\n    modules:\n      zsh:\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "--registry", exampleRegistry, "install", "--file", path, "--dry-run")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Using profile here (host "+host+" matches ") {
		t.Errorf("the matching profile should be named:\n%s", out)
	}
	if !strings.Contains(out, "git\n") || !strings.Contains(out, "nvim\n") || strings.Contains(out, "zsh\n") {
		t.Errorf("only the matching profile's modules should be added:\n%s", out)
	}
}

func TestInstallFromFileSeveralProfiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "machine.yaml")
	content := "modules:\n  git:\n    vars: {email: me@example.com, name: Flam}\n" +
		"profiles:\n" +
		"  work:\n    modules:\n      git:\n        vars: {email: me@work.example.com}\n" +
		"  editor:\n    modules:\n      nvim:\n      git:\n        vars: {email: me@editor.example.com}\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		args      []string
		wantEmail string
	}{
		{"comma-separated", []string{"--profile", "work,editor"}, "me@editor.example.com"},
		{"repeated, other order", []string{"-p", "editor", "-p", "work"}, "me@work.example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := isolateHome(t)
			out, err := run(t, append([]string{"--registry", exampleRegistry, "install", "--file", path}, tc.args...)...)
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if !strings.Contains(out, "Using profile work.") || !strings.Contains(out, "Using profile editor.") {
				t.Errorf("both profiles should be named:\n%s", out)
			}
			if b, _ := os.ReadFile(filepath.Join(home, ".gitconfig")); !strings.Contains(string(b), "email = "+tc.wantEmail) {
				t.Errorf("the last profile's answer should win:\n%s", b)
			}
			if _, err := os.Lstat(filepath.Join(nvimDir(home), "init.lua")); err != nil {
				t.Errorf("every profile's modules should be installed: %v", err)
			}
		})
	}
}

func TestInstallProfileErrors(t *testing.T) {
	isolateHome(t)
	path := filepath.Join(t.TempDir(), "machine.yaml")
	if err := os.WriteFile(path, []byte("profiles:\n  work:\n    hosts: [no-such-host]\n    modules:\n      nvim:\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"profile without file", []string{"--profile", "work"}, "pass the file with --file"},
		{"unknown profile", []string{"--file", path, "--profile", "home"}, `no profile "home"; the file has work`},
		{"no match and no modules", []string{"--file", path}, "pick one with --profile (work)"},
		{"profile named twice", []string{"--file", path, "--profile", "work,work"}, "profile work is named twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := run(t, append([]string{"--registry", exampleRegistry, "install"}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}
