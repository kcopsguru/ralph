package cli

import (
	"github.com/spf13/cobra"

	"github.com/kcopsguru/ralph/internal/home"
	"github.com/kcopsguru/ralph/internal/vm/create"
)

func newVMCreateCmd() *cobra.Command {
	var opts create.Options
	cmd := &cobra.Command{
		Use:   "create --name <vm> [--image <image>] [--key <path>] [--cpus <n>] [--memory <size>] [--disk <size>]",
		Short: "Create a Ralph VM",
		Long: `Launches a Multipass VM with vm/cloud-init.yaml, adds a 'Host <vm>' entry to ~/.ssh/config and copies
vm/home/ into it (ralph vm sync-config).`,
		Example: `  ralph vm create --name ralph
  ralph vm create --name demo --cpus 2 --memory 8G --key ~/.ssh/multipass`,
		Args: cobra.NoArgs,
		RunE: run(func(cmd *cobra.Command, _ []string) error {
			h, err := home.Find()
			if err != nil {
				return err
			}
			return create.Run(cmd.Context(), h, opts, cmd.OutOrStdout())
		}),
	}
	f := cmd.Flags()
	f.StringVar(&opts.Name, "name", "", "VM `name` and SSH alias (required)")
	f.StringVar(&opts.Image, "image", "26.04", "Ubuntu `image`")
	f.StringVar(&opts.Key, "key", "", "SSH private key; its .pub is installed in the VM (default: the key of an existing\n'Host <vm>' entry, else a new ~/.ssh/multipass_<random>)")
	f.IntVar(&opts.CPUs, "cpus", 4, "CPUs")
	f.StringVar(&opts.Memory, "memory", "16G", "memory `size`")
	f.StringVar(&opts.Disk, "disk", "80G", "disk `size` (can only grow later)")
	require(cmd, "name")
	return cmd
}
