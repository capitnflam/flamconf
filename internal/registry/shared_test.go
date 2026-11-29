package registry

import (
	"errors"
	"strings"
	"testing"
)

func TestSharedVariables(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml":   "name: r\nvariables:\n  email: {prompt: Email}\n  editor: {prompt: Editor, default: vim}\n",
		"git/module.yaml": modYAML("git", "uses: [email]\n"), "git/f": "",
		"jj/module.yaml": modYAML("jj", "uses: [email, editor]\n"), "jj/f": "",
	})
	reg, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := reg.Modules["jj"].Shared["editor"]; got.Prompt != "Editor" || got.Default != "vim" {
		t.Errorf("jj shared editor = %+v", got)
	}
	if _, ok := reg.Modules["git"].Shared["editor"]; ok {
		t.Error("git doesn't use editor")
	}
}

func TestSharedVariableProblems(t *testing.T) {
	root := writeRegistry(t, map[string]string{
		"registry.yaml":   "name: r\nvariables:\n  email: {prompt: Email}\n  name: {}\n",
		"git/module.yaml": modYAML("git", "uses: [emial]\n"), "git/f": "",
		"jj/module.yaml": modYAML("jj", "uses: [email]\nvariables:\n  email: {prompt: E}\n"), "jj/f": "",
	})
	_, err := Load(root)
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %v", err)
	}
	got := strings.Join(invalid.Problems, "\n")
	for _, want := range []string{
		`git/module.yaml: uses[0]: no shared variable "emial" in registry.yaml`,
		`jj/module.yaml: variable "email" is both the module's own and a shared one it uses`,
		`registry.yaml: variables.name: prompt is required`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestSharedVariablesAcrossLayers(t *testing.T) {
	team := writeRegistry(t, map[string]string{
		"registry.yaml":   "name: team\nvariables:\n  email: {prompt: Work email}\n",
		"git/module.yaml": modYAML("git", "uses: [email]\n"), "git/f": "",
	})
	personal := writeRegistry(t, map[string]string{
		"registry.yaml":  "name: personal\nvariables:\n  email: {prompt: Your email, default: me@example.com}\n",
		"jj/module.yaml": modYAML("jj", "uses: [email]\n"), "jj/f": "",
	})
	reg, err := LoadLayers([]string{team, personal})
	if err != nil {
		t.Fatal(err)
	}
	// The higher layer's declaration wins, for the lower layer's modules too.
	for _, m := range []string{"git", "jj"} {
		if got := reg.Modules[m].Shared["email"].Prompt; got != "Your email" {
			t.Errorf("%s: email prompt = %q", m, got)
		}
	}
}
