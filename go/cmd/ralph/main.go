// Command ralph runs a coding agent in a loop until every story of a task passes, one git worktree per task,
// on the host or in a Multipass VM.
package main

import (
	"context"
	"os"

	"github.com/kcopsguru/ralph/internal/cli"
)

// version is set at build time with -ldflags "-X main.version=<version>".
var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	err := cli.Execute(context.Background(), version, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	return cli.ExitCode(err)
}
