
# `varena` v3.0 System Flaws & Architecture Post-Mortem

> **Location:** `.varena/VARENA_SYSTEM_FLAWS_REPORT.md` (Private Studio Report)
> **Scope:** Full analysis of collaboration, design flow, tool calling, optimization, and testing flaws observed during the `connect` session (2026-12-12).
> **Authors:** Rit (`CEO`), Disha (`HR`), Prash (`Tech Lead`), Vicky & Sarth (`QA`), Shardy (`Security`)

---

## Executive Summary
While `varena` successfully guided `connect` from discovery through a working Android-tested PWA, the session exposed **7 structural flaws** in the `varena` orchestration framework itself. Most friction—extra design iterations, missed specialist delegation (`Sumedh`), bypassed QA tools (`Optics`), conflicting docs rules, and UI defects caught late by the user—stemmed from **telemetry theater masking single-thread execution**, **false-positive tool health checks**, **no enforced visual/skill gates**, and **contradictory rules between `AGENTS.md` and `Rules.md`**.

---

## 1. Collaboration & Agent Orchestration Flaws

### Flaw 1.1: Role-Play Telemetry vs. Real Subagent Isolation (`VARENA_DELEGATE_SUBAGENTS=true`)
- **What Happened:** `AGENTS.md` forbids inline specialist work by `Rit` and requires spawning subagents. In this session, only `Harsh` (`research`) and `image-generator` were invoked as true isolated subagents. `Susu`, `Isha`, `Prash`, `Ayush`, `Chetas`, `Sumedh`, `Vicky`, `Sarth`, `Shardy`, and `Disha` were mostly **emulated inline** in the main thread while emitting `varena emit` telemetry.
- **Root Cause:**
  1. `varena init` scaffolds `.agents/skills/` and `.agents/personas/`, but Antigravity's runtime `<subagents>` registry only exposed 4 subagents (`self`, `research`, `image-generator`, `cavecrew-builder`)—the 20 specialists were not auto-registered via `define_subagent` at session start.
  2. Iterative 1-file UI fixes via `invoke_subagent` add multi-turn latency, so the orchestrator silently bypassed delegation while still logging specialist names.
- **Fix for `varena`:**
  - Provide a `varena agents register` / bootstrap hook that maps `maker_lab`, `qa_track`, and `war_room` specialists cleanly to `define_subagent` (or explicitly allow `Rit` to batch micro-edits under a `fast-loop` flag without pretending a subagent ran).

### Flaw 1.2: Passive HR Provisioning & Missing Specialist Routing (`Sumedh` Ignored)
- **What Happened:** `Sumedh` (`media-sumedh`) is explicitly the owner of logos, backgrounds, `.webp`/`.svg` optimization, and media assets. Yet `Isha` and `Ayush` handled initial background extraction, high-res generation, and PWA icon creation until the user explicitly pointed out that `Sumedh` should own it.
- **Root Cause:**
  1. `varena staff` only runs once (and outputs a flat list of 10 recommended vault hires without keyword-triggered runtime auto-routing).
  2. `media-sumedh/SKILL.md` only mentions PDFs, PPTX decks, banners, and FFmpeg demo videos—it does **not** explicitly claim **app logos, PWA adaptive icons, and CSS/WebP/SVG background assets**, so the orchestrator treated app icons and backgrounds as `Isha`/`Ayush` work.
- **Fix for `varena`:**
  - Add an **Asset & Media Gate** in `AGENTS.md` + `media-sumedh/SKILL.md`: any task involving `public/backgrounds/*`, `icon.*`, `pwa-*.png`, `.webp`, `.svg`, or `image-generator` MUST route to `Sumedh` (`media-sumedh`) and auto-hire `sumedh` via `Disha`.

