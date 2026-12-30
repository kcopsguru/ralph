#!/usr/bin/env bash
# Create a Ralph VM: launch it with vm/ralph-cloud-init.yaml, add an SSH alias and copy vm/home/ into it.
#
# Usage: vm/create-vm.sh --name <name> [options]
#
# Options:
#   --name <name>     VM name and SSH alias (required)
#   --image <image>   Ubuntu image (default: 26.04)
#   --key <path>      SSH private key; its .pub is installed in the VM. Default: the key of an existing
#                     'Host <name>' entry, else a new ~/.ssh/multipass_<random>
#   --cpus <n>        CPUs (default: 4)
#   --memory <size>   Memory (default: 16G)
#   --disk <size>     Disk (default: 80G; can only grow later)
#   -h, --help        Show this help
#
# Examples:
#   vm/create-vm.sh --name ralph
#   vm/create-vm.sh --name demo --cpus 2 --memory 8G --key ~/.ssh/multipass
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
die()   { echo "Error: $*" >&2; exit 1; }
step()  { echo "==> $*"; }
short() { echo "${1/#$HOME/~}"; }
usage() { awk 'NR > 1 && !/^#/ {exit} NR > 3' "$0" | sed 's/^# \{0,1\}//'; }   # the header comment from "Usage" on

VM=""; IMAGE=26.04; KEY=""; CPUS=4; MEMORY=16G; DISK=80G
val() { [ -n "${2:-}" ] && [ "${2#--}" = "$2" ] || die "$1 needs a value"; }
[ $# -gt 0 ] || { usage; exit 0; }
while [ $# -gt 0 ]; do
  case "$1" in
    --name)     val "$@"; VM="$2"; shift 2 ;;
    --image)    val "$@"; IMAGE="$2"; shift 2 ;;
    --key)      val "$@"; KEY="$2"; shift 2 ;;
    --cpus)     val "$@"; CPUS="$2"; shift 2 ;;
    --memory)   val "$@"; MEMORY="$2"; shift 2 ;;
    --disk)     val "$@"; DISK="$2"; shift 2 ;;
    -h|--help)  usage; exit 0 ;;
    *)          die "Unknown option: $1 (see --help)" ;;
  esac
done
[ -n "$VM" ] || die "--name is required (see --help)"
[[ "$VM" =~ ^[a-zA-Z][a-zA-Z0-9-]*$ ]] || die "Invalid name: $VM (letters, digits and -, starting with a letter)"
[ "$VM" != primary ] || die "The name 'primary' is reserved by Multipass"

# ── Preflight ───────────────────────────────────────────────────────────────────
for c in multipass jq nc ssh ssh-keygen; do command -v "$c" >/dev/null || die "Missing command: $c"; done
if ! out="$(multipass list --format json 2>&1)"; then
  grep -qi "socket access denied" <<<"$out" && die "Multipass denied access. Run 'sudo multipass set local.passphrase'
       as an admin, then 'multipass authenticate'."
  die "$out"
fi
vm_json() { multipass list --format json | jq -c --arg n "$VM" '.list[] | select(.name == $n)'; }
[ -z "$(vm_json)" ] || die "VM '$VM' already exists"

# ── SSH key ─────────────────────────────────────────────────────────────────────
ALIAS_KEY=""
if grep -q "^Host $VM\$" "$HOME/.ssh/config" 2>/dev/null; then
  ALIAS_KEY="$(ssh -G "$VM" 2>/dev/null | awk '$1 == "identityfile" {print $2; exit}' | sed "s|^~|$HOME|")"
fi
if [ -n "$KEY" ]; then
  KEY="${KEY/#\~/$HOME}"
  [ -f "$KEY" ] && [ -f "$KEY.pub" ] || die "Key not found: $(short "$KEY") (needs $(short "$KEY").pub too)"
  [ -z "$ALIAS_KEY" ] || [ "$ALIAS_KEY" = "$KEY" ] \
    || die "'Host $VM' in ~/.ssh/config uses $(short "$ALIAS_KEY"); pass that key or remove the entry"
elif [ -n "$ALIAS_KEY" ]; then
  KEY="$ALIAS_KEY"
  [ -f "$KEY" ] && [ -f "$KEY.pub" ] || die "Key of 'Host $VM' not found: $(short "$KEY")"
else
  mkdir -p "$HOME/.ssh"
  while :; do
    KEY="$HOME/.ssh/multipass_$(od -An -N2 -tx1 /dev/urandom | tr -d ' \n')"
    [ -e "$KEY" ] || break
  done
  ssh-keygen -q -t ed25519 -f "$KEY" -N '' -C "multipass-$VM"
  step "Created key $(short "$KEY")"
fi

# ── Launch with cloud-init ──────────────────────────────────────────────────────
CI="$(mktemp)"; trap 'rm -f "$CI"' EXIT
sed "s|__SSH_PUBKEY__|$(cat "$KEY.pub")|" "$SCRIPT_DIR/ralph-cloud-init.yaml" > "$CI"
grep -q '^  - ssh-' "$CI" || die "Could not insert $(short "$KEY").pub into the cloud-init file"
step "Launching $VM ($IMAGE, $CPUS CPUs, $MEMORY, $DISK); cloud-init takes 10–20 min"
echo "    Log: multipass exec $VM -- tail -f /var/log/cloud-init-output.log"
if ! multipass launch "$IMAGE" --name "$VM" --cpus "$CPUS" --memory "$MEMORY" --disk "$DISK" \
       --timeout 1800 --cloud-init "$CI"; then
  [ -n "$(vm_json)" ] || die "Launch failed"
  echo "Note: launch timed out or failed; cloud-init may still be running. Check: multipass exec $VM -- cloud-init status"
fi
ssh-keygen -R "$VM" >/dev/null 2>&1 || true        # forget the host key of an earlier VM with this name
ssh -O exit "$VM" 2>/dev/null || true              # and any shared connection to it

# ── SSH alias ───────────────────────────────────────────────────────────────────
if [ -z "$ALIAS_KEY" ]; then
  # The Multipass network (the same for every VM on this Mac): the VM address in the same /24 as a Mac interface
  NET=""
  for ip in $(vm_json | jq -r '.ipv4[]'); do
    if ifconfig | awk -v p="${ip%.*}." '$1 == "inet" && index($2, p) == 1 {f = 1} END {exit !f}'; then
      NET="${ip%.*}."; break
    fi
  done
  [ -n "$NET" ] || die "Could not detect the Multipass network; add 'Host $VM' to ~/.ssh/config by hand"
  cat >> "$HOME/.ssh/config" <<EOF

Host $VM
  User ubuntu
  IdentityFile $KEY
  IdentitiesOnly yes
  ProxyCommand nc \$(multipass list --format json | jq -r '.list[] | select(.name == "%n") | .ipv4[] | select(startswith("$NET"))' | head -n1) %p
  ControlMaster auto
  ControlPath ~/.ssh/cm-%r@%h:%p
  ControlPersist 10m
EOF
  step "Added 'Host $VM' to ~/.ssh/config"
fi

# ── Agent config files ──────────────────────────────────────────────────────────
step "Syncing vm/home/ to $VM"
"$SCRIPT_DIR/sync-config.sh" --vm "$VM" \
  || echo "Note: config sync failed. Retry: vm/sync-config.sh --vm $VM"

cat <<EOF

Created VM '$VM'.
  Verify:    vm/doctor.sh --vm $VM [--provider anthropic|openrouter]
  Snapshot:  multipass stop $VM && multipass snapshot $VM --name baseline && multipass start $VM
EOF
