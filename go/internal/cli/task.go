package cli

import "github.com/spf13/cobra"

func newTaskCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "task",
		Short: "Create, run and finish tasks (one git worktree each)",
		Long: `A task is a branch with its own git worktree next to the main clone (<parent>/<repo>-<branch slug>) and
its .ralph/ (prd.json, progress.txt, ralph.log). Its loop runs on the host, or in a Multipass VM when
task init gets --vm and --provider.`,
		Example: `  ralph task init --branch ralph/demo --plan docs/prd-demo.md                # host task
  ralph task init --branch ralph/demo --plan docs/prd-demo.md --vm ralph --provider openrouter
  ralph task loop --tool claude --model sonnet
  ralph task status`,
		Args: cobra.ArbitraryArgs,
		RunE: groupRun,
	}
	cmd.AddCommand(
		newTaskInitCmd(),
		newTaskLoopCmd(),
		newTaskStatusCmd(),
		newTaskAttachCmd(),
		newTaskSyncCmd(),
		newTaskStopCmd(),
		newTaskMergeCmd(),
		newTaskDropCmd(),
	)
	return cmd
}
