package cli

import "github.com/spf13/cobra"

func newVMDeleteCmd() *cobra.Command {
	var name string
	var yes bool
	cmd := &cobra.Command{
		Use:   "delete --name <vm> [--yes]",
		Short: "Delete a Ralph VM",
		Long: `Deletes the VM with its snapshots, its 'Host <vm>' entry in ~/.ssh/config and its known host key.
The SSH key file is kept (other VMs may use it).`,
		Example: `  ralph vm delete --name ralph`,
		Args:    cobra.NoArgs,
		RunE:    run(notImplemented),
	}
	cmd.Flags().StringVar(&name, "name", "", "VM `name` and SSH alias (required)")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	require(cmd, "name")
	return cmd
}
