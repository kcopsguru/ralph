package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func execute(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	t.Setenv("RALPH_HOME", "../..")
	t.Setenv("RALPH_ANTHROPIC_KEY", "")
	t.Setenv("RALPH_OPENROUTER_KEY", "")
	var out, errOut bytes.Buffer
	err = Execute(context.Background(), "1.2.3", args, strings.NewReader(""), &out, &errOut)
	return out.String(), errOut.String(), err
}

func TestExecute(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		stdout   string // a line that starts with it, "" = none
		stderr   string // the whole error output
		exitCode int
	}{
		{name: "no arguments", args: nil, stdout: "Usage:"},
		{name: "help", args: []string{"-h"}, stdout: "Usage:"},
		{name: "version", args: []string{"--version"}, stdout: "ralph version 1.2.3"},
		{name: "task group", args: []string{"task"}, stdout: "  ralph task [command]"},
		{name: "vm group", args: []string{"vm"}, stdout: "  ralph vm [command]"},
		{name: "command help", args: []string{"task", "init", "-h"}, stdout: "      --branch name"},
		{name: "help command", args: []string{"help", "vm", "proxy"}, stdout: "  ralph vm proxy [anthropic|openrouter]"},
		{
			name:     "unknown command",
			args:     []string{"frob"},
			stderr:   "Error: unknown command \"frob\" for \"ralph\"\nRun 'ralph --help' for usage.\n",
			exitCode: 1,
		},
		{
			name:     "unknown subcommand",
			args:     []string{"task", "frob"},
			stderr:   "Error: unknown command \"frob\" for \"ralph task\"\nRun 'ralph task --help' for usage.\n",
			exitCode: 1,
		},
		{
			name:     "argument to a command without arguments",
			args:     []string{"task", "status", "x"},
			stderr:   "Error: unknown command \"x\" for \"ralph task status\"\nRun 'ralph task status --help' for usage.\n",
			exitCode: 1,
		},
		{
			name:     "unknown flag",
			args:     []string{"task", "merge", "--forse"},
			stderr:   "Error: unknown flag: --forse\nRun 'ralph task merge --help' for usage.\n",
			exitCode: 1,
		},
		{
			name:     "flag without value",
			args:     []string{"task", "init", "--branch"},
			stderr:   "Error: flag needs an argument: --branch\nRun 'ralph task init --help' for usage.\n",
			exitCode: 1,
		},
		{
			name:     "missing required flag",
			args:     []string{"task", "init", "--branch", "ralph/demo"},
			stderr:   "Error: required flag(s) \"plan\" not set\nRun 'ralph task init --help' for usage.\n",
			exitCode: 1,
		},
		{
			name:     "bad number",
			args:     []string{"task", "loop", "--max-iterations", "x"},
			stderr:   "Error: invalid argument \"x\" for \"--max-iterations\" flag: strconv.ParseInt: parsing \"x\": invalid syntax\nRun 'ralph task loop --help' for usage.\n",
			exitCode: 1,
		},
		{
			name:     "unknown provider",
			args:     []string{"vm", "proxy", "openai"},
			stderr:   "Error: invalid argument \"openai\" for \"ralph vm proxy\"\nRun 'ralph vm proxy --help' for usage.\n",
			exitCode: 1,
		},
		{
			name:     "not implemented",
			args:     []string{"task", "init", "--branch", "ralph/demo", "--plan", "docs/prd.md"},
			stderr:   "Error: not implemented yet\n",
			exitCode: 1,
		},
		{
			name:     "proxy without its key",
			args:     []string{"vm", "proxy", "openrouter"},
			stderr:   "Error: RALPH_OPENROUTER_KEY is not set (read -rs RALPH_OPENROUTER_KEY && export RALPH_OPENROUTER_KEY)\n",
			exitCode: 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, err := execute(t, tt.args...)
			if got := ExitCode(err); got != tt.exitCode {
				t.Errorf("exit code %d, want %d (error %v)", got, tt.exitCode, err)
			}
			if stderr != tt.stderr {
				t.Errorf("stderr %q, want %q", stderr, tt.stderr)
			}
			if tt.stdout == "" && stdout != "" {
				t.Errorf("stdout %q, want none", stdout)
			}
			if tt.stdout != "" && !hasLinePrefix(stdout, tt.stdout) {
				t.Errorf("stdout has no line starting with %q:\n%s", tt.stdout, stdout)
			}
		})
	}
}

