package cli

import "github.com/spf13/cobra"

func newVMSyncConfigCmd() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "sync-config --name <vm>",
		Short: "Copy vm/home/ into a Ralph VM",
		Long: `Copies the files in vm/home/ to the ubuntu user's home in the VM, replacing the files there.
__PROXY__ in a file becomes the proxy address (http://<the VM's default gateway>).`,
		Example: `  ralph vm sync-config --name ralph`,
		Args:    cobra.NoArgs,
		RunE:    run(notImplemented),
	}
	cmd.Flags().StringVar(&name, "name", "", "VM `name` and SSH alias (required)")
	require(cmd, "name")
	return cmd
}
