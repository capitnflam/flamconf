// Package backup keeps the files flamconf moves out of the way, so they can
// be put back later.
//
// Backups live in flamconf's backups folder (config.BackupsDir), never next
// to the user's files. Each backup is a folder named by when it was made,
// holding the files one install moved aside and a manifest saying where each
// one came from. Any number of backups can exist, so a file is never lost to
// a later backup of the same path.
package backup

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Latest names the most recent backup wherever an ID is expected.
const Latest = "latest"

// manifestName is the file in a backup's folder listing its files.
const manifestName = "manifest.yaml"

// idLayout formats a backup's time into its ID. IDs sort in time order.
const idLayout = "20060102-150405"

// Entry is one file kept in a backup.
type Entry struct {
	// Dest is the absolute path the file was moved from.
	Dest string `yaml:"dest"`
	// Module is the module whose file took its place.
	Module string `yaml:"module,omitempty"`
	// Name is the file's name inside the backup's folder.
	Name string `yaml:"name"`
}

// Backup is one folder of files moved aside together.
type Backup struct {
	// ID is the folder's name, made from the time of the backup.
	ID string `yaml:"-"`
	// Dir is the backup's folder.
	Dir string `yaml:"-"`
	// Created is when the backup was made.
	Created time.Time `yaml:"created"`
	// Entries are the files the backup holds, in the order they were saved.
	Entries []Entry `yaml:"files"`
}

// New starts an empty backup in root, named after now. Nothing is written
// until the first Save.
func New(root string, now time.Time) *Backup {
	now = now.UTC().Truncate(time.Second)
	id := now.Format(idLayout)
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(root, id)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		id = fmt.Sprintf("%s-%d", now.Format(idLayout), n)
	}
	return &Backup{ID: id, Dir: filepath.Join(root, id), Created: now}
}

// Path returns where e's file is kept.
func (b *Backup) Path(e Entry) string {
	return filepath.Join(b.Dir, "files", e.Name)
}

// Save moves the file, link or folder at dest into the backup and records
// it. It returns the new entry.
func (b *Backup) Save(dest, module string) (Entry, error) {
	e := Entry{Dest: dest, Module: module, Name: fmt.Sprintf("%d-%s", len(b.Entries)+1, filepath.Base(dest))}
	if err := os.MkdirAll(filepath.Dir(b.Path(e)), 0o700); err != nil {
		return e, err
	}
	if err := move(dest, b.Path(e)); err != nil {
		return e, err
	}
	b.Entries = append(b.Entries, e)
	return e, b.write()
}

// Find returns the entry for dest.
func (b *Backup) Find(dest string) (Entry, bool) {
	for _, e := range b.Entries {
		if filepath.Clean(e.Dest) == filepath.Clean(dest) {
			return e, true
		}
	}
	return Entry{}, false
}

// Restore moves e's file back to where it came from, which must be free,
// and drops it from the backup. A backup left empty is deleted.
func (b *Backup) Restore(e Entry) error {
	if _, err := os.Lstat(e.Dest); err == nil {
		return fmt.Errorf("%s already exists", e.Dest)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(e.Dest), 0o755); err != nil {
		return err
	}
	if err := move(b.Path(e), e.Dest); err != nil {
		return err
	}
	kept := b.Entries[:0]
	for _, x := range b.Entries {
		if x != e {
			kept = append(kept, x)
		}
	}
	b.Entries = kept
	if len(b.Entries) == 0 {
		return os.RemoveAll(b.Dir)
	}
	return b.write()
}

func (b *Backup) write() error {
	data, err := yaml.Marshal(b)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(b.Dir, manifestName), data, 0o600)
}

// List returns the backups in root, oldest first. A missing root has none.
func List(root string) ([]*Backup, error) {
	dirs, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Backup
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		b, err := load(root, d.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue // not a backup
		}
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Created.Equal(out[j].Created) {
			return out[i].Created.Before(out[j].Created)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// Open returns the backup with the given ID in root, or the most recent one
// for Latest.
func Open(root, id string) (*Backup, error) {
	if id == Latest {
		all, err := List(root)
		if err != nil {
			return nil, err
		}
		if len(all) == 0 {
			return nil, errors.New("there are no backups")
		}
		return all[len(all)-1], nil
	}
	if id == "" || id == "." || id == ".." || filepath.Base(id) != id || strings.ContainsAny(id, `/\`) {
		return nil, fmt.Errorf("no backup %q", id)
	}
	b, err := load(root, id)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("no backup %q (see `flamconf restore` for the list)", id)
	}
	return b, err
}

func load(root, id string) (*Backup, error) {
	dir := filepath.Join(root, id)
	data, err := os.ReadFile(filepath.Join(dir, manifestName))
	if err != nil {
		return nil, err
	}
	b := &Backup{}
	if err := yaml.Unmarshal(data, b); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, manifestName), err)
	}
	b.ID, b.Dir = id, dir
	return b, nil
}

// move renames src to dst. When that fails, as it does across drives or
// filesystems, it copies src (a file, link or folder tree) and removes it.
func move(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyTree(src, dst); err != nil {
		os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(src, dst string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	case fi.IsDir():
		if err := os.Mkdir(dst, fi.Mode().Perm()|0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		return nil
	case fi.Mode().IsRegular():
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	}
	return fmt.Errorf("%s: can't back up something that is not a file, link or folder", src)
}
