package render

import (
	"reflect"
	"strings"
	"testing"
)

func TestInspect(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		dest    bool
		vars    []string
		unknown []string
		partial bool
		err     string
	}{
		{name: "plain text", text: "hello", vars: []string{}, unknown: []string{}},
		{name: "vars and facts", text: "{{ .Vars.b }} {{ .OS }} {{ .Vars.a }} {{ .Vars.b }}", vars: []string{"a", "b"}, unknown: []string{}},
		{name: "unknown field", text: "{{ .Foo }} {{ .Home }}", vars: []string{}, unknown: []string{"Foo"}},
		{name: "in if and pipelines", text: `{{ if eq .Vars.x "1" }}{{ .Vars.y | printf "%s" }}{{ else }}{{ (.Vars.z) }}{{ end }}`, vars: []string{"x", "y", "z"}, unknown: []string{}},
		{name: "dot changes in with", text: "{{ with .Vars.x }}{{ .Foo }}{{ $.Vars.y }}{{ else }}{{ .Vars.z }}{{ end }}", vars: []string{"x", "y", "z"}, unknown: []string{}},
		{name: "dot changes in range", text: "{{ range .Vars.list }}{{ .Name }}{{ end }}", vars: []string{"list"}, unknown: []string{}},
		{name: "vars as a whole", text: `{{ index .Vars "x" }}`, vars: []string{}, unknown: []string{}, partial: true},
		{name: "defined template", text: `{{ define "t" }}{{ .Vars.x }}{{ end }}{{ template "t" . }}`, vars: []string{}, unknown: []string{}, partial: true},
		{name: "secret and env", text: `{{ secret "a" }}{{ env "B" }}`, vars: []string{}, unknown: []string{}},
		{name: "parse error", text: "{{ .Vars.x ", err: "unclosed action"},
		{name: "unknown function", text: "{{ nope }}", err: `function "nope" not defined`},
		{name: "dest", text: `{{ env "X" }}/{{ .Vars.dir }}`, dest: true, vars: []string{"dir"}, unknown: []string{}},
		{name: "no secret in dest", text: `{{ secret "a" }}`, dest: true, err: `function "secret" not defined`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Inspect("f.tmpl", tt.text, tt.dest)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Vars, tt.vars) {
				t.Errorf("Vars = %q, want %q", got.Vars, tt.vars)
			}
			if !reflect.DeepEqual(got.Unknown, tt.unknown) {
				t.Errorf("Unknown = %q, want %q", got.Unknown, tt.unknown)
			}
			if got.Partial != tt.partial {
				t.Errorf("Partial = %v, want %v", got.Partial, tt.partial)
			}
		})
	}
}

// Fields must match what Data gives templates.
func TestFieldsMatchData(t *testing.T) {
	for _, f := range Fields {
		if _, err := Text("t", "{{ ."+f+" }}", Data{Vars: map[string]any{}}); err != nil {
			t.Errorf("field %s: %v", f, err)
		}
	}
}
