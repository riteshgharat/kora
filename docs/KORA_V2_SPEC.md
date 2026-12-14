# Kora v2.0 — Single-Device Governance Architecture Specification

*Rebranded from `varena` to **Kora** — derived from **Core** (the deterministic Go governance control plane) and **Chorus** (the 20-agent studio operating in synchronized cadence).*

## 1. Executive Summary & Rebrand Rationale

**Kora** (`kora` CLI) is an ultra-lightweight, single-binary Go SDLC orchestrator (<15 MB RAM) that turns a single-line product idea into a tested, deployable, production-grade application across any coding harness (**Claude Code**, **Antigravity**, **Codex**, **OpenCode**, **Hermes**, **Pi**, and ACP/MCP-compatible agents).

### Why `Kora`?
- **Short & CLI-native:** 4 letters, effortless to type across daily workflows (`kora init`, `kora phase`, `kora tools doctor`).
- **Reflects the Architecture:** Captures the two halves of the system—a strict, deterministic **Core** (SQLite OCC state, System 1 gating, budget enforcement) governing a **Chorus** of 20 specialized personas.
- **Alternative Shortlist** *(if you prefer a different name via global find-and-replace)*:
  - **Takt** (`takt`) — Lean manufacturing cadence & conductor's beat; emphasizes synchronized SDLC stages.
  - **Keel** (`keel`) — Structural backbone that keeps multi-agent engineering stable under heavy load.
  - **Kord** (`kord`) — Harmonized multi-harness coordination across devices.
  - **Anvil** (`anvil`) — Hardened forge for shaping raw ideas into production software.

---

## 2. Research Foundation: Eliminating Multi-Agent Failure Modes

The v2.0 redesign directly addresses the empirical multi-agent coordination failures identified in **Anthropic's *Political Economy of Multi-Agent Governance* (Dec 2026)** and surfaced during the `varena` v3.1.0 audit:

| Empirical Failure Mode | Root Cause in Naive Swarms | Kora v2.0 Architectural Countermeasure |
| :--- | :--- | :--- |
| **Resource Exhaustion** | Agents ignore shared API/rate limits even when financial penalties are explained in prompts. | Hard **BYOK AI Gateway quotas** + `PROJECT_MODE` caps enforced in Go (`Raj` FinOps), never via prompt persuasion. |
| **Self-Propagating Rules** | Transient situational workarounds harden into permanent rules that deadlock downstream agents. | **SQLite OCC** versioned state store + ephemeral task leases + `gemini-decision-1` policy gate blocking rule drift. |
| **Coordination Brittleness** | Ad-hoc agent conventions collapse (100% -> 57% success) when a new agent joins or drops. | **3 Bounded Execution Topologies** + explicit contract locks (`ARCHITECTURE.md`, `SCHEMA.md`, `API.md`). |
| **Information Cascades** | Agents blindly adopt a peer's hallucinated diagnosis without independent verification. | **Clean-Context Verifier** topology (`Shardy`, `Vicky`, `Sarth`) executing black-box checks with zero builder chat history. |

---

## 3. Kora v2.0 — Single-Device Governance Architecture

Kora v2.0 separates fast, deterministic **System 1 control decisions** from expensive **System 2 code generation**, keeping all 20 agent personas intact while constraining *how* they read, write, and verify code.

### 3.1 System 1 Default Engine: `gemini-decision-1`

Instead of burning frontier reasoning tokens on routing, safety checks, or PR triage, Kora v2.0 routes control-plane decisions through Google's **Gemini Decision 1** (`gemini-decision-1`) via the Decisions API (`POST https://generativelanguage.googleapis.com/v1beta/decisions`) as the default engine, with **Jev** and local deterministic heuristics supported as optional add-on plugins.

| Specification | Gemini Decision 1 (`gemini-decision-1`) |
| :--- | :--- |
| **Modalities & Context** | Text, Image, Video, Audio, PDF up to **262,144 input tokens** (0 output tokens) |
| **Decision Primitives** | Up to **1,000 structured questions/call** (`noul`, `choice`, `score`) |
| **Latency** | **150–250 ms** per decision call (no Batch API) |
| **Free Tier Limits** | 200 RPM · 50,000 TPM · 10,000 RPD ($0) |
| **Tier 1 / Tier 2 / Tier 3** | 4,500 RPM (3M TPM, 150k RPD) · 15,000 RPM (12M TPM, Unlimited) · 90,000 RPM (60M TPM, Unlimited) |
| **Paid Pricing** | $0.10 / 1M input tokens ($0 output) |

