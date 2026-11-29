package cli

import (
	"fmt"
	"io"

	"github.com/capitnflam/flamconf/internal/registry"
)

// splitGone splits the names of installed modules into those the registry
// still has and those it no longer has, keeping their order. A module that
// was removed or renamed in the registry must not stop the others from
// being installed again.
func splitGone(reg *registry.Registry, names []string) (kept, gone []string) {
	for _, n := range names {
		if _, ok := reg.Modules[n]; ok {
			kept = append(kept, n)
		} else {
			gone = append(gone, n)
		}
	}
	return kept, gone
}

// goneFix says what to do about an installed module the registry no longer
// has.
func goneFix(name string) string {
	return fmt.Sprintf("run `flamconf uninstall %s` to remove its files, or add it back to the registry", name)
}

// warnGone warns about installed modules the registry no longer has.
func warnGone(w io.Writer, gone []string) {
	for _, n := range gone {
		fmt.Fprintf(w, "warning: %s is installed but no longer in the registry, so its files were left as they are; %s\n", n, goneFix(n))
	}
}

// goneError is the reason an installed module the registry no longer has
// can't be checked.
type goneError struct{ name string }

func (e goneError) Error() string {
	return fmt.Sprintf("no longer in the registry; %s", goneFix(e.name))
}
