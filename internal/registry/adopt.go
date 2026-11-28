package registry

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// NewFile is a file or folder tree on this machine to add to a module, for
// `flamconf adopt`.
type NewFile struct {
	// From is the absolute path of the file or folder to copy into the module.
	From string
	// Src is its path inside the module folder, slash-separated, without a
	// trailing slash (a folder gets one in module.yaml).
	Src string
	// Dest is its destination as written in module.yaml, such as ~/.vimrc.
	Dest string
	// GOOS is the platform Dest is known to be right for: the entry gets
	// dest: {GOOS: Dest}, and other platforms can be added by hand.
	GOOS string
	// Install is "" (a link) or InstallCopy.
	Install string
}

// Added is what AddFiles changed in the registry, so it can be undone.
type Added struct {
	// Module is the module the files were added to.
	Module string
	// Dir is the module's folder.
	Dir string
	// Created is true when AddFiles created the module.
	Created bool
	// Skipped lists the entries of adopted folders that are not regular
	// files, such as links, which were not copied.
	Skipped []string

	manifest []byte   // module.yaml before, for an existing module
	copied   []string // top-level files and folders copied into Dir
}

// Undo removes what AddFiles added, putting module.yaml back as it was.
func (a *Added) Undo() error {
	if a.Created {
		return os.RemoveAll(a.Dir)
	}
	var errs []error
	for _, p := range a.copied {
		errs = append(errs, os.RemoveAll(p))
	}
	errs = append(errs, os.WriteFile(filepath.Join(a.Dir, ModuleFile), a.manifest, 0o644))
	return errors.Join(errs...)
}

