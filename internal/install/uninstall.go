package install

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/capitnflam/flamconf/internal/config"
)

// PlanUninstall works out what uninstalling the named modules does, from
// what flamconf recorded installing for them. It changes nothing and needs
// no registry, so a module can be uninstalled after it left the registry.
//
// Each managed file that is still what flamconf put there is removed. One
// that was changed since (an edited copy, a link replaced or pointed
// elsewhere) is left in place and no longer tracked, as when a module drops
// a file. "once" files were never tracked, so they are never touched.
func PlanUninstall(names []string, st *config.State) *Plan {
	plan := &Plan{}
	for _, name := range names {
		for _, rec := range st.Modules[name] {
			plan.Actions = append(plan.Actions, decideStale(name, rec))
		}
	}
	return plan
}

// RemoveRendered deletes the rendered copies of a module's templates. Call
// it once the module's links to them are gone.
func RemoveRendered(renderedDir, module string) error {
	if module == "" || module == "." || module == ".." || filepath.Base(module) != module {
		return fmt.Errorf("bad module name %q", module)
	}
	err := os.RemoveAll(filepath.Join(renderedDir, module))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