### Flaw 1.3: Mid-Flight Skill Installs Without Roundtable Alignment
- **What Happened:** When `elayadesign/ai-design-skills` (`landing-page-design`) was installed mid-Phase 4, `Disha` copied the skill into `.agents/skills/`, and code was immediately edited—skipping a Roundtable sync. As a result, unrequested background toggles were left in, kinetic logo animation was dropped, and the mobile view shipped with textbook paragraphs before a second pass fixed it.
- **Root Cause:** `hr-disha/SKILL.md` ends at installation + `varena tools sync`; there is no mandatory **"Skill-Ingestion Micro-Roundtable"** gate requiring `Rit + Disha + affected specialist` to agree on how the new skill overrides or blends with `docs/DESIGN.md`.
- **Fix for `varena`:**
  - Update `hr-disha/SKILL.md`: after any `npx skills add` mid-project, trigger a mandatory 4-line Roundtable alignment (`vdocs/ROUNDTABLE_LOG.md`) reconciling conflicts with `docs/DESIGN.md` before editing files.

---

## 2. Tool Calling & Environment Verification Flaws

### Flaw 2.1: `varena tools doctor` False-Positive Masking & `tools.registry.json` Desync
- **What Happened:** `.varena/tools.registry.json` marked `"Optics CLI": "enabled": false` and `"FFmpeg CLI": "enabled": false` even though `optics.exe` (`1.11.7`) and `ffmpeg` (`7.1`) were installed on the machine. Worse, `varena tools doctor` reported:
  ```text
  optics    OK    (Playwright / Gradle)
  ffmpeg    OK    (Static PNG/SVG assets)
  ```
  Wait—printing `OK` alongside the **fallback name** deceived both the user and agents! In reality, `optics doctor` (`5 ok, 18 warning(s)`) showed `optics-framework` lacked `playwright`, `appium`, and a `config.yaml` inside its `uv` venv—causing QA to skip Optics completely until the user asked why Optics wasn't used.
- **Root Cause:** `varena tools doctor` checks neither the tool's own diagnostic (`optics doctor`) nor `enabled` status cleanly, and conflates "fallback available" with `OK`.
- **Fix for `varena`:**
  1. Distinguish `OK (Native)` vs `FALLBACK (<alt>)` vs `UNCONFIGURED (needs setup)` in `varena tools doctor`.
  2. When a tool binary exists on PATH (`optics`, `ffmpeg`, `adb`), auto-update `tools.registry.json` `"enabled": true` and run `<tool> doctor` if supported.

### Flaw 2.2: Missing Package/Toolchain Preflight for Browser & Mobile Testing
- **What Happened:** `npx playwright` failed initially because Playwright browsers weren't downloaded; `node` scripts in `scratch/` failed ESM resolution for `playwright` until `npm i -D playwright` ran; `emulator` wasn't on PATH; and `adb` had transient `offline`/`unauthorized` states.
- **Fix for `varena`:**
  - Standardize a `varena tools doctor --phase <1..7>` command that tests **actual execution capability** (e.g., for Phase 5 Web/Android: verify `playwright` importable + system browser `msedge`/`chrome` reachable, `adb devices` authorized, and `optics doctor` engine status) *before* Phase 5 starts.

---

## 3. Design & Prototyping Pipeline Flaws

### Flaw 3.1: Google Stitch MCP Limitations Not Modeled in `stitch-design-workflow`
- **What Happened:** `Isha` generated 10+ screens across two Stitch projects because:
  1. `generate_screen_from_text` was called instead of `edit_screens` early on.
  2. Stitch MCP's API (`update_screen.json`, `edit_screens.json`) has **zero `delete_screen`**, **zero canvas X/Y alignment**, and `edit_screens` still appends a new node on Stitch's web canvas—causing cluttered rows that frustrated the user.