// SuggestModuleName turns a file or folder name, such as .vimrc or
// starship.toml, into a module name, such as vimrc or starship. It returns
// "" when nothing usable is left.
func SuggestModuleName(base string) string {
	name := strings.ToLower(strings.TrimLeft(base, "."))
	if ext := path.Ext(name); ext != "" && ext != name {
		name = strings.TrimSuffix(name, ext)
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	name = strings.Trim(b.String(), "-._")
	if !moduleNameRe.MatchString(name) {
		return ""
	}
	return name
}

// SuggestSrc returns the name a file or folder gets inside a module: its own
// name without leading dots, so .vimrc is kept as vimrc and shows up in the
// registry.
func SuggestSrc(base string) string {
	if s := strings.TrimLeft(base, "."); s != "" {
		return s
	}
	return base
}

// AddFiles copies files into a module, creating the module (a folder named
// after it, with a module.yaml) when the registry has none of that name, and
// adds an entry to its module.yaml for each one. Nothing is overwritten: a
// Src already in the module folder is an error. Template files (.tmpl) can't
// be added, as they would be rendered instead of used as they are.
//
// The registry is not reloaded; load it again to see the new entries.
func (r *Registry) AddFiles(module, description string, files []NewFile) (*Added, error) {
	if !moduleNameRe.MatchString(module) {
		return nil, fmt.Errorf("module name %q must be lowercase letters, digits, '.', '_' or '-'", module)
	}
	if len(files) == 0 {
		return nil, errors.New("no files to add")
	}
	a := &Added{Module: module}
	if m, ok := r.Modules[module]; ok {
		a.Dir = m.Dir
		data, err := os.ReadFile(filepath.Join(m.Dir, ModuleFile))
		if err != nil {
			return nil, err
		}
		a.manifest = data
	} else {
		a.Dir, a.Created = filepath.Join(r.Root, module), true
		if _, err := os.Lstat(a.Dir); err == nil {
			return nil, fmt.Errorf("%s already exists but holds no module; pick another module name", a.Dir)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}

	srcs := map[string]bool{}
	var trees [][]string // regular files of each entry, relative to From
	for _, f := range files {
		if f.Src == "" || path.IsAbs(f.Src) || strings.HasPrefix(path.Clean(f.Src), "..") {
			return nil, fmt.Errorf("%s: src %q must be a path inside the module folder", f.From, f.Src)
		}
		if !IsPlatform(f.GOOS) {
			return nil, fmt.Errorf("unknown platform %q", f.GOOS)
		}
		if srcs[f.Src] {
			return nil, fmt.Errorf("two files would be kept as %s in module %s", f.Src, module)
		}
		srcs[f.Src] = true
		if _, err := os.Lstat(filepath.Join(a.Dir, filepath.FromSlash(f.Src))); err == nil {
			return nil, fmt.Errorf("module %s already has a %s; move it or adopt into another module", module, f.Src)
		}
		list, skipped, err := regularFiles(f.From)
		if err != nil {
			return nil, err
		}
		a.Skipped = append(a.Skipped, skipped...)
		trees = append(trees, list)
	}

	if a.Created {
		if err := os.MkdirAll(a.Dir, 0o755); err != nil {
			return nil, err
		}
	}
	ok := false
	defer func() {
		if !ok {
			_ = a.Undo()
		}
	}()
	for i, f := range files {
		to := filepath.Join(a.Dir, filepath.FromSlash(f.Src))
		a.copied = append(a.copied, to)
		if err := copyTree(f.From, to, trees[i]); err != nil {
			return nil, err
		}
	}

	var data []byte
	var err error
	if a.Created {
		data, err = newManifest(module, description, files)
	} else {
		data, err = appendFiles(a.manifest, files)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(a.Dir, ModuleFile), err)
	}
	if err := os.WriteFile(filepath.Join(a.Dir, ModuleFile), data, 0o644); err != nil {
		return nil, err
	}
	ok = true
	return a, nil
}

// regularFiles lists the regular files of from: from itself (as "") when it
// is a file, or every regular file under it when it is a folder. Entries
// that are neither, such as links, are returned as skipped.
func regularFiles(from string) (files, skipped []string, err error) {
	info, err := os.Lstat(from)
	if err != nil {
		return nil, nil, err
	}
	if info.Mode().IsRegular() {
		if strings.HasSuffix(from, ".tmpl") {
			return nil, nil, fmt.Errorf("%s ends in .tmpl, so flamconf would render it as a template; rename it first", from)
		}
		return []string{""}, nil, nil
	}
	if !info.IsDir() {
		return nil, nil, fmt.Errorf("%s is not a file or a folder", from)
	}
	err = filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			skipped = append(skipped, p)
			return nil
		}
		if strings.HasSuffix(p, ".tmpl") {
			return fmt.Errorf("%s ends in .tmpl, so flamconf would render it as a template; rename it first", p)
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	if len(files) == 0 {
		return nil, nil, fmt.Errorf("%s holds no files", from)
	}
	return files, skipped, nil
}

// copyTree copies the listed files of from (as regularFiles returns them)
// to to, keeping their permissions.
func copyTree(from, to string, files []string) error {
	for _, rel := range files {
		src, dst := from, to
		if rel != "" {
			src, dst = filepath.Join(from, rel), filepath.Join(to, rel)
		}
		if err := copyFile(src, dst); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// fileEntry is a files entry as AddFiles writes it to module.yaml.
type fileEntry struct {
	Src     string            `yaml:"src"`
	Dest    map[string]string `yaml:"dest"`
	Install string            `yaml:"install,omitempty"`
}

func entries(files []NewFile) []fileEntry {
	out := make([]fileEntry, 0, len(files))
	for _, f := range files {
		src := f.Src
		if info, err := os.Stat(f.From); err == nil && info.IsDir() {
			src += "/"
		}
		out = append(out, fileEntry{Src: src, Dest: map[string]string{f.GOOS: f.Dest}, Install: f.Install})
	}
	return out
}

func newManifest(module, description string, files []NewFile) ([]byte, error) {
	m := struct {
		Name        string      `yaml:"name"`
		Description string      `yaml:"description,omitempty"`
		Files       []fileEntry `yaml:"files"`
	}{module, description, entries(files)}
	return encodeYAML(m)
}

// appendFiles adds entries to the files list of a module.yaml, keeping the
// rest of it, comments included.
func appendFiles(manifest []byte, files []NewFile) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(manifest, &doc); err != nil {
		return nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("expected a mapping")
	}
	root := doc.Content[0]
	var list *yaml.Node
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "files" {
			list = root.Content[i+1]
		}
	}
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "files"}, list)
	}
	if list.Kind != yaml.SequenceNode {
		return nil, errors.New("files must be a list")
	}
	list.Style &^= yaml.FlowStyle
	for _, e := range entries(files) {
		var n yaml.Node
		if err := n.Encode(e); err != nil {
			return nil, err
		}
		list.Content = append(list.Content, &n)
	}
	return encodeYAML(&doc)
}

func encodeYAML(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
