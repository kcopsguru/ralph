// Package doctor checks a Ralph VM from the host (ralph vm doctor). It only reads: it reports problems and
// changes nothing.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/kcopsguru/ralph/internal/home"
	"github.com/kcopsguru/ralph/internal/printer"
	"github.com/kcopsguru/ralph/internal/proc"
	"github.com/kcopsguru/ralph/internal/settings"
	"github.com/kcopsguru/ralph/internal/vm"
	"github.com/kcopsguru/ralph/internal/vm/syncconfig"
)

// Options are the flags of ralph vm doctor.
type Options struct {
	// Name is the VM and its SSH alias.
	Name string
	// Provider, when set, also sends a test prompt through Claude Code and Pi via the proxy.
	Provider string
	// Model is the model of the test prompt: an alias from models.env or a provider model ID (default: sonnet).
	Model string
}

// Run checks the VM and returns the number of failed checks.
func Run(ctx context.Context, h home.Home, opts Options, out io.Writer) (int, error) {
	model, models, err := resolveModel(h, opts)
	if err != nil {
		return 0, err
	}
	c := &checker{p: printer.New(out)}
	remote := func(script string) func() (string, error) {
		return func() (string, error) { return vm.CombinedOutput(ctx, opts.Name, script) }
	}

	c.section("Host")
	c.check("multipass: "+opts.Name+" running", func() (string, error) { return vmState(ctx, opts.Name) })
	c.check("ssh "+opts.Name, remote(`echo "connected as $(whoami)"`))
	gw, _ := vm.Gateway(ctx, opts.Name) // empty when unreachable: the next check fails
	c.check("bridge IP "+orUnknown(gw), func() (string, error) { return bridgeIP(gw) })
	if c.fails > 0 {
		c.p.Println("Fix the host checks first.")
		return c.fails, c.p.Err()
	}

	c.section("VM setup")
	c.check("cloud-init done", remote(`cloud-init status | grep -x "status: done"`))
	c.check("swapfile", remote(`swapon --show=NAME,SIZE --noheadings | grep /swapfile`))
	c.check("inotify limits", remote(`test "$(sysctl -n fs.inotify.max_user_instances)" -ge 1024 && test "$(sysctl -n fs.inotify.max_user_watches)" -ge 524288 && echo "1024 / 524288"`))
	c.check("chrome sandbox (userns)", remote(`test "$(sysctl -n kernel.apparmor_restrict_unprivileged_userns 2>/dev/null || echo 0)" = 0 && echo "unprivileged user namespaces allowed"`))
	c.check("~/work", remote(`test -d ~/work && echo present`))
	c.check(".ralph/ globally ignored", remote(`grep -xF ".ralph/" ~/.config/git/ignore`))

	c.section("Config files (vm/home/)")
	files, err := syncconfig.ReadFiles(h.VMHome())
	if err != nil {
		return c.fails, err
	}
	before := c.fails
	for _, f := range files {
		want := string(syncconfig.ReplaceProxy(f.Data, syncconfig.ProxyURL(gw)))
		c.check("~/"+f.Path, func() (string, error) {
			got, err := vm.Run(ctx, opts.Name, "cat ~/"+proc.ShQuote(f.Path))
			if err != nil {
				return "missing", err
			}
			if strings.TrimRight(got, "\n") != strings.TrimRight(want, "\n") {
				return "differs from vm/home", errors.New("differs")
			}
			return "same as vm/home", nil
		})
	}
	if c.fails > before {
		c.p.Printf("  Copy them: ralph vm sync-config --name %s\n", opts.Name)
	}

	c.section("Tools")
	c.check("git", remote(`git --version`))
	c.check("tmux", remote(`tmux -V`))
	c.check("node", remote(`node -v`))
	c.check("pi", remote(`pi --version`))
	c.check("claude", remote(`claude --version`))
	c.check("devenv", remote(`devenv version`))
	c.check("nix trusted user", remote(`nix store info 2>&1 | grep -E "^Trusted: 1"`))
	c.check("docker (no sudo)", remote(`docker info --format "server {{.ServerVersion}}"`))
	c.check("k3d", remote(`k3d version | head -n1`))
	c.check("agent-browser", remote(`agent-browser --version`))

	c.section("Browser")
	c.check("agent-browser doctor", remote(`out="$(agent-browser doctor 2>&1)"; rc=$?; grep -m1 "Summary" <<<"$out" || echo "$out"; exit $rc`))
	c.check("agent-browser smoke test", remote(`agent-browser open https://example.com >/dev/null 2>&1 || { echo "open https://example.com failed"; exit 1; }
  title="$(agent-browser get title 2>&1)"; agent-browser close >/dev/null 2>&1
  echo "page title: $title"; grep -q "Example Domain" <<<"$title"`))

	c.section("API proxy (informational)")
	up := map[string]bool{}
	for _, pr := range []struct{ port, provider string }{{"4001", "anthropic"}, {"4002", "openrouter"}} {
		if _, err := vm.Run(ctx, opts.Name, fmt.Sprintf("curl -s -o /dev/null -m 3 http://%s:%s/", gw, pr.port)); err == nil {
			up[pr.port] = true
			c.line("ok", "proxy :"+pr.port, "reachable from the VM")
		} else {
			c.line("--", "proxy :"+pr.port, "not running (ralph vm proxy "+pr.provider+")")
		}
	}

	if opts.Provider != "" {
		agentChecks(ctx, c, opts, model, gw, up, models)
	}

	c.p.Println()
	if c.fails == 0 {
		c.p.Println("All checks passed.")
	} else {
		c.p.Printf("%d check(s) failed.\n", c.fails)
	}
	return c.fails, c.p.Err()
}

