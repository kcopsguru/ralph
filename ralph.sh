#!/bin/bash
# Ralph Wiggum - Long-running AI agent loop, one git worktree per feature
# Usage: ralph.sh init --branch <name> --plan <file> [--from <commit>]
#        ralph.sh loop [--prompt <file>] [--max-iterations <n>] [--tool claude|pi]
#                      [--provider anthropic|openrouter] [--model <id>]
#        ralph.sh merge [--yes]
#        ralph.sh drop [--yes]

set -e

# The ralph repo: this script's real location, also when run through a symlink (e.g. one in a PATH folder)
_src="${BASH_SOURCE[0]}"
while [ -L "$_src" ]; do
  _dir="$(cd "$(dirname "$_src")" && pwd)"; _src="$(readlink "$_src")"
  case "$_src" in /*) ;; *) _src="$_dir/$_src" ;; esac
done
SCRIPT_DIR="$(cd "$(dirname "$_src")" && pwd)"

die() { echo "Error: $*" >&2; exit 1; }

show_help() {
  cat << EOF
Ralph Wiggum - Long-running AI agent loop, one git worktree per feature

Usage: ralph.sh <command> [options]

Commands:
  init --branch <name> --plan <file> [--from <commit>]
        Run in the main clone. Creates the branch and its worktree next to the main clone
        (<parent>/<repo>-<branch slug>) with .ralph/prd.json (no stories yet) and .ralph/progress.txt.
        <file>: the plan (PRD markdown), committed in <commit> (default: HEAD).
  loop [options]
        Run in the feature worktree. Runs the agent once per iteration until all stories pass.
        Output is also appended to .ralph/ralph.log.
          --prompt <file>         Prompt file (default: the /ralph skill)
          --max-iterations <n>    Maximum number of iterations (default: 10)
          --tool <tool>           claude or pi (default: pi, or \$RALPH_TOOL)
          --provider <provider>   anthropic or openrouter, through the VM proxy (default: anthropic,
                                  or \$RALPH_PROVIDER)
          --model <id>            Coding-loop model: an alias from models.env (opus, sonnet, haiku, ...)
                                  or a provider model ID (default: \$RALPH_CODE_MODEL, else the tool's default)
  merge [--yes]
        Run in the feature worktree after its PR is merged. Archives .ralph/ into the main clone's
        .ralph/archive/<date>-<slug>/, then removes the worktree and the branch.
          --yes                   Don't ask for confirmation
  drop [--yes]
        Run in the feature worktree to throw the feature away: removes the worktree and the branch,
        also with commits that are not pushed and uncommitted changes. Nothing is archived; a branch
        already pushed stays on the remote.
          --yes                   Don't ask for confirmation

  -h, --help                      Show this help message and exit

Settings: the main clone's .ralph/.env, for every command and worktree (see .env.sample in the ralph repo).
No secrets. Model aliases: models.env in the ralph repo.

Workflow:
  ralph.sh init --branch ralph/demo --plan docs/prd-demo.md     # in the main clone
  cd ../<repo>-ralph-demo                                       # then the prd-json skill fills in the stories
  ralph.sh loop --tool claude
  git push -u origin ralph/demo && gh pr create --fill
  ralph.sh merge                                                # after the PR is merged
EOF
}

# ── Command ──────────────────────────────────────────────────────────────────────
case "${1:-}" in
  ""|-h|--help) show_help; exit 0 ;;
  init|loop|merge|drop) COMMAND="$1"; shift ;;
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
REPO="${REPO%.git}"
if [ "$GIT_DIR_ABS" = "$GIT_COMMON_ABS" ]; then IS_WORKTREE=false; else IS_WORKTREE=true; fi

# Settings, lowest priority first: models.env in the ralph repo (model aliases), the main clone's .ralph/.env
# (optional, no secrets), variables already set in the environment. Command-line options win over all of them.
# In the VM there is no .ralph/.env: ralph-vm.sh passes its entries as environment variables instead.
_RALPH_PASSED="$(export -p)"
if [ -f "$SCRIPT_DIR/models.env" ]; then . "$SCRIPT_DIR/models.env"; fi
if [ -f "$MAIN/.ralph/.env" ]; then set -a; . "$MAIN/.ralph/.env"; set +a; fi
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

# feature_checks <main-clone message>: the checks loop and merge share, from the worktree's top folder
feature_checks() {
  [ "$IS_WORKTREE" = true ] || die "$1"
  cd "$(git rev-parse --show-toplevel)"
  WORKTREE="$(pwd)"
  [ -f .ralph/prd.json ] || die "$2"
  jq empty .ralph/prd.json 2>/dev/null || die ".ralph/prd.json is not valid JSON"
  BRANCH="$(git branch --show-current)"
  PRD_BRANCH="$(prd '.branchName // ""')"
  [ "$PRD_BRANCH" = "$BRANCH" ] || die "prd.json is for $PRD_BRANCH, but this worktree is on ${BRANCH:-a detached HEAD}"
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
  local max_iterations=10 prompt_file="" tool="${RALPH_TOOL:-pi}" provider="${RALPH_PROVIDER:-anthropic}"
  local model="${RALPH_CODE_MODEL:-}"    # empty = the tool's own default; opus, sonnet, haiku = aliases (models.env)
  local default_prompt="Use the /ralph skill to execute the ralph workflow exactly ONCE"
  while [[ $# -gt 0 ]]; do
    case $1 in
      --prompt)         need_value "$@"; prompt_file="$2"; shift 2 ;;
      --max-iterations) need_value "$@"; max_iterations="$2"; shift 2 ;;
      --tool)           need_value "$@"; tool="$2"; shift 2 ;;
      --provider)       need_value "$@"; provider="$2"; shift 2 ;;
      --model)          need_value "$@"; model="$2"; shift 2 ;;
      *) die "Unknown option for loop: $1" ;;
    esac
  done

  [[ "$max_iterations" =~ ^[1-9][0-9]*$ ]] || die "--max-iterations must be a positive integer, got: $max_iterations"
  [[ "$tool" =~ ^(claude|pi)$ ]] || die "--tool must be claude or pi"
  [[ "$provider" =~ ^(anthropic|openrouter)$ ]] || die "--provider must be anthropic or openrouter, got: $provider"
  # The prompt file, before changing to the worktree's top folder
  if [ -n "$prompt_file" ]; then
    [ -f "$prompt_file" ] || die "Prompt file not found: $prompt_file"
    prompt_file="$(cd "$(dirname "$prompt_file")" && pwd)/$(basename "$prompt_file")"
  fi

  feature_checks "This is the main clone. Create a feature worktree (ralph.sh init)" \
    ".ralph/prd.json not found. Create a feature worktree (ralph.sh init)"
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

  # In the VM, LLM calls go through the host proxy, which adds the real key; the VM only has the dummy "via-proxy".
  # RALPH_PROXY (e.g. http://192.168.252.1) is set by ralph-vm.sh; on a plain host nothing changes.
  if [ -n "${RALPH_PROXY:-}" ]; then
    unset CLAUDE_CODE_OAUTH_TOKEN ANTHROPIC_AUTH_TOKEN
    if [ "$provider" = anthropic ]; then
      export ANTHROPIC_BASE_URL="$RALPH_PROXY:4001" ANTHROPIC_API_KEY=via-proxy
    else  # OpenRouter's Anthropic-compatible API: base URL ends in /api (no /v1), Bearer token, empty API key
      export ANTHROPIC_BASE_URL="$RALPH_PROXY:4002/api" ANTHROPIC_AUTH_TOKEN=via-proxy ANTHROPIC_API_KEY=""
      # Claude Code's own aliases (also used for background tasks) → OpenRouter IDs from models.env, unless already set
      local _a _var _id
      for _a in OPUS SONNET HAIKU; do
        _var="ANTHROPIC_DEFAULT_${_a}_MODEL"; _id="RALPH_MODEL_OPENROUTER_$_a"
        [ -n "${!_var:-}" ] || [ -z "${!_id:-}" ] || export "$_var=${!_id}"
      done
    fi
    PI_ARGS="--provider $provider ${PI_ARGS:-}"   # Pi's built-in providers, routed to the proxy by ~/.pi/agent/models.json
    if [ "$tool" = pi ] && [ -z "$model" ]; then  # Pi's --provider requires --model
      die "Pi needs a model: --model <id|sonnet|opus|haiku> or RALPH_CODE_MODEL (list them: pi --list-models $provider)"
    fi
  fi
  local model_args=()
  if [ -n "$model" ]; then
    [ -f "$SCRIPT_DIR/models.env" ] || echo "Warning: $SCRIPT_DIR/models.env not found; model aliases are not translated" >&2
    model_args=(--model "$(model_id "$provider" "$model")")
  fi

  # From here on: the pid file, and all output also appended to .ralph/ralph.log
  echo $$ > .ralph/loop.pid
  trap 'rm -f .ralph/loop.pid' EXIT
  trap 'exit 129' HUP
  trap 'exit 130' INT
  trap 'exit 143' TERM
  exec > >(tee -a .ralph/ralph.log) 2>&1
  echo ""
  echo "════ ralph.sh loop: $(date '+%Y-%m-%d %H:%M:%S'), $BRANCH, $tool${model:+ $model}, $pending of $total stories open ════"

  local prompt_content
  if [ -n "$prompt_file" ]; then
    prompt_content="$(cat "$prompt_file")"
    echo "Using prompt file: $prompt_file"
  else
    prompt_content="$default_prompt"
    echo "Using /ralph skill"
  fi
  echo "Starting Ralph - Max iterations: $max_iterations"

  local i output
  for i in $(seq 1 "$max_iterations"); do
    echo ""
    echo "═══════════════════════════════════════════════════════"
    echo "  Ralph Iteration $i of $max_iterations"
    echo "═══════════════════════════════════════════════════════"

    if [ "$tool" = pi ]; then
      # -p: print mode (run the prompt, print the answer, exit); stdin closed so it never waits for input
      output=$(pi ${PI_ARGS:-} "${model_args[@]}" -p "$prompt_content" < /dev/null 2>&1 | tee /dev/stderr) || true
    else
      # -p: headless; --dangerously-skip-permissions: no permission prompts (meant for the isolated VM)
      output=$(claude -p --dangerously-skip-permissions "${model_args[@]}" ${CLAUDE_ARGS:-} "$prompt_content" < /dev/null 2>&1 | tee /dev/stderr) || true
    fi

    if echo "$output" | grep -q "<promise>COMPLETE</promise>"; then
      echo ""
      echo "Ralph completed all tasks!"
      echo "Completed at iteration $i of $max_iterations"
      exit 0
    fi

    echo "Iteration $i complete. Continuing..."
    sleep 2
  done

  echo ""
  echo "Ralph reached max iterations ($max_iterations) without completing all tasks."
  echo "Check .ralph/progress.txt for status."
  exit 1
}

# model_id <provider> <model>: an alias with a RALPH_MODEL_<PROVIDER>_<ALIAS> entry (models.env) → that model ID;
# anything else unchanged
model_id() {
  local var
  var="RALPH_MODEL_$(echo "$1_$2" | tr 'a-z-' 'A-Z_')"
  if [[ "$var" =~ ^[A-Z0-9_]+$ ]] && [ -n "${!var:-}" ]; then echo "${!var}"; else echo "$2"; fi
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

# finish <merge|drop> [--yes]: both remove the worktree and the branch; merge (after the PR is merged)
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
