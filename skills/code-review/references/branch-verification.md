# Branch Verification

Run the review in the feature's worktree (created by `ralph.sh init`), where `.ralph/prd.json` lives. Verify before
reviewing:

```bash
git branch --show-current            # Must not be main/master
jq -r '.branchName' .ralph/prd.json  # Must match current branch
```

Stop with an error if `.ralph/prd.json` is missing ("Run the review in the feature worktree") or the two differ.
Fix stories go into this worktree's `.ralph/prd.json`.
