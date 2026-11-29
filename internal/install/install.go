// Package install puts a module's files in place on this machine.
//
// Installing is done in two steps. Build looks at every file the modules
// install and at what is on disk, and returns a Plan without changing
// anything. Apply then carries the plan out. A plan with conflicts (files in
// the way that flamconf did not create) is never applied, so an install
// either starts with every file accounted for or does nothing.
package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/capitnflam/flamconf/internal/backup"
	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
	"github.com/capitnflam/flamconf/internal/render"
)

// SecretPerm is the permission of files holding a rendered secret: the
// rendered copy and any installed copy. (Windows ignores it.)
const SecretPerm fs.FileMode = 0o600

// Module is a module to install with the data its templates are filled with.
type Module struct {
	*registry.Module
	Data render.Data
}

// Options control how a plan is built and applied.
type Options struct {
	// GOOS is the platform to install for.
	GOOS string
	// GOARCH is the CPU architecture to install for, matched against the
	// `when.arch` rules of file entries.
	GOARCH string
	// RenderedDir is the folder rendered templates are written to.
	RenderedDir string
	// Backup moves files that are in the way into a new backup in
	// BackupsDir, instead of reporting them as conflicts.
	Backup bool
	// BackupsDir is the folder backups are kept in (config.BackupsDir).
	BackupsDir string
	// CopyInsteadOfLinks installs files that would be links as copies,
	// because symlinks can't be created here (see CheckSymlinks). Once they
	// can, a plain install turns those copies back into links.
	CopyInsteadOfLinks bool
}

// Kind is what an action does to its destination.
type Kind int

const (
	// Create installs a file where there is none.
	Create Kind = iota
	// Update replaces a file flamconf installed earlier.
	Update
	// Adopt replaces a file flamconf did not install but that already holds
	// exactly what flamconf would install, so nothing is lost.
	Adopt
	// Replace moves a file that is in the way into a backup, then installs.
	Replace
	// Unchanged means the destination is already as it should be.
	Unchanged
	// Skip leaves an existing "once" file alone.
	Skip
	// Remove deletes a managed file the module no longer installs.
	Remove
	// Untrack stops tracking a managed file the module no longer installs,
	// leaving it in place because it was changed after flamconf installed it.
	Untrack
)

// Action is one step of a plan.
type Action struct {
	Module string
	Kind   Kind
	// Dest is the absolute path of the installed file.
	Dest string
	// Install is registry.InstallLink or registry.InstallCopy.
	Install string
	// Once is true for a "once" file, which is not tracked.
	Once bool
	// Target is what a link points to.
	Target string
	// Backup is where Replace moved the file that was in the way, inside
	// the plan's backup. Apply sets it.
	Backup string
	// Template is true when the file is rendered from a template.
	Template bool
	// Rendered is where the rendered copy of a linked template is written.
	Rendered string
	// Fallback is true for a copy installed because symlinks can't be
	// created (Options.CopyInsteadOfLinks), where the entry asks for a link.
	Fallback bool
	// Secret is true when the file is rendered with a secret. Whatever
	// holds its content is written with SecretPerm.
	Secret bool

	content []byte
	perm    fs.FileMode
}

// Conflict is a destination flamconf will not overwrite on its own.
type Conflict struct {
	Module string
	Dest   string
	Reason string
}

// Plan is what an install will do.
type Plan struct {
	Actions   []Action
	Conflicts []Conflict
	// BackupID names the backup Apply moved files into, if any.
	BackupID string
}

// NeedsSymlinks reports whether applying the plan creates symlinks.
func (p *Plan) NeedsSymlinks() bool {
	for _, a := range p.Actions {
		if a.Install == registry.InstallLink && a.places() {
			return true
		}
	}
	return false
}

// places reports whether the action writes the destination.
func (a Action) places() bool {
	switch a.Kind {
	case Create, Update, Adopt, Replace:
		return true
	}
	return false
}

// tracked reports whether the destination is recorded in the state after
// the action.
func (a Action) tracked() bool {
	return !a.Once && (a.places() || a.Kind == Unchanged)
}

// item is one file to install.
type item struct {
	module   string
	src      string
	dest     string
	install  string
	once     bool
	fallback bool // a copy standing in for a link
	secret   bool // rendered with a secret, so kept private
	template bool
	rendered string
	content  []byte // rendered template, or the source for copies
	perm     fs.FileMode
}

