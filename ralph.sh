#!/bin/bash
# Ralph Wiggum - Long-running AI agent loop
# Usage: ralph.sh [--prompt <file>] [--max-iterations <n>] [--tool amp|cursor|pi|claude]
#                 [--provider anthropic|openrouter] [--model <id>]

set -e

# The ralph repo: this script's real location, also when run through a symlink (e.g. one in a PATH folder)
_src="${BASH_SOURCE[0]}"
while [ -L "$_src" ]; do
  _dir="$(cd "$(dirname "$_src")" && pwd)"; _src="$(readlink "$_src")"
  case "$_src" in /*) ;; *) _src="$_dir/$_src" ;; esac
done
SCRIPT_DIR="$(cd "$(dirname "$_src")" && pwd)"

# Settings, lowest priority first: models.env in the ralph repo (model aliases), the project's .ralph/.env
# (optional, no secrets), variables already set in the environment. Command-line options win over all of them.
# In the VM there is no .ralph/.env: ralph-vm.sh passes its entries as environment variables instead.
_RALPH_PASSED="$(export -p)"
if [ -f "$SCRIPT_DIR/models.env" ]; then . "$SCRIPT_DIR/models.env"; fi
if [ -f .ralph/.env ]; then set -a; . .ralph/.env; set +a; fi
eval "$_RALPH_PASSED"

# Defaults
MAX_ITERATIONS=10
PROMPT_FILE=""
TOOL="${RALPH_TOOL:-amp}"
PROVIDER="${RALPH_PROVIDER:-anthropic}"
MODEL="${RALPH_CODE_MODEL:-}"            # empty = the tool's own default; opus, sonnet, haiku = aliases (below)
DEFAULT_PROMPT="Use the /ralph skill to execute the ralph workflow exactly ONCE"

# model_id <provider> <model>: an alias with a RALPH_MODEL_<PROVIDER>_<ALIAS> entry (models.env) → that model ID;
# anything else unchanged
model_id() {
  local var
  var="RALPH_MODEL_$(echo "$1_$2" | tr 'a-z-' 'A-Z_')"
  if [[ "$var" =~ ^[A-Z0-9_]+$ ]] && [ -n "${!var:-}" ]; then echo "${!var}"; else echo "$2"; fi
}

# Help function
show_help() {
  cat << EOF
Ralph Wiggum - Long-running AI agent loop

Usage: ralph.sh [OPTIONS]

Options:
  --prompt <file>         Path to prompt file (optional, uses /ralph skill by default)
  --max-iterations <n>    Maximum number of iterations (default: 10)
  --tool <tool>           CLI tool to use: amp, cursor, pi or claude (default: amp, or \$RALPH_TOOL)
  --provider <provider>   anthropic or openrouter, for pi/claude through the VM proxy (default: anthropic,
                          or \$RALPH_PROVIDER)
  --model <id>            Coding-loop model for pi/claude: an alias from models.env (opus, sonnet, haiku, ...)
                          or a provider model ID (default: \$RALPH_CODE_MODEL, else the tool's default)
  -h, --help              Show this help message and exit

Run from your project root (the folder with .ralph/prd.json); ralph.sh may live anywhere.
Settings: .ralph/.env in the project (see .env.sample in the ralph repo). No secrets.
Model aliases: models.env in the ralph repo.

Examples:
  ralph.sh                                    # Run with defaults (amp tool, default prompt, 10 iterations)
  ralph.sh --tool cursor                      # Use Cursor CLI instead of amp
  ralph.sh --tool claude                      # Use Claude Code (headless)
  ralph.sh --tool pi --model sonnet           # Use Pi with Sonnet
  ralph.sh --max-iterations 5                 # Run max 5 iterations
  ralph.sh --prompt custom.md                 # Use custom prompt file
  ralph.sh --prompt /path/to/file.md --max-iterations 20
EOF
}

# Parse named flags
while [[ $# -gt 0 ]]; do
  case $1 in
    -h|--help)
      show_help
      exit 0
      ;;
    --prompt)
      PROMPT_FILE="$2"
      shift 2
      ;;
    --max-iterations)
      MAX_ITERATIONS="$2"
      shift 2
      ;;
    --tool)
      TOOL="$2"
      shift 2
      ;;
    --provider)
      PROVIDER="$2"
      shift 2
      ;;
    --model)
      MODEL="$2"
      shift 2
      ;;
    *)
      echo "Error: Unknown option: $1" >&2
      exit 1
      ;;
  esac
done

# Validate max-iterations is a positive integer
if ! [[ "$MAX_ITERATIONS" =~ ^[1-9][0-9]*$ ]]; then
  echo "Error: --max-iterations must be a positive integer, got: $MAX_ITERATIONS" >&2
  exit 1
fi

# Validate tool value
if [[ ! "$TOOL" =~ ^(amp|cursor|pi|claude)$ ]]; then
  echo "Error: --tool must be 'amp', 'cursor', 'pi' or 'claude', got: $TOOL" >&2
  exit 1
fi

# Validate provider value
if [[ ! "$PROVIDER" =~ ^(anthropic|openrouter)$ ]]; then
  echo "Error: --provider must be 'anthropic' or 'openrouter', got: $PROVIDER" >&2
  exit 1
fi

# Validate prompt file exists (only if explicitly provided)
if [[ -n "$PROMPT_FILE" ]] && [ ! -f "$PROMPT_FILE" ]; then
  echo "Error: Prompt file not found: $PROMPT_FILE" >&2
  exit 1
fi

# In the VM, LLM calls go through the host proxy, which adds the real key; the VM only has the dummy "via-proxy".
# RALPH_PROXY (e.g. http://192.168.252.1) is set by ralph-vm.sh; on a plain host nothing changes.
if [ -n "${RALPH_PROXY:-}" ]; then
  unset CLAUDE_CODE_OAUTH_TOKEN ANTHROPIC_AUTH_TOKEN
  if [ "$PROVIDER" = anthropic ]; then
    export ANTHROPIC_BASE_URL="$RALPH_PROXY:4001" ANTHROPIC_API_KEY=via-proxy
  else  # OpenRouter's Anthropic-compatible API: base URL ends in /api (no /v1), Bearer token, empty API key
    export ANTHROPIC_BASE_URL="$RALPH_PROXY:4002/api" ANTHROPIC_AUTH_TOKEN=via-proxy ANTHROPIC_API_KEY=""
    # Claude Code's own aliases (also used for background tasks) → OpenRouter IDs from models.env, unless already set
    for _a in OPUS SONNET HAIKU; do
      _var="ANTHROPIC_DEFAULT_${_a}_MODEL"; _id="RALPH_MODEL_OPENROUTER_$_a"
      [ -n "${!_var:-}" ] || [ -z "${!_id:-}" ] || export "$_var=${!_id}"
    done
  fi
  PI_ARGS="--provider $PROVIDER ${PI_ARGS:-}"    # Pi's built-in providers, routed to the proxy by ~/.pi/agent/models.json
  if [ "$TOOL" = pi ] && [ -z "$MODEL" ]; then   # Pi's --provider requires --model
    echo "Error: Pi needs a model: --model <id|sonnet|opus|haiku> or RALPH_CODE_MODEL (list them: pi --list-models $PROVIDER)" >&2
    exit 1
  fi
fi
MODEL_ARGS=()
if [ -n "$MODEL" ]; then
  [ -f "$SCRIPT_DIR/models.env" ] || echo "Warning: $SCRIPT_DIR/models.env not found; model aliases are not translated" >&2
  MODEL_ARGS=(--model "$(model_id "$PROVIDER" "$MODEL")")
fi

# Determine the prompt to use
if [[ -n "$PROMPT_FILE" ]]; then
  PROMPT_CONTENT=$(cat "$PROMPT_FILE")
  echo "Using prompt file: $PROMPT_FILE"
else
  PROMPT_CONTENT="$DEFAULT_PROMPT"
  echo "Using /ralph skill"
fi

# Check for .ralph/prd.json
if [ ! -f ".ralph/prd.json" ]; then
  echo "Error: .ralph/prd.json not found. Run from your project root where .ralph/prd.json lives." >&2
  exit 1
fi

echo "Starting Ralph - Max iterations: $MAX_ITERATIONS"

for i in $(seq 1 $MAX_ITERATIONS); do
  echo ""
  echo "═══════════════════════════════════════════════════════"
  echo "  Ralph Iteration $i of $MAX_ITERATIONS"
  echo "═══════════════════════════════════════════════════════"

  # Run the specified tool
  if [[ "$TOOL" == "amp" ]]; then
    OUTPUT=$(echo "$PROMPT_CONTENT" | amp --dangerously-allow-all 2>&1 | tee /dev/stderr) || true
  elif [[ "$TOOL" == "cursor" ]]; then
    # --sandbox enabled: restricts file access to workspace only
    # --workspace: explicitly sets workspace to current directory
    # -f: auto-approve commands (within sandbox restrictions)
    OUTPUT=$(agent -p -f --sandbox enabled --approve-mcps --workspace "$(pwd)" --model "opus-4.5-thinking" "$PROMPT_CONTENT" 2>&1 | tee /dev/stderr) || true
  elif [[ "$TOOL" == "pi" ]]; then
    # -p: print mode (run the prompt, print the answer, exit); stdin closed so it never waits for input
    OUTPUT=$(pi ${PI_ARGS:-} "${MODEL_ARGS[@]}" -p "$PROMPT_CONTENT" < /dev/null 2>&1 | tee /dev/stderr) || true
  elif [[ "$TOOL" == "claude" ]]; then
    # -p: headless; --dangerously-skip-permissions: no permission prompts (meant for the isolated VM)
    OUTPUT=$(claude -p --dangerously-skip-permissions "${MODEL_ARGS[@]}" ${CLAUDE_ARGS:-} "$PROMPT_CONTENT" < /dev/null 2>&1 | tee /dev/stderr) || true
  fi

  # Check for completion signal
  if echo "$OUTPUT" | grep -q "<promise>COMPLETE</promise>"; then
    echo ""
    echo "Ralph completed all tasks!"
    echo "Completed at iteration $i of $MAX_ITERATIONS"
    exit 0
  fi

  echo "Iteration $i complete. Continuing..."
  sleep 2
done

echo ""
echo "Ralph reached max iterations ($MAX_ITERATIONS) without completing all tasks."
echo "Check .ralph/progress.txt for status."
exit 1
