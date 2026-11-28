package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadInstallFile(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		want    map[string]ModuleConfig
		wantErr string
	}{
		{
			name: "modules with and without answers",
			content: "modules:\n" +
				"  git:\n    vars:\n      email: me@example.com\n      sign: true\n" +
				"  nvim:\n",
			want: map[string]ModuleConfig{
				"git":  {Vars: map[string]any{"email": "me@example.com", "sign": true}},
				"nvim": {},
			},
		},
		{
			name:    "CRLF line endings",
			content: "modules:\r\n  nvim: {}\r\n",
			want:    map[string]ModuleConfig{"nvim": {}},
		},
		{name: "empty", content: "", wantErr: "file is empty"},
		{name: "no modules", content: "modules: {}\n", wantErr: "no modules listed"},
		{name: "unknown field", content: "module:\n  git:\n", wantErr: "field module not found"},
		{name: "unknown module field", content: "modules:\n  git:\n    var:\n      email: x\n", wantErr: "field var not found"},
		{name: "list value", content: "modules:\n  git:\n    vars:\n      email: [a, b]\n", wantErr: `git variable "email" must be a single value`},
		{name: "empty value", content: "modules:\n  git:\n    vars:\n      email:\n", wantErr: `git variable "email" has no value`},
		{
			name:    "only profiles",
			content: "profiles:\n  work:\n    modules:\n      git:\n",
			want:    nil,
		},
		{name: "empty profile", content: "modules:\n  nvim:\nprofiles:\n  work:\n    hosts: [box]\n", wantErr: "profile work lists no modules"},
		{name: "bad host pattern", content: "profiles:\n  work:\n    hosts: [\"box[\"]\n    modules:\n      git:\n", wantErr: `profile work: bad host pattern "box["`},
		{name: "empty host pattern", content: "profiles:\n  work:\n    hosts: [\"\"]\n    modules:\n      git:\n", wantErr: `bad host pattern ""`},
		{name: "unknown profile field", content: "profiles:\n  work:\n    host: [box]\n    modules:\n      git:\n", wantErr: "field host not found"},
		{name: "profile list value", content: "profiles:\n  work:\n    modules:\n      git:\n        vars:\n          email: [a]\n", wantErr: `profile work: git variable "email" must be a single value`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "machine.yaml")
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := LoadInstallFile(path)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Modules, tc.want) {
				t.Errorf("got %#v, want %#v", got.Modules, tc.want)
			}
		})
	}
}

func TestLoadInstallFileMissing(t *testing.T) {
	if _, err := LoadInstallFile(filepath.Join(t.TempDir(), "nope.yaml")); err == nil {
		t.Error("expected an error for a missing file")
	}
}

func TestInstallFileSelect(t *testing.T) {
	f := &InstallFile{
		Modules: map[string]ModuleConfig{
			"git":  {Vars: map[string]any{"email": "me@home.example", "name": "Flam"}},
			"nvim": {},
		},
		Profiles: map[string]Profile{
			"work": {
				Hosts: []string{"WORK-*"},
				Modules: map[string]ModuleConfig{
					"git": {Vars: map[string]any{"email": "me@work.example"}},
					"npm": {},
				},
			},
			"server": {
				Hosts:   []string{"srv?", "build.example.com"},
				Modules: map[string]ModuleConfig{"zsh": {Vars: map[string]any{"editor": "vim"}}},
			},
			"both": {
				Hosts:   []string{"work-shared"},
				Modules: map[string]ModuleConfig{"zsh": {}},
			},
		},
	}
	top := map[string]ModuleConfig{
		"git":  {Vars: map[string]any{"email": "me@home.example", "name": "Flam"}},
		"nvim": {},
	}
	for _, tc := range []struct {
		name, profile, host string
		wantProfile         string
		wantHost            string
		want                map[string]ModuleConfig
		wantErr             string
	}{
		{name: "no match", host: "laptop", want: top},
		{name: "no hostname", host: "", want: top},
		{
			name: "named profile overrides answers", profile: "work", host: "laptop", wantProfile: "work",
			want: map[string]ModuleConfig{
				"git":  {Vars: map[string]any{"email": "me@work.example", "name": "Flam"}},
				"nvim": {},
				"npm":  {},
			},
		},
		{
			name: "hostname match ignores case", host: "work-pc", wantProfile: "work", wantHost: "WORK-*",
			want: map[string]ModuleConfig{
				"git":  {Vars: map[string]any{"email": "me@work.example", "name": "Flam"}},
				"nvim": {},
				"npm":  {},
			},
		},
		{
			name: "short hostname matches", host: "srv1.lan", wantProfile: "server", wantHost: "srv?",
			want: map[string]ModuleConfig{
				"git":  top["git"],
				"nvim": {},
				"zsh":  {Vars: map[string]any{"editor": "vim"}},
			},
		},
		{name: "full hostname matches", host: "BUILD.example.com", wantProfile: "server", wantHost: "build.example.com", want: map[string]ModuleConfig{
			"git": top["git"], "nvim": {}, "zsh": {Vars: map[string]any{"editor": "vim"}},
		}},
		{name: "named profile wins over hostname", profile: "server", host: "work-pc", wantProfile: "server", want: map[string]ModuleConfig{
			"git": top["git"], "nvim": {}, "zsh": {Vars: map[string]any{"editor": "vim"}},
		}},
		{name: "several matches", host: "work-shared", wantErr: `matches profiles both, work; pick one with --profile`},
		{name: "unknown profile", profile: "home", wantErr: `no profile "home"; the file has both, server, work`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := f.Select(tc.profile, tc.host)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Profile != tc.wantProfile || got.Host != tc.wantHost {
				t.Errorf("profile, host = %q, %q, want %q, %q", got.Profile, got.Host, tc.wantProfile, tc.wantHost)
			}
			if !reflect.DeepEqual(got.Modules, tc.want) {
				t.Errorf("got %#v, want %#v", got.Modules, tc.want)
			}
		})
	}
	// Selecting doesn't change the file's own answers.
	if got := f.Modules["git"].Vars["email"]; got != "me@home.example" {
		t.Errorf("top-level answer changed to %v", got)
	}
}

func TestInstallFileSelectNothing(t *testing.T) {
	f := &InstallFile{Profiles: map[string]Profile{
		"work": {Hosts: []string{"work-*"}, Modules: map[string]ModuleConfig{"git": {}}},
	}}
	if _, err := f.Select("", "laptop"); err == nil || !strings.Contains(err.Error(), `no profile matches host "laptop"`) {
		t.Errorf("error = %v", err)
	}
	if _, err := (&InstallFile{}).Select("work", "laptop"); err == nil || !strings.Contains(err.Error(), "the file has no profiles") {
		t.Errorf("error = %v", err)
	}
}
