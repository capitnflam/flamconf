package config

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestFoldersLiveUnderConfigDir(t *testing.T) {
	root := filepath.Join(t.TempDir(), "flamconf")
	t.Setenv(EnvConfigDir, root)

	for _, tc := range []struct {
		name string
		get  func() (string, error)
		want string
	}{
		{"Dir", Dir, root},
		{"RegistryCloneDir", RegistryCloneDir, filepath.Join(root, "registry")},
		{"RenderedDir", RenderedDir, filepath.Join(root, "rendered")},
		{"BackupsDir", BackupsDir, filepath.Join(root, "backups")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.get()
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestConfigRoundTrip(t *testing.T) {
	t.Setenv(EnvConfigDir, filepath.Join(t.TempDir(), "flamconf"))
	want := &Config{
		Registry: RegistryRef{Source: "/r", Path: "/r"},
		Modules: map[string]ModuleConfig{
			"zsh": {Vars: map[string]any{"editor": "nvim", "work": true}},
		},
	}
	if err := Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestStateRoundTrip(t *testing.T) {
	t.Setenv(EnvConfigDir, filepath.Join(t.TempDir(), "flamconf"))
	empty, err := LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if empty.Modules == nil || len(empty.Modules) != 0 {
		t.Fatalf("missing state should load empty, got %+v", empty)
	}
	link := InstalledFile{Dest: filepath.Join("h", ".zshrc"), Install: "link", Target: filepath.Join("r", "zshrc")}
	copied := InstalledFile{Dest: filepath.Join("h", ".gitconfig"), Install: "copy", SHA256: "abc"}
	want := &State{Modules: map[string][]InstalledFile{"zsh": {link}, "git": {copied}}}
	if err := SaveState(want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadState()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if mod, f, ok := got.Owner(copied.Dest); !ok || mod != "git" || f != copied {
		t.Errorf("Owner = %q, %+v, %v", mod, f, ok)
	}
	if _, _, ok := got.Owner("elsewhere"); ok {
		t.Error("Owner of an unknown file should be false")
	}
}
