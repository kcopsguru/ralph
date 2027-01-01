package cli

import (
	"github.com/spf13/cobra"

	"github.com/kcopsguru/ralph/internal/vm/remove"
)

func newVMDeleteCmd() *cobra.Command {
	var opts remove.Options
	cmd := &cobra.Command{
		Use:   "delete --name <vm> [--yes]",
		Short: "Delete a Ralph VM",
		Long: `Deletes the VM with its snapshots, its 'Host <vm>' entry in ~/.ssh/config (backup: ~/.ssh/config.bak) and
its known host key. The SSH key file is kept (other VMs may use it).`,
		Example: `  ralph vm delete --name ralph`,
		Args:    cobra.NoArgs,
		RunE: run(func(cmd *cobra.Command, _ []string) error {
			opts.Confirm = func(question string) (bool, error) {
				return Confirm(cmd.InOrStdin(), cmd.OutOrStdout(), question)
			}
			return remove.Run(cmd.Context(), opts, cmd.OutOrStdout())
		}),
	}
	cmd.Flags().StringVar(&opts.Name, "name", "", "VM `name` and SSH alias (required)")
	cmd.Flags().BoolVarP(&opts.Yes, "yes", "y", false, "don't ask for confirmation")
	require(cmd, "name")
	return cmd
}
