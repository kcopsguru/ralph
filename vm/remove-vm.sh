#!/usr/bin/env bash
# Remove a Ralph VM: delete it with its snapshots, its 'Host <name>' entry in ~/.ssh/config and its known host key.
# The SSH key file is kept (other VMs may use it).
#
# Usage: vm/remove-vm.sh --name <name> [--yes]
#
# Options:
#   --name <name>   VM name and SSH alias (required)
#   -y, --yes       Do not ask for confirmation
#   -h, --help      Show this help
#
# Example:
#   vm/remove-vm.sh --name ralph
set -euo pipefail
die()   { echo "Error: $*" >&2; exit 1; }
step()  { echo "==> $*"; }
short() { echo "${1/#$HOME/~}"; }
usage() { awk 'NR > 1 && !/^#/ {exit} NR > 4' "$0" | sed 's/^# \{0,1\}//'; }   # the header comment from "Usage" on

VM=""; YES=""
val() { [ -n "${2:-}" ] && [ "${2#--}" = "$2" ] || die "$1 needs a value"; }
[ $# -gt 0 ] || { usage; exit 0; }
while [ $# -gt 0 ]; do
  case "$1" in
    --name)     val "$@"; VM="$2"; shift 2 ;;
    -y|--yes)   YES=1; shift ;;
    -h|--help)  usage; exit 0 ;;
    *)          die "Unknown option: $1 (see --help)" ;;
  esac
done
[ -n "$VM" ] || die "--name is required (see --help)"
[[ "$VM" =~ ^[a-zA-Z][a-zA-Z0-9-]*$ ]] || die "Invalid name: $VM"
for c in multipass jq ssh ssh-keygen; do command -v "$c" >/dev/null || die "Missing command: $c"; done

# ── What exists ─────────────────────────────────────────────────────────────────
if ! out="$(multipass list --format json 2>&1)"; then
  grep -qi "socket access denied" <<<"$out" && die "Multipass denied access. Run 'sudo multipass set local.passphrase'
       as an admin, then 'multipass authenticate'."
  die "$out"
fi
STATE="$(jq -r --arg n "$VM" '.list[] | select(.name == $n) | .state' <<<"$out")"
CONFIG="$HOME/.ssh/config"
HAS_HOST=""; KEY=""
if grep -qx "Host $VM" "$CONFIG" 2>/dev/null; then
  HAS_HOST=1
  KEY="$(ssh -G "$VM" 2>/dev/null | awk '$1 == "identityfile" {print $2; exit}')"
fi
[ -n "$STATE" ] || [ -n "$HAS_HOST" ] || die "Nothing to remove: no VM '$VM' and no 'Host $VM' in ~/.ssh/config"

echo "Remove:"
[ -n "$STATE" ]    && echo "  VM '$VM' ($STATE) and its snapshots"
[ -n "$HAS_HOST" ] && echo "  'Host $VM' in ~/.ssh/config"
[ -n "$KEY" ]      && echo "Keep:" && echo "  SSH key $(short "${KEY/#\~/$HOME}")"
if [ -z "$YES" ]; then
  read -r -p "Continue? [y/N] " answer
  [[ "$answer" =~ ^[yY]$ ]] || { echo "Cancelled."; exit 1; }
fi

# ── VM ──────────────────────────────────────────────────────────────────────────
ssh -O exit "$VM" 2>/dev/null || true             # close a shared SSH connection
if [ -n "$STATE" ]; then
  multipass delete --purge "$VM"
  step "Deleted VM '$VM'"
fi

# ── SSH config and known host ───────────────────────────────────────────────────
if [ -n "$HAS_HOST" ]; then
  cp -p "$CONFIG" "$CONFIG.bak"
  TMP="$(mktemp)"; trap 'rm -f "$TMP"' EXIT
  # Drop the block from "Host <name>" to the next Host/Match line, and the blank lines before it
  awk -v h="Host $VM" '
    $0 == h                         { skip = 1; blanks = ""; next }
    skip && /^(Host|Match)[ \t]/    { skip = 0 }
    skip                            { if ($0 ~ /^[ \t]*$/) blanks = blanks $0 "\n"; else blanks = ""; next }
    /^[ \t]*$/                      { blanks = blanks $0 "\n"; next }
                                    { printf "%s", blanks; blanks = ""; print }
  ' "$CONFIG" > "$TMP"
  cat "$TMP" > "$CONFIG"                          # keeps the file's permissions (and a symlink, if it is one)
  step "Removed 'Host $VM' from ~/.ssh/config (backup: ~/.ssh/config.bak)"
fi
ssh-keygen -R "$VM" >/dev/null 2>&1 || true

echo "Removed '$VM'."
