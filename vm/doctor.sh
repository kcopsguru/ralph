#!/usr/bin/env bash
# Check a Ralph VM from the host. Read-only: reports problems, changes nothing. Rerun any time, e.g. after restoring
# a snapshot.
#
# Usage: vm/doctor.sh --vm <name> [--provider anthropic|openrouter [--model <id>]]
#
# Options:
#   --vm <name>        VM name and SSH alias (required)
#   --provider <name>  Also send a test prompt through Claude Code and Pi via the proxy (needs vm/proxy.sh <name>
#                      running; uses a few tokens). Skipped without it.
#   --model <id>       Model for the test prompt: an alias from models.env or a provider model ID (default: sonnet)
#   -h, --help         Show this help
#
# Examples:
#   vm/doctor.sh --vm ralph
#   vm/doctor.sh --vm ralph --provider openrouter
set -uo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
die()   { echo "Error: $*" >&2; exit 1; }
usage() { awk 'NR > 1 && !/^#/ {exit} NR > 4' "$0" | sed 's/^# \{0,1\}//'; }   # the header comment from "Usage" on
VM=""; PROVIDER=""; MODEL=""
val() { [ -n "${2:-}" ] && [ "${2#--}" = "$2" ] || die "$1 needs a value"; }
[ $# -gt 0 ] || { usage; exit 0; }
while [ $# -gt 0 ]; do
  case "$1" in
    --vm)         val "$@"; VM="$2"; shift 2 ;;
    --provider)   val "$@"; PROVIDER="$2"; shift 2 ;;
    --model)      val "$@"; MODEL="$2"; shift 2 ;;
    -h|--help)    usage; exit 0 ;;
    *)            die "Unknown option: $1 (see --help)" ;;
  esac
done
[ -n "$VM" ] || die "--vm is required (see --help)"
case "$PROVIDER" in
  "")                 [ -z "$MODEL" ] || die "--model needs --provider" ;;
  anthropic|openrouter) ;;
  *)                  die "Unknown provider: $PROVIDER (anthropic or openrouter)" ;;
esac
# Model aliases from models.env in the ralph repo, as ralph.sh resolves them
if [ -n "$PROVIDER" ]; then
  MODELS_ENV="$SCRIPT_DIR/../models.env"
  [ -f "$MODELS_ENV" ] || die "Not found: $MODELS_ENV"
  . "$MODELS_ENV"
  MODEL="${MODEL:-sonnet}"
  var="RALPH_MODEL_$(echo "${PROVIDER}_$MODEL" | tr 'a-z-' 'A-Z_')"
  if [[ "$var" =~ ^[A-Z0-9_]+$ ]] && [ -n "${!var:-}" ]; then MODEL="${!var}"; fi
fi
FAILS=0

# check <name> <command...>: prints "ok" with the first output line, or "FAIL" with the last output lines (returns 1)
check() {
  local name="$1" out; shift
  if out="$("$@" 2>&1)"; then
    printf '  ok    %-28s %s\n' "$name" "$(head -n1 <<<"$out")"
  else
    printf '  FAIL  %s\n' "$name"; tail -n 5 <<<"$out" | sed 's/^/          /'
    FAILS=$((FAILS + 1)); return 1
  fi
}
# vm <script>: run in the VM in a login shell (Nix on PATH)
vm() { ssh -o BatchMode=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=accept-new "$VM" "bash -lc $(printf %q "$1")"; }

echo "Host"
check "multipass: $VM running" bash -c "multipass list --format json | jq -er --arg n '$VM' '.list[] | select(.name == \$n) | .state | select(. == \"Running\")'"
check "ssh $VM"                  vm 'echo "connected as $(whoami)"'
GW="$(vm "ip -4 route show default | awk '{print \$3; exit}'" 2>/dev/null)"
HOST_IP="$GW"                                    # the Mac's address on the Multipass network, where vm/proxy.sh listens
check "bridge IP ${HOST_IP:-?}"  bash -c "[ -n '$HOST_IP' ] && ifconfig | grep -q 'inet $HOST_IP ' && echo 'present on the Mac'"
[ "$FAILS" -eq 0 ] || { echo "Fix the host checks first."; exit "$FAILS"; }

echo "VM setup"
check "cloud-init done"          vm 'cloud-init status | grep -x "status: done"'
check "swapfile"                 vm 'swapon --show=NAME,SIZE --noheadings | grep /swapfile'
check "inotify limits"           vm 'test "$(sysctl -n fs.inotify.max_user_instances)" -ge 1024 && test "$(sysctl -n fs.inotify.max_user_watches)" -ge 524288 && echo "1024 / 524288"'
check "chrome sandbox (userns)"  vm 'test "$(sysctl -n kernel.apparmor_restrict_unprivileged_userns 2>/dev/null || echo 0)" = 0 && echo "unprivileged user namespaces allowed"'
check "~/work"                   vm 'test -d ~/work && echo present'
check ".ralph/ globally ignored" vm 'grep -xF ".ralph/" ~/.config/git/ignore'

