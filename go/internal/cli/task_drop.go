package cli

import "github.com/spf13/cobra"

func newTaskDropCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "drop [--yes]",
		Short: "Throw the task away (no archive)",
		Long: `Run in the task worktree to throw the task away: removes the worktree and the branch (and a VM task's
VM copy), also with commits that are not pushed and uncommitted changes. Nothing is archived; a branch
already pushed stays on the remote.`,
		Args: cobra.NoArgs,
		RunE: run(notImplemented),
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	return cmd
}
