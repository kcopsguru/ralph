// Package cli defines the ralph command tree: commands, flags, argument checks and help. Each command passes its
// flags to a function in another internal package, which holds the logic.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/kcopsguru/ralph/internal/home"
)

var errNotImplemented = errors.New("not implemented yet")

// Execute runs ralph with args. It prints help and normal output to out, and errors to errOut: "Error: <msg>",
// plus a pointer to the help for parsing errors. The returned error decides the exit code (see ExitCode).
func Execute(ctx context.Context, version string, args []string, in io.Reader, out, errOut io.Writer) error {
	root := newRootCmd(version)
	root.SetArgs(args)
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(errOut)

	cmd, err := root.ExecuteContextC(ctx)
	if err == nil {
		return nil
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		return err
	}
	msg := fmt.Sprintf("Error: %s\n", err)
	var failed *runError
	if !errors.As(err, &failed) {
		msg += fmt.Sprintf("Run '%s --help' for usage.\n", cmd.CommandPath())
	}
	_, _ = io.WriteString(errOut, msg) // the exit code still reports the error if stderr is gone
	return err
}

func newRootCmd(version string) *cobra.Command {
	root := &cobra.Command{
		Use:   "ralph",
		Short: "Run a coding agent in a loop until every story of a task passes",
		Long: `Ralph runs a coding agent (Claude Code or Pi) once per iteration, each time with a fresh context, until
every story in .ralph/prd.json passes. Each task lives in its own git worktree next to the main clone; its
loop runs on the host or in a Multipass VM.

Settings: the main clone's .ralph/.env, for every command and worktree (see .env.sample in RALPH_HOME).
No secrets. Model aliases: models.env in RALPH_HOME.

RALPH_HOME: the ralph repo with skills/ and models.env. Default: the folder above the one holding the ralph
binary (after following symlinks).`,
		Example: `  ralph task init --branch ralph/demo --plan docs/prd-demo.md   # in the main clone
  cd ../<repo>-ralph-demo                                         # then the prd-json skill fills in the stories
  ralph task loop --tool claude
  git push -u origin ralph/demo && gh pr create --fill
  ralph task merge                                                # after the PR is merged`,
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.AddCommand(newTaskCmd(), newVMCmd())
	return root
}

// groupRun shows the help of a command that only groups subcommands, and rejects an unknown subcommand.
func groupRun(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return cmd.Help()
	}
	return fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())
}

// runError is an error of a command that started: Execute prints it without the pointer to the help.
type runError struct{ err error }

func (e *runError) Error() string { return e.err.Error() }
func (e *runError) Unwrap() error { return e.err }

// run marks the errors of fn as errors of a command that started (no pointer to the help).
func run(fn func(cmd *cobra.Command, args []string) error) func(cmd *cobra.Command, args []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if err := fn(cmd, args); err != nil {
			return &runError{err: err}
		}
		return nil
	}
}

// notImplemented is the body of the commands that are not ported yet: it finds RALPH_HOME and stops.
func notImplemented(_ *cobra.Command, _ []string) error {
	if _, err := home.Find(); err != nil {
		return err
	}
	return errNotImplemented
}