#### Five SDLC Control-Plane Roles for System 1
1. **Dynamic Model & Tool Routing:** Classifies incoming tasks (`trivial_fix`, `refactor`, `architectural_design`), prunes irrelevant MCP tool schemas to cut token bloat, and routes simple edits to faster/cheaper models.
2. **High-Risk Action Gating:** Intercepts shell commands, file deletions, and git pushes before execution; blocks and escalates to the user when safety confidence drops (e.g., destructive `rm`, `git push --force`, secret exposure).
3. **Automated PR & Code Review Triage:** Runs parallel `score` and `noul` checks on diffs to verify unit-test coverage, schema/API contract adherence, and architectural rubric compliance.
4. **Semantic Regression Gates in CI/CD:** Grades agent execution traces in milliseconds for loop repetition, stalled progress, and policy violations, failing the stage gate on behavioral regression.
5. **Semantic Code Search & Reranking:** Reranks candidate repository chunks by functional intent after keyword/vector search so coding agents receive only high-signal context.

### 3.2 The Three Execution Topologies (20 Personas, Zero Chaos)

All 20 personas operate inside three strictly enforced execution topologies:

1. **Parallel Read-Only (Map-Reduce):** Used during research, product discovery, and GTM analysis (`Harsh`, `Susu`, `Isha` research, `Hritik`, `Deven`). Agents read the repo/web concurrently and emit structured artifacts; zero concurrent source-code writes are permitted.
2. **Single-Writer + Isolated Git Worktrees:** Used during architecture lock, design system handoff, and feature implementation (`Prash`, `Isha`, `Ayush`, `Chetas`, `Mohit`, `Gurya`, `Tejas`, `Vish`, `Sumedh`, `Prem`). Each builder receives an exclusive file-scope lease in its own Git worktree; merges pass through `Prash`'s locked contracts (`ARCHITECTURE.md`, `SCHEMA.md`, `API.md`) and `Shardy`'s gates.
3. **Clean-Context Verifier:** Used for financial governance, security audits, and Alpha/Beta QA (`Raj`, `Shardy`, `Vicky`, `Sarth`). Verifiers spawn with a stripped context window (`black_box_only: true` for `Sarth`) so they never inherit builder assumptions or rationalizations.

### 3.3 Go Governance Control Plane & Open Protocols

- **SQLite OCC State & Lease Store:** Replaces brittle flat-file/WebSocket state with atomic version-checked transactions (`version = expected_version`), preventing race conditions and stale overwrites.
- **BYOK AI Gateway & Quotas:** Integrates with LiteLLM, Bifrost, or Agentgateway to enforce per-stage and per-project spend limits defined in `vdocs/BUDGET.md`.
- **Protocol Bridges:** Connects to external coding harnesses over **ACP** (Agent Client Protocol) and **MCP** (Model Context Protocol), while streaming structured studio telemetry to the local web dashboard over **AG-UI**.
- **Disha HR & Tool Doctor:** Dynamically hires/retires Vault specialists per project needs, validates local CLI/MCP health (`kora tools doctor`), and installs missing tooling (`kora tools sync`).

---

## 4. 4-Stage SDLC Pipeline & `PROJECT_MODE` Tiers

### 4.1 Stage Progression & Exit Gates

| Stage | Studio Region | Primary Objective | Mandatory Exit Gate |
| :--- | :--- | :--- | :--- |
| **1. `roundtable`** | `war_room` | Problem framing, competitive research, PRD/SPEC lock, budget approval | Signed `PRD.md`, `SPEC.md`, `BUDGET.md` (`Rit` + `Raj` + `Susu`) |
| **2. `tinkering`** | `maker_lab` | UI/UX design system, architecture/schema/API lock, parallel worktree implementation | Contract lock (`ARCHITECTURE.md`, `SCHEMA.md`, `API.md`) + green unit/asset gates |
| **3. `evaluation`** | `qa_track` | Clean-context Alpha testing, Beta chaos testing, Semgrep/Trivy & 85-check security audit | Zero P0/P1 blockers + signed `EVAL_REPORT.md` (`Shardy` veto power) |
| **4. `launch`** | `mission_control` | CI/CD deployment, rollback verification, analytics setup, GTM & social launch assets | Passing live health check + telemetry funnel active (`Prem` + `Hritik`) |

### 4.2 `PROJECT_MODE` Governance Matrix

