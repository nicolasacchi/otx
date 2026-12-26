package commands

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// blankIsUnset are the global flags that may be given blank: --jq only shapes
// the output, and a blank credential falls back to the environment and the
// config file, as documented.
var blankIsUnset = map[string]bool{"jq": true, "client-id": true, "client-secret": true, "api-key": true}

// refuseBlank fails when an argument or a string flag is given but blank. It
// usually comes from an unset shell variable, and dropping it would make the
// command read or change more than was asked. A flag that is not given is fine.
func refuseBlank(cmd *cobra.Command, args []string) error {
	if cmd.Name() == cobra.ShellCompRequestCmd {
		return nil // the shell passes the word being completed, often empty
	}
	for i, arg := range args {
		if strings.TrimSpace(arg) == "" {
			return validationErr("argument %d is blank (usage: %s): a shell variable may be unset", i+1, cmd.UseLine())
		}
	}
	var err error
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if err != nil || !f.Changed || f.Value.Type() != "string" || strings.TrimSpace(f.Value.String()) != "" {
			return
		}
		if global := cmd.Root().PersistentFlags().Lookup(f.Name) == f; !global || !blankIsUnset[f.Name] {
			err = validationErr("--%s is blank: a shell variable may be unset", f.Name)
		}
	})
	return err
}
