package registry

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// DefaultIgnore names the files and folders never installed from a folder
// tree, wherever they are in it: what the OS, editors and git leave next to
// real files. Patterns use path.Match syntax.
var DefaultIgnore = []string{
	".DS_Store", "._*", // macOS Finder
	"Thumbs.db", "desktop.ini", // Windows Explorer
	"*.swp", "*.swo", "*~", ".#*", "#*#", // editors' swap, backup and lock files
	".git", // a submodule's .git file, or a nested repository
}

// IgnoredName reports whether a file or folder with this name is one of
// DefaultIgnore.
func IgnoredName(name string) bool {
	for _, p := range DefaultIgnore {
		if ok, _ := path.Match(p, name); ok {
			return true
		}
	}
	return false
}

// Ignored reports whether the file or folder at rel, a path inside the
// folder tree of entry f, is left out of it: by DefaultIgnore, or by the
// entry's own ignore patterns. A pattern without a slash matches the name of
// any file or folder in the tree; one with a slash matches the path from the
// tree's root. An ignored folder leaves out everything in it.
func (f File) Ignored(rel string) bool {
	rel = path.Clean(filepath.ToSlash(rel))
	name := path.Base(rel)
	if IgnoredName(name) {
		return true
	}
	for _, p := range f.Ignore {
		p = strings.TrimSuffix(p, "/")
		target := name
		if strings.Contains(p, "/") {
			target = rel
		}
		if ok, _ := path.Match(p, target); ok {
			return true
		}
	}
	return false
}

// WalkTree calls fn for each regular file of the folder tree of entry f,
// rooted at src, with its path relative to src, following links inside the
// registry and leaving out ignored files and folders.
func (m *Module) WalkTree(f File, src string, fn func(p, rel string, info fs.FileInfo) error) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == src {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if f.Ignored(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := os.Stat(p) // follows links inside the registry
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if err := m.CheckInside(p); err != nil {
			return err
		}
		return fn(p, rel, info)
	})
}

// validateIgnore checks a file entry's ignore patterns.
func validateIgnore(where string, f File, isDir bool) []string {
	if len(f.Ignore) == 0 {
		return nil
	}
	if !isDir {
		return []string{fmt.Sprintf("%s: ignore only applies to a folder tree (src %q is a file)", where, f.Src)}
	}
	var p []string
	for i, pat := range f.Ignore {
		if strings.TrimSuffix(pat, "/") == "" || strings.HasPrefix(pat, "/") {
			p = append(p, fmt.Sprintf("%s.ignore[%d]: %q must be a name or a path inside the tree", where, i, pat))
			continue
		}
		if _, err := path.Match(pat, ""); err != nil {
			p = append(p, fmt.Sprintf("%s.ignore[%d]: %q is not a valid pattern", where, i, pat))
		}
	}
	return p
}
