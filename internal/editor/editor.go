// Package editor finds the user's text editor and opens files in it.
package editor

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// Editor is a command that edits the files given as its last arguments.
type Editor struct {
	// Args is the program and the arguments it is run with before the files.
	Args []string
	// From says where the editor came from: "VISUAL", "EDITOR", or
	// "default" for the platform's fallback.
	From string
	// OneFile is true for an editor that opens a single file at a time,
	// such as Notepad: it is run once for each file, one after another.
	OneFile bool
}

// fallbacks are the editors tried, in order, when neither VISUAL nor
// EDITOR is set. Notepad comes with every Windows; nano or vi comes with
// almost every Linux and macOS.
var fallbacks = map[string][]string{
	"windows": {"notepad"},
	"linux":   {"nano", "vi"},
	"darwin":  {"nano", "vi"},
}

// Find returns the editor to use on goos: VISUAL, then EDITOR, then the
// first of the platform's fallbacks found by lookPath. The variables are
// split into words like a shell would, with quotes but no other shell
// features; they are never run through a shell.
func Find(goos string, getenv func(string) string, lookPath func(string) (string, error)) (Editor, error) {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		v := strings.TrimSpace(getenv(name))
		if v == "" {
			continue
		}
		args, err := Split(v)
		if err != nil {
			return Editor{}, fmt.Errorf("%s=%q: %w", name, v, err)
		}
		return Editor{Args: args, From: name}, nil
	}
	for _, prog := range fallbacks[goos] {
		if _, err := lookPath(prog); err == nil {
			return Editor{Args: []string{prog}, From: "default", OneFile: prog == "notepad"}, nil
		}
	}
	return Editor{}, errors.New("no editor found: set the EDITOR environment variable to the one you use, such as EDITOR=nano or EDITOR=\"code --wait\"")
}

// Split splits s into words at spaces and tabs. Single or double quotes
// keep spaces inside a word, for paths such as "C:\Program Files\...".
// Backslashes are kept as they are, so Windows paths need no escaping.
func Split(s string) ([]string, error) {
	var (
		words   []string
		word    strings.Builder
		inWord  bool
		quote   rune
		quoteAt int
	)
	for i, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, quoteAt, inWord = r, i, true
		case r == ' ' || r == '\t':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("the quote at position %d is never closed", quoteAt+1)
	}
	if inWord {
		words = append(words, word.String())
	}
	if len(words) == 0 {
		return nil, errors.New("no command given")
	}
	return words, nil
}

// String returns the editor's command line, without the files.
func (e Editor) String() string {
	return strings.Join(e.Args, " ")
}

// Commands returns the command lines that open files: one for all of them,
// or one per file for a OneFile editor.
func (e Editor) Commands(files []string) [][]string {
	if !e.OneFile {
		return [][]string{append(append([]string{}, e.Args...), files...)}
	}
	cmds := make([][]string, 0, len(files))
	for _, f := range files {
		cmds = append(cmds, append(append([]string{}, e.Args...), f))
	}
	return cmds
}

// Open runs the editor on files and waits for it to exit, connected to the
// given terminal streams. It stops at the first run that fails, so nothing
// is installed from a session the user gave up on.
func (e Editor) Open(files []string, stdin io.Reader, stdout, stderr io.Writer) error {
	for _, args := range e.Commands(files) {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("editor %s: %w", e, err)
		}
	}
	return nil
}