| Mode | Target Use Case | Active Roster | QA & Security Depth | Cost & Quota Policy |
| :--- | :--- | :--- | :--- | :--- |
| **`hackathon`** | 24–48 hr sprints, rapid demos | Core leads + essential builders (lean) | Fast smoke tests + System 1 secret/safety gate | Strict low-cost cap; favors Free Tier `gemini-decision-1` + fast models |
| **`mvp`** | Early user validation & pilots | Core leads + targeted Vault specialists | Core integration tests + Semgrep/Trivy baseline | Balanced token quotas; JSONL funnel logging fallback |
| **`bootstrap`** | Revenue-generating indie/startup apps | Full relevant department stack | Full Alpha/Beta QA + PostHog/Mixpanel telemetry | Monitored monthly BYOK budget caps (`Raj` alerts) |
| **`prod`** | Enterprise & high-scale deployments | Full 20-agent roster as needed | Strict 85-check/DPDP audit, chaos QA, rollback drills | Tiered gateway budgets + mandatory human approval on prod deploys |

---

## 5. Complete 20-Agent Hierarchy, Regions, States & Toolchain

Kora preserves all **20 specialized personas** in a 3-tier hierarchy (**Executive** -> **Department Leads** -> **Execution Specialists**) mapped across **5 studio regions** (`war_room`, `lounge`, `maker_lab`, `qa_track`, `mission_control`).

| # | Agent & Role | Reports To / Hiring | Region & SDLC States | Execution Topology | Tools, MCPs & Services |
| :--- | :--- | :--- | :--- | :--- | :--- |
| 1 | **Rit** — CEO & Orchestrator | Top-level (Core) | `war_room` · All (`roundtable`->`launch`) | Orchestrator / Chair | `kora` CLI (`phase`, `retro`, `emit`, `scrub`), `ask_user_question` MCP, `gemini-decision-1` router, Git/GitHub MCP, ACP Harness Bridge |
| 2 | **Raj** — CFO & FinOps Manager | Rit (Core) | `war_room` · `roundtable`, `launch` (Veto: all) | Clean-Context Verifier | `ask_user_question` MCP, BYOK AI Gateway quotas (LiteLLM/Bifrost/Agentgateway), `PROJECT_MODE` caps (`vdocs/BUDGET.md`) |
| 3 | **Harsh** — Deep Research & Strategy | Rit (Core) | `war_room` · All 4 stages | Parallel Read-Only (Map-Reduce) | Firecrawl MCP, Playwright MCP, Context7 MCP, Web Search |
| 4 | **Susu** — Product Manager | Rit (Core) | `war_room` · `roundtable`, `launch` (triage) | Parallel Read-Only / Spec Lock | `ask_user_question` MCP, `vibe-architect`, `docs/PRD.md`, `docs/SPEC.md` |
| 5 | **Disha** — HR & Talent Provisioner | Rit (Core) | `lounge` · All 4 stages | Control Plane Provisioner | `kora` HR/Tools CLI (`staff`, `hire`, `fire`, `tools doctor/sync`), `npx skills`, `uv`, `ask_user_question` MCP |
| 6 | **Isha** — Product Designer (UI/UX) | Rit (Core) | `war_room` -> `maker_lab` · `roundtable`, `tinkering` | Parallel Read-Only -> Single-Writer | Google Stitch MCP, Playwright MCP, Firecrawl MCP, `ask_user_question` MCP |
| 7 | **Prash** — Tech Lead / Architect | Rit (Core) | `war_room` -> `maker_lab` · `roundtable`, `tinkering` | Single-Writer (Contract Lock) | Context7 MCP, Postgres/Supabase MCP, Firecrawl MCP, Stitch MCP, `ask_user_question` MCP (`ARCHITECTURE.md`, `SCHEMA.md`, `API.md`) |
| 8 | **Shardy** — QA Lead & Security Auditor | Rit (Core) | `war_room` -> `qa_track` · `roundtable`, `evaluation` (Veto) | Clean-Context Verifier | Semgrep/Trivy CLI, Playwright MCP, Git/GitHub MCP, `kora scrub`, `gemini-decision-1` safety gate, 85-check/DPDP audit |
| 9 | **Prem** — DevOps & SRE | Rit (Vault) | `mission_control` · `launch` | Single-Writer (CI/CD & Infra) | Git/GitHub CLI, Docker/CI pipelines, Cloud deploy (Vercel/Cloudflare), health checks & rollbacks |
| 10 | **Hritik** — Growth, Business & GTM | Rit (Vault) | `mission_control` · `roundtable` (SaaS), `launch` | Parallel Read-Only / GTM Writer | Firecrawl MCP, PostHog/Mixpanel MCP (`bootstrap`+ mode, JSONL funnel fallback) |
| 11 | **Sumedh** — Media, Assets & Docs | Isha (Vault) | `maker_lab` / `mission_control` · `tinkering`, `launch` | Single-Writer (Assets/Media) | FFmpeg CLI, Image Generator, `.svg`/`.webp`/PWA safe-zone icon pipeline, PDF/PPTX/DOCX tools |
| 12 | **Ayush** — Web Frontend Engineer | Prash (Vault) | `maker_lab` · `tinkering` | Single-Writer / Worktree Builder | Context7 MCP, Playwright MCP, Stitch artifacts, Firecrawl MCP, Vite/React/Tailwind/`@base-ui/react` |
| 13 | **Chetas** — Backend Engineer | Prash (Vault) | `maker_lab` · `tinkering` | Single-Writer / Worktree Builder | Postgres/Supabase MCP (SQLite fallback), REST/Edge APIs, unit/integration test runners |
| 14 | **Mohit** — Cross-Platform App Eng | Prash (Vault) | `maker_lab` · `tinkering` | Single-Writer / Worktree Builder | Flutter CLI, React Native/Expo, Context7 MCP, Stitch artifacts, ADB |
| 15 | **Gurya** — Native & Desktop Eng | Prash (Vault) | `maker_lab` · `tinkering` | Single-Writer / Worktree Builder | SwiftUI, Kotlin/Gradle, Tauri, ADB, Stitch artifacts |
| 16 | **Tejas** — AI & ML Integration | Prash (Vault) | `maker_lab` · `tinkering` | Single-Writer / Worktree Builder | Vector DB MCP, Context7 MCP, Firecrawl MCP, Hugging Face CLI, Kaggle CLI (on-demand), `docs/AI_EVALS.md` |
| 17 | **Vish** — Blockchain & Web3 | Prash (Vault) | `maker_lab` · `tinkering` | Single-Writer / Worktree Builder | Foundry (`forge`) CLI (on-demand), Hardhat local, smart contract & ABI audit tools |
| 18 | **Vicky** — Alpha QA & Test Architect | Shardy (Vault) | `qa_track` · `evaluation` | Clean-Context Verifier | Optics CLI, Playwright/Vitest/Gradle suites, ADB, `gemini-decision-1` multimodal visual gate |
| 19 | **Sarth** — Beta & Chaos End-User | Shardy (Vault) | `qa_track` · `evaluation` | Clean-Context Verifier (`black_box_only`) | Playwright MCP, Optics CLI, ADB live device testing, `.kora/recordings/` captures, `EVAL_REPORT.md` |
| 20 | **Deven** — Social Media & Trends | Hritik (Vault) | `mission_control` · `launch` | Parallel Read-Only / Content Writer | Firecrawl MCP, FFmpeg CLI (promo clips), social & trend drafting |

