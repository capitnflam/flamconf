package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/capitnflam/flamconf/internal/cli"
	"github.com/capitnflam/flamconf/internal/install"
)

// envNoSymlinks, set in a script, makes flamconf act as on a machine where
// symlinks can't be created, so the copy fallback is tested on every OS.
const envNoSymlinks = "FLAMCONF_E2E_NO_SYMLINKS"

// envRequireSymlinks, set when running the tests, makes [symlinks] fail
// instead of skipping scenarios where symlinks can't be created, so CI
// can't skip them unnoticed.
const envRequireSymlinks = "FLAMCONF_E2E_REQUIRE_SYMLINKS"

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"flamconf": func() {
			if os.Getenv(envNoSymlinks) != "" {
				cli.NoSymlinks(errors.New("can't create symlinks: turned off by the test"))
			}
			main()
		},
		"fakeedit": fakeEdit,
	})
}

// fakeEdit is an editor for scripts, set as EDITOR=fakeedit: it appends
// $FAKEEDIT_TEXT and a newline to each file it is given, and exits with
// status 1 if $FAKEEDIT_FAIL is set.
func fakeEdit() {
	for _, path := range os.Args[1:] {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err == nil {
			_, err = f.WriteString(os.Getenv("FAKEEDIT_TEXT") + "\n")
			if cerr := f.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	if os.Getenv("FAKEEDIT_FAIL") != "" {
		os.Exit(1)
	}
}

// TestScripts runs the end-to-end scenarios in testdata/script: each runs the
// flamconf binary in a fresh work folder, with its own home and config
// folders, and checks what ends up on disk. See testdata/script/README.md.
func TestScripts(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir:                 "testdata/script",
		RequireExplicitExec: true,
		RequireUniqueNames:  true,
		Setup:               setup,
		Condition:           condition,
		Cmds: map[string]func(ts *testscript.TestScript, neg bool, args []string){
			"islink":  cmdIsLink,
			"isfile":  cmdIsFile,
			"waitfor": cmdWaitFor,
		},
	})
}

// setup gives each script a home folder, a config folder and a git identity
// of its own, so nothing reads or changes the real ones. $CONFIG is the
// config folder, and $ORIGIN_URL a file:// URL for the git repository a
// script may create in $WORK/origin.
func setup(env *testscript.Env) error {
	home := filepath.Join(env.WorkDir, "home")
	config := filepath.Join(env.WorkDir, "config")
	for _, d := range []string{home, config} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	origin := filepath.ToSlash(filepath.Join(env.WorkDir, "origin"))
	if !strings.HasPrefix(origin, "/") {
		origin = "/" + origin // a Windows drive path
	}
	gitconfig := filepath.Join(env.WorkDir, ".gitconfig-e2e")
	if err := os.WriteFile(gitconfig, []byte("[user]\n\tname = e2e\n\temail = e2e@example.com\n[init]\n\tdefaultBranch = main\n[core]\n\tautocrlf = false\n"), 0o644); err != nil {
		return err
	}
	for k, v := range map[string]string{
		"HOME":                home,
		"USERPROFILE":         home,
		"LOCALAPPDATA":        filepath.Join(home, "AppData", "Local"),
		"FLAMCONF_CONFIG_DIR": config,
		"CONFIG":              config,
		"ORIGIN_URL":          "file://" + origin,
		"GIT_CONFIG_GLOBAL":   gitconfig,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_TERMINAL_PROMPT": "0",
	} {
		env.Setenv(k, v)
	}
	return nil
}

// condition adds [symlinks], true where symlinks can be created (on Windows,
// only with Developer Mode or an elevated shell), for scripts that check links.
func condition(cond string) (bool, error) {
	if cond != "symlinks" {
		return false, fmt.Errorf("unknown condition %q", cond)
	}
	dir, err := os.MkdirTemp("", "flamconf-e2e")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	err = install.CheckSymlinks(dir, runtime.GOOS)
	if err != nil && os.Getenv(envRequireSymlinks) != "" {
		return false, fmt.Errorf("%s is set, but %v", envRequireSymlinks, err)
	}
	return err == nil, nil
}

// cmdIsLink checks that path is a symlink and, with a target, that it points
// to that file: islink path [target].
func cmdIsLink(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) < 1 || len(args) > 2 {
		ts.Fatalf("usage: islink path [target]")
	}
	path := ts.MkAbs(args[0])
	fi, err := os.Lstat(path)
	isLink := err == nil && fi.Mode()&os.ModeSymlink != 0
	if neg {
		if isLink {
			ts.Fatalf("%s is a symlink", args[0])
		}
		return
	}
	if !isLink {
		ts.Fatalf("%s is not a symlink (%v)", args[0], describe(fi, err))
	}
	if len(args) == 1 {
		return
	}
	got, err := filepath.EvalSymlinks(path)
	ts.Check(err)
	want, err := filepath.EvalSymlinks(ts.MkAbs(args[1]))
	ts.Check(err)
	if got != want {
		ts.Fatalf("%s points to %s, want %s", args[0], got, want)
	}
}

// cmdIsFile checks that path is a regular file, not a link: isfile path.
func cmdIsFile(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) != 1 {
		ts.Fatalf("usage: isfile path")
	}
	fi, err := os.Lstat(ts.MkAbs(args[0]))
	isFile := err == nil && fi.Mode().IsRegular()
	switch {
	case neg && isFile:
		ts.Fatalf("%s is a regular file", args[0])
	case !neg && !isFile:
		ts.Fatalf("%s is not a regular file (%v)", args[0], describe(fi, err))
	}
}

// cmdWaitFor waits until the file at path matches the regular expression,
// failing after 30 seconds: waitfor path regexp. It is for checking what a
// command running in the background (such as watch) does.
func cmdWaitFor(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) != 2 {
		ts.Fatalf("usage: waitfor path regexp")
	}
	re, err := regexp.Compile("(?m)" + args[1])
	ts.Check(err)
	path := ts.MkAbs(args[0])
	deadline := time.Now().Add(30 * time.Second)
	for {
		b, err := os.ReadFile(path)
		if err == nil && re.Match(b) {
			return
		}
		if time.Now().After(deadline) {
			ts.Fatalf("%s never matched %q (now %q, %v)", args[0], args[1], b, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func describe(fi os.FileInfo, err error) string {
	if err != nil {
		return err.Error()
	}
	return fmt.Sprintf("mode %v", fi.Mode())
}
