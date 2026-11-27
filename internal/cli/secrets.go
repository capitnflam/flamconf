package cli

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/capitnflam/flamconf/internal/config"
	"github.com/capitnflam/flamconf/internal/render"
	"github.com/capitnflam/flamconf/internal/secrets"
)

// secretLookup returns the lookup for {{ secret "name" }} on this machine.
// The secrets file is read the first time a template asks for a secret, so
// a machine that uses none needs none.
func secretLookup(cfg *config.Config, in io.Reader, errOut io.Writer) render.SecretFunc {
	var (
		once sync.Once
		src  *secrets.Source
		err  error
	)
	return func(name string) (string, error) {
		once.Do(func() {
			var dir string
			if dir, err = config.Dir(); err != nil {
				return
			}
			path := filepath.Join(dir, config.SecretsFileName)
			var file map[string]string
			if file, err = secrets.LoadFile(path, runtime.GOOS); err != nil {
				return
			}
			src = &secrets.Source{
				Getenv:   os.Getenv,
				File:     file,
				FilePath: path,
				Command:  cfg.Secrets.Command,
				Stdin:    in,
				Stderr:   errOut,
			}
		})
		if err != nil {
			return "", err
		}
		return src.Lookup(name)
	}
}
