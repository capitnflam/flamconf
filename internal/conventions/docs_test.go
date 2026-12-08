package conventions

import (
	"reflect"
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