// Build works out what installing mods does, in order, given what is on
// disk and what flamconf installed before. It changes nothing.
func Build(mods []Module, st *config.State, opts Options) (*Plan, error) {
	plan := &Plan{}
	claimed := map[string]string{} // dest -> module
	var all [][]item
	for _, m := range mods {
		if !m.SupportsOS(opts.GOOS) {
			return nil, fmt.Errorf("module %s does not support %s", m.Name, opts.GOOS)
		}
		items, err := expand(m, opts)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			if prev, dup := claimed[it.dest]; dup {
				return nil, fmt.Errorf("%s is installed by both %s and %s", it.dest, prev, m.Name)
			}
			claimed[it.dest] = m.Name
		}
		all = append(all, items)
	}

	for i, m := range mods {
		for _, it := range all[i] {
			a, c, err := decide(it, st, opts)
			if err != nil {
				return nil, err
			}
			if c != nil {
				plan.Conflicts = append(plan.Conflicts, *c)
				continue
			}
			plan.Actions = append(plan.Actions, a)
		}
		for _, rec := range st.Modules[m.Name] {
			if _, ok := claimed[rec.Dest]; ok {
				continue
			}
			plan.Actions = append(plan.Actions, decideStale(m.Name, rec))
		}
	}
	return plan, nil
}

// expand lists the files a module installs on opts.GOOS and opts.GOARCH.
func expand(m Module, opts Options) ([]item, error) {
	var items []item
	for i, f := range m.Files {
		raw, ok := f.DestFor(opts.GOOS, opts.GOARCH)
		if !ok {
			continue
		}
		where := fmt.Sprintf("%s: files[%d]", m.Name, i)
		dest, err := render.Dest(raw, m.Data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
		src := m.SourcePath(f)
		info, err := os.Stat(src)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
		if err := m.CheckInside(src); err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
		base := item{
			module:  m.Name,
			install: f.EffectiveInstall(),
			once:    f.EffectiveMode() == registry.ModeOnce,
		}
		if opts.CopyInsteadOfLinks && base.install == registry.InstallLink && !base.once {
			base.install, base.fallback = registry.InstallCopy, true
		}
		renderedRoot := filepath.Join(opts.RenderedDir, m.Name, filepath.FromSlash(strings.TrimSuffix(f.Src, "/")))

		if !info.IsDir() {
			it := base
			it.src, it.dest, it.perm = src, dest, info.Mode().Perm()
			it.template = render.IsTemplate(src)
			it.rendered = strings.TrimSuffix(renderedRoot, render.TemplateSuffix)
			items = append(items, it)
			continue
		}
		err = m.WalkTree(f, src, func(path, rel string, info fs.FileInfo) error {
			it := base
			it.src, it.perm = path, info.Mode().Perm()
			it.template = render.IsTemplate(path)
			if it.template {
				rel = strings.TrimSuffix(rel, render.TemplateSuffix)
			}
			it.dest = filepath.Join(dest, rel)
			it.rendered = filepath.Join(renderedRoot, rel)
			items = append(items, it)
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", where, err)
		}
	}

	for i := range items {
		it := &items[i]
		var err error
		switch {
		case it.template:
			data := m.Data
			data.IncludeRoot = m.Root
			if data.IncludeRoot == "" {
				data.IncludeRoot = m.Dir
			}
			it.content, it.secret, err = render.FileWithSecrets(it.src, data)
			if it.secret {
				it.perm = SecretPerm
			}
		case it.install == registry.InstallCopy:
			it.content, err = os.ReadFile(it.src)
		}
		if err != nil {
			rel, _ := filepath.Rel(m.Dir, it.src)
			return nil, fmt.Errorf("%s: %s: %w", m.Name, filepath.ToSlash(rel), err)
		}
	}
	return items, nil
}

func decide(it item, st *config.State, opts Options) (Action, *Conflict, error) {
	a := Action{
		Module:   it.module,
		Dest:     it.dest,
		Install:  it.install,
		Once:     it.once,
		Template: it.template,
		Fallback: it.fallback,
		Secret:   it.secret,
		content:  it.content,
		perm:     it.perm,
	}
	if it.install == registry.InstallLink {
		a.Target = it.src
		if it.template {
			a.Target, a.Rendered = it.rendered, it.rendered
		}
	}

	fi, err := os.Lstat(it.dest)
	if errors.Is(err, fs.ErrNotExist) {
		a.Kind = Create
		return a, nil, nil
	}
	if err != nil {
		return a, nil, err
	}
	if it.once {
		a.Kind = Skip
		return a, nil, nil
	}

	_, rec, owned := st.Owner(it.dest)
	reason := ""
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		cur, err := os.Readlink(it.dest)
		if err != nil {
			return a, nil, err
		}
		switch {
		case it.install == registry.InstallLink && samePath(cur, a.Target):
			a.Kind = Unchanged
			if it.template && !fileHolds(it.rendered, it.content) {
				a.Kind = Update
			}
			return a, nil, nil
		case owned && rec.Install == registry.InstallLink && samePath(cur, rec.Target):
			a.Kind = Update
			return a, nil, nil
		}
		reason = fmt.Sprintf("a link to %s that flamconf did not create", cur)
	case fi.Mode().IsRegular():
		cur, err := os.ReadFile(it.dest)
		if err != nil {
			return a, nil, err
		}
		want := it.content
		if want == nil {
			if want, err = os.ReadFile(it.src); err != nil {
				return a, nil, err
			}
		}
		editedCopy := owned && rec.Install == registry.InstallCopy && digest(cur) != rec.SHA256
		switch {
		case bytes.Equal(cur, want) && it.install == registry.InstallCopy:
			a.Kind = Unchanged
			return a, nil, nil
		case owned && rec.Install == registry.InstallCopy && !editedCopy:
			a.Kind = Update
			return a, nil, nil
		case bytes.Equal(cur, want):
			a.Kind = Adopt
			return a, nil, nil
		case editedCopy:
			reason = "a copy flamconf installed, edited since"
		default:
			reason = "a file flamconf did not create"
		}
	case fi.IsDir():
		reason = "a folder"
	default:
		reason = "something that is not a file"
	}

	if opts.Backup {
		a.Kind = Replace
		return a, nil, nil
	}
	return a, &Conflict{Module: it.module, Dest: it.dest, Reason: reason}, nil
}

// decideStale handles a managed file a module installed before but no
// longer installs.
func decideStale(module string, rec config.InstalledFile) Action {
	a := Action{Module: module, Dest: rec.Dest, Install: rec.Install, Target: rec.Target, Kind: Untrack}
	fi, err := os.Lstat(rec.Dest)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		a.Kind = Remove // already gone; only the record goes
	case err != nil:
	case rec.Install == registry.InstallLink && fi.Mode()&fs.ModeSymlink != 0:
		if cur, err := os.Readlink(rec.Dest); err == nil && samePath(cur, rec.Target) {
			a.Kind = Remove
		}
	case rec.Install == registry.InstallCopy && fi.Mode().IsRegular():
		if cur, err := os.ReadFile(rec.Dest); err == nil && digest(cur) == rec.SHA256 {
			a.Kind = Remove
		}
	}
	return a
}

