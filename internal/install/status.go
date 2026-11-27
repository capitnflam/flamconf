package install

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

// State is how an installed file compares with what install would put there.
type State int

const (
	// InSync means the file is exactly what install would produce.
	InSync State = iota
	// Missing means the file is not there; install creates it.
	Missing
	// Outdated means flamconf's file is behind the registry (a template's
	// output changed, a copy's source changed, or the entry now installs
	// differently); install updates it.
	Outdated
	// Edited means a copy flamconf installed was changed since. Install
	// won't overwrite it.
	Edited
	// Replaced means a link flamconf installed was replaced by a plain file,
	// as some apps do when they save. Install won't overwrite it.
	Replaced
	// Retargeted means a link flamconf installed now points somewhere else.
	// Install won't overwrite it.
	Retargeted
	// Broken means the link is right but what it points to is gone; install
	// puts it back.
	Broken
	// Blocked means something flamconf did not create is in the way.
	Blocked
	// Kept means a "once" file is there; it is the user's, not managed.
	Kept
	// Dropped means a managed file flamconf installed that the module no
	// longer lists; install removes it, or stops tracking it if it changed.
	Dropped
)

// FileStatus is the state of one file a module installs, or installed.
type FileStatus struct {
	Module string
	// Dest is the absolute path of the installed file.
	Dest string
	// Install is registry.InstallLink or registry.InstallCopy.
	Install string
	// Once is true for a "once" file.
	Once bool
	// Fallback is true for a file installed as a copy only because symlinks
	// can't be created (Options.CopyInsteadOfLinks).
	Fallback bool
	// Secret is true when the file is rendered with a secret, so its
	// content should not be shown.
	Secret bool
	// Template is true when the file is rendered from a template.
	Template bool
	// Target is what the link should point to, for a linked file.
	Target string
	State  State
	// Detail says more about the state, such as where a link points.
	Detail string

	src     string // the registry file
	content []byte // what install writes, when it isn't src as is
	keep    bool   // a dropped file that install leaves in place
}

// Contents returns what the file holds now and what it would hold after
// install, ignoring whether install would refuse to touch it. A side that
// doesn't exist (a missing file, a broken link, a file install removes) is
// nil.
func (s FileStatus) Contents() (installed, wanted []byte, err error) {
	installed, err = readIfExists(s.Dest)
	if err != nil {
		return nil, nil, err
	}
	switch {
	case s.State == Dropped:
		if s.keep {
			wanted = installed
		}
	case s.State == Kept:
		wanted = installed
	case s.content != nil:
		wanted = s.content
	default:
		if wanted, err = os.ReadFile(s.src); err != nil {
			return nil, nil, err
		}
	}
	return installed, wanted, nil
}

// readIfExists reads path, following links, or returns nil if it (or what
// it links to) does not exist.
func readIfExists(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if b == nil {
		b = []byte{}
	}
	return b, nil
}

// Status compares the files of mods with what is on disk and with what
// flamconf installed before (st). It changes nothing, and reads the files
// the same way Build does, so a file that is not InSync or Kept is one a
// plain install would change or refuse to touch.
func Status(mods []Module, st *config.State, opts Options) ([]FileStatus, error) {
	var out []FileStatus
	for _, m := range mods {
		if !m.SupportsOS(opts.GOOS) {
			return nil, fmt.Errorf("module %s does not support %s", m.Name, opts.GOOS)
		}
		items, err := expand(m, opts)
		if err != nil {
			return nil, err
		}
		listed := map[string]bool{}
		for _, it := range items {
			listed[it.dest] = true
			s, err := check(it, st)
			if err != nil {
				return nil, fmt.Errorf("%s: %s: %w", m.Name, it.dest, err)
			}
			out = append(out, s)
		}
		for _, rec := range st.Modules[m.Name] {
			if listed[rec.Dest] {
				continue
			}
			s := FileStatus{Module: m.Name, Dest: rec.Dest, Install: rec.Install, State: Dropped,
				Detail: "no longer in the module; install removes it"}
			if decideStale(m.Name, rec).Kind == Untrack {
				s.keep = true
				s.Detail = "no longer in the module, and changed since install; install leaves it and stops tracking it"
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// check works out the state of one file. It mirrors decide.
func check(it item, st *config.State) (FileStatus, error) {
	s := FileStatus{Module: it.module, Dest: it.dest, Install: it.install, Once: it.once, Template: it.template,
		Fallback: it.fallback, Secret: it.secret, src: it.src, content: it.content}
	if it.install == registry.InstallLink && !it.once {
		s.Target = it.src
		if it.template {
			s.Target = it.rendered
		}
	}
	set := func(state State, detail string) (FileStatus, error) {
		s.State, s.Detail = state, detail
		return s, nil
	}

	fi, err := os.Lstat(it.dest)
	if errors.Is(err, fs.ErrNotExist) {
		return set(Missing, "")
	}
	if err != nil {
		return s, err
	}
	if it.once {
		return set(Kept, "")
	}

	_, rec, owned := st.Owner(it.dest)
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		cur, err := os.Readlink(it.dest)
		if err != nil {
			return s, err
		}
		switch {
		case s.Target != "" && samePath(cur, s.Target):
			if _, err := os.Stat(cur); errors.Is(err, fs.ErrNotExist) {
				return set(Broken, "points to "+cur+", which is missing")
			}
			if it.template && !fileHolds(it.rendered, it.content) {
				return set(Outdated, "the template's output changed")
			}
			return set(InSync, "")
		case owned && rec.Install == registry.InstallLink && samePath(cur, rec.Target):
			if it.install == registry.InstallCopy {
				return set(Outdated, "now installed as a copy")
			}
			return set(Outdated, "the module now links it to "+s.Target)
		case owned:
			return set(Retargeted, "points to "+cur)
		}
		return set(Blocked, "a link to "+cur+" that flamconf did not create")
	case fi.Mode().IsRegular():
		cur, err := os.ReadFile(it.dest)
		if err != nil {
			return s, err
		}
		want := it.content
		if want == nil {
			if want, err = os.ReadFile(it.src); err != nil {
				return s, err
			}
		}
		same := bytes.Equal(cur, want)
		copyRec := owned && rec.Install == registry.InstallCopy
		edited := copyRec && digest(cur) != rec.SHA256
		switch {
		case same && it.install == registry.InstallCopy:
			return set(InSync, "")
		case copyRec && !edited:
			if it.install == registry.InstallLink {
				return set(Outdated, "now installed as a link")
			}
			if it.template {
				return set(Outdated, "the template's output changed")
			}
			return set(Outdated, "the registry file changed")
		case same:
			return set(Outdated, "holds the same content, but is not a link yet")
		case edited:
			return set(Edited, "")
		case owned:
			return set(Replaced, "replaced by a plain file")
		}
		return set(Blocked, "a file flamconf did not create")
	case fi.IsDir():
		return set(Blocked, "a folder")
	}
	return set(Blocked, "something that is not a file")
}

// String names the state for people.
func (s State) String() string {
	switch s {
	case InSync:
		return "in sync"
	case Missing:
		return "missing"
	case Outdated:
		return "out of date"
	case Edited:
		return "edited"
	case Replaced:
		return "replaced"
	case Retargeted:
		return "retargeted"
	case Broken:
		return "broken"
	case Blocked:
		return "in the way"
	case Kept:
		return "yours"
	case Dropped:
		return "dropped"
	}
	return fmt.Sprintf("State(%d)", int(s))
}
