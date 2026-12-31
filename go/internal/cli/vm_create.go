package cli

import "github.com/spf13/cobra"

type vmCreateFlags struct {
	name, image, key, memory, disk string
	cpus                           int
}

func newVMCreateCmd() *cobra.Command {
	var flags vmCreateFlags
	cmd := &cobra.Command{
		Use:   "create --name <vm> [--image <image>] [--key <path>] [--cpus <n>] [--memory <size>] [--disk <size>]",
		Short: "Create a Ralph VM",
		Long: `Launches a Multipass VM with vm/cloud-init.yaml, adds a 'Host <vm>' entry to ~/.ssh/config and copies
vm/home/ into it (ralph vm sync-config).`,
		Example: `  ralph vm create --name ralph
  ralph vm create --name demo --cpus 2 --memory 8G --key ~/.ssh/multipass`,
		Args: cobra.NoArgs,
		RunE: run(notImplemented),
	}
	f := cmd.Flags()
	f.StringVar(&flags.name, "name", "", "VM `name` and SSH alias (required)")
	f.StringVar(&flags.image, "image", "26.04", "Ubuntu `image`")
	f.StringVar(&flags.key, "key", "", "SSH private key; its .pub is installed in the VM (default: the key of an existing\n'Host <vm>' entry, else a new ~/.ssh/multipass_<random>)")
	f.IntVar(&flags.cpus, "cpus", 4, "CPUs")
	f.StringVar(&flags.memory, "memory", "16G", "memory `size`")
	f.StringVar(&flags.disk, "disk", "80G", "disk `size` (can only grow later)")
	require(cmd, "name")
	return cmd
}
