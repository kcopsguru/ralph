package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseLines(t *testing.T) {
	tests := []struct {
		name, line string
		key, value string // key "" = the line has no value
		bad        bool
	}{
		{name: "empty", line: ""},
		{name: "blanks", line: "   \t"},
		{name: "comment", line: "# RALPH_TOOL=pi"},
		{name: "indented comment", line: "  # x"},
		{name: "plain", line: "RALPH_TOOL=pi", key: "RALPH_TOOL", value: "pi"},
		{name: "export", line: "export RALPH_TOOL=pi", key: "RALPH_TOOL", value: "pi"},
		{name: "empty value", line: "PI_ARGS=", key: "PI_ARGS", value: ""},
		{name: "empty quoted value", line: `PI_ARGS=""`, key: "PI_ARGS", value: ""},
		{name: "double quotes", line: `RALPH_SHELL="devenv shell --"`, key: "RALPH_SHELL", value: "devenv shell --"},
		{name: "single quotes", line: `CLAUDE_ARGS='--verbose  --x'`, key: "CLAUDE_ARGS", value: "--verbose  --x"},
		{name: "single quotes keep double", line: `X='say "hi"'`, key: "X", value: `say "hi"`},
		{name: "double quotes keep single", line: `X="it's"`, key: "X", value: "it's"},
		{name: "no expansion", line: `X=$HOME/a`, key: "X", value: "$HOME/a"},
		{name: "no expansion in double quotes", line: `X="$HOME $(id)"`, key: "X", value: "$HOME $(id)"},
		{name: "comment after value", line: "RALPH_TOOL=pi # the agent", key: "RALPH_TOOL", value: "pi"},
		{name: "comment after quotes", line: `X="a b"   # c`, key: "X", value: "a b"},
		{name: "hash inside a value", line: "X=a#b", key: "X", value: "a#b"},
		{name: "hash inside quotes", line: `X="a # b"`, key: "X", value: "a # b"},
		{name: "equals in value", line: "X=a=b", key: "X", value: "a=b"},
		{name: "underscore name", line: "_X1=y", key: "_X1", value: "y"},
		{name: "trailing blanks", line: "X=y  ", key: "X", value: "y"},
		{name: "no equals", line: "RALPH_TOOL", bad: true},
		{name: "command", line: "echo hi", bad: true},
		{name: "spaces in value", line: "X=a b", bad: true},
		{name: "space before equals", line: "X =a", bad: true},
		{name: "space after equals", line: "X= a", bad: true},
		{name: "bad name", line: "1X=a", bad: true},
		{name: "dash in name", line: "A-B=a", bad: true},
		{name: "unclosed quote", line: `X="a b`, bad: true},
		{name: "text after quotes", line: `X="a"b`, bad: true},
		{name: "quote inside a value", line: `X=a"b"`, bad: true},
		{name: "export only", line: "export", bad: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse("f.env", strings.NewReader(tt.line+"\n"))
			if tt.bad {
				if err == nil || err.Error() != "f.env:1: not a NAME=value line" {
					t.Fatalf("error %v, want f.env:1: not a NAME=value line", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{}
			if tt.key != "" {
				want[tt.key] = tt.value
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}

func TestParseLineNumberAndLastWins(t *testing.T) {
	_, err := Parse("p/.env", strings.NewReader("# c\n\nA=1\nnot a line\n"))
	if err == nil || err.Error() != "p/.env:4: not a NAME=value line" {
		t.Fatalf("error %v", err)
	}
	got, err := Parse("p/.env", strings.NewReader("A=1\nA=2\nB=3"))
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"A": "2", "B": "3"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseFile(t *testing.T) {
	dir := t.TempDir()
	got, err := ParseFile(filepath.Join(dir, "missing.env"))
	if err != nil || len(got) != 0 {
		t.Fatalf("missing file: %v, %v", got, err)
	}
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("A=1\nB\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFile(path); err == nil || err.Error() != path+":2: not a NAME=value line" {
		t.Fatalf("error %v", err)
	}
}
