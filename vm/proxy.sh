#!/usr/bin/env bash
# Run the API-key proxy for the Ralph VM in the foreground, for one provider (Ctrl-C stops it, cutting the VM off).
# Usage: vm/proxy.sh [anthropic|openrouter]     (default: $RALPH_PROVIDER, else anthropic)
# Env: RALPH_ANTHROPIC_KEY or RALPH_OPENROUTER_KEY (the real key for that provider)
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
export RALPH_PROVIDER="${1:-${RALPH_PROVIDER:-anthropic}}"
die() { echo "Error: $*" >&2; exit 1; }

case "$RALPH_PROVIDER" in
  anthropic)  KEY_VAR=RALPH_ANTHROPIC_KEY;  OTHER_KEY=RALPH_OPENROUTER_KEY; PORT=4001; UPSTREAM=api.anthropic.com ;;
  openrouter) KEY_VAR=RALPH_OPENROUTER_KEY; OTHER_KEY=RALPH_ANTHROPIC_KEY;  PORT=4002; UPSTREAM=openrouter.ai ;;
  *) die "Unknown provider: $RALPH_PROVIDER (anthropic or openrouter)" ;;
esac

command -v caddy >/dev/null || die "Missing command: caddy (brew install caddy)"

# The Mac's address on the Multipass network: the host interface in the same /24 as a running VM. Every VM on this
# Mac shares that network, and the address only exists while a VM runs.
detect_host_ip() {
  local ip addr
  for ip in $(multipass list --format json 2>/dev/null | jq -r '.list[] | select(.state == "Running") | .ipv4[]'); do
    addr="$(ifconfig | awk -v p="${ip%.*}." '$1 == "inet" && index($2, p) == 1 {print $2; exit}')"
    [ -n "$addr" ] && { echo "$addr"; return; }
  done
}
export PROXY_ADDR="$(detect_host_ip)"             # read by the Caddyfile
[ -n "$PROXY_ADDR" ] || die "No running VM; start one first"
[ -n "${!KEY_VAR:-}" ] \
  || die "$KEY_VAR is not set (read -rs $KEY_VAR && export $KEY_VAR)"
export "${KEY_VAR?}"
unset "$OTHER_KEY"                                  # only the chosen provider's key reaches Caddy

echo "Proxy $PROXY_ADDR:$PORT → $UPSTREAM. Ctrl-C to stop."
exec caddy run --config "$SCRIPT_DIR/Caddyfile" --adapter caddyfile
