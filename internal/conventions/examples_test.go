package conventions

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/capitnflam/flamconf/internal/registry"
)

// TestExampleRegistryUsesEveryKey checks that examples/registry, which
// describes itself as showing every module feature, uses every key of
// registry.yaml and module.yaml, so a format change updates it too.
func TestExampleRegistryUsesEveryKey(t *testing.T) {
	want := map[string]bool{}
	for _, v := range []any{registry.Registry{}, registry.Module{}} {
		yamlFields(reflect.TypeOf(v), map[reflect.Type]bool{}, want)
	}
	used := map[string]bool{}
	dir := filepath.Join(root, "examples", "registry")
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if n := d.Name(); n != "registry.yaml" && n != "module.yaml" {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var node yaml.Node
		if err := yaml.Unmarshal(b, &node); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		mappingKeys(&node, used)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range sortedKeys(want) {
		if !used[k] {
			t.Errorf("examples/registry doesn't use the key %q", k)
		}
	}
}

// mappingKeys adds every mapping key in n to keys.
func mappingKeys(n *yaml.Node, keys map[string]bool) {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			keys[n.Content[i].Value] = true
		}
	}
	for _, c := range n.Content {
		mappingKeys(c, keys)
	}
}
