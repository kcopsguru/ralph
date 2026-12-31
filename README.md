# Ralph

![Ralph](ralph.webp)

Ralph is an autonomous AI agent loop that runs a coding agent ([Claude Code](https://claude.com/claude-code) or
Pi) repeatedly until all PRD items are complete. Each iteration is a fresh agent
instance with clean context. Memory persists via git history, `.ralph/progress.txt`, and `.ralph/prd.json`.

Each feature lives in its own git worktree, which `ralph.sh` creates and removes. The loop runs on the host
(`ralph.sh`) or in a Multipass VM (`vm/ralph-vm.sh`, see [vm/README.md](vm/README.md)).

Based on [Geoffrey Huntley's Ralph pattern](https://ghuntley.com/ralph/).

[Read my in-depth article on how I use Ralph](https://x.com/ryancarson/status/2008548371712135632)

## Prerequisites

- [Claude Code](https://claude.com/claude-code) (`claude`) or Pi (`pi`)
  installed and authenticated
- `jq` installed (`brew install jq` on macOS)
- A git repository for your project

## Setup

### Put the scripts on your PATH

Clone the repo once and put it and its `vm/` folder on your `PATH` (or symlink `ralph.sh` and `vm/ralph-vm.sh` into a
folder on your `PATH`):

```bash
git clone git@github.com:kcopsguru/ralph.git ~/src/agent/ralph
echo 'export PATH="$HOME/src/agent/ralph:$HOME/src/agent/ralph/vm:$PATH"' >> ~/.zshrc
```

The scripts read `models.env` from the ralph repo and `.ralph/` from your project. Nothing is copied into your
project.

### Install the skills

`ralph.sh loop` uses the `/ralph` skill by default. Install the skills by hand into your agent's global skills folder
or the project's skills folder, e.g. for Claude Code:

```bash
mkdir -p ~/.claude/skills && cp -r ~/src/agent/ralph/skills/* ~/.claude/skills/
```

Without them, the agent can't find `/ralph` and the iterations do nothing. `ralph-vm.sh loop` installs the skills in
the VM itself.

### Ignore `.ralph/` in git

`init` stops unless `.ralph/` is ignored. Ignore it in every repo:

```bash
echo '.ralph/' >> ~/.config/git/ignore
```

### Project settings (optional)

Defaults for the loop options go in the main clone's `.ralph/.env` (settings only, never secrets). Every command reads
it, from any of the project's worktrees. Start from `.env.sample` in this repo:

```bash
mkdir -p .ralph && cp ~/src/agent/ralph/.env.sample .ralph/.env
```

## Workflow

```
commit the plan (PRD markdown) in the main clone
ralph.sh init --branch ralph/demo --plan docs/prd-demo.md     # main clone → creates ../<repo>-ralph-demo
cd ../<repo>-ralph-demo
prd-json skill                                                # fills in the stories of .ralph/prd.json
ralph.sh loop --tool claude                                   # or: ralph-vm.sh loop (in the VM)
review → /code-review → fix stories? → loop again
git push -u origin ralph/demo && gh pr create --fill
PR comments → changes in the worktree: by hand, or new stories + loop → push
PR merged → ralph.sh merge                                    # archive into the main clone, remove the worktree
```

A feature you drop: `ralph.sh drop` (removes it with all its work and archives nothing; also undoes `init`).

### 1. Create a PRD

Use the PRD skill to generate a detailed requirements document:

```
Load the prd skill and create a PRD for [your feature description]
```

Answer the clarifying questions. The skill saves output to `tasks/prd-[feature-name].md`. Move it where you keep plans
(e.g. `docs/`) and commit it: `init` needs the plan in the commit the branch starts from.

### 2. Create the feature worktree

In the main clone:

```bash
ralph.sh init --branch ralph/task-status --plan docs/prd-task-status.md [--from <commit>]
```

This creates the branch from `--from` (default `HEAD`) and its worktree next to the main clone,
`<parent>/<repo>-<branch slug>` (e.g. `~/src/project-ralph-task-status`), with `.ralph/prd.json` (no stories yet) and
`.ralph/progress.txt`.

### 3. Convert the PRD to stories

In the new worktree:

```
Load the prd-json skill and convert the PRD
```

This fills in `description` and `userStories` of `.ralph/prd.json`.

### 4. Run Ralph

**Option A: Using the `/ralph` skill (single iteration)**

Within a Claude Code or Pi session in the worktree:

```
Use the /ralph skill to execute the ralph workflow exactly once
```

Repeat the prompt to continue implementing stories.

**Option B: Using `ralph.sh loop` (automated loop)**

```bash
ralph.sh loop [OPTIONS]
```

| Flag | Description | Default |
|------|-------------|---------|
| `--prompt <file>` | Path to prompt file (optional) | Uses `/ralph` skill |
| `--max-iterations <n>` | Maximum iterations to run | `10` |
| `--tool <tool>` | `claude` (Claude Code) or `pi` | `pi`, or `RALPH_TOOL` |
| `--provider <provider>` | `anthropic` or `openrouter`, for the VM proxy; required for `ralph-vm.sh loop`, no effect on the host | `anthropic` |
| `--model <id>` | Coding-loop model: an alias from `models.env` (`opus`, `sonnet`, `haiku`) or a provider model ID | `RALPH_CODE_MODEL`, else the tool's default |

**Examples:**

```bash
ralph.sh loop --tool claude                       # Claude Code (headless)
ralph.sh loop --tool pi --model sonnet            # Pi with Sonnet
ralph.sh loop --tool claude --max-iterations 5
ralph.sh loop --tool claude --prompt custom-prompt.md
```

`loop` stops before starting the agent when this is the main clone, `.ralph/prd.json` is missing or for another
branch, the plan is missing, there are uncommitted changes, or a loop already runs in this worktree. With no story
left (`"passes": false`), it says so and exits.

Ralph will, each iteration:
1. Pick the highest priority story where `passes: false`
2. Implement that single story
3. Run quality checks (typecheck, tests)
4. Commit if checks pass
5. Update `.ralph/prd.json` to mark the story as `passes: true` (not committed - ignored)
6. Append learnings to `.ralph/progress.txt` (not committed - ignored)
7. Repeat until all stories pass or max iterations reached

All output is also appended to `.ralph/ralph.log`.

### 5. Review Code

After Ralph completes all stories, use the code review skill in the worktree:

```
Load the code-review skill and review the code
```

This skill:
1. Runs automated checks (typecheck, lint, build, test)
2. Reviews the changes since `startingPoint` against PRD requirements
3. Identifies requirements deviations and code quality issues
4. Adds fix stories to `.ralph/prd.json` for any issues found

If issues are found, run `ralph.sh loop` again, then review again. Repeat until no issues remain.

### 6. Pull request and merge

```bash
git push -u origin ralph/task-status && gh pr create --fill
```

For PR comments, change the worktree by hand, or add stories to `.ralph/prd.json` and run `loop` again, then push.

After the PR is merged, in the worktree:

```bash
ralph.sh merge [--yes]
```

`merge` copies `prd.json`, `progress.txt` and `ralph.log` to the main clone's
`.ralph/archive/<date>-<branch slug>/`, then removes the worktree and the branch. It asks first (`--yes` skips the
question) and stops on uncommitted changes, a running loop, or commits that are not pushed.

To throw a feature away instead (e.g. right after `init`), run in its worktree:

```bash
ralph.sh drop [--yes]
```

`drop` removes the worktree and the branch, also with commits that are not pushed and uncommitted changes (it lists
them first). Nothing is archived. A branch already pushed stays on the remote.

## Commands

| Command | Run in | Does |
|---------|--------|------|
| `ralph.sh init --branch <name> --plan <file> [--from <commit>]` | main clone | Creates the branch, its worktree and `.ralph/` |
| `ralph.sh loop [options]` | feature worktree | Runs the agent loop on the host |
| `ralph.sh merge [--yes]` | feature worktree | Archives `.ralph/`, removes the worktree and the branch |
| `ralph.sh drop [--yes]` | feature worktree | Removes the worktree and the branch with all their work; no archive |
| `ralph-vm.sh init`, `loop [--vm <name>]`, `merge`, `drop` | as above | The same, with the loop in a VM |
| `ralph-vm.sh status`, `attach`, `sync`, `stop` | feature worktree | The feature's VM loop (see [vm/README.md](vm/README.md)) |

No arguments, `-h` or `--help` prints the help.

## Key Files

| File | Purpose |
|------|---------|
| `ralph.sh` | Commands `init`, `loop`, `merge`, `drop`; the loop spawns a fresh agent per iteration |
| `vm/ralph-vm.sh` | The same commands with the loop in a Multipass VM, plus `status`, `attach`, `sync`, `stop` |
| `models.env` | Model aliases for `--model` (`opus`, `sonnet`, `haiku` → each provider's model ID) |
| `.env.sample` | Template for a project's `.ralph/.env` settings |
| `vm/` | Running Ralph in a Multipass VM (see `vm/README.md`) |
| `prd.json.example` | Example PRD format for reference |
| `skills/prd/` | Skill for generating PRDs |
| `skills/prd-json/` | Skill for filling in the stories of `.ralph/prd.json` |
| `skills/ralph/` | Skill to execute the Ralph workflow within AI chat |
| `skills/code-review/` | Skill for reviewing code against PRD requirements |
| `flowchart/` | Interactive visualization of how Ralph works |

`.ralph/` in your project (ignored by git):

| Where | Files |
|-------|-------|
| Feature worktree | `prd.json` (user stories with `passes` status), `progress.txt` (append-only learnings), `ralph.log` (loop output); with VM runs also `vm` (the feature's VM) and `.vm-sum` |
| Main clone | `.env` (settings), `archive/` (one folder per merged feature) |

## Flowchart

[![Ralph Flowchart](ralph-flowchart.png)](https://snarktank.github.io/ralph/)

**[View Interactive Flowchart](https://snarktank.github.io/ralph/)** - Click through to see each step with animations.

The `flowchart/` directory contains the source code. To run locally:

```bash
cd flowchart
npm install
npm run dev
```

## Critical Concepts

### Each Iteration = Fresh Context

Each iteration spawns a **new agent instance** with clean context. The only memory between iterations is:
- Git history (commits from previous iterations)
- `.ralph/progress.txt` (learnings and context)
- `.ralph/prd.json` (which stories are done)

### Small Tasks

Each PRD item should be small enough to complete in one context window. If a task is too big, the LLM runs out of context before finishing and produces poor code.

Right-sized stories:
- Add a database column and migration
- Add a UI component to an existing page
- Update a server action with new logic
- Add a filter dropdown to a list

Too big (split these):
- "Build the entire dashboard"
- "Add authentication"
- "Refactor the API"

### AGENTS.md Updates Are Critical

After each iteration, Ralph updates the relevant `AGENTS.md` files with learnings. This is key because coding agents read these files, so future iterations (and future human developers) benefit from discovered patterns, gotchas, and conventions.

Examples of what to add to AGENTS.md:
- Patterns discovered ("this codebase uses X for Y")
- Gotchas ("do not forget to update Z when changing W")
- Useful context ("the settings panel is in component X")

### Feedback Loops

Ralph only works if there are feedback loops:
- Typecheck catches type errors
- Tests verify behavior
- CI must stay green (broken code compounds across iterations)

### Browser Verification for UI Stories

Frontend stories must include "Write e2e test scripts using /agent-browser skill" in acceptance criteria. Ralph will use the agent-browser skill to navigate to the page, interact with the UI, and create e2e scripts that confirm the changes work.

### Stop Condition

When all stories have `passes: true`, Ralph outputs `<promise>COMPLETE</promise>` and the loop exits.

## Debugging

Check current state:

```bash
# See which stories are done
cat .ralph/prd.json | jq '.userStories[] | {id, title, passes}'

# See learnings from previous iterations
cat .ralph/progress.txt

# Check git history
git log --oneline -10
```

## Customizing the Prompt

By default, `ralph.sh` uses the `/ralph` skill. To customize Ralph's behavior:

Copy and modify the skill:
```bash
cp ~/src/agent/ralph/skills/ralph/SKILL.md custom-prompt.md
# Edit custom-prompt.md with your changes
ralph.sh loop --prompt custom-prompt.md
```

Customization ideas:
- Add project-specific quality check commands
- Include codebase conventions
- Add common gotchas for your stack

## Archiving

`ralph.sh merge` archives each feature's `prd.json`, `progress.txt` and `ralph.log` into the main clone's
`.ralph/archive/YYYY-MM-DD-<branch slug>/`.

## References

- [Geoffrey Huntley's Ralph article](https://ghuntley.com/ralph/)
