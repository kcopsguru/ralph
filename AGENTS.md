# Ralph Agent Instructions

## Overview

Ralph is an autonomous AI agent loop that runs a coding agent (Claude Code or Pi) repeatedly until all PRD items are complete. Each iteration is a fresh agent instance with clean context. Each feature lives in its own git worktree, created and removed by the scripts.

## Commands

**Using the /ralph skill (recommended for single iterations):**

Within a Claude Code or Pi session in the feature worktree:
```
Use the /ralph skill to execute the ralph workflow exactly once
```

**Using ralph.sh (automated multi-iteration loop):**

```bash
ralph.sh init --branch <name> --plan <file> [--from <commit>]   # main clone: creates ../<repo>-<slug> with .ralph/
ralph.sh loop [OPTIONS]                                          # feature worktree: the agent loop
#   --prompt <file>         Path to prompt file (optional, uses /ralph skill by default)
#   --max-iterations <n>    Maximum iterations (default: 10)
#   --tool <tool>           claude or pi (default: pi, or $RALPH_TOOL)
#   --provider <provider>   anthropic or openrouter, through the VM proxy (default: anthropic)
#   --model <id>            Coding-loop model: an alias from models.env or a provider model ID
#                           (default: $RALPH_CODE_MODEL, else the tool's default)
ralph.sh merge [--yes]                                           # feature worktree, after the PR is merged:
                                                                 # archive .ralph/, remove the worktree and branch
ralph.sh drop [--yes]                                            # feature worktree: throw it away (no archive)
ralph.sh -h                                                      # help
```

**Using vm/ralph-vm.sh (the loop in a Multipass VM):** the same `init`, `loop [--vm <name>]`, `merge` and `drop`, plus
`status`, `attach`, `sync` and `stop` for the feature's VM loop. See `vm/README.md`.

**Flowchart dev commands:**

```bash
# Run the flowchart dev server
cd flowchart && npm run dev

# Build the flowchart
cd flowchart && npm run build
```

## Key Files

- `ralph.sh` - Commands `init`, `loop`, `merge`, `drop`; the loop spawns a fresh agent per iteration (loads `models.env` from this repo and the main clone's `.ralph/.env`)
- `vm/ralph-vm.sh` - The same commands with the loop in a Multipass VM, plus `status`, `attach`, `sync`, `stop`
- `models.env` - Model aliases (`RALPH_MODEL_<PROVIDER>_<ALIAS>`) for `--model` and `RALPH_CODE_MODEL`
- `skills/ralph/SKILL.md` - The `/ralph` skill for executing the workflow within AI chat
- `prd.json.example` - Example PRD format
- `flowchart/` - Interactive React Flow diagram explaining how Ralph works

## Flowchart

The `flowchart/` directory contains an interactive visualization built with React Flow. It's designed for presentations - click through to reveal each step with animations.

To run locally:
```bash
cd flowchart
npm install
npm run dev
```

## Patterns

- Each iteration spawns a fresh agent instance with clean context
- Memory persists via git history, `.ralph/progress.txt`, and `.ralph/prd.json` (in the feature worktree; the main clone's `.ralph/` holds only `.env` and `archive/`)
- Stories should be small enough to complete in one context window
- Always update AGENTS.md with discovered patterns for future iterations

## Code Review Step

After Ralph completes all stories, run `/code-review` to validate the implementation:

1. **Manual review** - Reviews `git diff <startingPoint>...HEAD` (from `.ralph/prd.json`) against PRD requirements.
2. **Issue identification** - Categorizes as: Requirements Deviations or Code Quality Issues.
3. **Interactive confirmation** - User confirms, modifies, or dismisses each issue.
4. **Fix stories added** - Confirmed issues become new stories in `.ralph/prd.json` with `[FIX]` or `[QUALITY]` prefixes.

The review cycle repeats until no issues are found:
- Run `/code-review`
- If issues found → Run Ralph to fix → Review again
- If no issues → Feature is ready for a PR; after it is merged, `ralph.sh merge`
