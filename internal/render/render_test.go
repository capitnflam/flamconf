package render

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/secrets"
)

func testData(home string) Data {
	return Data{
		Facts:  Facts{OS: "linux", Arch: "amd64", Hostname: "box", User: "flam", Home: home},
		Module: "zsh",
		Vars:   map[string]any{"editor": "nvim", "work": true},
	}
}

func TestText(t *testing.T) {
	t.Setenv("FLAMCONF_TEST_VAR", "from-env")
	t.Setenv("FLAMCONF_SECRET_TOKEN", "hunter2")
	for _, tc := range []struct {
		name, text, want, wantErr string
	}{
		{name: "facts", text: "{{ .OS }}/{{ .Arch }} {{ .User }}@{{ .Hostname }} {{ .Module }}", want: "linux/amd64 flam@box zsh"},
		{name: "vars", text: "EDITOR={{ .Vars.editor }}", want: "EDITOR=nvim"},
		{name: "typed var", text: "{{ if .Vars.work }}work{{ end }}", want: "work"},
		{name: "env", text: `{{ env "FLAMCONF_TEST_VAR" }}`, want: "from-env"},
		{name: "secret env", text: `{{ env "FLAMCONF_SECRET_TOKEN" }}`, wantErr: "secret"},
		{name: "secret env any case", text: `{{ env "flamconf_secret_token" }}`, wantErr: "secret"},
		{name: "crlf kept", text: "a\r\n{{ .OS }}\r\n", want: "a\r\nlinux\r\n"},
		{name: "unknown var", text: "{{ .Vars.edtior }}", wantErr: "edtior"},
		{name: "unknown field", text: "{{ .Shell }}", wantErr: "Shell"},
		{name: "syntax", text: "{{ .OS ", wantErr: "unclosed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Text("t", tc.text, testData("/home/flam"))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want it to mention %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "zshrc.tmpl")
	if err := os.WriteFile(path, []byte("export EDITOR={{ .Vars.editor }}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := File(path, testData("/home/flam"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "export EDITOR=nvim\n" {
		t.Errorf("got %q", got)
	}
}

func TestDest(t *testing.T) {
	home := t.TempDir()
	abs := filepath.Join(t.TempDir(), "elsewhere")
	t.Setenv("FLAMCONF_TEST_DIR", abs)
	t.Setenv("FLAMCONF_SECRET_DIR", abs)
	for _, tc := range []struct {
		name, raw, want, wantErr string
	}{
		{name: "home", raw: "~", want: home},
		{name: "under home", raw: "~/.config/nvim", want: filepath.Join(home, ".config", "nvim")},
		{name: "template", raw: "~/.config/{{ .Module }}", want: filepath.Join(home, ".config", "zsh")},
		{name: "env", raw: `{{ env "FLAMCONF_TEST_DIR" }}/nvim`, want: filepath.Join(abs, "nvim")},
		{name: "absolute", raw: filepath.ToSlash(abs) + "/x", want: filepath.Join(abs, "x")},
		{name: "cleaned", raw: "~/a/../b/", want: filepath.Join(home, "b")},
		{name: "relative", raw: ".zshrc", wantErr: "absolute"},
		{name: "tilde user", raw: "~bob/.zshrc", wantErr: "absolute"},
		{name: "empty env", raw: `{{ env "FLAMCONF_TEST_UNSET" }}/nvim`, wantErr: "FLAMCONF_TEST_UNSET is not set"},
		{name: "secret env", raw: `{{ env "FLAMCONF_SECRET_DIR" }}/nvim`, wantErr: "secret"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Dest(tc.raw, testData(home))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Dest = %q, error = %v, want it to mention %q", got, err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestMachineFacts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	f, err := MachineFacts("darwin", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if f.OS != "darwin" || f.Arch != "arm64" || f.Home != home {
		t.Errorf("facts = %+v", f)
	}
	if strings.Contains(f.User, `\`) {
		t.Errorf("user %q should not carry a domain", f.User)
	}
}

func TestIsTemplate(t *testing.T) {
	if !IsTemplate("zshrc.tmpl") || IsTemplate("zshrc") || IsTemplate("tmpl") {
		t.Error("IsTemplate is wrong")
	}
}

func TestSecrets(t *testing.T) {
	t.Setenv("FLAMCONF_TEST_TOKEN", "from-env")
	t.Setenv("FLAMCONF_TEST_EMPTY", "")
	data := testData("/home/flam")
	data.Secrets = func(name string) (string, error) {
		if name == "token" {
			return "s3cret", nil
		}
		return "", errors.New("no secret " + name)
	}
	for _, tc := range []struct {
		name, text, want, wantErr string
		used                      bool
	}{
		{name: "used", text: `token={{ secret "token" }}`, want: "token=s3cret", used: true},
		{name: "not used", text: "{{ .OS }}", want: "linux"},
		{name: "env value", text: `token={{ env "FLAMCONF_TEST_TOKEN" }}`, want: "token=from-env", used: true},
		{name: "empty env", text: `token={{ env "FLAMCONF_TEST_EMPTY" }}`, want: "token="},
		{name: "unknown", text: `{{ secret "nope" }}`, wantErr: "no secret nope"},
		{name: "hidden from templates", text: `{{ if .Secrets }}visible{{ else }}hidden{{ end }}`, want: "hidden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, used, err := TextWithSecrets("t", tc.text, data)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want || used != tc.used {
				t.Errorf("got %q, used %v; want %q, %v", got, used, tc.want, tc.used)
			}
		})
	}

	if _, err := Text("t", `{{ secret "token" }}`, testData("/home/flam")); err == nil ||
		!strings.Contains(err.Error(), "no secrets are available") {
		t.Errorf("without a source: error = %v", err)
	}
	if _, err := Dest(`~/{{ secret "token" }}`, data); err == nil {
		t.Error("a dest must not use secrets")
	}
}

func TestSecretEnvPrefix(t *testing.T) {
	if SecretEnvPrefix != secrets.EnvPrefix {
		t.Errorf("SecretEnvPrefix = %q, want secrets.EnvPrefix %q", SecretEnvPrefix, secrets.EnvPrefix)
	}
}
