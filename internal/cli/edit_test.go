package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/testenv"
)

// TestMain lets the test binary act as an editor: with FLAMCONF_TEST_EDITOR
// set, it appends a line to each file it is given, or exits with an error
// when that variable is "fail".
func TestMain(m *testing.M) {
	switch os.Getenv("FLAMCONF_TEST_EDITOR") {
	case "":
		testenv.Main(m)
	case "fail":
		os.Exit(2)
	}
	for _, f := range os.Args[1:] {
		fh, err := os.OpenFile(f, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			os.Exit(1)
		}
		_, _ = fh.WriteString("edited\n")
		_ = fh.Close()
	}
	os.Exit(0)
}

// fakeEditor makes the test binary the editor; with fail set, it exits
// with an error without editing.
func fakeEditor(t *testing.T, fail bool) {
	t.Helper()
	mode := "1"
	if fail {
		mode = "fail"
	}
	t.Setenv("FLAMCONF_TEST_EDITOR", mode)
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", `"`+os.Args[0]+`"`)
}

// editRegistry makes a writable registry with a module, demo, installing a
// linked template, a copied file and a linked plain file.
func editRegistry(t *testing.T) string {
	t.Helper()
	reg := t.TempDir()
	writeFiles(t, reg, map[string]string{
		"registry.yaml": "name: mine\n",
		"demo/module.yaml": `name: demo
files:
  - src: rc.tmpl
    dest: ~/.demorc
  - src: app.json
    dest: ~/.app.json
    install: copy
  - src: plain
    dest: ~/.plain
`,
		"demo/rc.tmpl":  "os={{ .OS }}\n",
		"demo/app.json": "{}\n",
		"demo/plain":    "plain\n",
	})
	return reg
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func TestEditInstallsAgain(t *testing.T) {
	home := isolateHome(t)
	reg := editRegistry(t)
	if out, err := run(t, "--registry", reg, "install", "demo"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	fakeEditor(t, false)

	out, err := run(t, "--registry", reg, "edit", "demo")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"Editing 3 files of demo with ",
		"($EDITOR):",
		filepath.Join(reg, "demo", "rc.tmpl"),
		"Installing demo again:",
		"updated   " + filepath.Join("~", ".demorc"),
		"updated   " + filepath.Join("~", ".app.json") + " (copy)",
		"unchanged " + filepath.Join("~", ".plain"),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "git repository") {
		t.Errorf("the registry is not a git repository:\n%s", out)
	}
	for file, want := range map[string]string{
		".demorc":   "os=" + runtime.GOOS + "\nedited\n",
		".app.json": "{}\nedited\n",
		".plain":    "plain\nedited\n",
	} {
		if got := readFile(t, filepath.Join(home, file)); got != want {
			t.Errorf("%s = %q, want %q", file, got, want)
		}
	}
}

func TestEditWithoutInstalling(t *testing.T) {
	for _, tc := range []struct {
		name    string
		install bool
		args    []string
		want    string
	}{
		{name: "no-install flag", install: true, args: []string{"--no-install"}, want: "Not installed again (--no-install); `flamconf install demo` does it."},
		{name: "not installed", want: "demo is not installed on this machine; `flamconf install demo` installs it."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := isolateHome(t)
			reg := editRegistry(t)
			if tc.install {
				if out, err := run(t, "--registry", reg, "install", "demo"); err != nil {
					t.Fatalf("%v\n%s", err, out)
				}
			}
			fakeEditor(t, false)
			out, err := run(t, append([]string{"--registry", reg, "edit", "demo"}, tc.args...)...)
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if !strings.Contains(out, tc.want) || strings.Contains(out, "Installing demo again") {
				t.Errorf("want %q and no install in:\n%s", tc.want, out)
			}
			if got := readFile(t, filepath.Join(reg, "demo", "app.json")); got != "{}\nedited\n" {
				t.Errorf("registry app.json = %q", got)
			}
			if tc.install {
				if got := readFile(t, filepath.Join(home, ".app.json")); got != "{}\n" {
					t.Errorf("the installed copy should not change: %q", got)
				}
			}
		})
	}
}

func TestEditFailingEditorInstallsNothing(t *testing.T) {
	home := isolateHome(t)
	reg := editRegistry(t)
	if out, err := run(t, "--registry", reg, "install", "demo"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// Change the registry as if an earlier edit wasn't installed yet.
	writeFiles(t, reg, map[string]string{"demo/app.json": "{\"a\": 1}\n"})
	fakeEditor(t, true)
	out, err := run(t, "--registry", reg, "edit", "demo")
	if err == nil || !strings.Contains(err.Error(), "nothing was installed") {
		t.Fatalf("error = %v\n%s", err, out)
	}
	if got := readFile(t, filepath.Join(home, ".app.json")); got != "{}\n" {
		t.Errorf("nothing should be installed: .app.json = %q", got)
	}
}

func TestEditGitRegistryReminder(t *testing.T) {
	isolateHome(t)
	reg := editRegistry(t)
	if err := os.Mkdir(filepath.Join(reg, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	fakeEditor(t, false)
	out, err := run(t, "--registry", reg, "edit", "demo", "--no-install")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "The registry is a git repository: commit and push your changes in") {
		t.Errorf("missing the git reminder in:\n%s", out)
	}
}

func TestEditErrors(t *testing.T) {
	isolateHome(t)
	reg := editRegistry(t)
	other := "linux"
	if runtime.GOOS == "linux" {
		other = "darwin"
	}
	writeFiles(t, reg, map[string]string{
		"none/module.yaml": "name: none\nfiles:\n  - src: rc\n    dest: {" + other + ": ~/.rc}\n",
		"none/rc":          "rc\n",
	})
	fakeEditor(t, false)
	for _, tc := range []struct {
		module, want string
	}{
		{"nope", "nope"},
		{"none", "module none installs no files on " + runtime.GOOS},
	} {
		_, err := run(t, "--registry", reg, "edit", tc.module)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("edit %s: error = %v, want %q", tc.module, err, tc.want)
		}
	}
}
