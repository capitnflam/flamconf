// Package conventions holds tests that check the repository's own rules
// across every package: where code lives, which packages may read the real
// machine or run programs, and that the user docs name every command, flag
// and registry field. A rule here replaces a sentence in CLAUDE.md, so a
// change that breaks one fails `go test ./...` instead of relying on review.
package conventions

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// root is the repository root, relative to this package's folder.
const root = "../.."

// goFile is one parsed Go file, with its folder relative to root in
// slash form (such as "internal/cli").
type goFile struct {
	dir  string
	name string
	test bool
	file *ast.File
	fset *token.FileSet
}

// goFiles parses every Go file of the module, skipping testdata and
// hidden folders.
func goFiles(t *testing.T) []goFile {
	t.Helper()
	var files []goFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if p != root && (n == "testdata" || strings.HasPrefix(n, ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files = append(files, goFile{
			dir:  path.Dir(filepath.ToSlash(rel)),
			name: filepath.ToSlash(rel),
			test: strings.HasSuffix(p, "_test.go"),
			file: f,
			fset: fset,
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("found no Go files")
	}
	return files
}

func (g goFile) pos(p token.Pos) string {
	return g.name + ":" + strconv.Itoa(g.fset.Position(p).Line)
}

func (g goFile) imports(pkg string) bool {
	for _, imp := range g.file.Imports {
		if v, _ := strconv.Unquote(imp.Path.Value); v == pkg {
			return true
		}
	}
	return false
}

// inDir reports whether dir is one of dirs or inside one.
func inDir(dir string, dirs ...string) bool {
	for _, d := range dirs {
		if dir == d || strings.HasPrefix(dir, d+"/") {
			return true
		}
	}
	return false
}

// TestPackagesLiveUnderInternal keeps the module to one command and
// internal packages, so nothing becomes a public API by accident.
func TestPackagesLiveUnderInternal(t *testing.T) {
	for _, g := range goFiles(t) {
		if !inDir(g.dir, "cmd/flamconf", "internal") {
			t.Errorf("%s: Go code goes in internal/ (or cmd/flamconf for the entry point)", g.name)
		}
	}
}

// TestMachinePlatformReadOnlyInCLI keeps runtime.GOOS and runtime.GOARCH
// out of the domain packages: they take goos and goarch as parameters, so
// every command can be previewed for another platform with --os and --arch.
func TestMachinePlatformReadOnlyInCLI(t *testing.T) {
	for _, g := range goFiles(t) {
		if g.test || inDir(g.dir, "internal/cli", "cmd/flamconf") || !g.imports("runtime") {
			continue
		}
		ast.Inspect(g.file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "runtime" && (sel.Sel.Name == "GOOS" || sel.Sel.Name == "GOARCH") {
				t.Errorf("%s: runtime.%s is read only in internal/cli; take goos/goarch as a parameter", g.pos(sel.Pos()), sel.Sel.Name)
			}
			return true
		})
	}
}

// TestProgramsRunOnlyWhereAllowed guards "no install hooks": flamconf only
// prints a module's commands, never runs them. Programs are run only by
// these files: git (registry/git.go), the user's editor, a secrets command
// the machine config names, and internal/cli, which looks tools up on PATH
// and passes the result down. A domain package that needs to know about
// programs takes a function from internal/cli instead of importing os/exec.
func TestProgramsRunOnlyWhereAllowed(t *testing.T) {
	allowedFiles := map[string]bool{
		"internal/registry/git.go":    true,
		"internal/editor/editor.go":   true,
		"internal/secrets/secrets.go": true,
	}
	allowedDirs := []string{"internal/cli", "cmd/flamconf"}
	for _, g := range goFiles(t) {
		if !g.test && g.imports("os/exec") && !allowedFiles[g.name] && !inDir(g.dir, allowedDirs...) {
			t.Errorf("%s imports os/exec: only internal/cli and %s run programs; take a lookup or run function from internal/cli instead (flamconf never runs module commands)", g.name, strings.Join(sortedKeys(allowedFiles), ", "))
		}
	}
}

// TestNoMachineSpecificPaths keeps flamconf's folders found with
// os.UserHomeDir and os.UserConfigDir: no hard-coded home folders, and
// nothing in a cache folder the OS or the user may clear while installed
// files still link to it.
func TestNoMachineSpecificPaths(t *testing.T) {
	banned := []string{"/home/", "/Users/", "$HOME", `C:\Users`}
	for _, g := range goFiles(t) {
		if g.test {
			continue
		}
		ast.Inspect(g.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if n.Kind != token.STRING {
					return true
				}
				for _, b := range banned {
					if strings.Contains(n.Value, b) {
						t.Errorf("%s: hard-coded %q; use os.UserHomeDir or os.UserConfigDir", g.pos(n.Pos()), b)
					}
				}
			case *ast.SelectorExpr:
				if x, ok := n.X.(*ast.Ident); ok && x.Name == "os" && n.Sel.Name == "UserCacheDir" {
					t.Errorf("%s: don't keep files in the cache folder: installed files may link to them", g.pos(n.Pos()))
				}
			}
			return true
		})
	}
}

// yamlFields returns the YAML keys of a struct type and of the structs it
// holds, skipping fields tagged "-".
func yamlFields(t reflect.Type, seen map[reflect.Type]bool, out map[string]bool) {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] {
		return
	}
	seen[t] = true
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := strings.Split(f.Tag.Get("yaml"), ",")[0]
		if tag == "-" || !f.IsExported() {
			continue
		}
		if tag != "" {
			out[tag] = true
		}
		yamlFields(f.Type, seen, out)
	}
}

// readDoc returns a file under docs/.
func readDoc(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "docs", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// sortedKeys returns m's keys in order, for stable messages.
func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestTestsAreIsolated checks that every package with tests gives them
// their own home and config folders through testenv, so no test can touch
// the real ones. cmd/flamconf is exempt: each of its scenarios gets its own
// folders from testscript's setup.
func TestTestsAreIsolated(t *testing.T) {
	hasTests := map[string]bool{}
	isolated := map[string]bool{}
	for _, g := range goFiles(t) {
		if !g.test || g.dir == "cmd/flamconf" {
			continue
		}
		hasTests[g.dir] = true
		for _, d := range g.file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "TestMain" || fn.Recv != nil {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					if x, ok := sel.X.(*ast.Ident); ok && x.Name == "testenv" {
						isolated[g.dir] = true
					}
				}
				return true
			})
		}
	}
	for _, dir := range sortedKeys(hasTests) {
		if !isolated[dir] {
			t.Errorf("%s: add func TestMain(m *testing.M) { testenv.Main(m) } so its tests can't touch the real home or config folders", dir)
		}
	}
}
