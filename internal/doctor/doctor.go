// Package doctor finds problems with what flamconf installed: files that
// drifted from the registry, copies standing in for links, and tools the
// modules expect that are not on PATH. It also lints a registry for its
// authors (see Lint).
package doctor

import (
	"fmt"

	"github.com/capitnflam/flamconf/internal/install"
	"github.com/capitnflam/flamconf/internal/registry"
)

// Severity says whether a finding needs fixing.
type Severity int

const (
	// Warning is worth knowing, but nothing is wrong with the files.
	Warning Severity = iota
	// Problem is something to fix.
	Problem
)

// String names the severity for people.
func (s Severity) String() string {
	if s == Problem {
		return "problem"
	}
	return "warning"
}

// Finding is one thing doctor noticed.
type Finding struct {
	Severity Severity
	// Path is the installed file the finding is about, if any.
	Path string
	// Message says what is wrong.
	Message string
	// Fix says what to do about it, if there is something to do.
	Fix string
	// Commands are commands the module suggests for the fix.
	Commands []string
}

// Files reports the files of module that are not what install would put
// there, and the copies installed only because symlinks can't be created.
func Files(module string, files []install.FileStatus) []Finding {
	var out []Finding
	reinstall := fmt.Sprintf("run `flamconf install %s`", module)
	for _, f := range files {
		what := f.State.String()
		if f.Detail != "" {
			what += ": " + f.Detail
		}
		p := Finding{Severity: Problem, Path: f.Dest, Message: what}
		switch f.State {
		case install.InSync, install.Kept:
			if !f.Fallback {
				continue
			}
			p.Severity = Warning
			p.Message = "a copy, as symlinks can't be created; edits to it don't reach the registry until you run `flamconf save`"
			p.Fix = "once symlinks work, " + reinstall + " to turn it back into a link"
		case install.Missing, install.Outdated, install.Broken, install.Dropped:
			p.Fix = reinstall
		case install.Edited, install.Replaced:
			if f.Template {
				p.Fix = "bring your changes into the template by hand (see `flamconf diff`), then delete the file and " + reinstall
			} else {
				p.Fix = fmt.Sprintf("run `flamconf save %s` to keep your changes in the registry, or delete the file and %s", module, reinstall)
			}
		case install.Retargeted:
			p.Fix = "if flamconf should manage it again, delete the link and " + reinstall
		case install.Blocked:
			p.Fix = fmt.Sprintf("move it aside, or run `flamconf install --backup %s`", module)
		}
		out = append(out, p)
	}
	return out
}

// LookPath finds a program on PATH, as exec.LookPath does.
type LookPath func(name string) (string, error)

// Tools reports the tools m expects on goos that look can't find, with the
// commands m suggests for goos (and, on Linux, the machine's distros, as
// registry.Command.RunFor takes them) to install them.
func Tools(m *registry.Module, goos string, distros []string, look LookPath) []Finding {
	var cmds []string
	for _, c := range m.Commands {
		if run, ok := c.RunFor(goos, distros); ok {
			cmds = append(cmds, run)
		}
	}
	var out []Finding
	for _, name := range m.ToolsFor(goos) {
		if _, err := look(name); err == nil {
			continue
		}
		f := Finding{Severity: Problem, Message: fmt.Sprintf("`%s` is not on PATH", name), Fix: "install it"}
		if len(cmds) > 0 {
			f.Fix = "install it; the module suggests:"
			f.Commands = cmds
		}
		out = append(out, f)
	}
	return out
}

// Count returns how many findings are problems and how many are warnings.
func Count(fs []Finding) (problems, warnings int) {
	for _, f := range fs {
		if f.Severity == Problem {
			problems++
		} else {
			warnings++
		}
	}
	return problems, warnings
}
