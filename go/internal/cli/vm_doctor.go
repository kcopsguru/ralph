package cli

import (
	"github.com/spf13/cobra"

	"github.com/kcopsguru/ralph/internal/home"
	"github.com/kcopsguru/ralph/internal/vm/doctor"
)

func newVMDoctorCmd() *cobra.Command {
	var opts doctor.Options
	cmd := &cobra.Command{
		Use:   "doctor --name <vm> [--provider <provider> [--model <id>]]",
		Short: "Check a Ralph VM",
		Long: `Checks a Ralph VM from the host. Read-only: reports problems, changes nothing. Rerun any time, e.g. after
restoring a snapshot. The exit code is the number of failed checks.`,
		Example: `  ralph vm doctor --name ralph
  ralph vm doctor --name ralph --provider openrouter`,
		Args: cobra.NoArgs,
		RunE: run(func(cmd *cobra.Command, _ []string) error {
			h, err := home.Find()
			if err != nil {
				return err
			}
			fails, err := doctor.Run(cmd.Context(), h, opts, cmd.OutOrStdout())
			if err != nil {
				return err
			}
			if fails > 0 {
				return &ExitError{Code: fails}
			}
			return nil
		}),
	}
	f := cmd.Flags()
	f.StringVar(&opts.Name, "name", "", "VM `name` and SSH alias (required)")
	f.StringVar(&opts.Provider, "provider", "", "also send a test prompt through Claude Code and Pi via the proxy: anthropic or\nopenrouter (needs ralph vm proxy running; uses a few tokens)")
	f.StringVar(&opts.Model, "model", "", "model for the test prompt: an alias from models.env or a provider model `id` (default: sonnet)")
	require(cmd, "name")
	return cmd
}