- **Root Cause:** `designer-isha/SKILL.md` and `stitch-design-workflow/SKILL.md` assumed Stitch behaves like Figma (`use_figma` has full node delete/position control), without documenting Stitch MCP's real API constraints.
- **Fix for `varena`:**
  - Add a **Pre-Stitch Lock Checklist** to `designer-isha/SKILL.md`: lock nav style (icons-only vs labels), layout scope (full-screen vs boxed card), forbidden stamps, conditional hardware buttons (`NFC` only if supported), and exact screen inventory *before* the first Stitch API call. Document explicitly that `edit_screens` spawns new canvas nodes and Stitch MCP cannot align X/Y coordinates.

### Flaw 3.2: Unvalidated First-Open Data & Visual Assumptions
- **What Happened:**
  1. `seed.ts` silently pre-filled fake user data (`Ritesh Gharat`, fake events/connections) on first load—violating zero-signup user-owned onboarding.
  2. Initial backgrounds used low-res Pinterest `.jpg` screenshots that pixelate on HiDPI displays.
  3. PWA launcher icons (`pwa-192x192.png`) exceeded Android's adaptive maskable safe zone (~50% center), causing clipping on the user's Samsung launcher.
- **Fix for `varena`:**
  - Add a **Zero-Fake-Seed Rule** for local-first apps in `frontend-ayush/SKILL.md`.
  - Add an **Asset Quality Gate** in `media-sumedh/SKILL.md`: ban low-res `<1080px` raster backgrounds (prefer `.svg` vectors or `>=1080p` `.webp`) and enforce a **50% center safe zone** for all Android `maskable` PWA icons.

---

## 4. Optimization, State Tracking & Testing Flaws

### Flaw 4.1: `AGENTS.md` vs. `Rules.md` Contradiction on `AUDIT.md` & State Sync
- **Contradiction Found:**
  - `AGENTS.md` (Section 4, Mode 3 `evaluation`) states: *"Exit Gate: `vdocs/EVAL_REPORT.md` + `vdocs/AUDIT.md` (zero open Criticals)."*
  - `Rules.md` (Section 3, line 31) states: *"Delete `vdocs/AUDIT.md` once fixes verify; save only sanitized takeaways to `vdocs/LESSONS.md`."*
- **State Desync Found:**
  - `varena mode tinkering` updated `.varena/PROJECT_STATE.json` to `current_phase: 2`, leaving Phases 3, 4, and 5 out of sync until manually edited, because `varena mode` only tracks 4 modes while `AGENTS.md` tracks 7 phases.
- **Fix for `varena`:**
  - Reconcile `AGENTS.md` and `Rules.md` (either keep `vdocs/AUDIT.md` as the git-ignored Phase 5 artifact, or standardize on `vdocs/EVAL_REPORT.md` only).
  - Add `varena phase <1..7>` to sync `PROJECT_STATE.json`, `vdocs/PHASES.md`, and `vdocs/Active_Context.md` atomically.

### Flaw 4.2: Missing Pre-Gate Visual Screenshot & PWA Dev/Prod Checks
- **What Happened:**
  1. Bugs like `.ticket-perforation` stray circles (`p-6` without `overflow-hidden`), desktop scrolling, textbook landing copy, and missing mobile `Install App` (`beforeinstallprompt` missed when only mounted in child view) reached user review before being caught.
  2. Testing initially ran against Vite dev assumptions (where SW & `beforeinstallprompt` are disabled) rather than `vite preview` + `adb reverse` + manifest verification.
- **Fix for `varena`:**
  - Make **Self-Screenshot Visual Inspection mandatory inside Phase 4** (`frontend-ayush`): Ayush MUST capture and inspect `desktop` (`1440×900`) and `mobile` (`390×844`) screenshots *using `read_file` vision* before calling the Phase 4 Gate!
  - Make **Production PWA + ADB Checklist mandatory in Phase 5** (`alpha-qa-vicky` / `chaos-qa-sarth`): verify `manifest.webmanifest`, `sw.js`, `beforeinstallprompt` capture, and `package.json` `"test"` script existence.

