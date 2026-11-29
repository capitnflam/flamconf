package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInstallFileSharedVars(t *testing.T) {
	path := filepath.Join(t.TempDir(), "machine.yaml")
	content := "vars:\n  email: me@home.example\n  editor: vim\n" +
		"modules:\n  git:\n" +
		"profiles:\n" +
		"  work:\n    hosts: [work-*]\n    vars:\n      email: me@work.example\n" +
		"  other:\n    hosts: [work-*]\n    vars:\n      email: other@example.com\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := LoadInstallFile(path)
	if err != nil {
		t.Fatal(err)
	}

	sel, err := f.Select(nil, "home")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"email": "me@home.example", "editor": "vim"}; !reflect.DeepEqual(sel.Vars, want) {
		t.Errorf("no profile: vars = %v", sel.Vars)
	}

	sel, err = f.Select([]string{"work"}, "home")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"email": "me@work.example", "editor": "vim"}; !reflect.DeepEqual(sel.Vars, want) {
		t.Errorf("work: vars = %v", sel.Vars)
	}

	// Two hostname matches answering a shared variable differently.
	if _, err := f.Select(nil, "work-laptop"); err == nil || !strings.Contains(err.Error(), "which answer email differently") {
		t.Errorf("err = %v", err)
	}
}

func TestInstallFileSharedVarsProblems(t *testing.T) {
	for _, tc := range []struct{ content, want string }{
		{"vars:\n  email: [a]\nmodules:\n  git:\n", `shared variable "email" must be a single value`},
		{"vars:\n  email:\nmodules:\n  git:\n", `shared variable "email" has no value`},
		{"modules:\n  git:\nprofiles:\n  w:\n    vars:\n      email: {a: b}\n", `profile w: shared variable "email" must be a single value`},
		{"modules:\n  git:\nprofiles:\n  w:\n    hosts: [x]\n", "profile w lists no modules or vars"},
	} {
		path := filepath.Join(t.TempDir(), "machine.yaml")
		if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadInstallFile(path); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: err = %v, want %q", tc.content, err, tc.want)
		}
	}
}
