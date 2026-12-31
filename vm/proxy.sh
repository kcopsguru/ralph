#!/usr/bin/env bash
# Run the API-key proxy for the Ralph VMs in the foreground (Ctrl-C stops it, cutting the VMs off).
# Serves every provider whose key is set: anthropic on :4001, openrouter on :4002. A provider argument serves only
# that one (the other key is not passed to the proxy).
# Usage: vm/proxy.sh [anthropic|openrouter]
# Env: RALPH_ANTHROPIC_KEY, RALPH_OPENROUTER_KEY (the real keys)
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
die() { echo "Error: $*" >&2; exit 1; }

case "${1:-}" in
  "")         ONLY="" ;;
  anthropic)  ONLY=anthropic ;;
  openrouter) ONLY=openrouter ;;
  -h|--help)  sed -n '2,6p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
  *) die "Unknown provider: $1 (anthropic or openrouter)" ;;
esac

command -v caddy >/dev/null || die "Missing command: caddy (brew install caddy)"

# The providers to serve: those whose key is set (only $ONLY when given). The Caddyfile imports one site per
# RALPH_SERVE_<PROVIDER>=<provider>; the keys of providers not served don't reach Caddy.
SERVED=""
for p in anthropic openrouter; do
  key_var="RALPH_$(echo "$p" | tr 'a-z' 'A-Z')_KEY"
  serve_var="RALPH_SERVE_$(echo "$p" | tr 'a-z' 'A-Z')"
  if [ -n "${!key_var:-}" ] && { [ -z "$ONLY" ] || [ "$ONLY" = "$p" ]; }; then
    export "${key_var?}" "$serve_var=$p"
    SERVED="$SERVED $p"
  else
    [ -z "$ONLY" ] || [ "$ONLY" != "$p" ] || die "$key_var is not set (read -rs $key_var && export $key_var)"
    unset "$key_var" "$serve_var"
  fi
done
[ -n "$SERVED" ] || die "No key set: read -rs RALPH_ANTHROPIC_KEY && export RALPH_ANTHROPIC_KEY (or RALPH_OPENROUTER_KEY)"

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

for p in $SERVED; do
  case $p in
    anthropic)  echo "Proxy $PROXY_ADDR:4001 → api.anthropic.com" ;;
    openrouter) echo "Proxy $PROXY_ADDR:4002 → openrouter.ai" ;;
  esac
done
echo "Ctrl-C to stop."
exec caddy run --config "$SCRIPT_DIR/Caddyfile" --adapter caddyfile