### Flaw 4.3: Token Economy (`caveman-protocol`) Drift
- **What Happened:** `VARENA_CAVEMAN_MODE=full` is configured in `.varena/.env`, yet fast iterative UI responses frequently reverted to standard multi-sentence prose even outside MCQs/plans/security warnings.
- **Fix for `varena`:**
  - Enforce caveman `full` strictly on status/build updates and reserve normal prose strictly for MCQs, `explain-before-acting`, and error explanations.

---

## 5. Prioritized Upgrade Checklist for `varena`

| Priority | Component | Exact Change Needed |
| :--- | :--- | :--- |
| **P0** | `varena tools doctor` & `tools.registry.json` | Separate `OK (Native)` vs `FALLBACK` vs `UNCONFIGURED`; run real sub-diagnostics (`optics doctor`, `adb devices`); auto-enable installed binaries. |
| **P0** | `AGENTS.md` vs `Rules.md` | Resolve `vdocs/AUDIT.md` keep-vs-delete contradiction; add `varena phase <1..7>` CLI command. |
| **P0** | `frontend-ayush/SKILL.md` | Mandate Playwright screenshot capture + `read_file` visual inspection **before** Phase 4 Gate; ban fake seed profiles on zero-signup apps. |
| **P1** | `media-sumedh/SKILL.md` + `AGENTS.md` | Explicitly assign app logos, PWA safe-zone icons (50% center), and `.svg`/`.webp` background optimization to `Sumedh`. |
| **P1** | `hr-disha/SKILL.md` | Mandate a Micro-Roundtable alignment after any mid-flight `npx skills add` or `varena hire`. |
| **P1** | `designer-isha/SKILL.md` | Add Pre-Stitch Lock Checklist and document Stitch MCP's lack of `delete_screen` / X-Y positioning. |
| **P2** | `alpha-qa-vicky/SKILL.md` | Scaffold a repeatable `npm test` / `optics` config automatically instead of one-off scratch scripts. |

---

## 6. Deep Architecture Review: Tool Awareness, Orchestrator, `SOUL.md` & Reward System

### 6.1 Do Agents Actually Know Which Tools to Use?
- **Current Reality:** Partially on paper, broken at runtime.
  - `.agents/personas/*.md` and `.varena/tools.registry.json` list tool names, **but** `.varena/tools.registry.json` shipped with `"Optics CLI": enabled: false` and `"FFmpeg CLI": enabled: false` even though `optics.exe` (`1.11.7`) and `ffmpeg` (`7.1`) exist on PATH.
  - Meanwhile, `varena tools doctor` printed `OK (Playwright / Gradle)` next to `optics`, masking that `optics doctor` actually had `18` warnings (`playwright`, `appium`, and `config.yaml` missing).
  - **Fix:** `varena` must auto-sync `tools.registry.json` against actual binary/health checks (`optics doctor`, `adb devices`, `ffmpeg -version`) and bind the verified active tool list directly into each agent's prompt before spawning.

### 6.2 Does `varena` Have a Real Orchestrator Like Antigravity `/teamwork`, `/goal`, or `/swarm`?
- **Current Reality:** **No.** Inspection of `.agents/personas/rit.md` revealed it is literally **`6` bytes (`# Rit`)**—completely empty.
  - Antigravity's `/swarm`, `/teamwork`, `run_workflow`, and `invoke_subagent` use real isolated agent turns, parallel DAG execution, message boards, and isolated workspaces (`workspace: "share"` / `"branch"`).
  - `varena` currently fakes multi-agent collaboration via single-thread role-switching and `varena emit` dashboard pings (`only Harsh and image-generator ran as real subagents`).
  - **Fix:** Upgrade `Rit` (`rit.md`) + `varena` into a real orchestrator backed by Antigravity `define_subagent` + `invoke_subagent` / `run_workflow` (for parallel multi-file / multi-role stages):
    1. Auto-register the active phase's specialists as real subagents at `varena init` / session start with scoped tools (`research`, `Ayush`, `Chetas`, `Sumedh`, `Vicky`, `Sarth`, `Shardy`).
    2. Use `run_workflow` (`parallel` / `pipeline` / `phase`) for multi-agent stages (e.g., Roundtable, parallel `Ayush` + `Chetas`, sequential `Vicky -> Sarth -> Shardy`).
    3. Enforce `/goal`-style deterministic exit gates (`tsc`, `vite build`, `playwright` screenshot inspection via `read_file`, `varena scrub`) before advancing.