func hasLinePrefix(text, prefix string) bool {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

// Every leaf command is reachable, takes the flags of the plan and marks the required ones.
func TestCommandTree(t *testing.T) {
	want := map[string]string{ // command path → its flags; "*" = required
		"ralph task init":      "branch* plan* from vm provider",
		"ralph task loop":      "prompt max-iterations tool model",
		"ralph task status":    "",
		"ralph task attach":    "",
		"ralph task sync":      "",
		"ralph task stop":      "",
		"ralph task merge":     "yes",
		"ralph task drop":      "yes",
		"ralph vm create":      "name* image key cpus memory disk",
		"ralph vm delete":      "name* yes",
		"ralph vm sync-config": "name*",
		"ralph vm doctor":      "name* provider model",
		"ralph vm proxy":       "",
	}
	got := map[string]string{}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if !c.HasSubCommands() && c.Name() != "help" {
			var flags []string
			c.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
				name := f.Name
				if _, ok := f.Annotations[cobra.BashCompOneRequiredFlag]; ok {
					name += "*"
				}
				flags = append(flags, name)
			})
			got[c.CommandPath()] = strings.Join(flags, " ")
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(newRootCmd("test"))
	for path, flags := range want {
		if got[path] != sortedFlags(flags) {
			t.Errorf("%s: flags %q, want %q", path, got[path], sortedFlags(flags))
		}
	}
	if len(got) != len(want) {
		t.Errorf("commands %v, want %d", got, len(want))
	}
}

func sortedFlags(flags string) string {
	names := strings.Fields(flags)
	slices.Sort(names)
	return strings.Join(names, " ")
}

func TestExitCode(t *testing.T) {
	tests := []struct {
		err  error
		want int
	}{
		{nil, 0},
		{errors.New("x"), 1},
		{&ExitError{Code: 130}, 130},
		{fmt.Errorf("wrapped: %w", &ExitError{Code: 143}), 143},
		{&runError{err: &ExitError{Code: 129}}, 129},
	}
	for _, tt := range tests {
		if got := ExitCode(tt.err); got != tt.want {
			t.Errorf("ExitCode(%v) = %d, want %d", tt.err, got, tt.want)
		}
	}
}

// An ExitError from a command ends ralph without an "Error:" line.
func TestExecuteExitError(t *testing.T) {
	root := newRootCmd("test")
	root.AddCommand(&cobra.Command{Use: "quit", RunE: run(func(*cobra.Command, []string) error {
		return &ExitError{Code: 130}
	})})
	var out, errOut bytes.Buffer
	root.SetArgs([]string{"quit"})
	root.SetOut(&out)
	root.SetErr(&errOut)
	_, err := root.ExecuteC()
	if ExitCode(err) != 130 {
		t.Fatalf("exit code %d", ExitCode(err))
	}
	if out.Len() != 0 || errOut.Len() != 0 {
		t.Fatalf("output %q %q", out.String(), errOut.String())
	}
}

func TestConfirm(t *testing.T) {
	tests := []struct {
		answer string
		want   bool
	}{
		{"y\n", true},
		{"Y\n", true},
		{"yes\n", true},
		{" YeS \n", true},
		{"y", true},
		{"n\n", false},
		{"\n", false},
		{"", false},
		{"yess\n", false},
		{"sure\n", false},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.answer), func(t *testing.T) {
			var out bytes.Buffer
			got, err := Confirm(strings.NewReader(tt.answer), &out, "Drop ralph/demo?")
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
			if out.String() != "Drop ralph/demo? [y/N] " {
				t.Errorf("prompt %q", out.String())
			}
		})
	}
}
