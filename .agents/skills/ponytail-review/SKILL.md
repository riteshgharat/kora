---
name: ponytail-review
description: Senior-dev pre-commit code review (/ponytail-review) inspired by DietrichGebert/ponytail. Enforces smallest complete changes, surrounding-context inspection, and Verified / Not Checked / Residual Risk handoffs.
---

# `/ponytail-review` — Pre-Commit Senior Engineer Review

Run before committing any code diff. Inspect **surrounding callers, types, tests, and config**—not just changed lines—as the engineer paged at 3 AM.

## Executable Review Commands
```bash
git diff --stat
git diff
```

## Review Checklist
1. **Smallest Complete Change:** Remove dead code, speculative abstractions, and unrelated refactors.
2. **Blast Radius:** Trace every caller and consumer of modified functions, types, or API payloads.
3. **Failure Modes:** Check null/empty inputs, race conditions, error propagation, and resource cleanup.
4. **Tests:** Confirm risky logic has direct unit/integration coverage; run the test suite and verify exit code 0.

## Mandatory Handoff Block
For each finding report: `1. What code does -> 2. What goes wrong -> 3. Minimal fix -> 4. Impact if skipped (P0-P3)`.
End every review with:
- **Verified:** exact commands/tests run and passed
- **Not Checked:** anything skipped (e.g. live prod, mobile device)
- **Residual Risk:** remaining edge cases or follow-ups
