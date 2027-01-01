package cli

import (
	"github.com/spf13/cobra"

	"github.com/kcopsguru/ralph/internal/home"
	"github.com/kcopsguru/ralph/internal/vm/syncconfig"
)

func newVMSyncConfigCmd() *cobra.Command {
	var opts syncconfig.Options
	cmd := &cobra.Command{
		Use:   "sync-config --name <vm>",
		Short: "Copy vm/home/ into a Ralph VM",
		Long: `Copies the files in vm/home/ to the ubuntu user's home in the VM, replacing the files there.
__PROXY__ in a file becomes the proxy address (http://<the VM's default gateway>). Stops on secrets or
provider settings in the files (the only apiKey allowed is the dummy "via-proxy").`,
		Example: `  ralph vm sync-config --name ralph`,
		Args:    cobra.NoArgs,
		RunE: run(func(cmd *cobra.Command, _ []string) error {
			h, err := home.Find()
			if err != nil {
				return err
			}
			return syncconfig.Run(cmd.Context(), h, opts, cmd.OutOrStdout())
		}),
	}
	cmd.Flags().StringVar(&opts.Name, "name", "", "VM `name` and SSH alias (required)")
	require(cmd, "name")
	return cmd
}
