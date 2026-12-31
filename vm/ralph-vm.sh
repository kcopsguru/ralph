#!/bin/bash
# Ralph with the loop in a Multipass VM: one git worktree per feature on the host, a copy of it in the VM
# Usage: ralph-vm.sh init --branch <name> --plan <file> [--from <commit>]
#        ralph-vm.sh loop [--vm <name>] [ralph.sh loop options]
#        ralph-vm.sh attach | status | sync | stop
#        ralph-vm.sh merge [--yes]
#        ralph-vm.sh drop [--yes]

set -e

# This script's real location (also through a symlink); the ralph repo is one folder up
_src="${BASH_SOURCE[0]}"
while [ -L "$_src" ]; do
  _dir="$(cd "$(dirname "$_src")" && pwd)"; _src="$(readlink "$_src")"
  case "$_src" in /*) ;; *) _src="$_dir/$_src" ;; esac
done
SCRIPT_DIR="$(cd "$(dirname "$_src")" && pwd)"
RALPH_DIR="$(dirname "$SCRIPT_DIR")"
SELF="ralph-vm.sh"

die() { echo "Error: $*" >&2; exit 1; }

show_help() {
  cat << EOF
Ralph with the loop in a Multipass VM, one git worktree per feature

Usage: ralph-vm.sh <command> [options]

Commands:
  init --branch <name> --plan <file> [--from <commit>]
        Run in the main clone. Creates the branch and its worktree next to the main clone
        (<parent>/<repo>-<branch slug>) with .ralph/prd.json (no stories yet) and .ralph/progress.txt.
        <file>: the plan (PRD markdown), committed in <commit> (default: HEAD).
  loop [--vm <name>] [options]
        Run in the feature worktree. Hands the worktree's commits and .ralph/ over to the VM and starts
        ralph.sh loop there in tmux. --vm: the VM (default: the feature's VM from .ralph/vm, else ralph);
        a feature always runs in the same VM. Options, as for ralph.sh loop:
          --prompt <file>         Prompt file (default: the /ralph skill)
          --max-iterations <n>    Maximum number of iterations (default: 10)
          --tool <tool>           claude or pi (default: pi, or \$RALPH_TOOL)
          --provider <provider>   anthropic or openrouter (required); vm/proxy.sh must serve it
          --model <id>            Coding-loop model: an alias from models.env or a provider model ID
                                  (default: \$RALPH_CODE_MODEL; required for pi)
  status   Run in the feature worktree. Whether the loop runs, the stories, the end of ralph.log (from the VM)
  attach   Watch the loop (tmux); detach with Ctrl-b d
  sync     Bring the VM's commits and .ralph/ into the feature worktree
  stop     Stop the loop
  merge [--yes]
        Run in the feature worktree after its PR is merged. Syncs from the VM, archives .ralph/ into the main
        clone's .ralph/archive/<date>-<slug>/, then removes the worktree, the branch and the VM copy.
          --yes                   Don't ask for confirmation
  drop [--yes]
        Run in the feature worktree to throw the feature away: removes the worktree, the branch and the VM copy,
        also with commits that are not pushed and uncommitted changes. Nothing is archived; a branch
        already pushed stays on the remote.
          --yes                   Don't ask for confirmation

  -h, --help                      Show this help message and exit

Settings: the main clone's .ralph/.env, for every command and worktree (see .env.sample in the ralph repo).
Its entries are passed to the loop in the VM as environment variables. No secrets.

Workflow:
  ralph-vm.sh init --branch ralph/demo --plan docs/prd-demo.md  # in the main clone
  cd ../<repo>-ralph-demo                                       # then the prd-json skill fills in the stories
  ralph-vm.sh loop --provider anthropic --tool claude --model sonnet
  ralph-vm.sh status | attach | sync | stop
  git push -u origin ralph/demo && gh pr create --fill
  ralph-vm.sh merge                                             # after the PR is merged
EOF
}

# ── Command ──────────────────────────────────────────────────────────────────────
case "${1:-}" in
  ""|-h|--help) show_help; exit 0 ;;
  init|loop|merge|drop|attach|status|sync|stop) COMMAND="$1"; shift ;;
  -*) die "Missing command: init, loop, merge or drop (see --help)" ;;
  *) die "Unknown command: $1 (see --help)" ;;
esac

command -v jq >/dev/null || die "Missing command: jq"
git rev-parse --git-dir >/dev/null 2>&1 || die "Not a git repository: $(pwd)"

# Main clone or feature worktree: the git dir equals the common dir only in the main clone
GIT_DIR_ABS="$(git rev-parse --path-format=absolute --git-dir)"
GIT_COMMON_ABS="$(git rev-parse --path-format=absolute --git-common-dir)"
MAIN="$(dirname "$GIT_COMMON_ABS")"
REPO="$(basename "$MAIN")"
if [ "$GIT_DIR_ABS" = "$GIT_COMMON_ABS" ]; then IS_WORKTREE=false; else IS_WORKTREE=true; fi

# Settings, lowest priority first: models.env in the ralph repo (model aliases), the main clone's .ralph/.env
# (optional, no secrets), variables already set in the environment. Command-line options win over all of them.
ENV_FILE="$MAIN/.ralph/.env"
_RALPH_PASSED="$(export -p)"
if [ -f "$RALPH_DIR/models.env" ]; then . "$RALPH_DIR/models.env"; fi
if [ -f "$ENV_FILE" ]; then set -a; . "$ENV_FILE"; set +a; fi
eval "$_RALPH_PASSED"

# slug <branch>: lowercase; "/", "_", "." → "-"; other characters dropped
slug() { printf '%s' "$1" | tr 'A-Z' 'a-z' | tr '/_.' '---' | tr -cd 'a-z0-9-'; }

# need_value <option> <value>: options that take a value
need_value() { [ $# -ge 2 ] && [ -n "$2" ] || die "$1 needs a value"; }

# prd <jq filter>: read .ralph/prd.json
prd() { jq -r "$1" .ralph/prd.json; }

# running_pid: the pid in .ralph/loop.pid when that process is alive
running_pid() {
  local pid
  [ -f .ralph/loop.pid ] || return 1
  pid="$(cat .ralph/loop.pid 2>/dev/null)"
  [[ "$pid" =~ ^[0-9]+$ ]] && kill -0 "$pid" 2>/dev/null && echo "$pid"
}

# to_worktree_top <main-clone message>: stop in the main clone, else change to the worktree's top folder
to_worktree_top() {
  [ "$IS_WORKTREE" = true ] || die "$1"
  cd "$(git rev-parse --show-toplevel)"
  WORKTREE="$(pwd)"
  BRANCH="$(git branch --show-current)"
  [ -n "$BRANCH" ] || die "This worktree is on a detached HEAD"
}

# feature_checks <main-clone message> <no-prd message>: the checks loop and merge share
feature_checks() {
  to_worktree_top "$1"
  [ -f .ralph/prd.json ] || die "$2"
  jq empty .ralph/prd.json 2>/dev/null || die ".ralph/prd.json is not valid JSON"
  local prd_branch
  prd_branch="$(prd '.branchName // ""')"
  [ "$prd_branch" = "$BRANCH" ] || die "prd.json is for $prd_branch, but this worktree is on $BRANCH"
}

# ── VM ───────────────────────────────────────────────────────────────────────────
SSH=(ssh -o BatchMode=yes -o ConnectTimeout=5 -o StrictHostKeyChecking=accept-new)

# vm_names: the VM-side names for this feature (needs VM, REPO, BRANCH)
vm_names() {
  SLUG="$(slug "$BRANCH")"
  RELAY="work/$REPO.git"                     # relative to the VM user's home
  VM_WT="work/$REPO-$SLUG"
  SESSION="ralph-$(printf '%s' "$REPO" | tr '.:' '--')-$SLUG"
  REMOTE="ralph-vm-$VM"
  REMOTE_URL="$VM:/home/ubuntu/$RELAY"
}

# vm_state: VM_STATE = the VM's state from multipass (empty when it doesn't exist)
vm_state() {
  command -v multipass >/dev/null || die "Missing command: multipass"
  local out
  out="$(multipass list --format json 2>/dev/null)" || die "multipass list failed (is Multipass running?)"
  VM_STATE="$(jq -r --arg n "$VM" '.list[] | select(.name == $n) | .state' <<<"$out")"
}

# vm_check: the VM exists and runs, and SSH works (uses VM_STATE when set)
vm_check() {
  [ -n "${VM_STATE+x}" ] || vm_state
  [ -n "$VM_STATE" ] || die "VM '$VM' not found (vm/create-vm.sh --name $VM)"
  [ "$VM_STATE" = Running ] || die "VM '$VM' is $VM_STATE (multipass start $VM)"
  "${SSH[@]}" "$VM" true 2>/dev/null || die "Cannot reach $VM over SSH (ssh $VM)"
}

# vm <script>: run in the VM in a login shell (Nix on PATH), from the VM user's home
vm() { "${SSH[@]}" "$VM" "bash -lc $(printf %q "$1")"; }

vm_session_running() { vm "tmux has-session -t $(printf %q "=$SESSION") 2>/dev/null"; }
vm_worktree_exists() { vm "test -e $VM_WT/.git"; }

# vm_ralph_sum: checksum of the VM worktree's .ralph/ (without loop.pid); empty when it has none
vm_ralph_sum() {
  vm "cd $VM_WT/.ralph 2>/dev/null && find . -type f ! -name loop.pid | LC_ALL=C sort | xargs -r sha256sum | sha256sum | cut -d' ' -f1" || true
}

# not_yet <message>: status only reports it (exit 0); attach, sync and stop stop with an error
not_yet() {
  if [ "$COMMAND" = status ]; then echo "$1"; exit 0; fi
  die "$1"
}

# feature_vm: the feature's VM from .ralph/vm (for every command but loop)
feature_vm() {
  [ -s .ralph/vm ] || not_yet "No VM loop for this feature yet. Start one: $SELF loop"
  VM="$(cat .ralph/vm)"
  vm_names
}

# do_sync: VM commits and .ralph/ → this worktree; .vm-sum when the loop has stopped
do_sync() {
  git fetch -q "$REMOTE" "$BRANCH" || die "git fetch $REMOTE $BRANCH failed"
  git merge-base --is-ancestor HEAD FETCH_HEAD \
    || die "This worktree has commits the VM doesn't have. Hand them over with: $SELF loop"
  rsync -a -e "${SSH[*]}" --exclude loop.pid "$VM:$VM_WT/.ralph/" .ralph/
  git merge -q --ff-only FETCH_HEAD
  if vm_session_running; then
    echo "(loop still running; sync again later)"
  else
    vm_ralph_sum > .ralph/.vm-sum
  fi
  echo "Synced from $VM. Last commits:"
  git log --oneline -5 | sed 's/^/  /'
}

# ── init ─────────────────────────────────────────────────────────────────────────
cmd_init() {
  local branch="" plan="" from="HEAD"
  while [[ $# -gt 0 ]]; do
    case $1 in
      --branch) need_value "$@"; branch="$2"; shift 2 ;;
      --plan)   need_value "$@"; plan="$2"; shift 2 ;;
      --from)   need_value "$@"; from="$2"; shift 2 ;;
      *) die "Unknown option for init: $1" ;;
    esac
  done

  [ "$IS_WORKTREE" = false ] || die "Run init from the main clone: $MAIN"
  [ -n "$branch" ] || die "--branch is required"
  [ -n "$plan" ] || die "--plan is required"

  # The plan, relative to the repo root (it may be given relative to the current folder)
  local top prefix
  top="$(git rev-parse --show-toplevel)"
  prefix="$(git rev-parse --show-prefix)"
  case "$plan" in
    "$top"/*) plan="${plan#"$top"/}" ;;
    /*) die "$plan is not in this repository" ;;
    *) plan="$prefix${plan#./}" ;;
  esac
  cd "$top"

  git check-ref-format --branch "$branch" >/dev/null 2>&1 || die "Invalid branch name: $branch"
  local commit
  commit="$(git rev-parse --verify -q "$from^{commit}")" || die "Not a commit: $from"
  ! git show-ref --verify -q "refs/heads/$branch" || die "Branch $branch already exists"
  local worktree
  worktree="$(dirname "$MAIN")/$REPO-$(slug "$branch")"
  [ ! -e "$worktree" ] || die "Folder already exists: $worktree"
  git cat-file -e "$commit:$plan" 2>/dev/null || die "$plan is not committed in $from; commit it first"
  git check-ignore -q --no-index .ralph/prd.json \
    || die ".ralph/ is not ignored by git (echo '.ralph/' >> ~/.config/git/ignore)"

  if ! git worktree add -b "$branch" "$worktree" "$commit"; then
    # A failing post-checkout hook makes the command fail after the worktree is complete
    [ -e "$worktree/.git" ] && [ "$(git -C "$worktree" branch --show-current 2>/dev/null)" = "$branch" ] \
      || die "git worktree add failed"
    echo "Warning: git worktree add reported an error (a post-checkout hook?), but the worktree is ready" >&2
  fi
  mkdir "$worktree/.ralph"
  jq -n --arg project "$REPO" --arg branch "$branch" --arg start "$commit" --arg plan "$plan" \
    '{project: $project, branchName: $branch, startingPoint: $start, reference: $plan,
      description: "", userStories: []}' > "$worktree/.ralph/prd.json"
  printf '# Ralph Progress Log\nStarted: %s\n---\n' "$(date '+%Y-%m-%d %H:%M:%S')" > "$worktree/.ralph/progress.txt"

  echo ""
  echo "Created $worktree on $branch (from $(git rev-parse --short "$commit"))"
  echo "Next:"
  echo "  cd $worktree"
  echo "  then use the prd-json skill to add the stories to .ralph/prd.json"
}

# ── loop ─────────────────────────────────────────────────────────────────────────
cmd_loop() {
  local vm_opt="" max_iterations="" prompt_file="" tool="${RALPH_TOOL:-pi}"
  local provider="" model="${RALPH_CODE_MODEL:-}"
  while [[ $# -gt 0 ]]; do
    case $1 in
      --vm)             need_value "$@"; vm_opt="$2"; shift 2 ;;
      --prompt)         need_value "$@"; prompt_file="$2"; shift 2 ;;
      --max-iterations) need_value "$@"; max_iterations="$2"; shift 2 ;;
      --tool)           need_value "$@"; tool="$2"; shift 2 ;;
      --provider)       need_value "$@"; provider="$2"; shift 2 ;;
      --model)          need_value "$@"; model="$2"; shift 2 ;;
      *) die "Unknown option for loop: $1" ;;
    esac
  done
  [ -z "$max_iterations" ] || [[ "$max_iterations" =~ ^[1-9][0-9]*$ ]] \
    || die "--max-iterations must be a positive integer, got: $max_iterations"
  [[ "$tool" =~ ^(claude|pi)$ ]] || die "--tool must be claude or pi"
  [ -n "$provider" ] || die "--provider is required: anthropic or openrouter"
  [[ "$provider" =~ ^(anthropic|openrouter)$ ]] || die "--provider must be anthropic or openrouter, got: $provider"
  [ "$tool" != pi ] || [ -n "$model" ] \
    || die "Pi needs a model: --model <id|sonnet|opus|haiku> or RALPH_CODE_MODEL (list them: pi --list-models $provider)"
  if [ -n "$prompt_file" ]; then
    [ -f "$prompt_file" ] || die "Prompt file not found: $prompt_file"
    prompt_file="$(cd "$(dirname "$prompt_file")" && pwd)/$(basename "$prompt_file")"
  fi

  feature_checks "This is the main clone. Create a feature worktree ($SELF init)" \
    ".ralph/prd.json not found. Create a feature worktree ($SELF init)"
  local reference pid
  reference="$(prd '.reference // ""')"
  [ -n "$reference" ] && [ -f "$reference" ] || die "Plan $reference not found in this worktree"
  [ -z "$(git status --porcelain)" ] || die "Uncommitted changes. Commit or stash them first"
  if pid="$(running_pid)"; then die "A loop is already running here (pid $pid)"; fi

  local total pending
  total="$(prd '.userStories // [] | length')"
  pending="$(prd '[.userStories // [] | .[] | select((.passes // false) == false)] | length')"
  if [ "$pending" -eq 0 ]; then
    echo "No stories to work on in .ralph/prd.json"
    [ "$total" -gt 0 ] || echo "Add them with the prd-json skill"
    exit 0
  fi

  # The feature's VM: --vm, else .ralph/vm, else ralph
  local feature_vm_name=""
  [ ! -s .ralph/vm ] || feature_vm_name="$(cat .ralph/vm)"
  if [ -n "$vm_opt" ] && [ -n "$feature_vm_name" ] && [ "$vm_opt" != "$feature_vm_name" ]; then
    die "This feature runs in VM '$feature_vm_name'"
  fi
  VM="${vm_opt:-${feature_vm_name:-ralph}}"
  vm_names
  vm_check
  command -v rsync >/dev/null || die "Missing command: rsync"

  local gw
  gw="$(vm "ip -4 route show default | awk '{print \$3; exit}'" 2>/dev/null)" || true
  [ -n "$gw" ] || die "No default gateway in $VM"
  local port key_var
  if [ "$provider" = anthropic ]; then port=4001; key_var=RALPH_ANTHROPIC_KEY; else port=4002; key_var=RALPH_OPENROUTER_KEY; fi
  vm "curl -s -o /dev/null -m 3 http://$gw:$port/" 2>/dev/null \
    || die "API proxy for $provider not reachable at http://$gw:$port from $VM; run vm/proxy.sh with $key_var set"

  local git_name git_email
  git_name="$(git -C "$MAIN" config user.name || true)"
  git_email="$(git -C "$MAIN" config user.email || true)"
  [ -n "$git_name" ] && [ -n "$git_email" ] \
    || die "No git user.name / user.email in $MAIN (git config user.name '<name>'; git config user.email '<email>')"

  ! vm_session_running || die "The loop is already running. Use: $SELF attach, status, stop"

  # Results in the VM that this worktree doesn't have yet: its .ralph/ changed since the last hand-over or sync
  local vm_sum
  vm_sum="$(vm_ralph_sum)"
  if [ -n "$vm_sum" ] && [ "$vm_sum" != "$(cat .ralph/.vm-sum 2>/dev/null)" ]; then
    die "The VM has results you haven't pulled. Run: $SELF sync"
  fi

  # Hand-over: commits through the relay repo, then the VM worktree
  echo "$VM" > .ralph/vm
  vm "mkdir -p work && { test -d $RELAY || git init -q --bare $RELAY; }"
  if git -C "$MAIN" remote get-url "$REMOTE" >/dev/null 2>&1; then
    [ "$(git -C "$MAIN" remote get-url "$REMOTE")" = "$REMOTE_URL" ] || git -C "$MAIN" remote set-url "$REMOTE" "$REMOTE_URL"
  else
    git -C "$MAIN" remote add "$REMOTE" "$REMOTE_URL"
  fi
  git push -q -f "$REMOTE" "$BRANCH:refs/heads/incoming/$BRANCH"
  local b
  b="$(printf %q "$BRANCH")"
  if vm_worktree_exists; then
    vm "cd $VM_WT && test -z \"\$(git status --porcelain)\"" \
      || die "Uncommitted changes in $VM:~/$VM_WT (look with: ssh $VM; or remove the VM copy)"
    vm "cd $VM_WT && git merge-base --is-ancestor HEAD incoming/$b && git merge -q --ff-only incoming/$b" \
      || die "The VM branch has diverged from this worktree"
  else
    vm "git -C $RELAY worktree add -q -B $b ~/$VM_WT incoming/$b"
  fi

  # .ralph/, the ralph repo and the skills; then the agent config files
  rsync -a --delete -e "${SSH[*]}" --exclude .env --exclude vm --exclude .vm-sum --exclude loop.pid \
    .ralph/ "$VM:$VM_WT/.ralph/"
  rsync -a --delete -e "${SSH[*]}" --exclude .git --exclude flowchart --exclude '*.png' --exclude '*.webp' \
    "$RALPH_DIR/" "$VM:ralph/"
  local skills_dir
  if [ "$tool" = claude ]; then skills_dir=".claude/skills"; else skills_dir=".pi/agent/skills"; fi
  vm "mkdir -p $skills_dir"
  rsync -a --delete -e "${SSH[*]}" "$RALPH_DIR/skills/" "$VM:$skills_dir/"
  "$SCRIPT_DIR/sync-config.sh" --vm "$VM" >/dev/null
  vm_ralph_sum > .ralph/.vm-sum

  # The loop's start script: .env entries, git identity, proxy, options
  local args=(--tool "$tool" --provider "$provider")
  [ -z "$model" ] || args+=(--model "$model")
  [ -z "$max_iterations" ] || args+=(--max-iterations "$max_iterations")
  if [ -n "$prompt_file" ]; then
    vm "mkdir -p .ralph-runs"
    rsync -a -e "${SSH[*]}" "$prompt_file" "$VM:.ralph-runs/$SESSION.prompt.md"
    args+=(--prompt "/home/ubuntu/.ralph-runs/$SESSION.prompt.md")
  fi
  local script name names=""
  [ ! -f "$ENV_FILE" ] || names="$(sed -nE 's/^[[:space:]]*(export[[:space:]]+)?([A-Za-z_][A-Za-z0-9_]*)=.*/\2/p' "$ENV_FILE")"
  script="#!/bin/bash"$'\n'"cd ~/$VM_WT || exit 1"$'\n'
  for name in $names CLAUDE_ARGS PI_ARGS; do
    [ -n "${!name+x}" ] && script+="export $name=$(printf %q "${!name}")"$'\n'
  done
  script+="export GIT_AUTHOR_NAME=$(printf %q "$git_name") GIT_AUTHOR_EMAIL=$(printf %q "$git_email")"$'\n'
  script+='export GIT_COMMITTER_NAME="$GIT_AUTHOR_NAME" GIT_COMMITTER_EMAIL="$GIT_AUTHOR_EMAIL"'$'\n'
  script+="export RALPH_PROXY=http://$gw"$'\n'
  script+="${RALPH_SHELL:+$RALPH_SHELL }~/ralph/ralph.sh loop$(printf ' %q' "${args[@]}")"$'\n'
  vm "mkdir -p .ralph-runs && cat > .ralph-runs/$SESSION.sh" <<<"$script"
  vm "tmux new-session -d -s $(printf %q "$SESSION") 'bash -l ~/.ralph-runs/$SESSION.sh'"

  echo "Loop started in $VM (tmux session $SESSION): $tool, $provider${model:+, $model}, $pending of $total stories open"
  echo "Next:"
  echo "  $SELF status      # stories and the end of ralph.log"
  echo "  $SELF attach      # watch it; detach with Ctrl-b d"
  echo "  $SELF sync        # bring the commits and .ralph/ back (when it has finished)"
}

