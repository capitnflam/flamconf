package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, files map[string]string) string {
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

// lines formats findings as "severity path: message" for comparison.
func lines(groups []Group) []string {
	var out []string
	for _, g := range groups {
		for _, f := range g.Findings {
			s := g.Name + " " + f.Severity.String() + " "
			if f.Path != "" {
				s += f.Path + ": "
			}
			out = append(out, s+f.Message)
		}
	}
	return out
}

func TestLintExampleIsClean(t *testing.T) {
	groups, err := Lint("../../examples/registry")
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(groups); len(got) != 0 {
		t.Errorf("findings in the example registry:\n%s", strings.Join(got, "\n"))
	}
	if len(groups) == 0 {
		t.Error("no module groups")
	}
}

func TestLintInvalidRegistry(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": "name: a\nfiles:\n  - src: missing\n    dest: ~/x\n",
	})
	groups, err := Lint(root)
	if err != nil {
		t.Fatal(err)
	}
	got := lines(groups)
	if len(got) != 1 || !strings.Contains(got[0], `registry problem a/module.yaml: files[0]: src "missing" not found`) {
		t.Errorf("got %q", got)
	}
}

func TestLintNotARegistry(t *testing.T) {
	if _, err := Lint(t.TempDir()); err == nil {
		t.Error("want an error for a folder with no registry.yaml")
	}
}

func TestLintModule(t *testing.T) {
	tests := []struct {
		name   string
		module string
		files  map[string]string
		want   []string // each in one finding, in order
	}{
		{
			name:   "clean",
			module: "files:\n  - src: f.tmpl\n    dest: ~/f\nvariables:\n  x: {prompt: X}\n",
			files:  map[string]string{"f.tmpl": "{{ .Vars.x }} {{ .OS }}"},
		},
		{
			name:   "parse error",
			module: "files:\n  - src: f.tmpl\n    dest: ~/f\n",
			files:  map[string]string{"f.tmpl": "{{ if .OS }}"},
			want:   []string{"m problem m/f.tmpl: template: f.tmpl:1: unexpected EOF"},
		},
		{
			name:   "parse error in a tree",
			module: "files:\n  - src: d/\n    dest: ~/d\n",
			files:  map[string]string{"d/sub/f.tmpl": "{{ nope }}", "d/plain": "{{ nope }}"},
			want:   []string{`m problem m/d/sub/f.tmpl: template: f.tmpl:1: function "nope" not defined`},
		},
		{
			name:   "undeclared variable",
			module: "files:\n  - src: f.tmpl\n    dest: ~/f\nvariables:\n  editor: {prompt: E}\n",
			files:  map[string]string{"f.tmpl": "{{ .Vars.editor }}{{ .Vars.edtor }}"},
			want:   []string{"m problem m/f.tmpl: uses .Vars.edtor, which the module doesn't declare"},
		},
		{
			name:   "unknown field",
			module: "files:\n  - src: f.tmpl\n    dest: ~/f\n",
			files:  map[string]string{"f.tmpl": "{{ .Hostnme }}"},
			want:   []string{"m problem m/f.tmpl: uses .Hostnme, which templates don't have (they have .OS, .Arch"},
		},
		{
			name:   "unused variable",
			module: "files:\n  - src: f\n    dest: ~/f\nvariables:\n  b: {prompt: B}\n  a: {prompt: A}\n",
			files:  map[string]string{"f": "{{ .Vars.a }}"}, // not a template
			want: []string{
				"m warning m/module.yaml: variables.a: no template or dest uses it",
				"m warning m/module.yaml: variables.b: no template or dest uses it",
			},
		},
		{
			name:   "variable used in dest",
			module: "files:\n  - src: f\n    dest: '~/{{ .Vars.dir }}/f'\nvariables:\n  dir: {prompt: D}\n",
			files:  map[string]string{"f": ""},
		},
		{
			name:   "vars used as a whole",
			module: "files:\n  - src: f.tmpl\n    dest: ~/f\nvariables:\n  a: {prompt: A}\n",
			files:  map[string]string{"f.tmpl": `{{ index .Vars "a" }}`},
		},
		{
			name:   "bad dest",
			module: "files:\n  - src: f\n    dest:\n      linux: '~/{{ .Vars.x'\n      darwin: '{{ secret \"s\" }}'\n      windows: '~/{{ .Vars.y }}'\n",
			files:  map[string]string{"f": ""},
			want: []string{
				"m problem m/module.yaml: files[0] (f).dest: template: files[0] (f).dest:1: unclosed action",
				`m problem m/module.yaml: files[0] (f).dest: template: files[0] (f).dest:1: function "secret" not defined`,
				"m problem m/module.yaml: files[0] (f).dest: uses .Vars.y, which the module doesn't declare",
			},
		},
		{
			name:   "no dest for a platform",
			module: "files:\n  - src: f\n    dest: {linux: ~/f}\n",
			files:  map[string]string{"f": ""},
			want:   []string{"m warning m/module.yaml: files[0] (f): no dest for darwin, windows, so it isn't installed there"},
		},
		{
			name:   "platforms limit the check",
			module: "platforms: [linux, darwin]\nfiles:\n  - src: f\n    dest: {linux: ~/f, darwin: ~/g}\n",
			files:  map[string]string{"f": ""},
		},
		{
			name:   "when.os says it's on purpose",
			module: "files:\n  - src: f\n    dest: {darwin: ~/f}\n    when: {os: darwin}\n",
			files:  map[string]string{"f": ""},
		},
		{
			name:   "when.os without a dest",
			module: "files:\n  - src: f\n    dest: {darwin: ~/f}\n    when: {os: [darwin, linux]}\n",
			files:  map[string]string{"f": ""},
			want:   []string{"m warning m/module.yaml: files[0] (f): when.os includes linux, but dest has nothing for it"},
		},
		{
			name:   "when.os outside the platforms",
			module: "platforms: [linux]\nfiles:\n  - src: f\n    dest: ~/f\n    when: {os: windows}\n",
			files:  map[string]string{"f": ""},
			want:   []string{"m warning m/module.yaml: files[0] (f): when.os matches none of the module's platforms (linux), so it is never installed"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string]string{
				"registry.yaml": "name: r\n",
				"m/module.yaml": "name: m\n" + tt.module,
			}
			for k, v := range tt.files {
				files["m/"+k] = v
			}
			groups, err := Lint(writeFiles(t, files))
			if err != nil {
				t.Fatal(err)
			}
			got := lines(groups)
			if len(got) != len(tt.want) {
				t.Fatalf("got %d findings, want %d:\n%s", len(got), len(tt.want), strings.Join(got, "\n"))
			}
			for i, w := range tt.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("finding %d = %q, want it to contain %q", i, got[i], w)
				}
			}
		})
	}
}

