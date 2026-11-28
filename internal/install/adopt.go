package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/capitnflam/flamconf/internal/config"
)

// CheckAdoptable reports why the file or folder at path (absolute and
// clean) can't be adopted into the registry, or nil. It must be a real file
// or folder, not a link, that flamconf does not already install, holding no
// file flamconf installs. It can't be home itself, nor be inside or hold any
// of keepOut (the registry and flamconf's config folder).
func CheckAdoptable(path string, st *config.State, home string, keepOut ...string) error {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%s does not exist", path)
	}
	if err != nil {
		return err
	}
	if home != "" && samePath(path, home) {
		return fmt.Errorf("%s is your home folder; adopt the files or folders in it instead", path)
	}
	if mod, _, ok := st.Owner(path); ok {
		return fmt.Errorf("%s is already installed by module %s", path, mod)
	}
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("%s is a link; adopt the file or folder it points to instead", path)
	case fi.IsDir():
		for mod, files := range st.Modules {
			for _, f := range files {
				if within(f.Dest, path) {
					return fmt.Errorf("%s holds %s, which module %s installs", path, f.Dest, mod)
				}
			}
		}
	case !fi.Mode().IsRegular():
		return fmt.Errorf("%s is not a file or a folder", path)
	}
	for _, k := range keepOut {
		if k == "" {
			continue
		}
		if samePath(path, k) || within(path, k) || within(k, path) {
			return fmt.Errorf("%s overlaps %s, which flamconf uses itself", path, k)
		}
	}
	return nil
}

// within reports whether p is inside dir.
func within(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
