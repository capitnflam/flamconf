package registry

import (
	"strings"
	"testing"
)

func TestCommandRunFor(t *testing.T) {
	c := Command{Run: PerOS{ByOS: map[string]string{
		"linux":        "apt install x",
		"linux/debian": "apt-get install x",
		"linux/fedora": "dnf install x",
		"linux/arch":   "pacman -S x",
		"darwin":       "brew install x",
	}}}
	for _, tc := range []struct {
		goos    string
		distros []string
		want    string
	}{
		{"linux", []string{"arch"}, "pacman -S x"},
		{"linux", []string{"ubuntu", "debian"}, "apt-get install x"}, // ID_LIKE
		{"linux", []string{"rocky", "rhel", "centos", "fedora"}, "dnf install x"},
		{"linux", []string{"gentoo"}, "apt install x"}, // plain linux
		{"linux", nil, "apt install x"},
		{"darwin", []string{"arch"}, "brew install x"},
	} {
		if got, ok := c.RunFor(tc.goos, tc.distros); !ok || got != tc.want {
			t.Errorf("%s %v = %q, %v, want %q", tc.goos, tc.distros, got, ok, tc.want)
		}
	}
	if _, ok := c.RunFor("windows", nil); ok {
		t.Error("windows has no command")
	}
	// Only distribution keys: other distributions get nothing.
	only := Command{Run: PerOS{ByOS: map[string]string{"linux/arch": "pacman -S x"}}}
	if _, ok := only.RunFor("linux", []string{"ubuntu", "debian"}); ok {
		t.Error("ubuntu has no command")
	}
	// A plain string is for every platform and distribution.
	if got, ok := (Command{Run: PerOS{All: "x"}}).RunFor("linux", []string{"arch"}); !ok || got != "x" {
		t.Errorf("plain = %q, %v", got, ok)
	}
}

func TestValidateRun(t *testing.T) {
	got := strings.Join(validateRun(PerOS{ByOS: map[string]string{
		"linux/arch": "a", "linux/": "b", "linux/Arch Linux": "c", "darwin/x": "d", "plan9": "e",
	}}, "commands[0].run"), "\n")
	for _, want := range []string{
		`"linux/": a distribution is named as in /etc/os-release`,
		`"linux/Arch Linux": a distribution`,
		`unknown platform "darwin/x"`,
		`unknown platform "plan9"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"linux/arch"`) {
		t.Errorf("linux/arch is fine:\n%s", got)
	}
}
