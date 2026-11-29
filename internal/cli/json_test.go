package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func decodeJSON(t *testing.T, out string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(out), v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
}

func TestListJSON(t *testing.T) {
	isolate(t)
	out, err := run(t, "--registry", exampleRegistry, "list", "--json", "--os", "windows")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var got struct {
		OS      string
		Modules []struct {
			Name, Description string
			Platforms         []string
			Supported         bool
			Layer             string
		}
	}
	decodeJSON(t, out, &got)
	if got.OS != "windows" || len(got.Modules) == 0 {
		t.Fatalf("list --json = %+v", got)
	}
	byName := map[string]int{}
	for i, m := range got.Modules {
		byName[m.Name] = i
	}
	zsh, git := got.Modules[byName["zsh"]], got.Modules[byName["git"]]
	if zsh.Supported || strings.Join(zsh.Platforms, ",") != "linux,darwin" || zsh.Description == "" {
		t.Errorf("zsh = %+v", zsh)
	}
	if !git.Supported || git.Platforms == nil || len(git.Platforms) != 0 || git.Layer != "" {
		t.Errorf("git = %+v", git)
	}
}

func TestStatusAndDoctorJSON(t *testing.T) {
	home := isolateHome(t)
	toolsOnPath(t, "git", "nvim")
	if out, err := run(t, "--registry", exampleRegistry, "install", "git", "nvim",
		"--set", "git.email=me@example.com", "--set", "git.name=Flam"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	type status struct {
		Modules []struct {
			Name, Error string
			Files       []struct{ Dest, State, Install, Detail string }
		}
		Files, Attention, Unchecked int
	}
	out, err := run(t, "--registry", exampleRegistry, "status", "--json")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var st status
	decodeJSON(t, out, &st)
	if len(st.Modules) != 2 || st.Files == 0 || st.Attention != 0 || st.Unchecked != 0 {
		t.Fatalf("status --json = %+v", st)
	}
	git := st.Modules[0]
	if git.Name != "git" || git.Files[0].Dest != filepath.Join(home, ".gitconfig") || git.Files[0].State != "in-sync" || git.Files[0].Install != "copy" {
		t.Errorf("git = %+v", git)
	}

	out, err = run(t, "--registry", exampleRegistry, "doctor", "--json")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	type doctorOut struct {
		Modules []struct {
			Name     string
			Findings []struct{ Severity, Path, Message, Fix string }
		}
		Problems, Warnings int
	}
	var doc doctorOut
	decodeJSON(t, out, &doc)
	if doc.Problems != 0 || len(doc.Modules) != 2 || doc.Modules[0].Findings == nil || len(doc.Modules[0].Findings) != 0 {
		t.Errorf("doctor --json = %+v", doc)
	}

	// Something to fix: status reports it, doctor reports it and fails.
	toolsOnPath(t, "git")
	if err := os.Remove(filepath.Join(nvimDir(home), "init.lua")); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "--registry", exampleRegistry, "status", "--json")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	st = status{}
	decodeJSON(t, out, &st)
	if st.Attention != 1 {
		t.Errorf("attention = %d\n%s", st.Attention, out)
	}
	found := false
	for _, f := range st.Modules[1].Files {
		found = found || f.State == "missing"
	}
	if !found {
		t.Errorf("no missing file in:\n%s", out)
	}

	var stdout strings.Builder
	cmd := NewRootCmd("test")
	cmd.SetOut(&stdout)
	cmd.SetErr(&strings.Builder{})
	cmd.SetArgs([]string{"--registry", exampleRegistry, "doctor", "--json"})
	err = cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "found 2 problems") {
		t.Errorf("doctor --json err = %v", err)
	}
	doc = doctorOut{}
	decodeJSON(t, stdout.String(), &doc)
	if doc.Problems != 2 || len(doc.Modules[1].Findings) != 2 || doc.Modules[1].Findings[0].Severity != "problem" || doc.Modules[1].Findings[0].Fix == "" {
		t.Errorf("doctor --json = %+v", doc)
	}
}

func TestJSONNothingInstalled(t *testing.T) {
	isolate(t)
	for _, c := range []string{"status", "doctor"} {
		out, err := run(t, "--registry", exampleRegistry, c, "--json")
		if err != nil {
			t.Fatalf("%s: %v\n%s", c, err, out)
		}
		var got struct{ Modules []any }
		decodeJSON(t, out, &got)
		if got.Modules == nil || len(got.Modules) != 0 {
			t.Errorf("%s --json = %s", c, out)
		}
	}
}
