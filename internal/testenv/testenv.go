// Package testenv gives a package's tests their own home and config
// folders, so no test can read or change the real ones, even one that
// forgets to set them itself. Every package with tests calls it from
// TestMain (internal/conventions checks this):
//
//	func TestMain(m *testing.M) { testenv.Main(m) }
package testenv

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// EnvConfigDir is flamconf's config folder override, the same as
// config.EnvConfigDir (not imported, so config's own tests can use this).
const EnvConfigDir = "FLAMCONF_CONFIG_DIR"

// Main runs the tests with Isolate's folders, then exits.
func Main(m *testing.M) {
	os.Exit(Run(m))
}

// Run runs the tests with Isolate's folders and returns their exit code,
// for a TestMain that does more than Main.
func Run(m *testing.M) int {
	cleanup, err := Isolate()
	if err != nil {
		fmt.Fprintln(os.Stderr, "testenv:", err)
		return 1
	}
	defer cleanup()
	return m.Run()
}

// Isolate points the home folder, the OS config folders and flamconf's
// config folder at a new temporary folder, on every OS, and returns a
// function that removes it.
func Isolate() (cleanup func(), err error) {
	dir, err := os.MkdirTemp("", "flamconf-test-")
	if err != nil {
		return nil, err
	}
	home := filepath.Join(dir, "home")
	env := map[string]string{
		"HOME":            home, // Linux and macOS
		"USERPROFILE":     home, // Windows
		"APPDATA":         filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":    filepath.Join(home, "AppData", "Local"),
		"XDG_CONFIG_HOME": filepath.Join(home, ".config"),
		EnvConfigDir:      filepath.Join(dir, "config"),
	}
	for k, v := range env {
		if err := os.MkdirAll(v, 0o755); err != nil {
			return nil, err
		}
		if err := os.Setenv(k, v); err != nil {
			return nil, err
		}
	}
	return func() { _ = os.RemoveAll(dir) }, nil
}
