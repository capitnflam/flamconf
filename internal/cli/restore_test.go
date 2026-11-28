package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
)

func TestRestore(t *testing.T) {
	home := isolateHome(t)
	gitconfig := filepath.Join(home, ".gitconfig")
	writeFiles(t, home, map[string]string{".gitconfig": "[user]\n  name = mine\n"})
	install := []string{"--registry", exampleRegistry, "install", "git", "--set", "git.email=e", "--set", "git.name=n", "--backup"}

	out, err := run(t, "restore")
	if err != nil || !strings.Contains(out, "No backups") {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := run(t, install...); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	out, err = run(t, "restore")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{", 1 file)", filepath.Join("~", ".gitconfig") + " (moved aside for git)", "flamconf restore <backup>"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	out, err = run(t, "restore", "latest", "--dry-run")
	if err != nil || !strings.Contains(out, "Dry run") || !strings.Contains(out, "[remove what flamconf installed there]") {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(gitconfig); strings.Contains(string(b), "mine") {
		t.Error("dry run must not restore anything")
	}

	if _, err := run(t, "restore", "latest", "~/.bashrc"); err == nil || !strings.Contains(err.Error(), "has no ~/.bashrc") {
		t.Errorf("unknown file: err = %v", err)
	}

	out, err = run(t, "restore", "latest", "~/.gitconfig")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "restored") || !strings.Contains(out, "Installing git again stops") {
		t.Errorf("output:\n%s", out)
	}
	if b, _ := os.ReadFile(gitconfig); !strings.Contains(string(b), "mine") {
		t.Errorf(".gitconfig = %q, want the backed-up one", b)
	}
	st, err := config.LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, owned := st.Owner(gitconfig); owned {
		t.Error("the restored file must no longer be tracked")
	}
	if out, _ := run(t, "restore"); !strings.Contains(out, "No backups") {
		t.Errorf("an emptied backup should be gone:\n%s", out)
	}
}

func TestRestoreRefusesChangedFile(t *testing.T) {
	home := isolateHome(t)
	writeFiles(t, home, map[string]string{".gitconfig": "mine\n"})
	install := []string{"--registry", exampleRegistry, "install", "git", "--set", "git.email=e", "--set", "git.name=n", "--backup"}
	if out, err := run(t, install...); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// Edit the copy flamconf installed: restoring would lose the edit.
	writeFiles(t, home, map[string]string{".gitconfig": "edited\n"})

	out, err := run(t, "restore", "latest")
	if err == nil || err.Error() != "1 file is in the way" || !strings.Contains(out, "changed since") {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".gitconfig")); string(b) != "edited\n" {
		t.Errorf(".gitconfig = %q, must be left alone", b)
	}
}

func TestRestoreErrors(t *testing.T) {
	isolate(t)
	for _, args := range [][]string{{"restore", "latest"}, {"restore", "20000101-000000"}, {"restore", ".."}} {
		if _, err := run(t, args...); err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
}
