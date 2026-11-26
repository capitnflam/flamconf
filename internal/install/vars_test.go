package install

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/registry"
)

func TestResolveVars(t *testing.T) {
	m := &registry.Module{Name: "git", Variables: map[string]registry.Variable{
		"email":  {Prompt: "Git email"},
		"editor": {Prompt: "Editor", Default: "nvim"},
		"sign":   {Prompt: "Sign commits", Default: false},
	}}
	answers := func(a map[string]string) Asker {
		return func(_, name string, _ registry.Variable) (string, bool, error) {
			s, ok := a[name]
			return s, ok, nil
		}
	}
	for _, tc := range []struct {
		name    string
		saved   map[string]any
		set     map[string]string
		ask     Asker
		want    map[string]any
		wantErr string
	}{
		{
			name: "answers and defaults",
			ask:  answers(map[string]string{"email": "me@example.com", "editor": ""}),
			want: map[string]any{"email": "me@example.com", "editor": "nvim", "sign": false},
		},
		{
			name:  "saved beats asking, set beats saved",
			saved: map[string]any{"email": "old@example.com", "editor": "vim", "sign": true, "gone": "x"},
			set:   map[string]string{"editor": "emacs"},
			ask: func(string, string, registry.Variable) (string, bool, error) {
				return "", false, errors.New("should not ask")
			},
			want: map[string]any{"email": "old@example.com", "editor": "emacs", "sign": true},
		},
		{
			name:    "no value",
			ask:     answers(nil),
			wantErr: "pass --set git.email=VALUE",
		},
		{
			name:    "no asker",
			wantErr: `no value for git variable "email"`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveVars(m, tc.saved, tc.set, tc.ask)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