# ── attach, status, sync, stop ───────────────────────────────────────────────────
vm_command_checks() {
  to_worktree_top "This is the main clone. Run this in a feature worktree"
  feature_vm
  vm_check
}

cmd_attach() {
  [ $# -eq 0 ] || die "Unknown option for attach: $1"
  vm_command_checks
  vm_session_running || die "No loop running. See: $SELF status"
  exec ssh -t "$VM" "tmux attach -t $(printf %q "=$SESSION")"
}

cmd_status() {
  [ $# -eq 0 ] || die "Unknown option for status: $1"
  vm_command_checks
  vm_worktree_exists || not_yet "No VM worktree yet. Start one: $SELF loop"
  if vm_session_running; then echo "Loop: running ($VM, tmux session $SESSION)"; else echo "Loop: not running ($VM)"; fi
  echo ""
  vm "cat $VM_WT/.ralph/prd.json" 2>/dev/null \
    | jq -r '.userStories // [] | .[] | "\(if .passes == true then "✔" else "·" end) \(.id) \(.title)"' \
    || echo "(no prd.json in the VM)"
  echo ""
  echo "ralph.log (last 15 lines):"
  vm "tail -n 15 $VM_WT/.ralph/ralph.log" 2>/dev/null || echo "(no ralph.log yet)"
}

cmd_sync() {
  [ $# -eq 0 ] || die "Unknown option for sync: $1"
  vm_command_checks
  vm_worktree_exists || die "No VM worktree yet. Start one: $SELF loop"
  do_sync
}

cmd_stop() {
  [ $# -eq 0 ] || die "Unknown option for stop: $1"
  vm_command_checks
  vm_session_running || die "No loop running"
  vm "tmux kill-session -t $(printf %q "=$SESSION")"
  echo "Stopped the loop in $VM. Bring its results back with: $SELF sync"
}

# ── merge, drop ──────────────────────────────────────────────────────────────────
# unpushed_commits: UPSTREAM (empty without one) and UNPUSHED (the commits that are not pushed, one line each)
unpushed_commits() {
  UPSTREAM="$(git rev-parse --abbrev-ref --symbolic-full-name '@{u}' 2>/dev/null)" || UPSTREAM=""
  if [ -n "$UPSTREAM" ]; then
    UNPUSHED="$(git log --oneline '@{u}..HEAD')"
    return
  fi
  local start
  start="$(prd '.startingPoint // ""')"
  if [ -n "$start" ] && git rev-parse --verify -q "$start^{commit}" >/dev/null; then
    UNPUSHED="$(git log --oneline "$start..HEAD")"
  else  # commits not on any other local branch
    UNPUSHED="$(git log --oneline HEAD --not $(git for-each-ref --format='%(refname)' refs/heads | grep -vxF "refs/heads/$BRANCH"))"
  fi
}

# finish <merge|drop> [--yes]: both remove the worktree and the branch and the VM copy; merge (after the PR is merged)
# first archives .ralph/, drop archives nothing and also removes commits that are not pushed and uncommitted changes
finish() {
  local mode="$1" yes=false
  shift
  while [[ $# -gt 0 ]]; do
    case $1 in
      --yes) yes=true; shift ;;
      *) die "Unknown option for $mode: $1" ;;
    esac
  done

  feature_checks "Run $mode from the feature worktree" ".ralph/prd.json not found. Not a Ralph feature worktree"
  local changes pid
  changes="$(git status --short)"
  [ "$mode" = drop ] || [ -z "$changes" ] || die "Uncommitted changes in $WORKTREE"
  if pid="$(running_pid)"; then die "A loop is running here (pid $pid)"; fi

  # The VM copy: VM gone → skip it; VM stopped → stop; loop running → stop; merge syncs first
  local vm_copy=false
  if [ -s .ralph/vm ]; then
    VM="$(cat .ralph/vm)"
    vm_names
    vm_state
    if [ -n "$VM_STATE" ]; then
      vm_check
      ! vm_session_running || die "The loop is running in $VM. Stop it first: $SELF stop"
      if vm_worktree_exists; then
        vm_copy=true
        if [ "$mode" = merge ]; then do_sync; echo ""; fi
      fi
    fi
  fi

  unpushed_commits
  if [ "$mode" = merge ] && { [ -z "$UPSTREAM" ] || [ -n "$UNPUSHED" ]; }; then
    die "$BRANCH has commits that are not pushed"
  fi

  local archive="" f files=()
  if [ "$mode" = merge ]; then
    archive="$MAIN/.ralph/archive/$(date +%F)-$(slug "$BRANCH")"
    [ ! -e "$archive" ] || die "Already exists: $archive"
    for f in prd.json progress.txt ralph.log; do [ -f ".ralph/$f" ] && files+=(".ralph/$f"); done
    echo "Archive into $archive:"
    for f in "${files[@]}"; do echo "  $f"; done
  fi
  echo "Remove:"
  echo "  worktree $WORKTREE (with .ralph/)"
  echo "  branch   $BRANCH"
  if [ "$vm_copy" = true ]; then echo "  VM copy  $VM:~/$VM_WT (branches $BRANCH, incoming/$BRANCH)"; fi
  if [ "$mode" = drop ]; then
    if [ -n "$UNPUSHED" ]; then
      echo "Commits that are not pushed (lost):"
      echo "$UNPUSHED" | sed 's/^/  /'
    fi
    if [ -n "$changes" ]; then
      echo "Uncommitted changes (lost):"
      echo "$changes" | sed 's/^/  /'
    fi
  fi
  echo ""
  local question
  if [ "$mode" = merge ]; then
    echo "Run merge only after the PR for $BRANCH has been merged."
    question="Archive and remove $BRANCH?"
  else
    question="Drop $BRANCH? Nothing is archived."
  fi
  if [ "$yes" = false ]; then
    local answer=""
    read -r -p "$question [y/N] " answer || true
    [[ "$answer" =~ ^[Yy]([Ee][Ss])?$ ]] || { echo "Nothing changed."; exit 0; }
  fi

  if [ "$mode" = merge ]; then
    mkdir -p "$archive"
    [ ${#files[@]} -eq 0 ] || cp "${files[@]}" "$archive"/
  fi

  if [ "$vm_copy" = true ]; then
    local b others
    b="$(printf %q "$BRANCH")"
    vm "git -C $RELAY worktree remove --force ~/$VM_WT && git -C $RELAY branch -q -D $b incoming/$b"
    # The remote stays while another worktree in the VM uses the relay repo (the bare repo itself is listed first)
    others="$(vm "git -C $RELAY worktree list --porcelain | grep -c '^worktree '" || echo 1)"
    if [ "$((others - 1))" -le 0 ] && git -C "$MAIN" remote get-url "$REMOTE" >/dev/null 2>&1; then
      git -C "$MAIN" remote remove "$REMOTE"
    fi
    vm "rm -f .ralph-runs/$SESSION.sh .ralph-runs/$SESSION.prompt.md"
  else
    echo "No VM copy to remove"
  fi

  cd "$MAIN"
  git worktree remove --force "$WORKTREE"     # --force: .ralph/ is untracked (and, for drop, any changes)
  git branch -D "$BRANCH"

  echo ""
  if [ "$mode" = merge ]; then
    echo "Archived into $archive"
    echo "Next:"
    echo "  cd $MAIN"
    echo "  git pull"
  else
    echo "Dropped $BRANCH"
    [ -z "$UPSTREAM" ] || echo "The branch on the remote stays: $UPSTREAM"
    echo "Next:"
    echo "  cd $MAIN"
  fi
}

cmd_merge() { finish merge "$@"; }
cmd_drop() { finish drop "$@"; }

"cmd_$COMMAND" "$@"