func TestLintIncludes(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"registry.yaml":      "name: r\n",
		"shared/header.tmpl": "# {{ .Vars.who }} {{ .Hostnme }}\n",
		"a/module.yaml":      "name: a\nvariables:\n  who: {prompt: W}\nfiles:\n  - src: f.tmpl\n    dest: ~/f\n",
		"a/f.tmpl":           "{{ include \"shared/header.tmpl\" . }}{{ include \"shared/missing.tmpl\" . }}\n",
	})
	groups, err := Lint(root)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(lines(groups), "\n")
	if !strings.Contains(got, "shared/header.tmpl: uses .Hostnme") || !strings.Contains(got, `a/f.tmpl: include "shared/missing.tmpl"`) {
		t.Errorf("findings:\n%s", got)
	}
	if strings.Contains(got, "variables.who: no template") {
		t.Errorf("a variable used in an included template is used:\n%s", got)
	}
}

func TestLintSharedVariables(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"registry.yaml": "name: r\nvariables:\n  email: {prompt: Email}\n  editor: {prompt: Editor}\n  spare: {prompt: Spare}\n",
		"a/module.yaml": "name: a\nuses: [email, editor]\nfiles:\n  - src: f.tmpl\n    dest: ~/f\n",
		"a/f.tmpl":      "{{ .Vars.email }}\n",
	})
	groups, err := Lint(root)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(lines(groups), "\n")
	for _, want := range []string{
		"registry warning registry.yaml: variables.spare: no module uses it",
		"a warning a/module.yaml: uses[1]: no template or dest uses the shared variable editor",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, ".Vars.email, which the module doesn't declare") {
		t.Errorf("a shared variable the module uses counts as declared:\n%s", got)
	}
}

func TestLintTemplateDefaults(t *testing.T) {
	root := writeFiles(t, map[string]string{
		"registry.yaml": "name: r\n",
		"a/module.yaml": "name: a\nvariables:\n  email: {prompt: E, default: '{{ env \"EMAIL\" }}'}\n  host: {prompt: H, default: {linux: '{{ .Hostnme }}'}}\nfiles:\n  - src: f.tmpl\n    dest: ~/f\n",
		"a/f.tmpl":      "{{ .Vars.email }}{{ .Vars.host }}\n",
	})
	groups, err := Lint(root)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(lines(groups), "\n")
	if !strings.Contains(got, "variables.host.default: uses .Hostnme") {
		t.Errorf("findings:\n%s", got)
	}
	if strings.Contains(got, "variables.email.default") {
		t.Errorf("env in a default is fine:\n%s", got)
	}
}
