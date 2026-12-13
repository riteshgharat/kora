---
name: varena
description: >
  Master control skill for the varena studio. Supports subcommands:
  `/varena setup-local` (customize agent names/personas & git-ignore rules for the current project),
  `/varena setup-global` (save global agent names/personas & defaults to ~/.varena/profile.json),
  `/varena auto-on` (enable autonomous post-roundtable execution per PROJECT_MODE), and
  `/varena auto-off` (restore manual phase-gate MCQ checkpoints).
---

# `/varena` — Studio Setup & Autopilot Skill

Parse the subcommand passed after `/varena`:
- `setup-local` -> Local project agent customization & git-privacy setup
- `setup-global` -> Global user profile setup (`~/.varena/profile.json`)
- `auto-on` -> Autonomous execution after Roundtable (`VARENA_REQUIRE_PHASE_GATES=false`)
- `auto-off` -> Manual phase-gate checkpoints (`VARENA_REQUIRE_PHASE_GATES=true`)

If no subcommand is given, display a concise 4-line command reference and ask which subcommand the user wants to run.

---

## 0. Studio CLI & Protocol Reference
- **Atomic Phase Sync**: `varena phase <1..7>` updates `.varena/PROJECT_STATE.json`, `.varena/vdocs/PHASES.md`, and `.varena/vdocs/Active_Context.md` together.
- **Retrospective & Reputation**: `varena retro --auto` runs at every phase gate and final wrap-up to record `.varena/vdocs/LESSONS.md`, promote scars to two-tier `SOUL.md` (`~/.varena/souls/` + `.varena/souls/`), and update `~/.varena/reputation.json` (`<90` escalates to `VARENA_HEAVY_MODEL` + mandatory verify loop).
- **MNC Telemetry**: `varena emit --from <Sender> --to <Recipient> --kind <brief|handoff|escalation|veto|signoff> --agent "<Name>" --role "<Role>" --status "<active|idle|blocked>" --msg "<Action>"`.
- **Interactive Questions**: Prefer `ask_user_question` MCP (`varena mcp` / dashboard modal) with automatic structured chat MCQ fallback when offline/headless.

---

## 1. `/varena setup-local`

Customize agent names, personas, and git-push safety **for the current workspace only** without altering global `~/.varena/profile.json`.

### Steps
1. **Check workspace**: Verify `.varena/agents.config.json` exists (if missing, run `varena init` first or ask the user for `PROJECT_MODE`). Check if `~/.varena/profile.json` exists.
2. **Ask 3 crisp MCQs** (include `Other: <type your own>`):
   - **Q1 (Roster Source)**:
     - `A) Import from global profile (~/.varena/profile.json)` *(if present, Recommended)*
     - `B) Role-Titles Only (no personal names anywhere)`
     - `C) Customize Core 7 + HR names (keep or auto-keep specialists)`
     - `D) Customize all 20 agent names`
     - `E) Other: <type your own>`
   - **Q2 (Git Push Safety for `AGENTS.md`, `CLAUDE.md`, `Rules.md`)**:
     - `A) Add AGENTS.md, CLAUDE.md, Rules.md, .agents/, .claude/ to .gitignore (Recommended)`
     - `B) Keep tracked in Git, but strip personal names (Role-Titles Only)`
     - `C) Leave .gitignore unchanged`
   - **Q3 (Custom Names — only if B/C/D chosen)**:
     - Present a compact table of `Role -> Current Name` and ask the user to reply with replacements (e.g., `ceo=Atlas, pm=Nova, architect=Orion`).
3. **Apply locally**:
   - Update `name` (and `avatar` if requested) in `.varena/agents.config.json`. **NEVER change** stable `id`, `role`, `skill_folder`, `region`, or `phase` so routing and `varena emit` stay intact.
   - Update `.gitignore` per Q2 choice (deduplicated).
   - If Q2=B or names changed, update `AGENTS.md`, `CLAUDE.md`, and `Rules.md` in the project root to match (Role-Titles Only if Q2=B, or custom names if Q2=A/C).
   - Emit telemetry: `varena emit --agent "<CEO_NAME>" --role "CEO & Orchestrator" --status "idle" --tool "varena" --tool-type "skill" --msg "Local studio setup updated"`.

---

## 2. `/varena setup-global`

Configure the user's **global** agent roster and preferences in `~/.varena/profile.json` so future projects can reuse the same custom team.

