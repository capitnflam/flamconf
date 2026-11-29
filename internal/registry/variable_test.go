package registry

import (
	"strings"
	"testing"
)

func TestVariableParse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		v       Variable
		answer  any
		want    any
		wantErr string
	}{
		{"untyped keeps a YAML bool", Variable{}, true, true, ""},
		{"untyped text", Variable{}, "x", "x", ""},
		{"string makes text", Variable{Type: VarString}, true, "true", ""},
		{"bool yes", Variable{Type: VarBool}, "Yes", true, ""},
		{"bool n", Variable{Type: VarBool}, "n", false, ""},
		{"bool from YAML", Variable{Type: VarBool}, false, false, ""},
		{"bool bad", Variable{Type: VarBool}, "maybe", nil, "is not yes or no"},
		{"int", Variable{Type: VarInt}, " 42 ", 42, ""},
		{"int from YAML", Variable{Type: VarInt}, 7, 7, ""},
		{"int bad", Variable{Type: VarInt}, "4.5", nil, "is not a whole number"},
		{"choice", Variable{Choices: []any{"zsh", "bash"}}, "bash", "bash", ""},
		{"not a choice", Variable{Choices: []any{"zsh", "bash"}}, "fish", nil, `"fish" is not one of zsh, bash`},
		{"int choice", Variable{Type: VarInt, Choices: []any{1, 2}}, "2", 2, ""},
		{"pattern", Variable{Pattern: `[^@]+@[^@]+`}, "me@example.com", "me@example.com", ""},
		{"pattern is whole", Variable{Pattern: `[a-z]+`}, "abc1", nil, `doesn't match [a-z]+`},
		{"a list", Variable{}, []any{"a"}, nil, "is not a single value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.v.Parse(tc.answer)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestVariableDefaultFor(t *testing.T) {
	v := Variable{Default: map[string]any{"linux": "xdg-open", "darwin": "open"}}
	if d, ok := v.DefaultFor("darwin"); !ok || d != "open" {
		t.Errorf("darwin = %v, %v", d, ok)
	}
	if _, ok := v.DefaultFor("windows"); ok {
		t.Error("windows has no default")
	}
	if d, ok := (Variable{Default: "x"}).DefaultFor("windows"); !ok || d != "x" {
		t.Errorf("plain default = %v, %v", d, ok)
	}
}

func TestVariableValidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    Variable
		want string
	}{
		{"ok", Variable{Prompt: "P", Type: VarBool, Default: true}, ""},
		{"template default", Variable{Prompt: "P", Type: VarInt, Default: `{{ env "N" }}`}, ""},
		{"no prompt", Variable{}, "prompt is required"},
		{"bad type", Variable{Prompt: "P", Type: "float"}, `type "float" must be string, bool or int`},
		{"pattern on bool", Variable{Prompt: "P", Type: VarBool, Pattern: "x"}, "pattern only applies to a string variable"},
		{"bad pattern", Variable{Prompt: "P", Pattern: "("}, "pattern:"},
		{"bad choice", Variable{Prompt: "P", Type: VarInt, Choices: []any{"a"}}, "v.choices[0]"},
		{"default not a choice", Variable{Prompt: "P", Choices: []any{"a"}, Default: "b"}, `v.default: "b" is not one of a`},
		{"bad default type", Variable{Prompt: "P", Type: VarBool, Default: "sure"}, "v.default:"},
		{"default by platform", Variable{Prompt: "P", Type: VarInt, Default: map[string]any{"linux": 1, "plan9": 2}}, `unknown platform "plan9"`},
		{"bad default for a platform", Variable{Prompt: "P", Type: VarInt, Default: map[string]any{"linux": "x"}}, "v.default.linux:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(tc.v.validate("v"), "\n")
			if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
				t.Errorf("problems = %q, want %q", got, tc.want)
			}
		})
	}
}
