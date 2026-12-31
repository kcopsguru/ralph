package cli

import "github.com/spf13/cobra"

// require marks flags of cmd as required. It fails only for a flag cmd doesn't define; the tests check that
// every required flag is marked.
func require(cmd *cobra.Command, names ...string) {
	for _, name := range names {
		_ = cmd.MarkFlagRequired(name)
	}
}
