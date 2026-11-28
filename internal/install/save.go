package install

import (
	"errors"
	"fmt"
	"os"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/registry"
)

// Change is an installed file that was changed in place (an edited copy, or
// a link an app replaced with a plain file) and whose content could go back
// into the registry, for `flamconf save`.
type Change struct {
	Module string
	// Dest is the absolute path of the installed file.
	Dest string
	// Src is the registry file it is installed from.
	Src string
	// State is Edited or Replaced.
	State State
	// Template is true when the file is rendered from a template. Its
	// changes can't be saved: a rendered file can't be turned back into
	// the template it came from.
	Template bool
	// Secret is true when the file is rendered with a secret.
	Secret bool
	// RegistryChanged is true when the registry file changed too since
	// flamconf installed the copy, so saving would lose that change.
	RegistryChanged bool
}

// Saveable reports whether Save can put the change into the registry. A
// change of a template can't be.
func (c Change) Saveable() bool { return !c.Template }

// Changes picks, out of files (as Status returns them), the ones changed in
// place since flamconf installed them.
func Changes(files []FileStatus, st *config.State) ([]Change, error) {
	var out []Change
	for _, f := range files {
		if f.State != Edited && f.State != Replaced {
			continue
		}
		c := Change{Module: f.Module, Dest: f.Dest, Src: f.src, State: f.State, Template: f.Template, Secret: f.Secret}
		if f.State == Edited && !f.Template {
			_, rec, ok := st.Owner(f.Dest)
			if ok && rec.Install == registry.InstallCopy {
				src, err := os.ReadFile(f.src)
				if err != nil {
					return nil, fmt.Errorf("%s: %s: %w", f.Module, f.Dest, err)
				}
				c.RegistryChanged = digest(src) != rec.SHA256
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// Save copies the content of a changed installed file over its registry
// file, keeping the registry file's permission, and records the copy as
// flamconf's again in st, so it is in sync afterwards. A replaced link is
// left as the plain file it is now; the next install links it again. The
// caller saves st.
//
// It refuses a template, and a copy whose registry file changed too unless
// force is set.
func Save(c Change, st *config.State, force bool) error {
	if c.Template {
		return errors.New("rendered from a template, so its changes can't be saved automatically; copy them into the template by hand")
	}
	if c.RegistryChanged && !force {
		return errors.New("the registry file changed too since install; saving would overwrite that change")
	}
	content, err := os.ReadFile(c.Dest)
	if err != nil {
		return err
	}
	info, err := os.Stat(c.Src)
	if err != nil {
		return err
	}
	if err := writeFile(c.Src, content, info.Mode().Perm()); err != nil {
		return err
	}
	mod, rec, ok := st.Owner(c.Dest)
	if !ok || rec.Install != registry.InstallCopy {
		return nil
	}
	files := st.Modules[mod]
	for i := range files {
		if files[i].Dest == c.Dest {
			files[i].SHA256 = digest(content)
		}
	}
	return nil
}
