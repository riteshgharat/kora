# AGENTS.md — Kora v2.0 Governed 20-Agent SDLC Studio

**Kora** (`kora` CLI) is a single-binary Go orchestrator governing 20 specialized personas across 4 SDLC stages (`roundtable` -> `tinkering` -> `evaluation` -> `launch`) using SQLite OCC (`.kora/kora.db`), `gemini-decision-1` System 1 gating, and 3 execution topologies.

## 1. Core Protocols & Privacy Split
- **Public Blueprints (`docs/*.md`)**: Git-tracked (`PRD.md`, `SPEC.md`, `DESIGN.md`, `ARCHITECTURE.md`, `SCHEMA.md`, `API.md`, `SECURITY.md`). **NEVER write personal agent names** in `docs/*.md` — use Role Titles only.
- **Local State (`.kora/`, `~/.kora/`)**: Git-ignored runtime state (`.kora/kora.db`, `.kora/vdocs/*`, `.kora/runs/*`, `.kora/worktrees/*`, `.kora/.env`). Personal agent names are allowed in `.kora/` and chat.
- **Root Environment (`~/.kora/.env`)**: Auto-loaded at startup without overwriting OS env vars. Manage via `kora env init|check|export`. Never print raw secrets in logs or traces.
- **Token Economy**: Use `caveman` (`full` in chat/handoffs, `lite` in commits/reviews) and `karpathy-guidelines` (surgical diffs, `/ponytail-review`, `/ponytail-audit`).

## 2. System 1 Control Plane & Governance
- **System 1 Engine (`gemini-decision-1`)**: Default control-plane engine (`internal/decision`) with automatic fallback to `LocalHeuristicEngine`. Gates destructive commands (`kora gate "<cmd>"`), routes task tiers, triages diffs, and grades execution traces.
- **SQLite OCC & Leases**: All state transitions (`kora phase`), budget tracking (`internal/budget`), and path leases (`leases` table) use atomic SQLite OCC in `.kora/kora.db`.
- **Protocol Telemetry**: Every `kora run` emits scrubbed AG-UI/OTel spans to SQLite `traces`, `.kora/runs/<run_id>/trace.jsonl`, and `/api/agui/events`. Inspect via `kora logs`.
- **Disha HR & Tooling**: `kora tools doctor`, `kora tools sync [--dry-run]`, `kora harness list`, `kora hr <staff|hire|fire>`. `kora init` skips utility skills already present in `~/.agents/skills/`.

## 3. Three Execution Topologies & 20-Agent Roster

| Topology | Agents | Rules & Constraints |
| :--- | :--- | :--- |
| **`orchestrator`** | `Rit` (CEO) | Chairs stages & tie-breaks; never writes specialist code inline. |
| **`control_plane`** | `Disha` (HR) | Provisions Vault skills/MCPs & validates tools (`kora tools doctor`). |
| **`parallel_read_only`** | `Harsh`, `Susu`, `Hritik`, `Deven` | Concurrent repo/web research & specs; **write leases rejected**. |
| **`single_writer_worktree`** | `Isha`, `Prash`, `Ayush`, `Chetas`, `Mohit`, `Gurya`, `Tejas`, `Vish`, `Sumedh`, `Prem` | Exclusive SQLite OCC path lease + isolated Git worktree (`.kora/worktrees/`); contracts locked before merge. |
| **`clean_context_verifier`** | `Raj` (Budget Veto), `Shardy` (Merge/Release Veto), `Vicky`, `Sarth` (`black_box_only: true`) | Stripped builder transcripts (`SanitizeVerifierContext`); `Sarth` runs black-box live GUI checks only. |

## 4. 4-Stage SDLC & `PROJECT_MODE` Caps
1. **`roundtable`** (`war_room`): `Rit`, `Raj`, `Harsh`, `Susu`, `Isha`, `Prash`, `Shardy`, `Disha`. Exit gate: populated `PRD.md`, `SPEC.md`, `SECURITY.md`, `.kora/vdocs/BUDGET.md`.
2. **`tinkering`** (`maker_lab`): Design/Arch lock (`DESIGN.md`, `ARCHITECTURE.md`, `SCHEMA.md`, `API.md`) + isolated worktree builds + System 1 gate & trace grade.
3. **`evaluation`** (`qa_track`): Clean-context `Vicky` -> `Sarth` -> `Shardy` (`EVAL_REPORT.md` + `.kora/vdocs/AUDIT.md` `Verdict: PASS`).
4. **`launch`** (`mission_control`): `kora scrub`, `Prem` deploy/health checks, `Hritik`/`Deven`/`Sumedh` GTM, `kora retro --auto`.

- **`PROJECT_MODE` Ceilings**: `hackathon` (`$0`), `mvp` (`$0-$20/mo`), `bootstrap` (`$20-$200/mo`), `prod` (enterprise). `Raj` enforces `ErrBudgetVeto` in SQLite.
