package doctor

import (
	"errors"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
)

func TestFiles(t *testing.T) {
	tests := []struct {
		name     string
		file     install.FileStatus
		severity Severity
		want     string // in the message
		fix      string // in the fix
	}{
		{"in sync", install.FileStatus{State: install.InSync}, -1, "", ""},
		{"once file", install.FileStatus{State: install.Kept, Once: true}, -1, "", ""},
		{"fallback copy", install.FileStatus{State: install.InSync, Fallback: true}, Warning, "symlinks can't be created", "turn it back into a link"},
		{"missing", install.FileStatus{State: install.Missing}, Problem, "missing", "flamconf install zsh"},
		{"outdated", install.FileStatus{State: install.Outdated, Detail: "now installed as a link"}, Problem, "out of date: now installed as a link", "flamconf install zsh"},
		{"broken", install.FileStatus{State: install.Broken, Detail: "points to x, which is missing"}, Problem, "broken: points to x", "flamconf install zsh"},
		{"dropped", install.FileStatus{State: install.Dropped}, Problem, "dropped", "flamconf install zsh"},
		{"edited", install.FileStatus{State: install.Edited}, Problem, "edited", "flamconf save zsh"},
		{"edited template", install.FileStatus{State: install.Edited, Template: true}, Problem, "edited", "into the template by hand (see `flamconf diff`)"},
		{"replaced", install.FileStatus{State: install.Replaced, Detail: "replaced by a plain file"}, Problem, "replaced by a plain file", "flamconf save zsh"},
		{"retargeted", install.FileStatus{State: install.Retargeted, Detail: "points to y"}, Problem, "retargeted: points to y", "delete the link"},
		{"blocked", install.FileStatus{State: install.Blocked}, Problem, "in the way", "--backup zsh"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.file.Dest = "/home/me/.zshrc"
			got := Files("zsh", []install.FileStatus{tt.file})
			if tt.severity < 0 {
				if len(got) != 0 {
					t.Fatalf("got %+v, want no finding", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("got %d findings, want 1", len(got))
			}
			f := got[0]
			if f.Severity != tt.severity || f.Path != tt.file.Dest ||
				!strings.Contains(f.Message, tt.want) || !strings.Contains(f.Fix, tt.fix) {
				t.Errorf("got %+v, want %v with %q, fix %q", f, tt.severity, tt.want, tt.fix)
			}
		})
	}
}

func TestTools(t *testing.T) {
	var m registry.Module
	err := yaml.Unmarshal([]byte(`
name: fd
tools:
  - git
  - {linux: fdfind, darwin: fd}
commands:
  - run: {linux: sudo apt install fd-find, darwin: brew install fd}
`), &m)
	if err != nil {
		t.Fatal(err)
	}
	onPath := map[string]bool{"git": true, "fd": true}
	look := func(name string) (string, error) {
		if onPath[name] {
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("not found")
	}

	if got := Tools(&m, "darwin", nil, look); len(got) != 0 {
		t.Errorf("darwin: got %+v, want nothing missing", got)
	}
	got := Tools(&m, "linux", nil, look)
	if len(got) != 1 || got[0].Severity != Problem || !strings.Contains(got[0].Message, "`fdfind` is not on PATH") ||
		len(got[0].Commands) != 1 || got[0].Commands[0] != "sudo apt install fd-find" {
		t.Errorf("linux: got %+v", got)
	}
	// windows has no fd entry and no command: only git is checked.
	onPath["git"] = false
	got = Tools(&m, "windows", nil, look)
	if len(got) != 1 || !strings.Contains(got[0].Message, "`git`") || got[0].Fix != "install it" || got[0].Commands != nil {
		t.Errorf("windows: got %+v", got)
	}
}

func TestCount(t *testing.T) {
	p, w := Count([]Finding{{Severity: Problem}, {Severity: Warning}, {Severity: Problem}})
	if p != 2 || w != 1 {
		t.Errorf("Count = %d, %d, want 2, 1", p, w)
	}
}

func TestToolsSuggestsTheDistrosCommand(t *testing.T) {
	m := registry.Module{
		Tools: []registry.PerOS{{All: "nvim"}},
		Commands: []registry.Command{{Run: registry.PerOS{ByOS: map[string]string{
			"linux": "sudo apt install neovim", "linux/arch": "sudo pacman -S neovim",
		}}}},
	}
	none := func(string) (string, error) { return "", errors.New("not found") }
	got := Tools(&m, "linux", []string{"arch"}, none)
	if len(got) != 1 || len(got[0].Commands) != 1 || got[0].Commands[0] != "sudo pacman -S neovim" {
		t.Errorf("got %+v", got)
	}
}
