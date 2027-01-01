package doctor

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/kcopsguru/ralph/internal/home"
	"github.com/kcopsguru/ralph/internal/printer"
	"github.com/kcopsguru/ralph/internal/settings"
)

func TestCheckerOutput(t *testing.T) {
	var buf bytes.Buffer
	c := &checker{p: printer.New(&buf)}
	c.section("Tools")
	c.check("git", func() (string, error) { return "git version 2.50.1\nmore", nil })
	c.check("tmux", func() (string, error) {
		return "1\n2\n3\n4\n5\n6\nbash: tmux: command not found\n", errors.New("exit status 127")
	})
	c.check("node", func() (string, error) { return "", errors.New("exit status 1") })
	c.line("--", "proxy :4001", "not running (ralph vm proxy anthropic)")
	want := `Tools
  ok    git                          git version 2.50.1
  FAIL  tmux
          3
          4
          5
          6
          bash: tmux: command not found
  FAIL  node
          exit status 1
  --    proxy :4001                  not running (ralph vm proxy anthropic)
`
	if buf.String() != want {
		t.Fatalf("got\n%s\nwant\n%s", buf.String(), want)
	}
	if c.fails != 2 {
		t.Fatalf("fails %d", c.fails)
	}
}

func TestReplyOK(t *testing.T) {
	out, err := ReplyOK("thinking\nOK\n", nil)
	if err != nil || out != "replied: OK" {
		t.Fatalf("got %q %v", out, err)
	}
	exitErr := exec.Command("sh", "-c", "exit 3").Run()
	out, err = ReplyOK("401 Missing Authentication header", exitErr)
	if err == nil || out != "401 Missing Authentication header\n(exit 3)" {
		t.Fatalf("got %q %v", out, err)
	}
	if _, err := ReplyOK("no", nil); err == nil {
		t.Fatal("no error without OK")
	}
}

func TestAgentEnv(t *testing.T) {
	s := settings.Merge(map[string]string{
		"RALPH_MODEL_OPENROUTER_SONNET": "anthropic/claude-sonnet-5.5",
		"RALPH_MODEL_OPENROUTER_OPUS":   "anthropic/claude-opus-5.5",
	})
	port, env := AgentEnv("anthropic", "10.0.0.1", s)
	if port != "4001" || env != "ANTHROPIC_BASE_URL=http://10.0.0.1:4001 ANTHROPIC_API_KEY=via-proxy" {
		t.Fatalf("anthropic: %s %s", port, env)
	}
	port, env = AgentEnv("openrouter", "10.0.0.1", s)
	want := "ANTHROPIC_BASE_URL=http://10.0.0.1:4002/api ANTHROPIC_AUTH_TOKEN=via-proxy ANTHROPIC_API_KEY= " +
		"ANTHROPIC_DEFAULT_OPUS_MODEL='anthropic/claude-opus-5.5' ANTHROPIC_DEFAULT_SONNET_MODEL='anthropic/claude-sonnet-5.5'"
	if port != "4002" || env != want {
		t.Fatalf("openrouter: %s %s", port, env)
	}
}

func TestResolveModel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "models.env"), []byte("RALPH_MODEL_OPENROUTER_SONNET=anthropic/claude-sonnet-5.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := home.Home{Dir: dir}
	tests := []struct {
		opts      Options
		want, err string
	}{
		{opts: Options{}, want: ""},
		{opts: Options{Model: "opus"}, err: "--model needs --provider"},
		{opts: Options{Provider: "openai"}, err: "unknown provider: openai (anthropic or openrouter)"},
		{opts: Options{Provider: "openrouter"}, want: "anthropic/claude-sonnet-5.5"},
		{opts: Options{Provider: "openrouter", Model: "x/y"}, want: "x/y"},
		{opts: Options{Provider: "anthropic"}, want: "sonnet"},
	}
	for _, tt := range tests {
		got, _, err := resolveModel(h, tt.opts)
		gotErr := ""
		if err != nil {
			gotErr = err.Error()
		}
		if got != tt.want || gotErr != tt.err {
			t.Errorf("%+v: got %q %q", tt.opts, got, gotErr)
		}
	}
	if _, _, err := resolveModel(home.Home{Dir: t.TempDir()}, Options{Provider: "anthropic"}); err == nil {
		t.Error("no error without models.env")
	}
}
