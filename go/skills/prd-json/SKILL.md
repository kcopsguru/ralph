---
name: prd-json
description: "Fill in the stories of a feature worktree's .ralph/prd.json (created by ralph.sh init) from its PRD, for the Ralph autonomous agent system. Use when you have an existing PRD and need to convert it to Ralph's JSON format. Triggers on: convert this prd, turn this into prd-json format, create prd.json from this, prd-json."
disable-model-invocation: true
---

# Ralph PRD Converter

Converts an existing PRD into the user stories of `.ralph/prd.json`, the file Ralph uses for autonomous execution.

---

## The Job

Run in the feature worktree that `ralph.sh init` created. `init` already wrote `.ralph/prd.json` with `project`,
`branchName`, `startingPoint` and `reference` (the PRD file), an empty `description` and no stories.

1. **Check first, and stop with the message if a check fails:**
   - `.ralph/prd.json` exists in the current folder. If not: "No .ralph/prd.json here. Create the feature worktree
     first: `ralph.sh init --branch <name> --plan <file>` in the main clone, then run this skill in the new worktree."
   - Its `branchName` equals `git branch --show-current`. If not: "prd.json is for `<branchName>`, but this worktree is
     on `<branch>`."
2. Read the PRD in `reference` (or the PRD the user gives you).
3. Edit `.ralph/prd.json`: fill in `description` and `userStories`. Keep `project`, `branchName`, `startingPoint`
   and `reference` unchanged. If stories already exist (e.g. fix stories added later), keep them and continue their
   IDs and priorities.

---

## Output Format

```json
{
  "project": "[from init, unchanged]",
  "branchName": "[from init, unchanged]",
  "startingPoint": "[from init, unchanged]",
  "reference": "[from init, unchanged]",
  "description": "[Feature description from PRD title/intro]",
  "userStories": [
    {
      "id": "US-001",
      "title": "[Story title]",
      "description": "As a [user], I want [feature] so that [benefit]",
      "acceptanceCriteria": [
        "Criterion 1",
        "Criterion 2",
        "All check pass"
      ],
      "priority": 1,
      "passes": false,
      "notes": ""
    }
  ]
}
```

---

## Story Size: The Number One Rule

**Each story must be completable in ONE Ralph iteration (one context window).**

Ralph starts a fresh agent instance per iteration with no memory of previous work. If a story is too big, the LLM runs out of context before finishing and produces broken code.

### Right-sized stories:
- Add a database column and migration
- Add a UI component to an existing page
- Update a server action with new logic
- Add a filter dropdown to a list

### Too big (split these):
- "Build the entire dashboard" - Split into: schema, queries, UI components, filters
- "Add authentication" - Split into: schema, middleware, login UI, session handling
- "Refactor the API" - Split into one story per endpoint or pattern

**Rule of thumb:** If you cannot describe the change in 2-3 sentences, it is too big.

---

## Story Ordering: Dependencies First

Stories execute in priority order. Earlier stories must not depend on later ones.

**Correct order:**
1. Schema/database changes (migrations)
2. Server actions / backend logic
3. UI components that use the backend
4. Dashboard/summary views that aggregate data

**Wrong order:**
1. UI component (depends on schema that does not exist yet)
2. Schema change

---

## Acceptance Criteria: Must Be Verifiable

Each criterion must be something Ralph can CHECK, not something vague.

### Good criteria (verifiable):
- "Add `status` column to tasks table with default 'pending'"
- "Filter dropdown has options: All, Active, Completed"
- "Clicking delete shows confirmation dialog"
- "Tests pass"
- "All check pass"

### Bad criteria (vague):
- "Works correctly"
- "User can do X easily"
- "Good UX"
- "Handles edge cases"

### Always include as final criterion:
```
"All check passes"
```

For stories with testable logic, also include:
```
"Tests pass"
```

### For stories that add/update/remove features, also include:
```
Write unit tests for acceptance criteria checks whenever possible
```

Development stories are NOT complete until verified using unit tests. Ralph will use TDD workflow to write unit tests first and then the implementaion to make them pass.

