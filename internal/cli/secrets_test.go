package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/config"
)

func TestInstallWithSecrets(t *testing.T) {
	home := isolateHome(t)
	npmrc := filepath.Join(home, ".npmrc")

	// No secret anywhere: the install stops and says where to put it.
	out, err := run(t, "--registry", exampleRegistry, "install", "npm")
	if err == nil || !strings.Contains(err.Error(), "FLAMCONF_SECRET_NPM_TOKEN") {
		t.Fatalf("error = %v\n%s", err, out)
	}

	// From the secrets file.
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, config.SecretsFileName), []byte("npm.token: from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "--registry", exampleRegistry, "install", "npm"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(npmrc); !strings.Contains(string(b), "_authToken=from-file") {
		t.Errorf(".npmrc:\n%s", b)
	}

	// The environment wins over the file.
	t.Setenv("FLAMCONF_SECRET_NPM_TOKEN", "from-env")
	out, err = run(t, "--registry", exampleRegistry, "diff")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(out, "from-env") || strings.Contains(out, "from-file") ||
		!strings.Contains(out, "rendered with secrets, so not shown") {
		t.Errorf("diff must not show secrets:\n%s", out)
	}
	if out, err := run(t, "--registry", exampleRegistry, "install"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if b, _ := os.ReadFile(npmrc); !strings.Contains(string(b), "_authToken=from-env") {
		t.Errorf(".npmrc:\n%s", b)
	}
	if runtime.GOOS != "windows" {
		rendered, _ := config.RenderedDir()
		fi, err := os.Stat(filepath.Join(rendered, "npm", "npmrc"))
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("rendered .npmrc should be private: %v %v", fi.Mode(), err)
		}
	}
}