// Apply carries out a plan and records the managed files in st as it goes,
// so st is accurate even if Apply stops part way. The caller saves st.
func Apply(plan *Plan, st *config.State, opts Options) error {
	if len(plan.Conflicts) > 0 {
		return fmt.Errorf("plan has %d conflicts", len(plan.Conflicts))
	}
	return applyActions(plan, st, opts)
}

// ApplyAround carries out a plan's actions like Apply, but leaves the
// files of its conflicts alone instead of refusing the whole plan. It is
// for `flamconf watch`, which keeps the files it can up to date and never
// touches one changed in place (an edited copy, a replaced or retargeted
// link) or one flamconf did not create.
func ApplyAround(plan *Plan, st *config.State, opts Options) error {
	return applyActions(plan, st, opts)
}

func applyActions(plan *Plan, st *config.State, opts Options) error {
	if plan.NeedsSymlinks() {
		if err := CheckSymlinks(opts.RenderedDir, opts.GOOS); err != nil {
			return err
		}
	}
	var bak *backup.Backup
	for i := range plan.Actions {
		a := &plan.Actions[i]
		if a.Kind == Replace {
			if opts.BackupsDir == "" {
				return errors.New("no backups folder to move files in the way to")
			}
			if bak == nil {
				bak = backup.New(opts.BackupsDir, time.Now())
			}
			e, err := bak.Save(a.Dest, a.Module)
			if err != nil {
				return fmt.Errorf("%s: backing up %s: %w", a.Module, a.Dest, err)
			}
			a.Backup, plan.BackupID = bak.Path(e), bak.ID
		}
		if err := apply(*a); err != nil {
			return fmt.Errorf("%s: %s: %w", a.Module, a.Dest, err)
		}
		switch {
		case a.tracked():
			record(st, *a)
		case a.Kind == Remove || a.Kind == Untrack:
			forget(st, a.Dest)
		}
	}
	return nil
}

