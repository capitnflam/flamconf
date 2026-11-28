package cli

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/capitnflam/flamconf/internal/backup"
	"github.com/capitnflam/flamconf/internal/config"
)

// complete runs cobra's hidden completion command and returns the
// candidates' names, without descriptions or the trailing directive line.
func complete(t *testing.T, args ...string) []string {
	t.Helper()
	out, err := run(t, append([]string{"__complete"}, args...)...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" || strings.HasPrefix(line, ":") || strings.HasPrefix(line, "Completion ended") {
			continue
		}
		name, _, _ := strings.Cut(line, "\t")
		names = append(names, name)
	}
	return names
}

func TestCompletion(t *testing.T) {
	isolate(t)
	all := []string{"git", "npm", "nvim", "zsh"}
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"show", []string{"--registry", exampleRegistry, "show", ""}, all},
		{"show prefix", []string{"--registry", exampleRegistry, "show", "n"}, []string{"npm", "nvim"}},
		{"show takes one module", []string{"--registry", exampleRegistry, "show", "git", ""}, nil},
		{"install skips named", []string{"--registry", exampleRegistry, "install", "git", "zsh", ""}, []string{"npm", "nvim"}},
		{"status", []string{"--registry", exampleRegistry, "status", "z"}, []string{"zsh"}},
		{"diff", []string{"--registry", exampleRegistry, "diff", "g"}, []string{"git"}},
		{"doctor", []string{"--registry", exampleRegistry, "doctor", "nv"}, []string{"nvim"}},
		{"no registry", []string{"show", ""}, nil},
		{"nothing installed", []string{"uninstall", ""}, nil},
		{"no backups", []string{"restore", ""}, nil},
		{"os flag", []string{"list", "--os", ""}, []string{"linux", "darwin", "windows"}},
		{"profile flag", []string{"install", "--file", exampleInstallFile, "--profile", ""}, []string{"server", "work"}},
		{"profile list", []string{"install", "--file", exampleInstallFile, "--profile", "work,"}, []string{"work,server"}},
		{"profile repeated", []string{"install", "--file", exampleInstallFile, "-p", "server", "--profile", ""}, []string{"work"}},
		{"profile flag without file", []string{"install", "--profile", ""}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := complete(t, tt.args...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCompletionInstalledModules(t *testing.T) {
	isolateHome(t)
	if out, err := run(t, "--registry", exampleRegistry, "install", "git", "nvim",
		"--set", "git.email=me@example.com", "--set", "git.name=Flam"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got, want := complete(t, "uninstall", ""), []string{"git", "nvim"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := complete(t, "uninstall", "nvim", ""), []string{"git"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompletionBackups(t *testing.T) {
	isolate(t)
	root, err := config.BackupsDir()
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	writeFiles(t, home, map[string]string{"a": "a\n", "b": "b\n"})
	b := backup.New(root, time.Date(2026, 11, 28, 15, 4, 5, 0, time.UTC))
	for _, f := range []string{"a", "b"} {
		if _, err := b.Save(filepath.Join(home, f), "m"); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := complete(t, "restore", ""), []string{"latest", b.ID}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	a := filepath.Join(home, "a")
	if got, want := complete(t, "restore", b.ID, a, ""), []string{filepath.Join(home, "b")}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCompletionScripts(t *testing.T) {
	isolate(t)
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		out, err := run(t, "completion", shell)
		if err != nil {
			t.Fatalf("%s: %v", shell, err)
		}
		if !strings.Contains(out, "flamconf") {
			t.Errorf("%s script doesn't mention flamconf:\n%.200s", shell, out)
		}
	}
}
