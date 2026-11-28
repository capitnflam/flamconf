package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestLintExample(t *testing.T) {
	isolate(t)
	for _, args := range [][]string{
		{"lint", exampleRegistry},
		{"--registry", exampleRegistry, "lint", "--strict"},
	} {
		out, err := run(t, args...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		for _, want := range []string{"zsh: ok", "No problems found."} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: missing %q in:\n%s", args, want, out)
			}
		}
	}
}

func TestLintFindings(t *testing.T) {
	isolate(t)
	warnOnly := writeTree(t, map[string]string{
		"registry.yaml": "name: r\n",
		"m/module.yaml": "name: m\nfiles:\n  - src: f\n    dest: {linux: ~/f}\n",
		"m/f":           "",
	})
	broken := writeTree(t, map[string]string{
		"registry.yaml": "name: r\n",
		"m/module.yaml": "name: m\nfiles:\n  - src: f.tmpl\n    dest: {linux: ~/f}\n",
		"m/f.tmpl":      "{{ .Vars.x }}",
	})
	tests := []struct {
		name string
		args []string
		err  string
		want []string
	}{
		{"warnings pass", []string{"lint", warnOnly}, "",
			[]string{"m\n  warning: m/module.yaml: files[0] (f): no dest for darwin, windows", "    fix: add a dest for darwin, windows", "No problems found, 1 warning."}},
		{"strict fails on warnings", []string{"lint", "--strict", warnOnly}, "found 1 warning", nil},
		{"problems fail", []string{"lint", broken}, "found 1 problem and 1 warning",
			[]string{"  problem: m/f.tmpl: uses .Vars.x, which the module doesn't declare"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := run(t, tt.args...)
			if tt.err == "" && err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if tt.err != "" && (err == nil || err.Error() != tt.err) {
				t.Fatalf("err = %v, want %q\n%s", err, tt.err, out)
			}
			for _, w := range tt.want {
				if !strings.Contains(out, w) {
					t.Errorf("missing %q in:\n%s", w, out)
				}
			}
		})
	}
}

func TestLintNoRegistry(t *testing.T) {
	isolate(t)
	if _, err := run(t, "lint"); err == nil {
		t.Error("want an error when no registry is set")
	}
}
