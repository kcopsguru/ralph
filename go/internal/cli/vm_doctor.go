package cli

import "github.com/spf13/cobra"

type vmDoctorFlags struct {
	name, provider, model string
}

func newVMDoctorCmd() *cobra.Command {
	var flags vmDoctorFlags
	cmd := &cobra.Command{
		Use:   "doctor --name <vm> [--provider <provider> [--model <id>]]",
		Short: "Check a Ralph VM",
		Long: `Checks a Ralph VM from the host. Read-only: reports problems, changes nothing. Rerun any time, e.g. after
restoring a snapshot. The exit code is the number of failed checks.`,
		Example: `  ralph vm doctor --name ralph
  ralph vm doctor --name ralph --provider openrouter`,
		Args: cobra.NoArgs,
		RunE: run(notImplemented),
	}
	f := cmd.Flags()
	f.StringVar(&flags.name, "name", "", "VM `name` and SSH alias (required)")
	f.StringVar(&flags.provider, "provider", "", "also send a test prompt through Claude Code and Pi via the proxy: anthropic or\nopenrouter (needs ralph vm proxy running; uses a few tokens)")
	f.StringVar(&flags.model, "model", "", "model for the test prompt: an alias from models.env or a provider model `id` (default: sonnet)")
	require(cmd, "name")
	return cmd
}