### Steps
1. **Check global home**: Inspect `~/.varena/profile.json` and `~/.varena/vault/`.
2. **Ask 3–4 crisp MCQs**:
   - **Q1 (Global Roster Preset)**:
     - `A) Custom names for Core 7 + HR (Recommended)`
     - `B) Role-Titles Only (privacy-first, no personal names)`
     - `C) Custom names for all 20 agents`
     - `D) Keep default studio names`
     - `E) Other: <type your own>`
   - **Q2 (Default `PROJECT_MODE` for new projects)**:
     - `A) mvp ($0-$20/mo) (Recommended)`
     - `B) hackathon ($0 strict)`
     - `C) bootstrap ($20-$200/mo)`
     - `D) prod (Production scale)`
   - **Q3 (Default Git Safety for `AGENTS.md`, `CLAUDE.md`, `Rules.md`)**:
     - `A) Gitignore instruction files by default (Recommended)`
     - `B) Role-Titles Only in shared instruction files`
3. **Save Global Profile**:
   - Write `~/.varena/profile.json` containing:
     - `schema_version`: `"1.0"`
     - `default_mode`: chosen `PROJECT_MODE`
     - `git_ignore_instructions`: boolean
     - `role_only_mode`: boolean
     - `roster`: map of stable `id` -> `{ "name": "...", "avatar": "...", "persona_note": "..." }`
   - Confirm where `~/.varena/profile.json` was saved and tell the user they can apply it to any repo anytime with `/varena setup-local` (choosing option A).

---

## 3. `/varena auto-on`

Enable **Autonomous Post-Roundtable Execution** so the studio runs end-to-end according to `.varena/PROJECT_STATE.json` (`PROJECT_MODE`) without pausing for Next-Step MCQs at every phase boundary.

### Steps & Guardrails
1. **Roundtable Gate Check**:
   - Check `.varena/PROJECT_STATE.json` (`active_mode`, `current_phase`) and verify `docs/PRD.md`, `docs/SECURITY.md`, and `vdocs/BUDGET.md` exist / Roundtable is complete.
   - If Roundtable is **not** complete yet, inform the user:
     - Enable auto-mode flag now, **but** complete Roundtable (Mode 1) with user sign-off first before autonomous Tinkering -> Evaluation -> Launch begins.
2. **Update `.varena/.env`**:
   - Set `VARENA_REQUIRE_PHASE_GATES=false` (use `varena config --set VARENA_REQUIRE_PHASE_GATES=false` if available, or edit `.varena/.env` directly).
   - Set `VARENA_AUTO_MODE=true` in `.varena/.env`.
3. **Autonomous Behavior Rules (while `auto-on`)**:
   - Still **strictly obey** `PROJECT_MODE` budget caps (`hackathon` $0, `mvp` $0-$20/mo, `bootstrap` $20-$200/mo, `prod`).
   - Still **strictly obey** `Shardy` (QA Lead & Security Auditor) Merge/Release Veto and `varena scrub` privacy checks.
   - Still **pause and ask** on: missing required tools/credentials, destructive operations (DB drops, force-pushes, paid spend above cap), or unrecoverable blockers.
   - Otherwise, advance autonomously across Design -> Architecture -> Build -> Alpha/Beta QA & Security -> Deploy/Launch per `PROJECT_MODE`, syncing phases via `varena phase <1..7>`, running `varena retro --auto` at every phase gate and final wrap-up, and emitting `varena emit --from <A> --to <B> --kind <brief|handoff|escalation|veto|signoff>` at every handoff.
4. **Emit telemetry**:
   - `varena emit --agent "<CEO_NAME>" --role "CEO & Orchestrator" --status "active" --tool "varena" --tool-type "skill" --msg "Autopilot ON: autonomous post-roundtable execution enabled"`.

---

## 4. `/varena auto-off`

Restore **Manual Phase-Gate Checkpoints** so the orchestrator stops and asks a Next-Step MCQ at every SDLC phase boundary.

### Steps
1. **Update `.varena/.env`**:
   - Set `VARENA_REQUIRE_PHASE_GATES=true` (via `varena config --set VARENA_REQUIRE_PHASE_GATES=true` or editing `.varena/.env`).
   - Set `VARENA_AUTO_MODE=false` in `.varena/.env`.
2. **Emit telemetry**:
   - `varena emit --agent "<CEO_NAME>" --role "CEO & Orchestrator" --status "idle" --tool "varena" --tool-type "skill" --msg "Autopilot OFF: manual phase-gate checkpoints restored"`.
3. Confirm to the user that manual phase gates are active again.
