// Package proc runs commands from argument lists and quotes values for sh.
package proc

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Options set where and how a command runs. The zero value runs it in the current folder with the current
// environment and no input.
type Options struct {
	// Dir is the working folder; empty = the current one.
	Dir string
	// Env holds NAME=value entries added to the current environment.
	Env []string
	// Stdin is the command's input; nil = none.
	Stdin io.Reader
}

// Error is a command that could not start or exited with an error.
type Error struct {
	// Args is the command and its arguments.
	Args []string
	// Stderr is the command's error output, when it was captured.
	Stderr string
	// Err is the error from os/exec, e.g. an *exec.ExitError.
	Err error
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = e.Err.Error()
	}
	return fmt.Sprintf("%s: %s", strings.Join(e.Args, " "), msg)
}

func (e *Error) Unwrap() error { return e.Err }

// Output runs a command and returns its output without the final newline. Its error output becomes part of the
// error.
func Output(ctx context.Context, opts Options, name string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := command(ctx, opts, name, args)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", &Error{Args: cmd.Args, Stderr: stderr.String(), Err: err}
	}
	return strings.TrimSuffix(stdout.String(), "\n"), nil
}

// CombinedOutput runs a command and returns its output and error output, interleaved, without the final newline.
// The error is an *Error without Stderr.
func CombinedOutput(ctx context.Context, opts Options, name string, args ...string) (string, error) {
	var out bytes.Buffer
	cmd := command(ctx, opts, name, args)
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	text := strings.TrimSuffix(out.String(), "\n")
	if err != nil {
		return text, &Error{Args: cmd.Args, Err: err}
	}
	return text, nil
}

// Run runs a command and streams its output to stdout and stderr.
func Run(ctx context.Context, opts Options, stdout, stderr io.Writer, name string, args ...string) error {
	cmd := command(ctx, opts, name, args)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return &Error{Args: cmd.Args, Err: err}
	}
	return nil
}

func command(ctx context.Context, opts Options, name string, args []string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = opts.Dir
	if len(opts.Env) > 0 {
		cmd.Env = append(os.Environ(), opts.Env...)
	}
	cmd.Stdin = opts.Stdin
	return cmd
}

// ShQuote quotes s as one word for sh: 'it'\”s'.
func ShQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
