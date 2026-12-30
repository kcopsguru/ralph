#!/usr/bin/env bash
# Copy the VM config files in vm/home/ to the ubuntu user's home in a Ralph VM, replacing the files there.
# __PROXY__ in a file becomes the proxy address (http://<the VM's default gateway>).
#
# Usage: vm/sync-config.sh --vm <name>
#
# Options:
#   --vm <name>     VM name and SSH alias (required)
#   -h, --help      Show this help
#
# Example:
#   vm/sync-config.sh --vm ralph
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
HOME_DIR="$SCRIPT_DIR/home"
die()   { echo "Error: $*" >&2; exit 1; }
usage() { awk 'NR > 1 && !/^#/ {exit} NR > 4' "$0" | sed 's/^# \{0,1\}//'; }   # the header comment from "Usage" on
VM=""
val() { [ -n "${2:-}" ] && [ "${2#--}" = "$2" ] || die "$1 needs a value"; }
[ $# -gt 0 ] || { usage; exit 0; }
while [ $# -gt 0 ]; do
  case "$1" in
    --vm)         val "$@"; VM="$2"; shift 2 ;;
    -h|--help)    usage; exit 0 ;;
    *)            die "Unknown option: $1 (see --help)" ;;
  esac
done
[ -n "$VM" ] || die "--vm is required (see --help)"
for c in jq rsync ssh; do command -v "$c" >/dev/null || die "Missing command: $c"; done

FILES="$(cd "$HOME_DIR" && find . -type f ! -name .DS_Store | sed 's|^\./||' | sort)"
[ -n "$FILES" ] || die "No files in $HOME_DIR"

# No secrets or provider settings: keys stay on the host, and ralph.sh sets the provider variables for each run
BAD="$(cd "$HOME_DIR" && grep -lE 'ANTHROPIC_(BASE_URL|API_KEY|AUTH_TOKEN)|CLAUDE_CODE_OAUTH_TOKEN|apiKeyHelper|sk-(ant|or)-' $FILES || true)"
for f in $FILES; do
  case "$f" in *.json)
    jq empty "$HOME_DIR/$f" 2>/dev/null || die "Invalid JSON: vm/home/$f"
    jq -e '[.. | objects | select(has("apiKey")) | .apiKey | select(. != "via-proxy")] | length == 0' \
      "$HOME_DIR/$f" >/dev/null || BAD="$BAD $f" ;;
  esac
done
[ -z "$BAD" ] || die "Secrets or provider settings in vm/home: $(echo $BAD) (only the dummy apiKey \"via-proxy\" is allowed)"

SSH=(ssh -o BatchMode=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=accept-new)
GW="$("${SSH[@]}" "$VM" "ip -4 route show default | awk '{print \$3; exit}'" 2>/dev/null)" \
  || die "Cannot reach $VM over SSH (multipass start $VM; ssh $VM)"
[ -n "$GW" ] || die "No default gateway in $VM"
PROXY="http://$GW"

STAGE="$(mktemp -d)"; trap 'rm -rf "$STAGE"' EXIT
for f in $FILES; do
  mkdir -p "$STAGE/$(dirname "$f")"
  sed "s#__PROXY__#$PROXY#g" "$HOME_DIR/$f" > "$STAGE/$f"
done
rsync -rt -e "${SSH[*]}" "$STAGE/" "$VM:"

echo "Synced to $VM:"
for f in $FILES; do echo "  ~/$f"; done
