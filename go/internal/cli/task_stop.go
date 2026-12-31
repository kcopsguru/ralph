package cli

import "github.com/spf13/cobra"

func newTaskStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the running loop",
		Long:  `Run in the task worktree. Stops the task's loop, on the host or in the VM.`,
		Args:  cobra.NoArgs,
		RunE:  run(notImplemented),
	}
}
