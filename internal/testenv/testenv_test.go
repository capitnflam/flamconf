package testenv_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func TestIsolate(t *testing.T) {
	for _, k := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", testenv.EnvConfigDir} {
		t.Setenv(k, os.Getenv(k)) // restored after the test
	}
	cleanup, err := testenv.Isolate()
	if err != nil {
		t.Fatal(err)
	}
	cfg := os.Getenv(testenv.EnvConfigDir)
	root := filepath.Dir(cfg)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	userCfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{"home": home, "config": userCfg} {
		if !strings.HasPrefix(p, root+string(filepath.Separator)) {
			t.Errorf("%s folder %s is not inside %s", name, p, root)
		}
	}
	cleanup()
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Errorf("cleanup left %s: %v", root, err)
	}
}
