package cli

import "github.com/spf13/cobra"

type taskInitFlags struct {
	branch, plan, from, vm, provider string
}

func newTaskInitCmd() *cobra.Command {
	var flags taskInitFlags
	cmd := &cobra.Command{
		Use:   "init --branch <name> --plan <file> [--from <commit>] [--vm <vm> --provider <provider>]",
		Short: "Create a task: its branch, worktree and .ralph/",
		Long: `Run in the main clone. Creates the branch and its worktree next to the main clone
(<parent>/<repo>-<branch slug>) with .ralph/prd.json (no stories yet) and .ralph/progress.txt.

With --vm and --provider, the task's loop runs in that VM (stored in .ralph/task.json); without them, on
the host.`,
		Example: `  ralph task init --branch ralph/demo --plan docs/prd-demo.md
  ralph task init --branch ralph/demo --plan docs/prd-demo.md --from main --vm ralph --provider anthropic`,
		Args: cobra.NoArgs,
		RunE: run(notImplemented),
	}
	f := cmd.Flags()
	f.StringVar(&flags.branch, "branch", "", "the task's branch `name` (required)")
	f.StringVar(&flags.plan, "plan", "", "the plan (PRD markdown) `file`, committed in --from (required)")
	f.StringVar(&flags.from, "from", "HEAD", "the `commit` to start the branch from")
	f.StringVar(&flags.vm, "vm", "", "run the task's loop in this `vm` (needs --provider)")
	f.StringVar(&flags.provider, "provider", "", "the API for the VM loop: anthropic or openrouter (needs --vm)")
	require(cmd, "branch", "plan")
	return cmd
}
