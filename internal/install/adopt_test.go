package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
)

func TestCheckAdoptable(t *testing.T) {
	requireSymlinks(t)
	home := t.TempDir()
	reg := filepath.Join(home, "dotfiles")
	cfgDir := filepath.Join(home, ".config", "flamconf")
	writeFiles(t, home, map[string]string{
		".vimrc":                     "x",
		".config/nvim/init.lua":      "x",
		".config/zsh/managed.zsh":    "x",
		".config/zsh/mine.zsh":       "x",
		"dotfiles/registry.yaml":     "name: r\n",
		".config/flamconf/state.yml": "x",
		".managedrc":                 "x",
	})
	if err := os.Symlink(filepath.Join(home, ".vimrc"), filepath.Join(home, ".link")); err != nil {
		t.Fatal(err)
	}
	st := &config.State{Modules: map[string][]config.InstalledFile{
		"zsh": {
			{Dest: filepath.Join(home, ".managedrc"), Install: "copy"},
			{Dest: filepath.Join(home, ".config", "zsh", "managed.zsh"), Install: "copy"},
		},
	}}
	for _, tc := range []struct {
		path string
		want string // "" means adoptable
	}{
		{".vimrc", ""},
		{".config/nvim", ""},
		{".config/zsh/mine.zsh", ""},
		{"missing", "does not exist"},
		{".link", "is a link"},
		{".managedrc", "already installed by module zsh"},
		{".config/zsh", "which module zsh installs"},
		{".config", "which module zsh installs"},
		{"", "home folder"},
		{"dotfiles", "flamconf uses itself"},
		{"dotfiles/registry.yaml", "flamconf uses itself"},
		{".config/flamconf", "flamconf uses itself"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			err := CheckAdoptable(filepath.Join(home, filepath.FromSlash(tc.path)), st, home, reg, cfgDir)
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}

	// A registry inside the adopted folder is refused too.
	if err := CheckAdoptable(home, st, "", reg); err == nil || !strings.Contains(err.Error(), "which module zsh installs") {
		t.Errorf("err = %v", err)
	}
	if err := CheckAdoptable(filepath.Join(home, ".config", "nvim"), st, "", filepath.Join(home, ".config")); err == nil {
		t.Error("a folder inside a kept-out folder should be refused")
	}
}
