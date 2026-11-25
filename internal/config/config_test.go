package config

import (
	"path/filepath"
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
