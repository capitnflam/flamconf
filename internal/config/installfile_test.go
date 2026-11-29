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
				Hosts:   []string{"srv?", "srv-*", "build.example.com"},
				Modules: map[string]ModuleConfig{"zsh": {Vars: map[string]any{"editor": "vim"}}},
			},
			"both": {
				Hosts:   []string{"work-shared"},
				Modules: map[string]ModuleConfig{"zsh": {}},
			},
			"srvwork": {
				Hosts:   []string{"srv-work"},
				Modules: map[string]ModuleConfig{"zsh": {Vars: map[string]any{"editor": "emacs"}}},
			},
			"srvhome": {
				Hosts:   []string{"srv-home"},
				Modules: map[string]ModuleConfig{"zsh": {Vars: map[string]any{"editor": "vim"}}},
			},
		},
	}
	top := map[string]ModuleConfig{
		"git":  {Vars: map[string]any{"email": "me@home.example", "name": "Flam"}},
		"nvim": {},
	}
	workMods := map[string]ModuleConfig{
		"git":  {Vars: map[string]any{"email": "me@work.example", "name": "Flam"}},
		"nvim": {},
		"npm":  {},
	}
	for _, tc := range []struct {
		name     string
		profiles []string
		host     string
		want     []UsedProfile
		wantMods map[string]ModuleConfig
		wantErr  string
	}{
		{name: "no match", host: "laptop", wantMods: top},
		{name: "no hostname", host: "", wantMods: top},
		{name: "named profile overrides answers", profiles: []string{"work"}, host: "laptop", want: []UsedProfile{{Name: "work"}}, wantMods: workMods},
		{name: "hostname match ignores case", host: "work-pc", want: []UsedProfile{{"work", "WORK-*"}}, wantMods: workMods},
		{
			name: "short hostname matches", host: "srv1.lan", want: []UsedProfile{{"server", "srv?"}},
			wantMods: map[string]ModuleConfig{
				"git":  top["git"],
				"nvim": {},
				"zsh":  {Vars: map[string]any{"editor": "vim"}},
			},
		},
		{name: "full hostname matches", host: "BUILD.example.com", want: []UsedProfile{{"server", "build.example.com"}}, wantMods: map[string]ModuleConfig{
			"git": top["git"], "nvim": {}, "zsh": {Vars: map[string]any{"editor": "vim"}},
		}},
		{name: "named profile wins over hostname", profiles: []string{"server"}, host: "work-pc", want: []UsedProfile{{Name: "server"}}, wantMods: map[string]ModuleConfig{
			"git": top["git"], "nvim": {}, "zsh": {Vars: map[string]any{"editor": "vim"}},
		}},
		{
			name: "several matches combine", host: "work-shared", want: []UsedProfile{{"both", "work-shared"}, {"work", "WORK-*"}},
			wantMods: map[string]ModuleConfig{
				"git":  {Vars: map[string]any{"email": "me@work.example", "name": "Flam"}},
				"nvim": {},
				"npm":  {},
				"zsh":  {},
			},
		},
		{name: "matches answering differently", host: "srv-work", wantErr: `host "srv-work" matches profiles server and srvwork, which answer zsh.editor differently; pick their order with --profile server,srvwork`},
		{name: "matches answering alike", host: "srv-home", want: []UsedProfile{{"server", "srv-*"}, {"srvhome", "srv-home"}}, wantMods: map[string]ModuleConfig{
			"git": top["git"], "nvim": {}, "zsh": {Vars: map[string]any{"editor": "vim"}},
		}},
		{
			name: "named profiles apply in order", profiles: []string{"srvwork", "server"}, want: []UsedProfile{{Name: "srvwork"}, {Name: "server"}},
			wantMods: map[string]ModuleConfig{
				"git": top["git"], "nvim": {}, "zsh": {Vars: map[string]any{"editor": "vim"}},
			},
		},
		{
			name: "last named profile wins", profiles: []string{"server", "srvwork"}, want: []UsedProfile{{Name: "server"}, {Name: "srvwork"}},
			wantMods: map[string]ModuleConfig{
				"git": top["git"], "nvim": {}, "zsh": {Vars: map[string]any{"editor": "emacs"}},
			},
		},
		{name: "unknown profile", profiles: []string{"home"}, wantErr: `no profile "home"; the file has both, server, srvhome, srvwork, work`},
		{name: "unknown profile in a list", profiles: []string{"work", "home"}, wantErr: `no profile "home"`},
		{name: "profile named twice", profiles: []string{"work", "server", "work"}, wantErr: "profile work is named twice"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := f.Select(tc.profiles, tc.host)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Profiles, tc.want) {
				t.Errorf("profiles = %v, want %v", got.Profiles, tc.want)
			}
			if !reflect.DeepEqual(got.Modules, tc.wantMods) {
				t.Errorf("got %#v, want %#v", got.Modules, tc.wantMods)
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
	if _, err := f.Select(nil, "laptop"); err == nil || !strings.Contains(err.Error(), `no profile matches host "laptop"`) {
		t.Errorf("error = %v", err)
	}
	if _, err := (&InstallFile{}).Select([]string{"work"}, "laptop"); err == nil || !strings.Contains(err.Error(), "the file has no profiles") {
		t.Errorf("error = %v", err)
	}
}

func TestExportRoundTrip(t *testing.T) {
	cfg := &Config{
		Vars: map[string]any{"email": "me@example.com", "editor": "nvim"},
		Modules: map[string]ModuleConfig{
			"git":  {Vars: map[string]any{"name": "Ada", "sign": true}},
			"nvim": {},
		},
	}
	dropDefaults := func(module, name string, _ any) bool {
		return !(module == "" && name == "editor") && !(module == "git" && name == "sign")
	}
	data, err := cfg.Export(dropDefaults).Marshal()
	if err != nil {
		t.Fatal(err)
	}
	want := "vars:\n  email: me@example.com\nmodules:\n  git:\n    vars:\n      name: Ada\n  nvim:\n"
	if string(data) != want {
		t.Errorf("Marshal =\n%s\nwant\n%s", data, want)
	}

	path := filepath.Join(t.TempDir(), "machine.yaml")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := LoadInstallFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Vars["email"] != "me@example.com" || f.Modules["git"].Vars["name"] != "Ada" {
		t.Errorf("loaded %+v", f)
	}
	if _, ok := f.Modules["nvim"]; !ok {
		t.Errorf("nvim missing from %v", f.Modules)
	}

	// Keeping everything keeps every answer.
	all := cfg.Export(func(string, string, any) bool { return true })
	if all.Vars["editor"] != "nvim" || all.Modules["git"].Vars["sign"] != true {
		t.Errorf("Export(all) = %+v", all)
	}
}
