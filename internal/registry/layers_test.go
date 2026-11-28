package registry

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestLoadLayers(t *testing.T) {
	team := writeRegistry(t, map[string]string{
		"registry.yaml":   "name: team\n",
		"git/module.yaml": modYAML("git", "description: team git\n"), "git/f": "",
		"zsh/module.yaml": modYAML("zsh", "description: team zsh\n"), "zsh/f": "",
		"tmux/module.yaml": modYAML("tmux", ""), "tmux/f": "",
	})
	personal := writeRegistry(t, map[string]string{
		"registry.yaml":   "name: personal\n",
		"zsh/module.yaml": modYAML("zsh", "description: my zsh\nrequires: [git]\n"), "zsh/f": "",
		"nvim/module.yaml": modYAML("nvim", "requires: [tmux]\n"), "nvim/f": "",
	})
	laptop := writeRegistry(t, map[string]string{
		"registry.yaml":   "name: laptop\n",
		"zsh/module.yaml": modYAML("zsh", "description: laptop zsh\n"), "zsh/f": "",
	})

	reg, err := LoadLayers([]string{team, personal, laptop})
	if err != nil {
		t.Fatal(err)
	}
	if got := reg.ModuleNames(); !reflect.DeepEqual(got, []string{"git", "nvim", "tmux", "zsh"}) {
		t.Errorf("modules = %v", got)
	}
	if reg.Name != "laptop" || reg.Root != laptop {
		t.Errorf("top layer = %s at %s, want laptop at %s", reg.Name, reg.Root, laptop)
	}
	if got := reg.LayerNames(); got != "team + personal + laptop" {
		t.Errorf("LayerNames() = %q", got)
	}
	if got := reg.Roots(); !reflect.DeepEqual(got, []string{team, personal, laptop}) {
		t.Errorf("Roots() = %v", got)
	}
	for _, tc := range []struct {
		module, layer, root, desc string
		overrides                 []string
	}{
		{"git", "team", team, "team git", nil},
		{"nvim", "personal", personal, "", nil},
		{"zsh", "laptop", laptop, "laptop zsh", []string{"team", "personal"}},
	} {
		m := reg.Modules[tc.module]
		if m.Layer != tc.layer || m.Root != tc.root || m.Description != tc.desc || !reflect.DeepEqual(m.Overrides, tc.overrides) {
			t.Errorf("%s: layer %s, root %s, description %q, overrides %v; want %s, %s, %q, %v",
				tc.module, m.Layer, m.Root, m.Description, m.Overrides, tc.layer, tc.root, tc.desc, tc.overrides)
		}
	}
	// The module replaces the lower ones as a whole: the laptop zsh has no
	// requirements, though the personal one had.
	if r := reg.Modules["zsh"].Requires; len(r) != 0 {
		t.Errorf("zsh requires %v, want nothing from the lower layers", r)
	}
	// Each layer is still there on its own.
	if len(reg.Layers) != 3 || reg.Layers[0].Modules["zsh"].Description != "team zsh" {
		t.Errorf("layers not kept: %+v", reg.Layers)
	}
}

func TestLoadSingleLayerHasNoLayers(t *testing.T) {
	reg, err := Load(exampleRegistry)
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.Layers) != 0 || len(reg.Roots()) != 1 || reg.LayerNames() != reg.Name {
		t.Errorf("single registry: layers %v, roots %v, names %q", reg.Layers, reg.Roots(), reg.LayerNames())
	}
	for _, m := range reg.Modules {
		if m.Root != reg.Root || m.Layer != reg.Name || len(m.Overrides) != 0 {
			t.Errorf("%s: root %s, layer %s, overrides %v", m.Name, m.Root, m.Layer, m.Overrides)
		}
	}
}

func TestLoadLayersErrors(t *testing.T) {
	team := writeRegistry(t, map[string]string{
		"registry.yaml":   "name: team\n",
		"git/module.yaml": modYAML("git", ""), "git/f": "",
	})
	for _, tc := range []struct {
		name  string
		upper map[string]string
		want  string
	}{
		{
			name: "requirement in no layer",
			upper: map[string]string{
				"registry.yaml":   "name: personal\n",
				"zsh/module.yaml": modYAML("zsh", "requires: [nope]\n"), "zsh/f": "",
			},
			want: `personal: zsh/module.yaml: requires unknown module "nope"`,
		},
		{
			name: "loop across layers",
			upper: map[string]string{
				"registry.yaml":   "name: personal\n",
				"git/module.yaml": modYAML("git", "requires: [zsh]\n"), "git/f": "",
				"zsh/module.yaml": modYAML("zsh", "requires: [git]\n"), "zsh/f": "",
			},
			want: "modules require each other in a loop: git -> zsh -> git",
		},
		{
			name: "same name",
			upper: map[string]string{
				"registry.yaml": "name: team\n",
			},
			want: `are both named "team"`,
		},
		{
			name: "invalid layer",
			upper: map[string]string{
				"registry.yaml":   "name: personal\n",
				"zsh/module.yaml": modYAML("zsh", "bogus: 1\n"), "zsh/f": "",
			},
			want: "field bogus not found",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadLayers([]string{team, writeRegistry(t, tc.upper)})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}

	if _, err := LoadLayers([]string{team, team}); err == nil || !strings.Contains(err.Error(), "layered twice") {
		t.Errorf("same folder twice: %v", err)
	}
	// A layer that only makes sense on top of another is invalid alone.
	personal := writeRegistry(t, map[string]string{
		"registry.yaml":   "name: personal\n",
		"zsh/module.yaml": modYAML("zsh", "requires: [git]\n"), "zsh/f": "",
	})
	var invalid *ValidationError
	if _, err := Load(personal); !errors.As(err, &invalid) {
		t.Errorf("personal alone: %v", err)
	}
}

// modYAML is a module.yaml for a module installing one file, f, with more
// fields after it.
func modYAML(name, more string) string {
	return "name: " + name + "\nfiles:\n  - src: f\n    dest: ~/." + name + "\n" + more
}