---

## 6. CLI Surface & v2.0 Implementation Roadmap

### Core CLI Commands (v2.0)
- `kora init --mode <hackathon|mvp|bootstrap|prod>` — Initializes `.kora/`, SQLite OCC database (`.kora/kora.db`), and `PROJECT_MODE` quotas.
- `kora phase <roundtable|tinkering|evaluation|launch>` — Advances SDLC stage after verifying exit gates via `gemini-decision-1`.
- `kora staff` / `kora hire <agent>` / `kora fire <agent>` — Manages active Vault specialists via Disha.
- `kora tools doctor` / `kora tools sync` — Audits authenticated MCPs/CLIs and auto-installs missing local dependencies.
- `kora scrub` / `kora retro` — Runs secret/hygiene checks and writes structured retrospective telemetry.

### Phased Build Plan (v2.0)
1. **Phase 1 — Kora v2.0 Core Hardening (Go Binary):** Replace legacy flat state/WS with SQLite OCC, wire the `gemini-decision-1` Decisions API client (with local heuristic fallback), implement Git worktree lease isolation, and ship `kora tools doctor/sync`.
2. **Phase 2 — Multi-Harness ACP/MCP & Clean Verifiers:** Standardize harness adapters (Claude Code, Antigravity, Codex, OpenCode, Hermes, Pi), enforce `black_box_only` verifier contexts for `Shardy`/`Vicky`/`Sarth`, and connect BYOK AI Gateway budget caps.
