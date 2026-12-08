package editor

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/capitnflam/flamconf/internal/testenv"
)

func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		in      string
		want    []string
		wantErr string
	}{
		{in: "vim", want: []string{"vim"}},
		{in: "  code   --wait\t", want: []string{"code", "--wait"}},
		{in: `"C:\Program Files\Editor\ed.exe" -w`, want: []string{`C:\Program Files\Editor\ed.exe`, "-w"}},
		{in: `emacs -nw '--eval=(setq a 1)'`, want: []string{"emacs", "-nw", "--eval=(setq a 1)"}},
		{in: `ed ""`, want: []string{"ed", ""}},
		{in: `a"b c"d`, want: []string{"ab cd"}},
		{in: `vim "oops`, wantErr: "position 5 is never closed"},
		{in: "  ", wantErr: "no command given"},
	} {
		got, err := Split(tc.in)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("Split(%q) error = %v, want %q", tc.in, err, tc.wantErr)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Split(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestFind(t *testing.T) {
	onPath := func(progs ...string) func(string) (string, error) {
		return func(p string) (string, error) {
			for _, q := range progs {
				if p == q {
					return "/bin/" + p, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	for _, tc := range []struct {
		name    string
		goos    string
		env     map[string]string
		path    func(string) (string, error)
		want    Editor
		wantErr string
	}{
		{name: "VISUAL first", goos: "linux", env: map[string]string{"VISUAL": "code --wait", "EDITOR": "vi"}, path: onPath(),
			want: Editor{Args: []string{"code", "--wait"}, From: "VISUAL"}},
		{name: "EDITOR", goos: "darwin", env: map[string]string{"EDITOR": "hx"}, path: onPath(),
			want: Editor{Args: []string{"hx"}, From: "EDITOR"}},
		{name: "blank VISUAL ignored", goos: "linux", env: map[string]string{"VISUAL": " ", "EDITOR": "vim"}, path: onPath(),
			want: Editor{Args: []string{"vim"}, From: "EDITOR"}},
		{name: "linux nano", goos: "linux", path: onPath("vi", "nano"),
			want: Editor{Args: []string{"nano"}, From: "default"}},
		{name: "macOS vi", goos: "darwin", path: onPath("vi"),
			want: Editor{Args: []string{"vi"}, From: "default"}},
		{name: "windows notepad", goos: "windows", path: onPath("notepad"),
			want: Editor{Args: []string{"notepad"}, From: "default", OneFile: true}},
		{name: "none", goos: "linux", path: onPath(), wantErr: "set the EDITOR environment variable"},
		{name: "bad quote", goos: "linux", env: map[string]string{"EDITOR": `"vim`}, path: onPath("vi"), wantErr: `EDITOR="\"vim"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Find(tc.goos, func(k string) string { return tc.env[k] }, tc.path)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Find = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestCommands(t *testing.T) {
	files := []string{"a", "b"}
	if got, want := (Editor{Args: []string{"code", "--wait"}}).Commands(files), [][]string{{"code", "--wait", "a", "b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Commands = %q, want %q", got, want)
	}
	if got, want := (Editor{Args: []string{"notepad"}, OneFile: true}).Commands(files), [][]string{{"notepad", "a"}, {"notepad", "b"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("one file at a time: Commands = %q, want %q", got, want)
	}
}

// TestMain lets the test binary act as an editor: with
// FLAMCONF_TEST_EDITOR set, it appends a line to each file it is given, or
// fails when that variable is "fail".
func TestMain(m *testing.M) {
	switch os.Getenv("FLAMCONF_TEST_EDITOR") {
	case "":
		testenv.Main(m)
	case "fail":
		os.Exit(2)
	}
	for _, f := range os.Args[1:] {
		fh, err := os.OpenFile(f, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			os.Exit(1)
		}
		_, _ = fh.WriteString("edited\n")
		_ = fh.Close()
	}
	os.Exit(0)
}

func TestOpen(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, f := range []string{a, b} {
		if err := os.WriteFile(f, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, oneFile := range []bool{false, true} {
		t.Setenv("FLAMCONF_TEST_EDITOR", "1")
		e := Editor{Args: []string{os.Args[0]}, OneFile: oneFile}
		if err := e.Open([]string{a, b}, nil, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{a, b} {
		if got, _ := os.ReadFile(f); string(got) != "x\nedited\nedited\n" {
			t.Errorf("%s = %q", f, got)
		}
	}

	t.Setenv("FLAMCONF_TEST_EDITOR", "fail")
	if err := (Editor{Args: []string{os.Args[0]}}).Open([]string{a}, nil, nil, nil); err == nil {
		t.Error("expected an error when the editor fails")
	}
}
