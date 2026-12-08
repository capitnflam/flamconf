package secrets

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/testenv"
)

// TestMain lets the test binary act as a secrets command: with
// FLAMCONF_TEST_SECRET_CMD set, it prints a value for its last argument.
func TestMain(m *testing.M) {
	if os.Getenv("FLAMCONF_TEST_SECRET_CMD") == "1" {
		name := os.Args[len(os.Args)-1]
		if name == "fail" {
			os.Exit(3)
		}
		fmt.Printf("cmd:%s\r\n", name)
		os.Exit(0)
	}
	testenv.Main(m)
}

func helperCommand(t *testing.T, args ...string) []string {
	t.Helper()
	t.Setenv("FLAMCONF_TEST_SECRET_CMD", "1")
	return append([]string{os.Args[0]}, args...)
}

func TestEnvName(t *testing.T) {
	if got := EnvName("github.api-token"); got != "FLAMCONF_SECRET_GITHUB_API_TOKEN" {
		t.Errorf("EnvName = %s", got)
	}
}

func TestLookupOrder(t *testing.T) {
	env := map[string]string{"FLAMCONF_SECRET_BOTH": "from-env"}
	s := &Source{
		Getenv:  func(k string) string { return env[k] },
		File:    map[string]string{"both": "from-file", "file": "from-file"},
		Command: helperCommand(t, "show", "dotfiles/{name}"),
	}
	for _, tc := range []struct{ name, want string }{
		{"both", "from-env"},
		{"file", "from-file"},
		{"other", "cmd:dotfiles/other"},
	} {
		got, err := s.Lookup(tc.name)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, got, tc.want)
		}
	}

	// Looked up once per run.
	env["FLAMCONF_SECRET_BOTH"] = "changed"
	if got, _ := s.Lookup("both"); got != "from-env" {
		t.Errorf("second lookup = %q, want the cached value", got)
	}
}

func TestLookupCommandAppendsName(t *testing.T) {
	s := &Source{Command: helperCommand(t, "get")}
	if got, err := s.Lookup("tok"); err != nil || got != "cmd:tok" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestLookupErrors(t *testing.T) {
	for _, tc := range []struct {
		name    string
		src     *Source
		secret  string
		wantErr string
	}{
		{"not found", &Source{FilePath: "/cfg/secrets.yaml"}, "tok", "set FLAMCONF_SECRET_TOK, add it to /cfg/secrets.yaml"},
		{"bad name", &Source{}, "../x", "a name is"},
		{"command fails", &Source{Command: helperCommand(t)}, "fail", "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.src.Lookup(tc.secret)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoadFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	got, err := LoadFile(write("ok.yaml", "token: abc\npin: 1234\n"), runtime.GOOS)
	if err != nil {
		t.Fatal(err)
	}
	if got["token"] != "abc" || got["pin"] != "1234" {
		t.Errorf("got %v", got)
	}
	if got, err := LoadFile(filepath.Join(dir, "missing.yaml"), runtime.GOOS); err != nil || got != nil {
		t.Errorf("missing file: %v, %v", got, err)
	}
	for _, bad := range []string{"a: {b: c}\n", "a: [1]\n", "a:\n", "'x y': 1\n"} {
		if _, err := LoadFile(write("bad.yaml", bad), runtime.GOOS); err == nil {
			t.Errorf("%q: expected an error", bad)
		}
	}

	if runtime.GOOS == "windows" {
		return
	}
	open := write("open.yaml", "token: abc\n")
	if err := os.Chmod(open, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadFile(open, "linux"); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Errorf("readable file: error = %v", err)
	}
}
