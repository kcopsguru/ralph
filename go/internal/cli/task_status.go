package cli

import "github.com/spf13/cobra"

func newTaskStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show whether the loop runs, the stories and the end of ralph.log",
		Long: `Run in the task worktree. Shows whether the task's loop runs, its stories and the last lines of
.ralph/ralph.log (for a VM task: from the VM).`,
		Args: cobra.NoArgs,
		RunE: run(notImplemented),
	}
}
