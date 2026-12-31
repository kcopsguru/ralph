package cli

import "github.com/spf13/cobra"

func newVMProxyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "proxy [anthropic|openrouter]",
		Short: "Run the API-key proxy for the Ralph VMs",
		Long: `Runs the API-key proxy for the Ralph VMs in the foreground (Ctrl-C stops it, cutting the VMs off).
Serves every provider whose key is set: anthropic on :4001, openrouter on :4002, on the host's address in
the Multipass network only. A provider argument serves only that one.

Keys: RALPH_ANTHROPIC_KEY, RALPH_OPENROUTER_KEY in the environment.`,
		Example: `  read -rs RALPH_OPENROUTER_KEY && export RALPH_OPENROUTER_KEY
  ralph vm proxy`,
		ValidArgs: []string{"anthropic", "openrouter"},
		Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		RunE:      run(notImplemented),
	}
}
