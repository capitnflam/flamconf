package render

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestHelpers(t *testing.T) {
	data := Data{Facts: Facts{OS: "linux", Hostname: "Work-Laptop"}, Vars: map[string]any{
		"name": "  Ada Lovelace ", "empty": "", "list": []any{"a", 1}, "off": false,
	}}
	for _, tc := range []struct{ tmpl, want string }{
		{`{{ .Hostname | lower }}`, "work-laptop"},
		{`{{ .Hostname | upper }}`, "WORK-LAPTOP"},
		{`[{{ .Vars.name | trim }}]`, "[Ada Lovelace]"},
		{`{{ .Hostname | replace "-" "_" }}`, "Work_Laptop"},
		{`{{ .Hostname | split "-" | join "+" }}`, "Work+Laptop"},
		{`{{ join "," .Vars.list }}`, "a,1"},
		{`{{ if .Hostname | contains "Laptop" }}yes{{ end }}`, "yes"},
		{`{{ if .Hostname | hasPrefix "Work" }}yes{{ end }}`, "yes"},
		{`{{ if .Hostname | hasSuffix "top" }}yes{{ end }}`, "yes"},
		{`{{ .Vars.empty | default "none" }}`, "none"},
		{`{{ .Vars.off | default "dflt" }}`, "dflt"},
		{`{{ .OS | default "none" }}`, "linux"},
		{`{{ .Vars.name | trim | quote }}`, `"Ada Lovelace"`},
	} {
		got, err := Text("t", tc.tmpl, data)
		if err != nil {
			t.Errorf("%s: %v", tc.tmpl, err)
			continue
		}
		if string(got) != tc.want {
			t.Errorf("%s = %q, want %q", tc.tmpl, got, tc.want)
		}
	}
	// Destinations have them too.
	data.Home = t.TempDir()
	got, err := Dest(`~/{{ .Hostname | lower }}`, data)
	if want := filepath.Join(data.Home, "work-laptop"); err != nil || got != want {
		t.Errorf("Dest = %q, %v, want %q", got, err, want)
	}
}

func writeTemplates(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestInclude(t *testing.T) {
	root := writeTemplates(t, map[string]string{
		"shared/header.tmpl": "# {{ .Module }} on {{ .Hostname }}{{ include \"shared/sig.tmpl\" . }}",
		"shared/sig.tmpl":    " by {{ .Vars.who }}",
		"shared/secret.tmpl": "{{ secret \"tok\" }}",
		"shared/loop.tmpl":   "{{ include \"shared/loop.tmpl\" . }}",
	})
	data := Data{Facts: Facts{Hostname: "h"}, Module: "git", Vars: map[string]any{"who": "me"}, IncludeRoot: root,
		Secrets: func(string) (string, error) { return "s3cret", nil }}

	out, secret, err := TextWithSecrets("t", `{{ include "shared/header.tmpl" . }}!`, data)
	if err != nil || string(out) != "# git on h by me!" || secret {
		t.Errorf("include = %q, %v, %v", out, secret, err)
	}
	// A secret in an included template makes the whole file private.
	out, secret, err = TextWithSecrets("t", `{{ include "shared/secret.tmpl" . }}`, data)
	if err != nil || string(out) != "s3cret" || !secret {
		t.Errorf("secret include = %q, %v, %v", out, secret, err)
	}
	for _, tc := range []struct{ path, want string }{
		{"../outside.tmpl", "must be inside the registry"},
		{"/etc/passwd", "must be inside the registry"},
		{`\\shared\\header.tmpl`, "must be inside the registry"},
		{"C:/Windows/win.ini", "must be inside the registry"},
		{"shared/missing.tmpl", "include \"shared/missing.tmpl\""},
		{"shared/loop.tmpl", "includes deep"},
	} {
		if _, err := Text("t", `{{ include "`+tc.path+`" . }}`, data); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("include %s: err = %v, want %q", tc.path, err, tc.want)
		}
	}
	if _, err := Text("t", `{{ include "shared/sig.tmpl" . }}`, Data{}); err == nil || !strings.Contains(err.Error(), "not available here") {
		t.Errorf("no root: err = %v", err)
	}
}

func TestInspectIncludes(t *testing.T) {
	refs, err := Inspect("t", `{{ include "shared/a.tmpl" . }}{{ .Hostname | lower }}{{ .ConfigDir }}{{ .Distro }}`, false)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(refs.Includes, []string{"shared/a.tmpl"}) || refs.Partial || len(refs.Unknown) != 0 {
		t.Errorf("refs = %+v", refs)
	}
	refs, err = Inspect("t", `{{ include .Vars.which . }}`, false)
	if err != nil || !refs.Partial {
		t.Errorf("a computed include path should be partial: %+v, %v", refs, err)
	}
}

func TestConfigDirFor(t *testing.T) {
	home := filepath.Join("h", "me")
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, tc := range []struct {
		goos string
		env  map[string]string
		want string
	}{
		{"linux", nil, filepath.Join(home, ".config")},
		{"linux", map[string]string{"XDG_CONFIG_HOME": "relative"}, filepath.Join(home, ".config")},
		{"darwin", nil, filepath.Join(home, "Library", "Application Support")},
		{"windows", map[string]string{"APPDATA": `C:\Users\me\AppData\Roaming`}, `C:\Users\me\AppData\Roaming`},
		{"windows", nil, filepath.Join(home, "AppData", "Roaming")},
	} {
		if got := ConfigDirFor(tc.goos, home, env(tc.env)); got != tc.want {
			t.Errorf("%s %v: %q, want %q", tc.goos, tc.env, got, tc.want)
		}
	}
	xdg := filepath.Join(t.TempDir(), "xdg")
	if got := ConfigDirFor("linux", home, env(map[string]string{"XDG_CONFIG_HOME": xdg})); got != xdg {
		t.Errorf("XDG_CONFIG_HOME: %q", got)
	}
}

func TestReadOSRelease(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "os-release")
	if err := os.WriteFile(p, []byte("NAME=\"Ubuntu\"\nID=ubuntu\nID_LIKE=\"debian\"\r\nVERSION_ID=\"24.04\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, like := readOSRelease([]string{filepath.Join(dir, "missing"), p})
	if id != "ubuntu" || !reflect.DeepEqual(like, []string{"debian"}) {
		t.Errorf("got %q %v", id, like)
	}
	if id, like := readOSRelease([]string{filepath.Join(dir, "missing")}); id != "" || like != nil {
		t.Errorf("none: %q %v", id, like)
	}
}
