package install

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

func TestResolveVars(t *testing.T) {
	m := &registry.Module{Name: "git", Variables: map[string]registry.Variable{
		"email":  {Prompt: "Git email"},
		"editor": {Prompt: "Editor", Default: "nvim"},
		"sign":   {Prompt: "Sign commits", Default: false},
	}}
	answers := func(a map[string]string) Asker {
		return func(q Question) (string, bool, error) {
			s, ok := a[q.Name]
			return s, ok, nil
		}
	}
	for _, tc := range []struct {
		name    string
		saved   map[string]any
		given   map[string]any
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
			ask: func(Question) (string, bool, error) {
				return "", false, errors.New("should not ask")
			},
			want: map[string]any{"email": "old@example.com", "editor": "emacs", "sign": true},
		},
		{
			name:  "install file beats saved, set beats install file",
			saved: map[string]any{"email": "old@example.com", "editor": "vim"},
			given: map[string]any{"email": "file@example.com", "editor": "nano", "sign": true},
			set:   map[string]string{"editor": "emacs"},
			ask: func(Question) (string, bool, error) {
				return "", false, errors.New("should not ask")
			},
			want: map[string]any{"email": "file@example.com", "editor": "emacs", "sign": true},
		},
		{
			name:  "install file answers some, the rest are asked",
			given: map[string]any{"editor": "nano"},
			ask:   answers(map[string]string{"email": "me@example.com"}),
			want:  map[string]any{"email": "me@example.com", "editor": "nano", "sign": false},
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
			got, err := ResolveVars(m, render.Facts{OS: "linux"}, tc.saved, tc.given, tc.set, tc.ask)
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

func TestCheckVars(t *testing.T) {
	m := &registry.Module{Name: "git", Variables: map[string]registry.Variable{"email": {Prompt: "Git email"}}}
	if err := CheckVars(m, map[string]any{"email": "x"}, "machine.yaml"); err != nil {
		t.Errorf("known variable: %v", err)
	}
	if err := CheckVars(m, nil, "machine.yaml"); err != nil {
		t.Errorf("no variables: %v", err)
	}
	err := CheckVars(m, map[string]any{"mail": "x"}, "machine.yaml")
	if want := `machine.yaml: module git has no variable "mail"`; err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
}

func TestSharedResolvesOnce(t *testing.T) {
	email := registry.Variable{Prompt: "Email"}
	editor := registry.Variable{Prompt: "Editor", Default: "vim"}
	git := &registry.Module{Name: "git", Uses: []string{"email"}, Shared: map[string]registry.Variable{"email": email}}
	jj := &registry.Module{Name: "jj", Uses: []string{"email", "editor"}, Shared: map[string]registry.Variable{"email": email, "editor": editor}}
	asked := 0
	s := &Shared{Ask: func(q Question) (string, bool, error) {
		asked++
		if q.Module != "" {
			t.Errorf("shared variable asked for module %q", q.Module)
		}
		if q.Name == "email" {
			return "me@example.com", true, nil
		}
		return "", false, nil
	}}
	for _, m := range []*registry.Module{git, jj} {
		if _, err := s.For(m); err != nil {
			t.Fatal(err)
		}
	}
	if asked != 2 {
		t.Errorf("asked %d times, want once per variable", asked)
	}
	want := map[string]any{"email": "me@example.com", "editor": "vim"}
	if !reflect.DeepEqual(s.Resolved, want) {
		t.Errorf("Resolved = %v, want %v", s.Resolved, want)
	}
}

func TestSharedOrder(t *testing.T) {
	v := registry.Variable{Prompt: "Email", Default: "default"}
	m := &registry.Module{Name: "git", Uses: []string{"email"}, Shared: map[string]registry.Variable{"email": v}}
	for _, tc := range []struct {
		name string
		s    Shared
		want any
	}{
		{"set wins", Shared{Set: map[string]string{"email": "set"}, Given: map[string]any{"email": "given"}, Saved: map[string]any{"email": "saved"}}, "set"},
		{"then given", Shared{Given: map[string]any{"email": "given"}, Saved: map[string]any{"email": "saved"}}, "given"},
		{"then saved", Shared{Saved: map[string]any{"email": "saved"}}, "saved"},
		{"then default", Shared{}, "default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.s.For(m)
			if err != nil {
				t.Fatal(err)
			}
			if got["email"] != tc.want {
				t.Errorf("email = %v, want %v", got["email"], tc.want)
			}
		})
	}
	m.Shared["email"] = registry.Variable{Prompt: "Email"}
	if _, err := (&Shared{}).For(m); err == nil || !strings.Contains(err.Error(), "pass --set email=VALUE") {
		t.Errorf("err = %v", err)
	}
}

func TestWithShared(t *testing.T) {
	got := WithShared(map[string]any{"a": 1}, map[string]any{"b": 2})
	if !reflect.DeepEqual(got, map[string]any{"a": 1, "b": 2}) {
		t.Errorf("got %v", got)
	}
}

func TestResolveVarsTypesAndDefaults(t *testing.T) {
	t.Setenv("FLAMCONF_TEST_EMAIL", "env@example.com")
	t.Setenv("FLAMCONF_TEST_UNSET", "")
	m := &registry.Module{Name: "app", Variables: map[string]registry.Variable{
		"sign":   {Prompt: "Sign", Type: registry.VarBool, Default: false},
		"jobs":   {Prompt: "Jobs", Type: registry.VarInt, Default: 4},
		"email":  {Prompt: "Email", Default: `{{ env "FLAMCONF_TEST_EMAIL" }}`},
		"host":   {Prompt: "Host", Default: "{{ .Hostname }}-{{ .OS }}"},
		"opener": {Prompt: "Opener", Default: map[string]any{"linux": "xdg-open", "darwin": "open"}},
		"shell":  {Prompt: "Shell", Choices: []any{"zsh", "bash"}, Default: "zsh"},
	}}
	facts := render.Facts{OS: "darwin", Hostname: "mac"}
	var problems []string
	answers := map[string][]string{"sign": {"perhaps", "yes"}, "shell": {"fish", "bash"}}
	ask := func(q Question) (string, bool, error) {
		if q.Problem != nil {
			problems = append(problems, q.Name+": "+q.Problem.Error())
		}
		if q.Name == "host" && q.Default != "mac-darwin" {
			t.Errorf("host default shown as %v", q.Default)
		}
		a := answers[q.Name]
		if len(a) == 0 {
			return "", false, nil
		}
		answers[q.Name] = a[1:]
		return a[0], true, nil
	}
	got, err := ResolveVars(m, facts, nil, nil, nil, ask)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"sign": true, "jobs": 4, "email": "env@example.com", "host": "mac-darwin", "opener": "open", "shell": "bash"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
	wantProblems := []string{`shell: "fish" is not one of zsh, bash`, `sign: "perhaps" is not yes or no`}
	if !reflect.DeepEqual(problems, wantProblems) {
		t.Errorf("problems = %q, want %q", problems, wantProblems)
	}

	// A platform with no default, and an empty template default, must be answered.
	m2 := &registry.Module{Name: "app", Variables: map[string]registry.Variable{
		"opener": {Prompt: "Opener", Default: map[string]any{"linux": "xdg-open"}},
	}}
	if _, err := ResolveVars(m2, render.Facts{OS: "windows"}, nil, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "pass --set app.opener=VALUE") {
		t.Errorf("err = %v", err)
	}
	m3 := &registry.Module{Name: "app", Variables: map[string]registry.Variable{
		"email": {Prompt: "Email", Default: `{{ env "FLAMCONF_TEST_UNSET" }}`},
	}}
	if _, err := ResolveVars(m3, facts, nil, nil, nil, nil); err == nil || !strings.Contains(err.Error(), "no value for app variable") {
		t.Errorf("err = %v", err)
	}
}

func TestResolveVarsRefusesBadValues(t *testing.T) {
	m := &registry.Module{Name: "app", Variables: map[string]registry.Variable{
		"jobs": {Prompt: "Jobs", Type: registry.VarInt},
	}}
	if _, err := ResolveVars(m, render.Facts{}, nil, nil, map[string]string{"jobs": "many"}, nil); err == nil || !strings.Contains(err.Error(), `--set app.jobs: "many" is not a whole number`) {
		t.Errorf("set: err = %v", err)
	}
	if _, err := ResolveVars(m, render.Facts{}, nil, map[string]any{"jobs": "many"}, nil, nil); err == nil || !strings.Contains(err.Error(), "install file: app variable \"jobs\"") {
		t.Errorf("given: err = %v", err)
	}
	// A saved answer that no longer fits is asked again.
	got, err := ResolveVars(m, render.Facts{}, map[string]any{"jobs": "many"}, nil, nil, func(Question) (string, bool, error) { return "3", true, nil })
	if err != nil || got["jobs"] != 3 {
		t.Errorf("saved: got %v, %v", got, err)
	}
}
