package registry

import (
	"bufio"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// EmptySubmodules returns the submodule paths listed in the registry's
// .gitmodules whose folders are missing or empty, slash-separated and in file
// order. Such a submodule was never fetched (for example, a local clone made
// without `git submodule update --init`), so any module inside it is missing.
// A registry without .gitmodules has none.
func EmptySubmodules(root string) ([]string, error) {
	f, err := os.Open(filepath.Join(root, ".gitmodules"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var empty []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		key, value, ok := strings.Cut(strings.TrimSpace(sc.Text()), "=")
		if !ok || strings.TrimSpace(key) != "path" {
			continue
		}
		p := path.Clean(strings.Trim(strings.TrimSpace(value), `"`))
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if len(entries) == 0 {
			empty = append(empty, p)
		}
	}
	return empty, sc.Err()
}
