package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/capitnflam/flamconf/internal/config"
)

// lockConfig takes flamconf's lock for a command that changes the machine
// config or the install state, saying so if it has to wait for another
// flamconf command, such as an install still asking its questions.
func lockConfig(cmd *cobra.Command) (func(), error) {
	return config.Lock(func() {
		fmt.Fprintln(cmd.ErrOrStderr(), "Waiting for another flamconf command to finish...")
	})
}
