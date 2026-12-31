package cli

import "github.com/spf13/cobra"

func newTaskSyncCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "sync",
		Short: "Bring the VM's commits and .ralph/ into the task worktree",
		Long: `Run in the task worktree of a VM task. Brings the VM's commits and .ralph/ into the task worktree.
A host task has nothing to sync.`,
		Args: cobra.NoArgs,
		RunE: run(notImplemented),
	}
}
