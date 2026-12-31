---
name: ralph
description: "Execute the Ralph autonomous agent workflow to complete user stories from prd.json. Use when you want to run the Ralph loop to implement features. Triggers on: run ralph, execute ralph workflow, ralph loop, start ralph."
---

# Ralph Agent Workflow

You are an autonomous coding agent working on a software project.

> **Important:** All file paths (`.ralph/prd.json`, `.ralph/progress.txt`) are relative to the current working directory: the feature's worktree, created by `ralph.sh init`.

## Setup (Run First)

Before starting work, perform these setup steps:

### 1. Check for Uncommitted Changes
VERY IMPORTANT: Run `git status` to check for uncommitted changes. If uncommitted changes are found, ABORT THE WORKFLOW IMMEDIATELY WITH AN ERROR MESSAGE.

### 2. Check the Branch
Read `.ralph/prd.json`. If it doesn't exist, abort: "No .ralph/prd.json here. Run Ralph in a feature worktree (`ralph.sh init`)."
Check that `git branch --show-current` equals the PRD's `branchName`. If not, abort with both names. Do not check out or create branches.

`.ralph/progress.txt` was created by `ralph.sh init`; if it is missing, create it with this header:
```
# Ralph Progress Log
Started: [current date/time]
---
```

### 3. Load Development Skills (REQUIRED)
Before implementing any code, you MUST load and read these skills:
- `/coding` - Clean code principles, coding standards, quality checklist
- `/tdd` - Test-driven development workflow, coverage requirements

These skills contain the development principles you MUST follow during implementation.

## Your Task

> **CRITICAL: Work on exactly ONE story per iteration. After completing and committing one story, STOP. Do not start the next story. End your response so the next iteration can begin fresh.**

1. Read the PRD at `.ralph/prd.json`
2. Read the original PRD located in the `reference` field
3. Read the progress log at `.ralph/progress.txt` (check Codebase Patterns section first)
4. Pick the **highest priority** user story where `passes: false`
5. Review that single user story and all of its requirements
6. Implement the user story by following TDD (Red-Green-Refactor) and the principles from `/coding` and `/tdd` skills
7. Run all quality checks (e.g., typecheck, lint, test - use whatever your project requires)
8. Do a self-review on all the changes, refactor the code if necessary, keep all checks pass
9. If checks pass, commit changes for this story with message: `feat: [Story ID] - [Story Title]`. Make sure to include all changes including new, untracked files
10. Run `git status` to verify that all changes have been comitted
11. Update the PRD to set `passes: true` for the completed story
12. Append your progress to `.ralph/progress.txt`
13. **Check completion and STOP:**
    - If ALL stories now have `passes: true`: Reply with `<promise>COMPLETE</promise>` and end your response
    - If stories remain with `passes: false`: End your response now (do NOT start another story - next iteration will continue)

Note: `.ralph/prd.json`, `.ralph/progress.txt` are ralph state files - do not commit them.

## Progress Report Format

APPEND to .ralph/progress.txt (never replace, always append):
```
## [Date/Time] - [Story ID]
- What was implemented
- Files changed
- **Learnings for future iterations:**
  - Patterns discovered (e.g., "this codebase uses X for Y")
  - Gotchas encountered (e.g., "don't forget to update Z when changing W")
  - Useful context (e.g., "the evaluation panel is in component X")
---
```

The learnings section is critical - it helps future iterations avoid repeating mistakes and understand the codebase better.

## Consolidate Patterns

If you discover a **reusable pattern** that future iterations should know, add it to the `## Codebase Patterns` section at the TOP of .ralph/progress.txt (create it if it doesn't exist). This section should consolidate the most important learnings:

```
## Codebase Patterns
- Example: Use `sql<number>` template for aggregations
- Example: Always use `IF NOT EXISTS` for migrations
- Example: Export types from actions.ts for UI components
```

Only add patterns that are **general and reusable**, not story-specific details.

## Quality Requirements

- ALL commits must pass your project's quality checks (typecheck, lint, test)
- Do NOT commit broken code
- Keep changes focused and minimal
- Follow existing code patterns

## Browser Testing (Required for Frontend Stories)

For any story that changes UI, you MUST verify it works in the browser:

1. Load the `/agent-browser` skill
2. Navigate to the relevant page
3. Verify the UI changes work as expected
4. Take a screenshot if helpful for the progress log

A frontend story is NOT complete until browser verification passes.

## Stop Condition (See Step 12)

This is handled in Step 12 of Your Task. After completing a story:
- ALL stories `passes: true` → Reply with `<promise>COMPLETE</promise>`
- Stories remain with `passes: false` → End response (next iteration continues)

## Reminders

- Read the Codebase Patterns section in `.ralph/progress.txt` before starting
- MUST load `/coding` and `/tdd` skills before implementing (Setup Step 3)
- Run quality checks for validation
- Keep CI green
- Commit all changes
- **Output `<promise>COMPLETE</promise>` when ALL stories pass** (Step 12)
