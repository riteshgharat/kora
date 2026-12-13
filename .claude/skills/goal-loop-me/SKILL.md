---
name: goal-loop-me
description: Autonomous goal anchoring (goal) and self-correcting iteration loop (loop-me). Anchors every task to measurable acceptance criteria and loops implement -> test -> inspect -> fix until checks pass or budget/gate limits are reached.
---

# Goal & Loop-Me Autonomous Execution

## 1. Anchor the Goal (`goal`)
Before acting, define 1–3 concrete, verifiable pass conditions (e.g., `pytest passes 100%`, `tsc --noEmit exits 0`, `Playwright E2E checkout passes with 0 console errors`).

## 2. Self-Correcting Loop (`loop-me`)
1. Execute the smallest complete step (`ponytail-review` + `karpathy-guidelines`).
2. Run the verification command.
3. If it fails: fold logs (`caveman-protocol`), diagnose root cause, patch surgically, and re-run.
4. **Loop Guardrails**: Cap autonomous retries at **3 iterations** per failure class. If still failing or hitting a `PROJECT_MODE` budget/tool wall, emit `status: "blocked"` and escalate to **Rit** (or the user).
