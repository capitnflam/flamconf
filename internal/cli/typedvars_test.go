package cli

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func typedRegistry(t *testing.T) string {
	t.Helper()
	return writeTree(t, map[string]string{
		"registry.yaml": "name: typed\n",
		"app/module.yaml": `name: app
variables:
  sign: {prompt: Sign commits, type: bool, default: false}
  shell: {prompt: Shell, choices: [zsh, bash], default: zsh}
  jobs: {prompt: Jobs, type: int, default: {linux: 8, darwin: 8, windows: 4}}
files:
  - src: app.conf.tmpl
    dest: ~/.app.conf
    install: copy
`,
		"app/app.conf.tmpl": "{{ if .Vars.sign }}sign{{ else }}nosign{{ end }} {{ .Vars.shell }} {{ if eq .Vars.jobs 8 }}eight{{ else }}{{ .Vars.jobs }}{{ end }}\n",
	})
}

func TestTypedVariables(t *testing.T) {
	home := isolateHome(t)
	reg := typedRegistry(t)
	jobs := "eight" // the default on Linux and macOS
	if runtime.GOOS == "windows" {
		jobs = "4"
	}
	out, err := runWithInput(t, "\nfish\nbash\nperhaps\nno\n", "--registry", reg, "install", "app")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"Jobs (app.jobs) [",
		`Shell (app.shell) {zsh, bash} [zsh]: `,
		`  "fish" is not one of zsh, bash; try again.`,
		"Sign commits (app.sign) {yes, no} [no]: ",
		`  "perhaps" is not yes or no; try again.`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if got := readFile(t, filepath.Join(home, ".app.conf")); got != "nosign bash "+jobs+"\n" {
		t.Errorf(".app.conf = %q", got)
	}
	if out, err := run(t, "--registry", reg, "install", "app", "--set", "app.sign=yes"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := readFile(t, filepath.Join(home, ".app.conf")); got != "sign bash "+jobs+"\n" {
		t.Errorf(".app.conf after --set = %q", got)
	}
	out, err = run(t, "--registry", reg, "show", "app", "--os", "windows")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"jobs: Jobs (a whole number; default: 4)", "shell: Shell (one of zsh, bash; default: zsh)", "sign: Sign commits (yes or no; default: false)"} {
		if !strings.Contains(out, want) {
			t.Errorf("show: missing %q in:\n%s", want, out)
		}
	}
	_, err = run(t, "--registry", reg, "install", "app", "--set", "app.jobs=lots")
	if err == nil || !strings.Contains(err.Error(), `--set app.jobs: "lots" is not a whole number`) {
		t.Errorf("err = %v", err)
	}
}