func apply(a Action) error {
	if a.Rendered != "" && a.Kind != Remove && a.Kind != Untrack {
		if err := os.MkdirAll(filepath.Dir(a.Rendered), 0o755); err != nil {
			return err
		}
		if !fileHolds(a.Rendered, a.content) {
			if err := writeFile(a.Rendered, a.content, a.perm); err != nil {
				return err
			}
		}
		if a.Secret {
			if err := os.Chmod(a.Rendered, a.perm); err != nil {
				return err
			}
		}
	}
	switch a.Kind {
	case Create, Replace: // Apply has moved what was in the way to the backup
		if err := os.MkdirAll(filepath.Dir(a.Dest), 0o755); err != nil {
			return err
		}
	case Update, Adopt:
		// A copy replacing a plain file is written in place: on Windows a
		// file another program has open (an app reading its config) can't
		// be removed, but can be written. Anything else, such as a link,
		// is removed first, so the write doesn't go through it.
		if fi, err := os.Lstat(a.Dest); err == nil && fi.Mode().IsRegular() &&
			(a.Install != registry.InstallLink || a.Once) {
			break
		}
		if err := os.Remove(a.Dest); err != nil {
			return err
		}
	case Remove:
		if err := os.Remove(a.Dest); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	default:
		return nil
	}
	if a.Install == registry.InstallLink && !a.Once {
		return os.Symlink(a.Target, a.Dest)
	}
	return writeFile(a.Dest, a.content, a.perm)
}

// writeFile writes content to path with perm, also when path already
// exists (os.WriteFile keeps an existing file's permission), so a file
// holding a secret is never left readable by others. An existing file gets
// perm before the new content is written: the other way round, a secret
// written over a file others can read would be readable until the chmod.
func writeFile(path string, content []byte, perm fs.FileMode) error {
	if err := os.Chmod(path, perm); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeContent(path, content, perm); err != nil {
		return err
	}
	return os.Chmod(path, perm)
}

// writeContent is os.WriteFile; tests replace it to see the file as the
// content is written.
var writeContent = os.WriteFile

func record(st *config.State, a Action) {
	forget(st, a.Dest)
	rec := config.InstalledFile{Dest: a.Dest, Install: a.Install}
	if a.Install == registry.InstallLink {
		rec.Target = a.Target
	} else {
		rec.SHA256 = digest(a.content)
	}
	if st.Modules == nil {
		st.Modules = map[string][]config.InstalledFile{}
	}
	st.Modules[a.Module] = append(st.Modules[a.Module], rec)
	sort.Slice(st.Modules[a.Module], func(i, j int) bool {
		return st.Modules[a.Module][i].Dest < st.Modules[a.Module][j].Dest
	})
}

func forget(st *config.State, dest string) {
	for mod, files := range st.Modules {
		kept := files[:0]
		for _, f := range files {
			if f.Dest != dest {
				kept = append(kept, f)
			}
		}
		if len(kept) == 0 {
			delete(st.Modules, mod)
		} else {
			st.Modules[mod] = kept
		}
	}
}

// CheckSymlinks makes sure symlinks can be created, by creating one in dir.
// On Windows that needs Developer Mode or an elevated shell. When it fails,
// callers install copies instead (Options.CopyInsteadOfLinks) and say so.
func CheckSymlinks(dir, goos string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	target := filepath.Join(dir, ".flamconf-symlink-check")
	link := target + "-link"
	defer os.Remove(target)
	defer os.Remove(link)
	if err := os.WriteFile(target, nil, 0o644); err != nil {
		return err
	}
	os.Remove(link)
	err := os.Symlink(target, link)
	if err == nil {
		return nil
	}
	if goos == "windows" {
		return fmt.Errorf("can't create symlinks: on Windows, turn on Developer Mode (Settings > System > For developers) or run flamconf from an elevated shell (%w)", err)
	}
	return fmt.Errorf("can't create symlinks: %w", err)
}

func samePath(a, b string) bool { return filepath.Clean(a) == filepath.Clean(b) }

func fileHolds(path string, content []byte) bool {
	cur, err := os.ReadFile(path)
	return err == nil && bytes.Equal(cur, content)
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
