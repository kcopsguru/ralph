package proc

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOutput(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		opts    Options
		args    []string
		want    string
		wantErr string
	}{
		{name: "output without final newline", args: []string{"echo", "a b"}, want: "a b"},
		{name: "only one newline removed", args: []string{"printf", `x\n\n`}, want: "x\n"},
		{name: "dir", opts: Options{Dir: dir}, args: []string{"pwd", "-P"}, want: dir},
		{name: "env added", opts: Options{Env: []string{"RALPH_TEST_X=1"}}, args: []string{"sh", "-c", `echo "$RALPH_TEST_X:${HOME:+home}"`}, want: "1:home"},
		{name: "stdin", opts: Options{Stdin: strings.NewReader("in\n")}, args: []string{"cat"}, want: "in"},
		{name: "error output in the error", args: []string{"sh", "-c", "echo out; echo oops >&2; exit 3"}, wantErr: "sh -c echo out; echo oops >&2; exit 3: oops"},
		{name: "exit code without error output", args: []string{"false"}, wantErr: "false: exit status 1"},
		{name: "not found", args: []string{"ralph-no-such-command"}, wantErr: "ralph-no-such-command: exec: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Output(context.Background(), tt.opts, tt.args[0], tt.args[1:]...)
			if tt.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), tt.wantErr) {
					t.Fatalf("error %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOutputExitCode(t *testing.T) {
	_, err := Output(context.Background(), Options{}, "sh", "-c", "exit 3")
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("error %v, want an *exec.ExitError with code 3", err)
	}
	var procErr *Error
	if !errors.As(err, &procErr) || strings.Join(procErr.Args, " ") != "sh -c exit 3" {
		t.Fatalf("error %v, want a *proc.Error with the arguments", err)
	}
}

func TestOutputCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Output(ctx, Options{}, "sleep", "5"); err == nil {
		t.Fatal("no error for a cancelled context")
	}
}

func TestRun(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), Options{}, &stdout, &stderr, "sh", "-c", "echo out; echo err >&2")
	if err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "out\n" || stderr.String() != "err\n" {
		t.Fatalf("stdout %q, stderr %q", stdout.String(), stderr.String())
	}

	stderr.Reset()
	err = Run(context.Background(), Options{}, &stdout, &stderr, "sh", "-c", "echo oops >&2; exit 2")
	if err == nil || err.Error() != "sh -c echo oops >&2; exit 2: exit status 2" {
		t.Fatalf("error %v", err)
	}
	if stderr.String() != "oops\n" {
		t.Fatalf("stderr %q, want it streamed", stderr.String())
	}
}

func TestCombinedOutput(t *testing.T) {
	out, err := CombinedOutput(context.Background(), Options{}, "sh", "-c", "echo a; echo b >&2; echo c")
	if err != nil || out != "a\nb\nc" {
		t.Fatalf("got %q, %v", out, err)
	}
	out, err = CombinedOutput(context.Background(), Options{}, "sh", "-c", "echo partial; exit 4")
	var exit *exec.ExitError
	if out != "partial" || !errors.As(err, &exit) || exit.ExitCode() != 4 {
		t.Fatalf("got %q, %v", out, err)
	}
}

func TestShQuote(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", "''"},
		{"plain", "'plain'"},
		{"a b", "'a b'"},
		{"it's", `'it'\''s'`},
		{"ralph/it's$x;y", `'ralph/it'\''s$x;y'`},
		{`"$(rm -rf /)"`, `'"$(rm -rf /)"'`},
		{"line\nbreak", "'line\nbreak'"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got := ShQuote(tt.in)
			if got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
			// sh reads it back as the same single word
			out, err := Output(context.Background(), Options{}, "sh", "-c", "printf '%s|' "+got)
			if err != nil {
				t.Fatal(err)
			}
			if out != tt.in+"|" {
				t.Fatalf("sh read %q, want %q", out, tt.in+"|")
			}
		})
	}
}
