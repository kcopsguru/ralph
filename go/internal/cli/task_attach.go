package cli

import "github.com/spf13/cobra"

func newTaskAttachCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "attach",
		Short: "Watch the running loop",
		Long: `Run in the task worktree. Host task: follows .ralph/ralph.log until Ctrl-C. VM task: attaches to the
loop's tmux session in the VM; detach with Ctrl-b d.`,
		Args: cobra.NoArgs,
		RunE: run(notImplemented),
	}
}