### 6.3 Should Agents Have `SOUL.md` to Personalize & Remember Mistakes?
- **Current Reality:** **Missing.** `.agents/personas/<name>.md` is a static 16-line card, and `vdocs/LESSONS.md` is a passive, project-local markdown file that is **never injected into future agent prompts** across projects.
- **Fix — Two-Tier `SOUL.md` Architecture (`~/.varena/souls/<agent>.md` + `.varena/souls/<agent>.md`):**
  1. **Personality & Non-Negotiables:** Tone, craft standards, tool ownership (e.g., `Sumedh` = icons, safe-zone masks, WebP/SVG backgrounds; `Isha` = Pre-Stitch checklist; `Rit` = zero inline code).
  2. **Scar Memory (`Never Again`):** Every time a mistake is logged for an agent in `vdocs/LESSONS.md`, promote the universal rule to `~/.varena/souls/<agent>.md` so **every future project** injects that agent's past mistakes straight into its subagent `SystemPrompt`.

### 6.4 Should `varena` Add a Reward-Based System?
- **Verdict:** **Yes — ONLY if rewards are 100% deterministic and affect runtime routing** (never LLM self-grading, which causes Goodhart's Law reward hacking).
- **Proposed Deterministic Reputation Ledger (`~/.varena/reputation.json`):**
  - **Objective Rewards (`+`):**
    - `+10` Zero user-reported visual/UX regressions on first review after passing self-screenshot check.
    - `+5` Using native verified toolchain (`optics`, `ffmpeg`, `Context7`, `Stitch`) instead of silent fallback.
    - `+5` Accurate delegation (`Disha` wakes `Sumedh` for media/logos; `Rit` spawns real subagent).
  - **Objective Penalties (`-`):**
    - `-15` User catches visual/UX/onboarding bug missed by Phase 4 self-check (e.g., clipped PWA icon, stray circles, fake seed data, scrolling overflow).
    - `-10` Bypassing specialist owner (`Sumedh` skipped) or repeating a documented `SOUL.md` / `LESSONS.md` scar.
    - `-20` Contradictory rule violation or unverified `PASS` claim.
  - **How Score Changes System Behavior (The Feedback Loop):**
    1. **Dynamic Model/Effort Escalation:** Score drop auto-upgrades that agent from `flash` -> `pro` (`VARENA_HEAVY_MODEL`) and triggers a mandatory `goal-loop-me` verification pass before showing output to the user.
    2. **Auto-Scar Injection:** Any penalty (`<= -10`) writes a mandatory rule into `~/.varena/souls/<agent>.md`.
    3. **Autonomy Gate:** High-reputation agents qualify for `varena auto on`; low-reputation agents force manual CEO/user verification gates.

### 6.5 Automatic Post-Session Chat Retrospective (`varena retro` — Never Repeat Mistakes)
- **Requirement:** At the end of every phase gate or final launch state, `varena` should **automatically analyze the full conversation transcript, `.varena/events.jsonl`, and user corrections**—without waiting for the user to ask—so mistakes never repeat in future sessions.
- **Automated Pipeline (`varena retro --auto`):**
  1. **Signal Extraction:** Scan the session transcript for user friction signals (*"why is this...", "not working", "remove this", "I told you..."*), failed tool calls, skipped specialists, and Phase 4/5 visual regressions.
  2. **Root-Cause Attribution:** Map each friction item to the responsible agent (`Isha`, `Ayush`, `Sumedh`, `Disha`, `Vicky`, `Rit`) and verify against actual files/commands.
  3. **Write Dual Memory:**
     - Append full **Problem -> Actions -> Outcome -> What We Learned** entry to project `.varena/vdocs/LESSONS.md`.
     - Promote concise 1-line **`NEVER AGAIN:`** rules directly into the global **`~/.varena/souls/<agent>.md`** and update **`~/.varena/reputation.json`**.
  4. **Zero-Friction Next Session:** On the next `varena init` / `varena hydrate`, `varena` automatically injects each agent's `SOUL.md` scars into `.agents/personas/<agent>.md` and `define_subagent` `SystemPrompt`s before a single line of code is written.

### 6.6 Real Adversarial Roundtable & "Concept -> Real-World Executable Product" Bridge
- **Problem Observed:**
  1. **Scripted Single-Model Roundtable Theater:** `roundtable-conference` currently writes `Role (Name)> : ...` lines sequentially inside a single LLM turn. Because one model plays all 8 voices simultaneously, there is **no genuine independent debate**, minimal challenge of weak assumptions, and rapid premature consensus rather than opening up bold new ways to build the idea.
  2. **Concept-Level Drift Instead of Real-World Executability:** Without hard adversarial pushback (`Architect` vs. `Research` vs. `PM` vs. `QA` vs. `CFO`), ideas risk staying abstract concepts ("3 sharing modes", "Radar", "Luma sync") instead of forcing a **Concept -> Real-World Working Product** blueprint grounded in real OS/browser constraints, real user day-1 flows (zero fake data), and real device testing.
- **Required Fix for `varena`:**
  1. **True Multi-Agent Roundtable Execution (`invoke_subagent` / `run_workflow`):** Spawn real isolated agent turns (in parallel for Round 1 independent briefs with divergent options; Round 2 genuine cross-examination where `Shardy`, `Prash`, and `Harsh` MUST raise >= 1 concrete failure mode or alternative approach; Round 3 `Rit` binding decision).
  2. **Mandatory "Concept -> Executable Reality" Roundtable Exit Gate:** Every Roundtable MUST lock:
     - **3 Divergent Product/Tech Approaches** (not 1 obvious path), explicitly debating *why* an unexpected wedge wins.
     - **Real-World Execution Feasibility Matrix** (verified hardware/OS/API limits, real network/offline behavior, real first-time user empty state with zero fake seed data, exact deploy & real-device test plan).
     - **Executable Day-1 Vertical Slice:** What a real user can open, click, and verify end-to-end on real data/hardware in the very first build sprint.

### 6.7 Missing `/varena` Skill, `.claude/` Directory & Broken Transitive Skill Linking
- **Smoking-Gun Evidence (Verified on Disk):**
  - `D:\dev\cool-projects\varena\.agents\skills\` contains **80+ skills**, including `varena` (`/varena setup-local`, `setup-global`, `auto-on`, `auto-off`), `ponytail-audit`, `domain-modeling`, `vercel-composition-patterns`, `vercel-react-best-practices`, `vercel-optimize`, `vercel-react-view-transitions`, `caveman-commit`, `caveman-review`, `loop-me`, `context-save`, `context-restore`, `mcp-builder`, and `sub-skill-builder`.
  - Meanwhile, `D:\dev\etc\connect\.agents\skills\` is **missing** `varena`, `ponytail-audit`, `domain-modeling`, `vercel-composition-patterns`, `vercel-react-best-practices`, `caveman-commit`, `caveman-review`, `loop-me`, `context-save`, `context-restore`, `mcp-builder`, and `sub-skill-builder`!
  - Furthermore, `D:\dev\etc\connect\.claude\` **does not exist at all (`NO_CLAUDE_DIR`)**, breaking `AGENTS.md` references to `.claude/agents/<name>.md` and slash commands (`/varena`, `/ponytail-audit`).
- **Root Causes:**
  1. `varena init` only links Core 7 + HR + a minimal subset of global skills, **forgetting the `varena` master control skill itself** and mandatory gate skills (`ponytail-audit`, `caveman-commit`, `caveman-review`, `context-save`, `context-restore`).
  2. `varena hire <agent>` does not recursively resolve `Deep Referenced Skills` from each specialist's `SKILL.md` (e.g., `frontend-ayush` references `vercel-composition-patterns`, `vercel-react-best-practices`, `ponytail-audit`, none of which were linked when `varena hire ayush` ran).
  3. Cross-harness generation skips `.claude/agents/<name>.md` and `.claude/commands/` (or Antigravity workflows) unless explicitly synced.
- **Required Fix for `varena` (`internal/cli/` & `internal/hr/`):**
  1. **Always link `varena` + Core Gate Skills on `varena init`:** `varena`, `ponytail-audit`, `ponytail-review`, `caveman`, `caveman-commit`, `caveman-review`, `context-save`, `context-restore`, `loop-me`, `goal-loop-me`, `explain-before-acting`, `find-skills`, `mcp-builder`, `sub-skill-builder`.
  2. **Transitive `Deep Referenced Skills` Resolution on `varena hire`:** Parse `Deep Referenced Skills` in the agent's `SKILL.md` / `.varena/vault/` and copy/link every dependency automatically into `.agents/skills/` (and `.claude/`).
  3. **Generate `.claude/agents/<id>.md` + Slash Command Wrappers:** Ensure `/varena` and all active specialist agents exist across `.agents/`, `.claude/`, and Antigravity workflows, and sync `varena` repo `.agents/skills/*` -> `~/.varena/vault/` cleanly during `varena setup` / `install`.

### 6.8 On-Demand Missing Skill Discovery/Download & Hierarchical Agent Communication
- **Gaps Identified:**
  1. **No Auto-Search & Vault Caching for Missing Skills:** When a required skill is absent from `.agents/skills/` and `~/.varena/vault/`, agents either skipped it or asked the user instead of having `Disha` search (`find-skills` / `npx skills find`), download via `npx skills add`, and cache into `~/.varena/vault/` for cross-project reuse.
  2. **Flat Unstructured Agent Messaging (No True Org Hierarchy):** `AGENTS.md` defines an MNC org chart (`CEO -> Department Leads -> Execution Specialists`), yet `events.jsonl` only tracks flat `{ agent, status, msg }` strings—there is no enforced escalation path (`Specialist -> Dept Lead -> HR/CEO`), no peer handoff packet, and no `parent_agent` / `to_agent` routing in `varena emit` / `send_message`.
- **Required Fix:**
  1. **Auto-Download Missing Skills (`hr-disha` + `varena hr/tools`):** When a task needs a missing skill, `Disha` runs `find-skills` (`npx skills find <query>`), presents the exact skill + source to install (or auto-installs under `VARENA_AUTO_MODE=true`), saves it to `.agents/skills/` **and** `~/.varena/vault/`, and runs a Micro-Roundtable sync.
  2. **Hierarchical Communication Protocol (`routing.json` + `varena emit --from/--to`):**
     - **Chain of Command:** `CEO (Rit)` <-> **Department Leads** (`Susu`, `Isha`, `Prash`, `Shardy`, `Raj`, `Disha`) <-> **Execution Teams** (`Ayush`/`Chetas`/`Mohit`/`Gurya`/`Tejas`/`Vish`/`Sumedh` under `Prash`/`Isha`; `Vicky`/`Sarth` under `Shardy`; `Prem`/`Hritik`/`Deven` under `Rit`/`Raj`).
     - Extend `varena emit` & subagent `send_message` with structured `--from`, `--to`, `--kind <brief|handoff|escalation|veto|signoff>` so the dashboard and logs display real **hierarchical delegation & escalation trails**.
