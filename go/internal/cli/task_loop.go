package cli

import "github.com/spf13/cobra"

type taskLoopFlags struct {
	prompt, tool, model string
	maxIterations       int
}

func newTaskLoopCmd() *cobra.Command {
	var flags taskLoopFlags
	cmd := &cobra.Command{
		Use:   "loop [--prompt <file>] [--max-iterations <n>] [--tool <tool>] [--model <id>]",
		Short: "Run the agent once per iteration until all stories pass",
		Long: `Run in the task worktree. Runs the agent once per iteration until all stories pass. Output is also
appended to .ralph/ralph.log.

A host task loops here. A VM task hands the worktree's commits and .ralph/ over to its VM and starts the
loop there in tmux (see: ralph task status, attach, sync, stop).`,
		Example: `  ralph task loop --tool claude
  ralph task loop --tool pi --model sonnet --max-iterations 4`,
		Args: cobra.NoArgs,
		RunE: run(notImplemented),
	}
	f := cmd.Flags()
	f.StringVar(&flags.prompt, "prompt", "", "prompt `file` (default: the /ralph skill)")
	f.IntVar(&flags.maxIterations, "max-iterations", 10, "maximum number of iterations")
	f.StringVar(&flags.tool, "tool", "", "claude or pi (default: $RALPH_TOOL, else pi)")
	f.StringVar(&flags.model, "model", "", "coding-loop model: an alias from models.env (opus, sonnet, haiku, ...) or a provider model `id`\n(default: $RALPH_CODE_MODEL, else the tool's default)")
	return cmd
}
