---
name: roundtable-conference
description: Full corporate hierarchical 3-round roundtable conference chaired by Rit (CEO) spawning all Core 7 leaders + HR (+ conditional Hritik) to debate approaches, failure modes, UX differentiation, competitors, tech stacks, workforce capacity, and Kanban allocation, logged verbatim to vdocs/ROUNDTABLE_LOG.md before generating docs.
---

# Corporate Roundtable Conference Protocol (Chaired by CEO Rit)

Run this as a **real, hierarchical, multi-agent MNC leadership conference**—NEVER as single-model scripted theater. Every core department head runs in an isolated subagent context (`invoke_subagent` / `run_workflow`), challenges assumptions, and stress-tests the product against real-world execution before any code or prototype is built.

## Participants (Spawn All Core Leaders)
- **War Room Leadership**: `CEO (Rit)` (Chair), `Research (Harsh)` (Deep Research & Facts), `PM (Susu)`, `Design (Isha)`, `Architect (Prash)`, `Security/QA (Shardy)`, `CFO (Raj)`
- **Staffing & GTM**: `HR (Disha)` (workforce, skill/MCP readiness & Asset Gate for `Sumedh`), plus `Growth/GTM (Hritik)` (when business/SaaS or positioning is in scope)
*(For targeted mid-build conflict resolution, Rit may convene a focused 2–4 specialist subset using the same isolated Round 1 -> adversarial Round 2 -> binding Round 3 mechanics.)*

## Agenda & Required Discussion Topics
1. **Competitors, Market & Verified Facts (`Research (Harsh)`)**: What competitors/companies do, where existing solutions fail, verified benchmarks, OS/runtime/API realities, and fact-checks.
2. **Product Strategy & Differentiation (`PM (Susu)` / `GTM (Hritik)`)**: 3 divergent ways to build the product, MVP MoSCoW scope, non-goals, real first-time empty state, and value proposition.
3. **Design & UX Standout (`Design (Isha)`)**: How we stand out in UI/UX craft, navigation & layout framing, edge states (empty/loading/error/offline), accessibility, and asset requirements (`Sumedh`).
4. **Architecture, Innovation & Failure-Mode Analysis (`Architect (Prash)`)**: Alternative tech stacks, verified runtime/OS/API feasibility, optimization, reliability, single points of failure, and Day-1 vertical slice.
5. **Security, Compliance & Release Risk (`Security/QA (Shardy)`)**: Threat vectors, abuse cases, DPDP/OWASP guardrails, and production-runtime / real-device testability.
6. **Budget & Unit Economics (`CFO (Raj)`)**: Cost per `PROJECT_MODE`, infra/API caps, and ROI.
7. **Workforce, Skills & Kanban Allocation (`HR (Disha)` + `CEO (Rit)`)**: Required specialists (including `Sumedh` via Asset & Media Gate), skills, and MCPs/CLIs; vault hires (`varena staff` / `varena hr hire`); **Kanban board** (`Backlog` / `Ready` / `In Progress` / `Review`) in `vdocs/TASKS.md`.

## 3-Round Multi-Agent Execution & Transcript (`vdocs/ROUNDTABLE_LOG.md`)
Log the full discussion in `vdocs/ROUNDTABLE_LOG.md` using clear **`Role (Name)> : ...`** transcript lines:
- **Round 1 — Parallel Isolated Subagent Briefs (`invoke_subagent` / `run_workflow`)**:
  - `Rit` frames the decision question, `PROJECT_MODE`, and success criteria, then spawns isolated parallel subagents for `Harsh`, `Susu`, `Isha`, `Prash`, `Shardy`, `Raj`, `Disha` (+ `Hritik` if applicable).
  - Each subagent loads its own `SOUL.md` scars and `.varena/vdocs/LESSONS.md`, evaluates the domain independently (without echoing peers), and emits `varena emit --from <Name> --to Rit --kind brief`.
  ```text
  CEO (Rit)> : [Frames decision question, PROJECT_MODE, and success criteria]
  Research (Harsh)> : [Competitor teardown, OS/runtime/API fact-checks & failure-mode data]
  PM (Susu)> : [Product options, MVP scope, authentic first-run empty state, user impact]
  Design (Isha)> : [UX differentiation, design craft, edge-state plan & asset needs]
  Architect (Prash)> : [Tech stack options, verified feasibility, reliability, Day-1 vertical slice]
  Security/QA (Shardy)> : [Threat model, compliance & real-device/runtime test gates]
  CFO (Raj)> : [Cost breakdown, PROJECT_MODE cap check]
  HR (Disha)> : [Workforce readiness, Asset Gate check, required vault hires & tool/MCP gaps]
  ```
- **Round 2 — Mandatory Adversarial Cross-Examination**:
  - Spawn adversarial follow-up turns (`Role (Name)> : @Role (Name) ...`) and emit `varena emit --from <Challenger> --to <Target> --kind escalation` (or `handoff`) for unresolved risks.
  - **Mandatory Rule**: **`Research (Harsh)`**, **`Architect (Prash)`**, and **`Security/QA (Shardy)`** MUST each challenge **`>= 1` Round 1 assumption** from another department AND propose **`>= 1` concrete alternative approach**. Round 2 cannot pass if any of those three fails to issue a substantive challenge + alternative.
- **Round 3 — Binding Cut-Line, Kanban & Doc Generation (`CEO (Rit)`)**:
  - Apply tie-breaker cut-line: **`Security > Reliability > UX > Simplicity > Speed`**.
  - Lock the Kanban board & department task assignments in `vdocs/TASKS.md`, update `vdocs/Active_Context.md` and `vdocs/BUDGET.md`, and emit `varena emit --from Rit --to Team --kind signoff`.
  - Generate public blueprints from the signed-off Roundtable decisions (`docs/PRD.md`, `docs/SPEC.md`, `docs/SECURITY.md`, and phase docs), keeping personal names out of `docs/*.md` (`varena scrub`).

## Mandatory "Concept -> Real-World Working Product" Exit Gate
Roundtable CANNOT exit (`varena phase 2` is blocked) until `vdocs/ROUNDTABLE_LOG.md` and `docs/PRD.md`/`docs/SPEC.md` explicitly verify all 4 criteria:
1. **3 Divergent Approaches Debated**: Document at least 3 genuinely distinct approaches, their trade-offs, and why the selected path won.
2. **Verified OS / Runtime / API Feasibility Matrix**: Verify target OS, browser/native/mobile runtime, hardware permissions, and external API/SDK constraints against real docs or probes (zero unverified assumptions).
3. **Real First-Time User Empty State**: Explicitly specify the authentic first-run empty state (zero fake/hardcoded seed data when the user owns initial setup or onboarding).
4. **Executable Day-1 Vertical Slice + Real-Device / Runtime Test Plan**: Define the concrete Day-1 end-to-end working vertical slice on real data plus the production-build verification plan on target runtimes/devices.
