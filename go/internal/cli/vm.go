package cli

import "github.com/spf13/cobra"

func newVMCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "vm",
		Short: "Create, check and remove the Multipass VMs that run task loops",
		Long: `A Ralph VM is a Multipass VM with an SSH alias of the same name. Task loops in it reach the model
APIs only through ralph vm proxy on the host, which holds the API keys.`,
		Example: `  ralph vm create --name ralph
  ralph vm doctor --name ralph
  ralph vm proxy`,
		Args: cobra.ArbitraryArgs,
		RunE: groupRun,
	}
	cmd.AddCommand(
		newVMCreateCmd(),
		newVMDeleteCmd(),
		newVMSyncConfigCmd(),
		newVMDoctorCmd(),
		newVMProxyCmd(),
	)
	return cmd
}