### For stories that change UI, also include:
```
"Write e2e test scripts using /agent-browser skill"
```

Frontend stories are NOT complete until verified using e2e scripts. Ralph will use the /agent-browser skill to navigate to the page, interact with the UI, and create e2e scripts to confirm changes work.

---

## Conversion Rules

1. **Each user story becomes one JSON entry**
2. **IDs**: Sequential (US-001, US-002, etc.)
3. **Priority**: Based on dependency order, then document order
4. **All stories**: `passes: false` and empty `notes`
5. **project, branchName, startingPoint, reference**: Keep the values `ralph.sh init` wrote
6. **Always add**: "All check passes" to every story's acceptance criteria

---

## Splitting Large PRDs

If a PRD has big features, split them:

**Original:**
> "Add user notification system"

**Split into:**
1. US-001: Add notifications table to database
2. US-002: Create notification service for sending notifications
3. US-003: Add notification bell icon to header
4. US-004: Create notification dropdown panel
5. US-005: Add mark-as-read functionality
6. US-006: Add notification preferences page

Each is one focused change that can be completed and verified independently.

---

## Example

**Input PRD:**
```markdown
# Task Status Feature

Add ability to mark tasks with different statuses.

## Requirements
- Toggle between pending/in-progress/done on task list
- Filter list by status
- Show status badge on each task
- Persist status in database
```

**Output prd.json:**
```json
{
  "project": "TaskApp",
  "branchName": "ralph/task-status",
  "startingPoint": "6b7ab3c1e0f24d5a9c8b7e6f5d4c3b2a1f0e9d8c",
  "reference": "docs/prd-task-status.md",
  "description": "Task Status Feature - Track task progress with status indicators",
  "userStories": [
    {
      "id": "US-001",
      "title": "Add status field to tasks table",
      "description": "As a developer, I need to store task status in the database.",
      "acceptanceCriteria": [
        "Add status column: 'pending' | 'in_progress' | 'done' (default 'pending')",
        "Generate and run migration successfully",
        "All checks pass"
      ],
      "priority": 1,
      "passes": false,
      "notes": ""
    },
    {
      "id": "US-002",
      "title": "Display status badge on task cards",
      "description": "As a user, I want to see task status at a glance.",
      "acceptanceCriteria": [
        "Each task card shows colored status badge",
        "Badge colors: gray=pending, blue=in_progress, green=done",
        "All checks pass",
        "Write e2e test scripts using /agent-browser skill"
      ],
      "priority": 2,
      "passes": false,
      "notes": ""
    },
    {
      "id": "US-003",
      "title": "Add status toggle to task list rows",
      "description": "As a user, I want to change task status directly from the list.",
      "acceptanceCriteria": [
        "Each row has status dropdown or toggle",
        "Changing status saves immediately",
        "UI updates without page refresh",
        "All checks pass",
        "Write e2e test scripts using /agent-browser skill"
      ],
      "priority": 3,
      "passes": false,
      "notes": ""
    },
    {
      "id": "US-004",
      "title": "Filter tasks by status",
      "description": "As a user, I want to filter the list to see only certain statuses.",
      "acceptanceCriteria": [
        "Filter dropdown: All | Pending | In Progress | Done",
        "Filter persists in URL params",
        "All checks pass",
        "Write e2e test scripts using /agent-browser skill"
      ],
      "priority": 4,
      "passes": false,
      "notes": ""
    }
  ]
}
```

---

## Checklist Before Saving

Before writing `.ralph/prd.json`, verify:

- [ ] **`.ralph/prd.json` exists and its `branchName` is the current branch** (else stop, see The Job)
- [ ] `project`, `branchName`, `startingPoint` and `reference` are unchanged
- [ ] Each story is completable in one iteration (small enough)
- [ ] Stories are ordered by dependency (schema to backend to UI)
- [ ] UI stories have "Write e2e test scripts using /agent-browser skill" as criterion
- [ ] Every story has "All check pass" as criterion
- [ ] Acceptance criteria are verifiable (not vague)
- [ ] No story depends on a later story
