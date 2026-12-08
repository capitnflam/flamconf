package conventions

import (
	"go/ast"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/capitnflam/flamconf/internal/cli"
	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

// TestCommandsDocumented checks that docs/commands.md names every command
// and every flag, so a new command or flag can't ship undocumented.
func TestCommandsDocumented(t *testing.T) {
	doc := readDoc(t, "commands.md")
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Hidden || c.Name() == "help" {
			return
		}
		if c.HasParent() {
			// "flamconf layer add" is documented as `layer add`.
			name := strings.TrimPrefix(c.CommandPath(), c.Root().Name()+" ")
			if !strings.Contains(doc, "`"+name+"`") && !strings.Contains(doc, "flamconf "+name) {
				t.Errorf("docs/commands.md doesn't name the command `%s`", name)
			}
		}
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if f.Hidden || f.Name == "help" || f.Name == "version" {
				return
			}
			if !strings.Contains(doc, "--"+f.Name) {
				t.Errorf("docs/commands.md doesn't name the flag --%s of `%s`", f.Name, c.CommandPath())
			}
		})
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(cli.NewRootCmd("test"))
}

// TestFileFormatsDocumented checks that the docs name every key of the
// YAML files a user writes: registry.yaml and module.yaml in
// docs/registry.md, and the machine config and install files anywhere in
// docs/.
func TestFileFormatsDocumented(t *testing.T) {
	tests := []struct {
		docs  []string
		types []any
	}{
		{[]string{"registry.md"}, []any{registry.Registry{}, registry.Module{}}},
		{
			[]string{"registry.md", "commands.md", "files.md", "quickstart.md", "troubleshooting.md"},
			[]any{config.Config{}, config.InstallFile{}},
		},
	}
	for _, tt := range tests {
		var doc strings.Builder
		for _, d := range tt.docs {
			doc.WriteString(readDoc(t, d))
		}
		keys := map[string]bool{}
		for _, v := range tt.types {
			yamlFields(reflect.TypeOf(v), map[reflect.Type]bool{}, keys)
		}
		for _, k := range sortedKeys(keys) {
			if !strings.Contains(doc.String(), k+":") && !strings.Contains(doc.String(), "`"+k+"`") {
				t.Errorf("%s doesn't name the YAML key %q (as `%s` or %s:)", strings.Join(tt.docs, ", "), k, k, k)
			}
		}
	}
}

// templateFuncs returns the names of the functions templates can call:
// the keys of every template.FuncMap literal in internal/render, and the
// names it adds with fm["name"] = ....
func templateFuncs(t *testing.T) []string {
	names := map[string]bool{}
	for _, g := range goFiles(t) {
		if g.test || g.dir != "internal/render" {
			continue
		}
		ast.Inspect(g.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				if sel, ok := n.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "FuncMap" {
					for _, e := range n.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							if lit, ok := kv.Key.(*ast.BasicLit); ok {
								if s, err := strconv.Unquote(lit.Value); err == nil {
									names[s] = true
								}
							}
						}
					}
				}
			case *ast.AssignStmt:
				for _, l := range n.Lhs {
					if ix, ok := l.(*ast.IndexExpr); ok {
						if id, ok := ix.X.(*ast.Ident); ok && id.Name == "fm" {
							if lit, ok := ix.Index.(*ast.BasicLit); ok {
								if s, err := strconv.Unquote(lit.Value); err == nil {
									names[s] = true
								}
							}
						}
					}
				}
			}
			return true
		})
	}
	if len(names) == 0 {
		t.Fatal("found no template functions in internal/render")
	}
	return sortedKeys(names)
}

// TestTemplateFuncsDocumentedAndTested checks that every function templates
// can call is in the registry reference and used by an end-to-end scenario,
// so a new helper is documented and run through the real binary.
func TestTemplateFuncsDocumentedAndTested(t *testing.T) {
	doc := readDoc(t, "registry.md")
	scripts, err := filepath.Glob(filepath.Join(root, "cmd", "flamconf", "testdata", "script", "*.txtar"))
	if err != nil {
		t.Fatal(err)
	}
	var e2e strings.Builder
	for _, s := range scripts {
		b, err := os.ReadFile(s)
		if err != nil {
			t.Fatal(err)
		}
		e2e.Write(b)
	}
	for _, name := range templateFuncs(t) {
		if !strings.Contains(doc, "`"+name) && !strings.Contains(doc, "{{ "+name) {
			t.Errorf("docs/registry.md doesn't document the template function %s", name)
		}
		used := regexp.MustCompile(`\{\{[^}]*\b` + regexp.QuoteMeta(name) + `\b[^}]*\}\}`)
		if !used.MatchString(e2e.String()) {
			t.Errorf("no scenario in cmd/flamconf/testdata/script uses the template function %s", name)
		}
	}
}
