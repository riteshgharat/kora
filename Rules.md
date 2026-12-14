# Rules.md — Kora v2.0 Studio Guardrails

## 1. Public vs. Private Split
- `docs/*.md` are **public GitHub blueprints**: NEVER write personal agent names, API keys, `AUDIT.md`, or binary media into `docs/`. Always use Role Titles only.
- `.kora/` (`kora.db`, `vdocs/`, `runs/`, `worktrees/`, `.env`, `souls/`), `ref/`, `inspirations/`, `*.mp4`, and `*.mov` stay git-ignored.
- Keep `AGENTS.md`, `CLAUDE.md`, `Rules.md`, `.agents/`, and `.claude/` git-ignored when they contain personal agent names (or use `kora init --shared` / `kora scrub --fix-instructions`).

## 2. Governance, Topologies & State
- **SQLite OCC Store (`.kora/kora.db`)**: All project state, ordered AG-UI/OTel traces, budget usage, and path leases are stored in SQLite with WAL mode and OCC version checks.
- **No Unpopulated Stubs**: Stage gates (`ValidateDocPopulated`) reject empty template stubs in `PRD.md`, `SPEC.md`, `DESIGN.md`, `ARCHITECTURE.md`, and `EVAL_REPORT.md`.
- **Three Execution Topologies**:
  - `parallel_read_only` (`Harsh`, `Susu`, `Hritik`, `Deven`): write leases rejected.
  - `single_writer_worktree` (`Isha`, `Prash`, builders, `Prem`, `Sumedh`): isolated Git worktree + exclusive SQLite OCC lease required.
  - `clean_context_verifier` (`Raj`, `Shardy`, `Vicky`, `Sarth`): builder transcripts stripped; `Sarth` is strictly `black_box_only: true`.
- **System 1 Gate (`gemini-decision-1`)**: Destructive commands (`rm -rf`, `git push --force`, `DROP TABLE`, `.env` leaks) are blocked via `kora gate` with zero-dependency heuristic fallback.

## 3. FinOps, Tooling & Security
- **FinOps Veto (`Raj`)**: `hackathon` (`$0`), `mvp` (`$0-$20/mo`), `bootstrap` (`$20-$200/mo`), `prod` ceilings enforced via `internal/budget` (`ErrBudgetVeto`).
- **Tool & Env Preflight**: Run `kora env check`, `kora tools doctor`, and `kora harness list`. `kora tools sync` uses allowlisted package managers only (`npx`, `uv`, `go`, `brew`, `winget`).
- **Secret Scrubbing**: `internal/telemetry` and `kora scrub` redact `GEMINI_API_KEY`, `STITCH_API_KEY`, `Bearer` tokens, `sk-`, `ghp_`, `AIza`, `fc-`, and `hf_` patterns before writing logs or traces.
- **Security Veto (`Shardy`)**: Localhost-only server (`127.0.0.1`), strict WebSocket `Origin` validation, `/ponytail-audit`, and persistent `.kora/vdocs/AUDIT.md` (`Verdict: PASS`).
