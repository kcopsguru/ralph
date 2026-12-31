package cli

import "github.com/spf13/cobra"

func newTaskMergeCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "merge [--yes]",
		Short: "Archive .ralph/ and remove the task after its PR is merged",
		Long: `Run in the task worktree after its PR is merged. Archives .ralph/ into the main clone's
.ralph/archive/<date>-<slug>/, then removes the worktree and the branch. A VM task is synced first, and
its VM copy is removed too.`,
		Args: cobra.NoArgs,
		RunE: run(notImplemented),
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "don't ask for confirmation")
	return cmd
}
