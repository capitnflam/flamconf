package registry

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestEmptySubmodules(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		dirs  []string
		want  []string
	}{
		{name: "no .gitmodules", files: map[string]string{"registry.yaml": "name: r\n"}},
		{
			name: "fetched, empty and missing",
			files: map[string]string{
				".gitmodules": "[submodule \"tmux\"]\n\tpath = tmux\n\turl = https://example.com/tmux\r\n" +
					"[submodule \"zsh/plugins\"]\n\tpath = \"zsh/plugins\"\n" +
					"[submodule \"gone\"]\n\tpath=gone\n",
				"tmux/module.yaml": "name: tmux\n",
			},
			dirs: []string{"zsh/plugins"},
			want: []string{"zsh/plugins", "gone"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeRegistry(t, tc.files)
			for _, d := range tc.dirs {
				if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(d)), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			got, err := EmptySubmodules(root)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