// agentChecks sends a test prompt through Claude Code and Pi in the VM via the proxy.
func agentChecks(ctx context.Context, c *checker, opts Options, model, gw string, up map[string]bool, s settings.Settings) {
	c.section(fmt.Sprintf("Agents via %s (%s)", opts.Provider, model))
	port, env := AgentEnv(opts.Provider, gw, s)
	if !up[port] {
		c.p.Printf("  FAIL  %s\n          %s\n", "claude, pi", "skipped: proxy :"+port+" not running (ralph vm proxy "+opts.Provider+")")
		c.fails++
		return
	}
	const prompt = "'Reply with exactly: OK'"
	replyOK := func(command string) func() (string, error) {
		return func() (string, error) {
			out, err := vm.CombinedOutput(ctx, opts.Name, "cd ~ && "+command+" < /dev/null")
			return ReplyOK(out, err)
		}
	}
	c.check("claude", replyOK("unset CLAUDE_CODE_OAUTH_TOKEN ANTHROPIC_AUTH_TOKEN; env "+env+" timeout 180 claude -p --model "+proc.ShQuote(model)+" "+prompt))
	c.check("pi", replyOK("timeout 180 pi --provider "+opts.Provider+" --model "+proc.ShQuote(model)+" -p "+prompt))
}

// AgentEnv returns the proxy port of a provider and the environment (NAME=value words for env) that sends
// Claude Code through it.
func AgentEnv(provider, gw string, s settings.Settings) (port, env string) {
	if provider == "anthropic" {
		return "4001", fmt.Sprintf("ANTHROPIC_BASE_URL=http://%s:4001 ANTHROPIC_API_KEY=via-proxy", gw)
	}
	env = fmt.Sprintf("ANTHROPIC_BASE_URL=http://%s:4002/api ANTHROPIC_AUTH_TOKEN=via-proxy ANTHROPIC_API_KEY=", gw)
	for _, alias := range []string{"OPUS", "SONNET", "HAIKU"} { // Claude Code's own aliases
		if id := s.Get("RALPH_MODEL_OPENROUTER_" + alias); id != "" {
			env += fmt.Sprintf(" ANTHROPIC_DEFAULT_%s_MODEL=%s", alias, proc.ShQuote(id))
		}
	}
	return "4002", env
}

// ReplyOK turns the output of a test prompt into a check result: OK when the answer contains "OK".
func ReplyOK(out string, err error) (string, error) {
	if strings.Contains(out, "OK") {
		return "replied: " + lastLine(out), nil
	}
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) {
		out += fmt.Sprintf("\n(exit %d)", exit.ExitCode())
	}
	if err == nil {
		err = errors.New("no OK in the answer")
	}
	return out, err
}

// resolveModel checks the provider and returns the test prompt's model ID and the aliases of models.env.
func resolveModel(h home.Home, opts Options) (string, settings.Settings, error) {
	switch opts.Provider {
	case "":
		if opts.Model != "" {
			return "", settings.Settings{}, errors.New("--model needs --provider")
		}
		return "", settings.Settings{}, nil
	case "anthropic", "openrouter":
	default:
		return "", settings.Settings{}, fmt.Errorf("unknown provider: %s (anthropic or openrouter)", opts.Provider)
	}
	if _, err := os.Stat(h.ModelsEnv()); err != nil {
		return "", settings.Settings{}, fmt.Errorf("not found: %s", h.ModelsEnv())
	}
	values, err := settings.ParseFile(h.ModelsEnv())
	if err != nil {
		return "", settings.Settings{}, err
	}
	models := settings.Merge(values)
	model := opts.Model
	if model == "" {
		model = "sonnet"
	}
	return models.ModelID(opts.Provider, model), models, nil
}

func vmState(ctx context.Context, name string) (string, error) {
	instances, err := vm.List(ctx)
	if err != nil {
		return err.Error(), err
	}
	instance, ok := vm.Find(instances, name)
	if !ok {
		return fmt.Sprintf("no VM '%s' (ralph vm create --name %s)", name, name), errors.New("not found")
	}
	if !instance.Running() {
		return fmt.Sprintf("%s (multipass start %s)", instance.State, name), errors.New("not running")
	}
	return instance.State, nil
}

func bridgeIP(gw string) (string, error) {
	if gw == "" {
		return "no default gateway in the VM", errors.New("no gateway")
	}
	hostIPs, err := vm.HostIPs()
	if err != nil {
		return err.Error(), err
	}
	if !vm.HostHasIP(gw, hostIPs) {
		return gw + " is not an address of this host", errors.New("not on the host")
	}
	return "present on the Mac", nil
}

func orUnknown(s string) string {
	if s == "" {
		return "?"
	}
	return s
}