echo "Config files (vm/home/)"
# config_check <path under home>: the VM's file must equal the repo's, with __PROXY__ replaced
config_check() {
  local want got
  want="$(sed "s#__PROXY__#http://$HOST_IP#g" "$SCRIPT_DIR/home/$1")"
  got="$(vm "cat ~/$1" 2>/dev/null)" || { echo "missing"; return 1; }
  [ "$want" = "$got" ] && echo "same as vm/home" || { echo "differs from vm/home"; return 1; }
}
CONFIG_FAILS=$FAILS
for f in $(cd "$SCRIPT_DIR/home" && find . -type f ! -name .DS_Store | sed 's|^\./||' | sort); do
  check "~/$f" config_check "$f"
done
[ "$FAILS" -eq "$CONFIG_FAILS" ] || echo "  Copy them: vm/sync-config.sh --vm $VM"

echo "Tools"
check "git"                      vm 'git --version'
check "tmux"                     vm 'tmux -V'
check "node"                     vm 'node -v'
check "pi"                       vm 'pi --version'
check "claude"                   vm 'claude --version'
check "devenv"                   vm 'devenv version'
check "nix trusted user"         vm 'nix store info 2>&1 | grep -E "^Trusted: 1"'
check "docker (no sudo)"         vm 'docker info --format "server {{.ServerVersion}}"'
check "k3d"                      vm 'k3d version | head -n1'
check "agent-browser"            vm 'agent-browser --version'

echo "Browser"
check "agent-browser doctor"     vm 'out="$(agent-browser doctor 2>&1)"; rc=$?; grep -m1 "Summary" <<<"$out" || echo "$out"; exit $rc'
check "agent-browser smoke test" vm 'agent-browser open https://example.com >/dev/null 2>&1 || { echo "open https://example.com failed"; exit 1; }
  title="$(agent-browser get title 2>&1)"; agent-browser close >/dev/null 2>&1
  echo "page title: $title"; grep -q "Example Domain" <<<"$title"'

echo "API proxy (informational)"
PROXY_UP=""                                     # ports that answered, for the agent test
for port in 4001 4002; do
  if vm "curl -s -o /dev/null -m 3 http://$HOST_IP:$port/" 2>/dev/null; then
    PROXY_UP="$PROXY_UP $port"
    printf '  ok    %-28s %s\n' "proxy :$port" "reachable from the VM"
  else
    printf '  --    %-28s %s\n' "proxy :$port" "not running (vm/proxy.sh $([ "$port" = 4001 ] && echo anthropic || echo openrouter))"
  fi
done

if [ -n "$PROVIDER" ]; then
  echo "Agents via $PROVIDER ($MODEL)"
  if [ "$PROVIDER" = anthropic ]; then
    PORT=4001; AGENT_ENV="ANTHROPIC_BASE_URL=http://$HOST_IP:4001 ANTHROPIC_API_KEY=via-proxy"
  else
    PORT=4002; AGENT_ENV="ANTHROPIC_BASE_URL=http://$HOST_IP:4002/api ANTHROPIC_AUTH_TOKEN=via-proxy ANTHROPIC_API_KEY="
    for a in OPUS SONNET HAIKU; do                # Claude Code's own aliases, as ralph.sh sets them
      id="RALPH_MODEL_OPENROUTER_$a"; [ -z "${!id:-}" ] || AGENT_ENV+=" ANTHROPIC_DEFAULT_${a}_MODEL=${!id}"
    done
  fi
  PROMPT="Reply with exactly: OK"
  # reply_ok <command>: run it in the VM (no stdin, 3-minute limit) and look for OK in the answer
  reply_ok() {
    local out; out="$(vm "cd ~ && $1 < /dev/null" 2>&1)"; local rc=$?
    grep -q OK <<<"$out" && { echo "replied: $(tail -n1 <<<"$out")"; return 0; }
    echo "$out"; [ $rc -ne 0 ] && echo "(exit $rc)"; return 1
  }
  case " $PROXY_UP " in
    *" $PORT "*)
      check "claude" reply_ok "unset CLAUDE_CODE_OAUTH_TOKEN ANTHROPIC_AUTH_TOKEN; env $AGENT_ENV timeout 180 claude -p --model $(printf %q "$MODEL") '$PROMPT'"
      check "pi"     reply_ok "timeout 180 pi --provider $PROVIDER --model $(printf %q "$MODEL") -p '$PROMPT'" ;;
    *)
      printf '  FAIL  %s\n          %s\n' "claude, pi" "skipped: proxy :$PORT not running (vm/proxy.sh $PROVIDER)"
      FAILS=$((FAILS + 1)) ;;
  esac
fi

echo
if [ "$FAILS" -eq 0 ]; then echo "All checks passed."
else echo "$FAILS check(s) failed."; fi
exit "$FAILS"
