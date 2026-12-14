package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"kora/internal/decision"
	"kora/internal/env"
	"kora/internal/harness"
	"kora/internal/hr"
	"kora/internal/mcp"
	"kora/internal/models"
	"kora/internal/profile"
	"kora/internal/retro"
	"kora/internal/soul"
	"kora/internal/state"
	"kora/internal/tools"
)

var publicDocTemplates = map[string]string{
	"PRD.md":          "# Product Requirements Document (PRD)\n\n> Owner: **Product Manager** | Critics: **Tech Lead / Architect**, **Growth, Business & GTM**\n\n## 1. Problem Statement\n## 2. Target Personas\n## 3. Value Proposition & North Star Metric\n## 4. User Stories & Acceptance Criteria\n## 5. MoSCoW Prioritization\n",
	"SPEC.md":         "# Technical & Functional Specification\n\n> Owner: **Product Manager** & **Tech Lead / Architect** | Critics: **Alpha QA & Test Architect**, **QA Lead & Security Auditor**\n\n## 1. Core Functional Workflows\n## 2. Edge Cases & Acceptance Criteria\n",
	"DESIGN.md":       "# UI/UX & Design System\n\n> Owner: **Product Designer - UI/UX** | Critics: **Web Frontend Engineer**, **QA Lead & Security Auditor**\n\n## 1. Information Architecture & User Flows\n## 2. Empty, Loading, Error & Offline States\n## 3. Design Tokens & WCAG AA/AAA Checklist\n",
	"ARCHITECTURE.md": "# System Architecture & ADRs\n\n> Owner: **Tech Lead / Architect** | Critics: **AI & ML Integration Expert**, **Backend Engineer**, **DevOps & SRE**\n\n## 1. System Topology\n## 2. Tech Stack & Rationale\n## 3. Non-Functional Requirements & ADRs\n",
	"SCHEMA.md":       "# Database Schema & Data Model\n\n> Owner: **Tech Lead / Architect** & **Backend Engineer** | Critics: **QA Lead & Security Auditor**\n\n## 1. Entities & Relationships\n## 2. Tables, Indexes & Tenant Isolation\n",
	"API.md":          "# API Contracts\n\n> Owner: **Tech Lead / Architect** & **Backend Engineer** | Critics: **Web Frontend Engineer**, **Cross-Platform App Engineer**\n\n## 1. Auth, ETag & Error Conventions\n## 2. Endpoints & Streaming Schemas\n",
	"SECURITY.md":     "# Security Model & Audit Checklist\n\n> Owner: **QA Lead & Security Auditor** | Critics: **Tech Lead / Architect**, **Blockchain & Web3 Expert**\n\n## 1. Threat Model & AuthZ Matrix\n## 2. OWASP Top 10 & AI Prompt-Injection Mitigations\n## 3. Ranked Audit Findings (P0-P3)\n",
}

var privateVDocTemplates = map[string]string{
	"Active_Context.md": "# Active Context\n\n- **Studio**: `kora`\n- **Active Lead**: Rit (CEO)\n- **Current Phase**: Phase 1 — Discovery\n",
	"BUDGET.md":         "# Budget & FinOps Ledger\n\n> Owner: **Raj** (CFO & FinOps Manager)\n\n| Service | Est. Monthly USD | Mode | Status |\n| :--- | :--- | :--- | :--- |\n| Local Dev / SQLite | $0.00 | hackathon+ | Active |\n",
	"GTM.md":            "# Growth, GTM & Social Playbook\n\n> Owners: **Hritik** & **Deven**\n",
	"LESSONS.md":        "# Studio Lessons Learned\n\n> Curated by **Rit** & **Shardy**\n",
	"LOG.md":            "# Swarm Trace Log (Caveman-Lite)\n\n",
	"PHASES.md":         "# Delivery Phases & Quality Gates\n\n",
	"REFERENCES.md":     "# User References, Taste & Assets Registry\n\n",
	"ROUNDTABLE_LOG.md": "# Corporate Roundtable Conference Log\n\n> Chair: **Rit** (CEO & Orchestrator) | Format: `Role (Name)> : ...`\n\n## Round 1 — Departmental Briefs & Deep Research Facts\n\n## Round 2 — Cross-Examination & Failure Modes\n\n## Round 3 — Binding Decision, Kanban & Doc Generation\n",
	"EVAL_REPORT.md":    "# Beta & Evaluation Report\n\n> Owners: **Vicky** & **Sarth** | Reviewer: **Shardy**\n\n",
	"AUDIT.md":          "# 85-Check Security & Privacy Audit (Git-Ignored)\n\n> Owner: **Shardy** (QA Lead & Security Auditor)\n\n",
	"TASKS.md": `# Sprint Kanban Board

## Backlog / Discovery
- [ ] Run deep research, competitor teardown & failure-mode facts (@Harsh)
- [ ] Run Phase 1 MCQ intake & lock MVP scope (@Susu)
- [ ] Validate budget caps for PROJECT_MODE (@Raj)
- [ ] Audit workforce & skill/MCP readiness (@Disha)

## Design, Arch & AI
- [ ] Collect visual reference MCQs & author DESIGN.md (@Isha)
- [ ] Lock SCHEMA.md, API.md & reliability/failure-mode plan (@Prash)

## In Progress / Building
- [ ] Implement core Web UI components (@Ayush)
- [ ] Implement Hexagonal API & DB migrations (@Chetas)

## Review / QA & Security
- [ ] Generate Optics YAML/CSV test suite (@Vicky)
- [ ] Run OWASP & /ponytail-audit gate (@Shardy)

## Deploy & GTM
- [ ] Configure CI/CD & zero-downtime deploy (@Prem)
- [ ] Instrument funnel telemetry & launch copy (@Hritik)
`,
}

// Init scaffolds .kora/, docs/, vdocs/, kora.manifest.json, links Core 7 + Disha, and updates .gitignore.
func Init(args []string, embeddedAgents fs.FS) error {
	flagSet := flag.NewFlagSet("init", flag.ContinueOnError)
	mode := flagSet.String("mode", "mvp", "PROJECT_MODE: hackathon|mvp|bootstrap|prod")
	shared := flagSet.Bool("shared", false, "Render Role-Titles Only instruction files so they can be safely tracked in Git")
	if err := flagSet.Parse(args); err != nil {
		return err
	}
	modeExplicit := false
	flagSet.Visit(func(f *flag.Flag) {
		if f.Name == "mode" {
			modeExplicit = true
		}
	})

	prof, _ := profile.LoadGlobalProfile()
	if !modeExplicit && prof != nil && isValidMode(prof.DefaultMode) {
		*mode = prof.DefaultMode
	}
	if !isValidMode(*mode) {
		return fmt.Errorf("invalid --mode %q (expected hackathon|mvp|bootstrap|prod)", *mode)
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	projectName := filepath.Base(cwd)

	// 1. Create directories
	dirs := []string{
		".kora", ".kora/vdocs", ".kora/avatars", ".kora/recordings",
		".kora/inspirations", ".kora/inspirations/moodboards", ".kora/inspirations/competitors", ".kora/inspirations/flows",
		"docs",
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(cwd, d), 0o755); err != nil {
			return err
		}
	}
	if err := writeTextIfMissing(filepath.Join(cwd, ".kora", "inspirations", "README.md"), inspirationsReadmeContent()); err != nil {
		return err
	}

	// 2. Write .kora/agents.config.json (20-agent roster: 7 Core + Disha hired, 12 in vault)
	defaults := models.DefaultAgents()
	agents := profile.ApplyProfile(defaults, prof)
	useRoleOnly := *shared || (prof != nil && prof.RoleOnlyMode)
	if err := writeJSONIfMissing(filepath.Join(cwd, ".kora", "agents.config.json"), agents); err != nil {
		return err
	}

	// 2b. Write .kora/routing.json and .kora/tools.registry.json
	if err := writeJSONIfMissing(filepath.Join(cwd, ".kora", "routing.json"), models.DefaultRoutingConfig()); err != nil {
		return err
	}
	if err := writeJSONIfMissing(filepath.Join(cwd, ".kora", "tools.registry.json"), tools.DefaultRegistry()); err != nil {
		return err
	}

	// 3. Write .kora/PROJECT_STATE.json
	st := models.ProjectState{
		Studio:        "kora",
		ProjectName:   projectName,
		ProjectMode:   *mode,
		ActiveMode:    "roundtable",
		CurrentPhase:  1,
		EstMonthlyUSD: 0,
		BudgetCap:     models.ModeBudgetCap(*mode),
		UpdatedAt:     time.Now().UTC(),
	}
	if err := writeJSONFile(filepath.Join(cwd, ".kora", "PROJECT_STATE.json"), st); err != nil {
		return err
	}

	// 3b. Sync installed CLIs in .kora/tools.registry.json based on PROJECT_MODE
	_, _ = tools.SyncInstalledTools(cwd, nil)

	// 4. Touch .kora/events.jsonl
	eventsPath := filepath.Join(cwd, ".kora", "events.jsonl")
	if _, err := os.Stat(eventsPath); os.IsNotExist(err) {
		seed := models.Event{
			ID:       fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			TS:       time.Now().UTC(),
			Agent:    models.CEOAgentName(agents),
			Role:     "CEO & Orchestrator",
			Region:   "war_room",
			Status:   "active",
			Kind:     "mode_changed",
			To:       "roundtable",
			Tool:     "cavecrew",
			ToolType: "skill",
			Msg:      fmt.Sprintf("Initialized kora v2.0.0-dev (%s mode, roundtable). Core 7 + Disha active.", *mode),
		}
		b, _ := json.Marshal(seed)
		if err := os.WriteFile(eventsPath, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}

	// 4b. Write .kora/.env (runtime & dashboard config)
	if err := writeTextIfMissing(filepath.Join(cwd, ".kora", ".env"), DefaultEnvContent(*mode)); err != nil {
		return err
	}

	// 5. Write docs/ (Git-tracked public blueprints) & vdocs/ (Git-ignored scratchpads)
	var pubList, privList []string
	for name, body := range publicDocTemplates {
		pubList = append(pubList, name)
		if err := writeTextIfMissing(filepath.Join(cwd, "docs", name), body); err != nil {
			return err
		}
	}
	for name, body := range privateVDocTemplates {
		privList = append(privList, name)
		rendered := profile.RenderText(body, defaults, agents, useRoleOnly)
		if err := writeTextIfMissing(filepath.Join(cwd, ".kora", "vdocs", name), rendered); err != nil {
			return err
		}
	}

	// 6. Install local instruction files (AGENTS.md, CLAUDE.md, Rules.md) & link Core 7 + HR Provisioner
	docsInstalled, _ := InstallRenderedInstructions(embeddedAgents, cwd, defaults, agents, useRoleOnly)
	linked := 0
	if vaultDir, err := hr.DefaultVaultDir(); err == nil {
		if embeddedAgents != nil {
			if sub, err := fs.Sub(embeddedAgents, ".agents"); err == nil {
				_, _, _ = hr.ExtractVault(sub, vaultDir)
			}
		}
		if n, err := hr.LinkCoreInitWithOptions(vaultDir, cwd, agents, useRoleOnly); err == nil {
			linked = n
		}
	}
	homeDir, _ := os.UserHomeDir()
	_ = soul.EnsureGlobalSouls(homeDir, agents)
	_ = soul.SyncLocalSouls(cwd, homeDir, agents)
	rep, _ := retro.LoadReputation(homeDir)
	_ = soul.InjectSoulsIntoWorkspace(cwd, agents, rep, useRoleOnly)

	// 7. Write kora.manifest.json
	manifest := models.Manifest{
		SchemaVersion: "2.0",
		Studio:        "kora",
		DefaultMode:   *mode,
		PublicDocs:    pubList,
		PrivateVDocs:  privList,
		KoraDirs: []string{
			".kora", ".kora/vdocs", ".kora/avatars", ".kora/recordings",
			".kora/inspirations", ".kora/inspirations/moodboards", ".kora/inspirations/competitors", ".kora/inspirations/flows",
		},
	}
	if err := writeJSONFile(filepath.Join(cwd, "kora.manifest.json"), manifest); err != nil {
		return err
	}

	// 8. Update .gitignore idempotently
	ignoreEntries := append(InstructionGitignoreEntries(), MediaGitignoreEntries()...)
	if *shared || (prof != nil && !prof.GitIgnoreInstructions) {
		ignoreEntries = MediaGitignoreEntries()
	}
	if err := ensureGitignore(filepath.Join(cwd, ".gitignore"), ignoreEntries); err != nil {
		return err
	}

	// 8b. Install pre-push scrub hook if .git/ exists and no pre-push hook is present yet
	_ = installPrePushHookIfMissing(cwd)

	// 9. Register workspace in ~/.kora/projects.json
	_ = RegisterProject(cwd)

	fmt.Printf("[kora] Initialized %q in %s mode (Core 7 + HR Provisioner, %d core skills linked, %d local rule files, 7 docs/, 11 .kora/vdocs/).\n", projectName, *mode, linked, docsInstalled)
	fmt.Println("[kora] Run `kora up` to launch the Virtual Agent Office.")
	return nil
}

// Hydrate reads kora.manifest.json and recreates missing vdocs/ and .kora/ without touching docs/.
func Hydrate() error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(cwd, "kora.manifest.json"))
	if os.IsNotExist(err) {
		if lraw, lerr := os.ReadFile(filepath.Join(cwd, "varena.manifest.json")); lerr == nil {
			fmt.Fprintln(os.Stderr, "[kora warning] legacy varena.manifest.json found; reading in fallback mode. Re-run `kora init` to generate kora.manifest.json.")
			raw = lraw
			err = nil
		}
	}
	if err != nil {
		return fmt.Errorf("kora.manifest.json not found (run `kora init` first): %w", err)
	}
	var m models.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}

	created := 0
	extraDirs := []string{
		filepath.Join(".kora", "vdocs"),
		filepath.Join(".kora", "inspirations"),
		filepath.Join(".kora", "inspirations", "moodboards"),
		filepath.Join(".kora", "inspirations", "competitors"),
		filepath.Join(".kora", "inspirations", "flows"),
	}
	for _, d := range append(m.KoraDirs, extraDirs...) {
		if strings.HasPrefix(d, ".varena") {
			d = ".kora" + strings.TrimPrefix(d, ".varena")
		}
		if err := os.MkdirAll(filepath.Join(cwd, d), 0o755); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(cwd, ".kora", "inspirations", "README.md")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(cwd, ".kora", "inspirations", "README.md"), []byte(inspirationsReadmeContent()), 0o644); err != nil {
			return err
		}
		created++
	}
	prof, _ := profile.LoadGlobalProfile()
	defaults := models.DefaultAgents()
	activeAgents := profile.ApplyProfile(defaults, prof)
	useRoleOnly := prof != nil && prof.RoleOnlyMode

	if _, err := os.Stat(filepath.Join(cwd, ".kora", "agents.config.json")); os.IsNotExist(err) {
		if err := writeJSONFile(filepath.Join(cwd, ".kora", "agents.config.json"), activeAgents); err != nil {
			return err
		}
		created++
	}
	if _, err := os.Stat(filepath.Join(cwd, ".kora", "PROJECT_STATE.json")); os.IsNotExist(err) {
		mode := m.DefaultMode
		if !isValidMode(mode) {
			mode = "mvp"
		}
		st := models.ProjectState{
			Studio: "kora", ProjectName: filepath.Base(cwd), ProjectMode: mode,
			CurrentPhase: 1, BudgetCap: models.ModeBudgetCap(mode), UpdatedAt: time.Now().UTC(),
		}
		if err := writeJSONFile(filepath.Join(cwd, ".kora", "PROJECT_STATE.json"), st); err != nil {
			return err
		}
		created++
	}
	if err := writeJSONIfMissing(filepath.Join(cwd, ".kora", "routing.json"), models.DefaultRoutingConfig()); err != nil {
		return err
	}
	if err := writeJSONIfMissing(filepath.Join(cwd, ".kora", "tools.registry.json"), tools.DefaultRegistry()); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(cwd, ".kora", "events.jsonl")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(cwd, ".kora", "events.jsonl"), []byte{}, 0o644); err != nil {
			return err
		}
		created++
	}
	if _, err := os.Stat(filepath.Join(cwd, ".kora", ".env")); os.IsNotExist(err) {
		mode := m.DefaultMode
		if !isValidMode(mode) {
			mode = "mvp"
		}
		if err := os.WriteFile(filepath.Join(cwd, ".kora", ".env"), []byte(DefaultEnvContent(mode)), 0o644); err != nil {
			return err
		}
		created++
	}
	for _, name := range m.PrivateVDocs {
		target := filepath.Join(cwd, ".kora", "vdocs", name)
		if _, err := os.Stat(target); os.IsNotExist(err) {
			body := privateVDocTemplates[name]
			if body == "" {
				body = fmt.Sprintf("# %s\n", strings.TrimSuffix(name, ".md"))
			}
			body = profile.RenderText(body, defaults, activeAgents, useRoleOnly)
			if err := os.WriteFile(target, []byte(body), 0o644); err != nil {
				return err
			}
			created++
		}
	}

	_, _ = tools.SyncInstalledTools(cwd, nil)

	agents, err := LoadAgents(cwd)
	if err != nil {
		agents = activeAgents
	}
	useRoleOnly = useRoleOnly || isRoleOnlyRoster(agents)
	if vaultDir, err := hr.DefaultVaultDir(); err == nil {
		_, _ = hr.LinkCoreInitWithOptions(vaultDir, cwd, agents, useRoleOnly)
	}
	homeDir, _ := os.UserHomeDir()
	_ = soul.SyncLocalSouls(cwd, homeDir, agents)
	rep, _ := retro.LoadReputation(homeDir)
	_ = soul.InjectSoulsIntoWorkspace(cwd, agents, rep, useRoleOnly)

	_ = RegisterProject(cwd)
	fmt.Printf("[kora] Hydrated %d missing local file(s). Existing docs/*.md untouched.\n", created)
	return nil
}

// Scrub scans docs/*.md and tracked instruction files for personal names, blocks AUDIT.md in docs/ or Git,
// and flags unmasked secrets.
func Scrub(args ...string) error {
	fsFlags := flag.NewFlagSet("scrub", flag.ContinueOnError)
	fixInstructions := fsFlags.Bool("fix-instructions", false, "Strip personal agent names from AGENTS.md, CLAUDE.md, Rules.md (Role-Titles Only)")
	installHook := fsFlags.Bool("install-hook", false, "Install .git/hooks/pre-push to run kora scrub before pushing")
	if err := fsFlags.Parse(args); err != nil {
		return err
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	if *installHook {
		hookPath, err := installPrePushHook(cwd)
		if err != nil {
			return err
		}
		fmt.Printf("[kora] Installed pre-push scrub hook -> %s\n", hookPath)
		if !*fixInstructions {
			return nil
		}
	}

	agents, err := LoadAgents(cwd)
	if err != nil {
		return err
	}
	if *fixInstructions {
		defaults := models.DefaultAgents()
		fixed := 0
		for _, name := range []string{"AGENTS.md", "CLAUDE.md", "Rules.md"} {
			p := filepath.Join(cwd, name)
			raw, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			updated := profile.RenderText(string(raw), defaults, agents, true)
			if updated != string(raw) {
				if err := os.WriteFile(p, []byte(updated), 0o644); err != nil {
					return err
				}
				fixed++
			}
		}
		fmt.Printf("[kora] Stripped personal names (Role-Titles Only) across %d instruction file(s).\n", fixed)
	}

	res, err := state.Scrub(cwd, agents)
	if err != nil {
		return err
	}
	if res.NamesReplaced == 0 {
		fmt.Println("[kora] Privacy check passed: 0 personal agent names found in docs/*.md.")
	} else {
		fmt.Printf("[kora] Scrubbed %d personal name(s) across %d file(s) in docs/.\n", res.NamesReplaced, res.FilesModified)
	}
	for _, s := range res.SecretsFound {
		fmt.Fprintf(os.Stderr, "[kora BLOCK] Unmasked secret in %s:%d (%s)\n", s.File, s.Line, s.Masked)
	}
	for _, mf := range res.MediaFiles {
		fmt.Fprintf(os.Stderr, "[kora BLOCK] Binary media file in docs/: %s (move to .kora/inspirations/ or ref/)\n", mf)
	}
	for _, leak := range res.InstructionLeaks {
		fmt.Fprintf(os.Stderr, "[kora BLOCK] Tracked/staged instruction file contains personal agent names: %s\n", leak)
	}
	if res.AuditBlocked {
		return fmt.Errorf("scrub blocked: %s", res.AuditReason)
	}
	if len(res.SecretsFound) > 0 {
		return fmt.Errorf("scrub blocked: %d unmasked secret(s) detected", len(res.SecretsFound))
	}
	if len(res.MediaFiles) > 0 {
		return fmt.Errorf("scrub blocked: %d binary media file(s) found in docs/", len(res.MediaFiles))
	}
	if len(res.InstructionLeaks) > 0 {
		return fmt.Errorf("scrub blocked: %d tracked instruction file(s) contain personal names (add to .gitignore or run `kora scrub --fix-instructions`)", len(res.InstructionLeaks))
	}
	return nil
}

// Auto toggles autonomous post-roundtable execution (`kora auto on|off|status`).
func Auto(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	envPath := filepath.Join(models.ResolveWriteStateDir(cwd), ".env")
	if _, err := os.Stat(envPath); os.IsNotExist(err) {
		return fmt.Errorf(".kora/.env not found (run `kora init` first)")
	}
	cfg := LoadEnvConfig(cwd)
	action := "status"
	if len(args) > 0 {
		action = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch action {
	case "status":
		fmt.Printf("[kora] AutoMode=%s (KORA_REQUIRE_PHASE_GATES=%s)\n", cfg["KORA_AUTO_MODE"], cfg["KORA_REQUIRE_PHASE_GATES"])
		return nil
	case "on":
		if err := state.CheckExitGate(cwd, "roundtable"); err != nil {
			fmt.Printf("[kora warning] Roundtable is not signed off yet (%v). Auto-pilot will engage after Roundtable sign-off.\n", err)
		}
		if err := saveEnvKey(envPath, "KORA_AUTO_MODE", "true"); err != nil {
			return err
		}
		if err := saveEnvKey(envPath, "KORA_REQUIRE_PHASE_GATES", "false"); err != nil {
			return err
		}
		agents, _ := LoadAgents(cwd)
		_ = AppendEvent(cwd, models.Event{
			ID:       fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			TS:       time.Now().UTC(),
			Agent:    models.CEOAgentName(agents),
			Role:     "CEO & Orchestrator",
			Region:   "war_room",
			Status:   "active",
			Kind:     "dispatch",
			Tool:     "kora",
			ToolType: "skill",
			Msg:      "Autopilot ON: autonomous post-roundtable execution enabled",
		})
		fmt.Println("[kora] Autopilot ON (KORA_AUTO_MODE=true, KORA_REQUIRE_PHASE_GATES=false).")
		return nil
	case "off":
		if err := saveEnvKey(envPath, "KORA_AUTO_MODE", "false"); err != nil {
			return err
		}
		if err := saveEnvKey(envPath, "KORA_REQUIRE_PHASE_GATES", "true"); err != nil {
			return err
		}
		agents, _ := LoadAgents(cwd)
		_ = AppendEvent(cwd, models.Event{
			ID:       fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			TS:       time.Now().UTC(),
			Agent:    models.CEOAgentName(agents),
			Role:     "CEO & Orchestrator",
			Region:   "war_room",
			Status:   "idle",
			Kind:     "dispatch",
			Tool:     "kora",
			ToolType: "skill",
			Msg:      "Autopilot OFF: manual phase-gate checkpoints restored",
		})
		fmt.Println("[kora] Autopilot OFF (KORA_AUTO_MODE=false, KORA_REQUIRE_PHASE_GATES=true).")
		return nil
	default:
		return fmt.Errorf("usage: kora auto <on|off|status>")
	}
}

// Emit appends a timestamped event to .kora/events.jsonl (< 2ms) and notifies a running server if up.
func Emit(args []string) error {
	fs := flag.NewFlagSet("emit", flag.ContinueOnError)
	agent := fs.String("agent", "", "Agent name")
	role := fs.String("role", "", "Agent role title")
	region := fs.String("region", "", "war_room|maker_lab|qa_track|mission_control|lounge")
	status := fs.String("status", "active", "active|idle|blocked")
	kind := fs.String("kind", "dispatch", "brief|handoff|escalation|veto|signoff|dispatch|artifact_ready|tool_blocked|mode_changed|hired|fired")
	from := fs.String("from", "", "Sender agent name")
	to := fs.String("to", "", "Target agent name")
	target := fs.String("target", "", "Alias for --to")
	tool := fs.String("tool", "", "Tool, MCP, CLI, or Skill name")
	toolType := fs.String("tool-type", "skill", "mcp|plugin|cli|skill")
	artifact := fs.String("artifact", "", "Artifact path or name")
	msg := fs.String("msg", "", "Action message")
	port := fs.Int("port", 4173, "Optional running kora server port")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *agent == "" {
		return fmt.Errorf("--agent is required")
	}
	kindVal := strings.TrimSpace(*kind)
	if kindVal == "" {
		kindVal = "dispatch"
	}
	if !models.IsValidEventKind(kindVal) {
		return fmt.Errorf("invalid --kind %q (expected brief|handoff|escalation|veto|signoff|dispatch|artifact_ready|tool_blocked|mode_changed|hired|fired)", kindVal)
	}
	if *role == "" {
		*role = *agent
	}
	toVal := *to
	if toVal == "" {
		toVal = *target
	}

	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	ev := models.Event{
		ID:       fmt.Sprintf("evt-%d", time.Now().UnixNano()),
		TS:       time.Now().UTC(),
		Agent:    *agent,
		Role:     *role,
		Region:   *region,
		Status:   *status,
		Kind:     kindVal,
		From:     *from,
		To:       toVal,
		Tool:     *tool,
		ToolType: *toolType,
		Artifact: *artifact,
		Msg:      *msg,
	}

	if err := AppendEvent(cwd, ev); err != nil {
		return err
	}

	// Best-effort fast local push to running UI server (120ms timeout)
	payload, _ := json.Marshal(ev)
	client := &http.Client{Timeout: 120 * time.Millisecond}
	resp, err := client.Post(fmt.Sprintf("http://127.0.0.1:%d/api/emit?skip_write=1", *port), "application/json", bytes.NewReader(payload))
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
	return nil
}

// Staff prints the HR staffing proposal based on docs/PRD.md & docs/ARCHITECTURE.md.
func Staff() error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	prop, err := hr.StaffPlan(cwd)
	if err != nil {
		return err
	}
	fmt.Printf("[HR] Matched tags: %v\n", prop.MatchedTags)
	fmt.Printf("[HR] Recommended hires: %v\n", prop.Agents)
	fmt.Printf("[HR] Skills to link: %v\n", prop.Skills)
	fmt.Println("Run `kora hire <agent|stack>` to provision from ~/.kora/vault/.")
	return nil
}

// Hire provisions an agent or stack from ~/.kora/vault/ into .agents/skills/.
func Hire(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: kora hire <agent|stack>")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	vaultDir, err := hr.DefaultVaultDir()
	if err != nil {
		return err
	}
	res, err := hr.Hire(cwd, vaultDir, args[0])
	if err != nil {
		return err
	}
	syncWorkspaceSouls(cwd)
	fmt.Printf("[HR] Hired %d specialist(s) (linked %d skill(s)).\n", len(res.HiredAgents), len(res.LinkedSkills))
	return nil
}

// HRCmd handles `kora hr <staff|hire|fire|find|add>` (Disha's HR provisioning & custom specialist hiring).
func HRCmd(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: kora hr <staff|hire|fire|find|add> ...")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "staff":
		return Staff()
	case "fire":
		return Fire(rest)
	case "find":
		query := strings.TrimSpace(strings.Join(rest, " "))
		if query == "" {
			return fmt.Errorf("usage: kora hr find <query>")
		}
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		vaultDir, _ := hr.DefaultVaultDir()
		res, err := hr.FindSkill(nil, cwd, vaultDir, query)
		if err != nil {
			return err
		}
		fmt.Printf("[HR] Skill search (%s) for %q:\n", res.Source, res.Query)
		if len(res.LocalMatches) > 0 {
			fmt.Printf("  local (.agents/skills): %v\n", res.LocalMatches)
		}
		if len(res.VaultMatches) > 0 {
			fmt.Printf("  vault (~/.kora/vault/skills): %v\n", res.VaultMatches)
		}
		if res.RemoteOutput != "" {
			fmt.Println(res.RemoteOutput)
		}
		return nil
	case "add":
		pkg, skillName, autoConfirm, err := parseHRAddArgs(rest)
		if err != nil {
			return err
		}
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		vaultDir, _ := hr.DefaultVaultDir()
		res, err := hr.InstallExternalSkill(nil, cwd, vaultDir, pkg, skillName, autoConfirm)
		if err != nil {
			return err
		}
		if res.NeedsConfirmation {
			fmt.Println(res.ConfirmPrompt)
			return nil
		}
		fmt.Printf("[HR] Installed skill(s) %v from %s.\n", res.SkillNames, res.Package)
		if len(res.VaultPaths) > 0 {
			fmt.Printf("[HR] Cached in vault: %v\n", res.VaultPaths)
		}
		if len(res.ClaudePaths) > 0 {
			fmt.Printf("[HR] Mirrored to .claude/skills: %v\n", res.ClaudePaths)
		}
		fmt.Println("[HR] Micro-Roundtable sync logged to .kora/vdocs/ROUNDTABLE_LOG.md.")
		return nil
	case "hire":
		fs := flag.NewFlagSet("hr hire", flag.ContinueOnError)
		id := fs.String("id", "", "Optional specialist ID")
		name := fs.String("name", "", "Custom specialist name")
		role := fs.String("role", "", "Custom specialist role title")
		region := fs.String("region", "maker_lab", "Studio region (war_room|maker_lab|qa_track|mission_control|lounge)")
		skills := fs.String("skills", "", "Comma-separated skill folder names")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if strings.TrimSpace(*name) == "" && strings.TrimSpace(*role) == "" {
			return Hire(fs.Args())
		}
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		vaultDir, _ := hr.DefaultVaultDir()
		var skillList []string
		if strings.TrimSpace(*skills) != "" {
			skillList = strings.Split(*skills, ",")
		}
		res, err := hr.HireCustom(cwd, vaultDir, hr.CustomHireSpec{
			ID:     *id,
			Name:   *name,
			Role:   *role,
			Region: *region,
			Skills: skillList,
		})
		if err != nil {
			return err
		}
		syncWorkspaceSouls(cwd)
		fmt.Printf("[HR] Hired custom specialist %v (linked %d skill(s), status=active).\n", res.HiredAgents, len(res.LinkedSkills))
		return nil
	default:
		return fmt.Errorf("unknown hr subcommand %q (expected staff|hire|fire|find|add)", sub)
	}
}

// Fire unlinks an agent or skill from .agents/skills/.
func Fire(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: kora fire <agent|skill>")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	res, err := hr.Fire(cwd, args[0])
	if err != nil {
		return err
	}
	fmt.Printf("[HR] Offboarded %d specialist(s) (unlinked %d skill(s)).\n", len(res.FiredAgents), len(res.UnlinkedSkills))
	return nil
}

// Phase shows the current phase or atomically sets phase 1..7 (`kora phase <1..7> [--force] [--no-retro]`).
func Phase(args []string) error {
	fs := flag.NewFlagSet("phase", flag.ContinueOnError)
	force := fs.Bool("force", false, "Bypass mode exit gate")
	noRetro := fs.Bool("no-retro", false, "Skip automatic retrospective on forward phase transition")
	if err := fs.Parse(normalizeBoolFlagArgs(args)); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		raw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), "PROJECT_STATE.json"))
		if err != nil {
			return err
		}
		var st models.ProjectState
		if err := json.Unmarshal(raw, &st); err != nil {
			return err
		}
		if spec, ok := state.PhaseSpecFor(st.CurrentPhase); ok {
			fmt.Printf("[kora] CurrentPhase=%d (%s) ActiveMode=%s (PROJECT_MODE=%s, lead=%s)\n", st.CurrentPhase, spec.Name, st.ActiveMode, st.ProjectMode, spec.Lead)
		} else {
			fmt.Printf("[kora] CurrentPhase=%d ActiveMode=%s (PROJECT_MODE=%s)\n", st.CurrentPhase, st.ActiveMode, st.ProjectMode)
		}
		return nil
	}
	phaseNum, err := strconv.Atoi(strings.TrimSpace(rest[0]))
	if err != nil {
		return fmt.Errorf("invalid phase %q (expected 1..7)", rest[0])
	}
	if !*force {
		envCfg := LoadEnvConfig(cwd)
		if eng, eerr := decision.NewEngine(decision.FactoryConfig{
			Engine: envCfg["KORA_DECISION_ENGINE"],
			APIKey: envCfg["GEMINI_API_KEY"],
		}); eerr == nil {
			gateRes, gerr := eng.GateCommand(context.Background(), decision.CommandRequest{
				Command: fmt.Sprintf("kora phase %d", phaseNum),
				Cwd:     cwd,
				Phase:   phaseNum,
			})
			if gerr == nil && gateRes.Verdict == decision.GateBlock {
				return fmt.Errorf("phase %d blocked by System 1 gate: %s", phaseNum, gateRes.Reason)
			}
		}
	}
	res, err := state.SetPhase(cwd, phaseNum, *force)
	if err != nil {
		return err
	}
	fmt.Printf("[kora] Phase set: Phase %d (%s) | mode=%s -> %s | lead=%s | region=%s\n",
		res.ToPhase, res.PhaseName, res.FromMode, res.ToMode, res.Lead, res.Region)
	if !*noRetro && (res.ToPhase > res.FromPhase || res.ToPhase == 7) {
		runBestEffortAutoRetro(cwd)
	}
	return nil
}

// Mode shows or transitions the 4-Mode State Machine (roundtable|tinkering|evaluation|launch).
func Mode(args []string) error {
	fs := flag.NewFlagSet("mode", flag.ContinueOnError)
	force := fs.Bool("force", false, "Bypass mode exit gate")
	noRetro := fs.Bool("no-retro", false, "Skip automatic retrospective on forward mode transition")
	if err := fs.Parse(normalizeBoolFlagArgs(args)); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		raw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), "PROJECT_STATE.json"))
		if err != nil {
			return err
		}
		var st models.ProjectState
		if err := json.Unmarshal(raw, &st); err != nil {
			return err
		}
		fmt.Printf("[kora] ActiveMode=%s (PROJECT_MODE=%s)\n", st.ActiveMode, st.ProjectMode)
		return nil
	}
	res, err := state.TransitionMode(cwd, rest[0], *force)
	if err != nil {
		return err
	}
	fmt.Printf("[kora] Mode transitioned: %s -> %s (region: %s)\n", res.FromMode, res.ToMode, res.Region)
	if !*noRetro && modeOrderIndex(res.ToMode) > modeOrderIndex(res.FromMode) {
		runBestEffortAutoRetro(cwd)
	}
	return nil
}

// Gate evaluates a command through Kora's System 1 safety gate (`kora gate "<command>"`).
func Gate(args []string) error {
	fs := flag.NewFlagSet("gate", flag.ContinueOnError)
	engineFlag := fs.String("engine", "", "System 1 decision engine (gemini-decision-1|heuristic|jev)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cmdStr := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if cmdStr == "" {
		return fmt.Errorf("usage: kora gate [--engine gemini-decision-1|heuristic] \"<command>\"")
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	envCfg := LoadEnvConfig(cwd)
	engineName := strings.TrimSpace(*engineFlag)
	if engineName == "" {
		engineName = envCfg["KORA_DECISION_ENGINE"]
	}
	eng, err := decision.NewEngine(decision.FactoryConfig{
		Engine: engineName,
		APIKey: envCfg["GEMINI_API_KEY"],
	})
	if err != nil {
		return err
	}
	res, err := eng.GateCommand(context.Background(), decision.CommandRequest{
		Command: cmdStr,
		Cwd:     cwd,
	})
	if err != nil {
		return err
	}
	fmt.Printf("[kora gate] verdict=%s confidence=%.2f engine=%s fallback=%v reason=%s\n",
		res.Verdict, res.Confidence, res.EngineUsed, res.FallbackUsed, res.Reason)
	if res.Verdict == decision.GateBlock || res.Verdict == decision.GateEscalate {
		return fmt.Errorf("command %sed by System 1 gate: %s", res.Verdict, res.Reason)
	}
	return nil
}

// HarnessCmd handles `kora harness list` to inspect detected local coding harnesses.
func HarnessCmd(args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch sub {
	case "list":
		statuses := harness.DefaultRegistry().List()
		fmt.Println("HARNESS       PROTOCOL    AVAILABLE  AUTHENTICATED  DETAIL")
		for _, s := range statuses {
			fmt.Printf("%-13s %-11s %-10v %-14v %s\n",
				s.Name, s.Protocol, s.Available, s.Authenticated, s.Detail)
		}
		return nil
	default:
		return fmt.Errorf("unknown harness subcommand %q (expected list)", sub)
	}
}

// EnvCmd handles `kora env <init|check|export [--shell ps|bash] [--raw]>`.
func EnvCmd(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: kora env <init|check|export [--shell ps|bash] [--raw]>")
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	rest := args[1:]
	switch sub {
	case "init":
		envPath, exPath, created, err := env.Init(homeDir)
		if err != nil {
			return err
		}
		if created {
			fmt.Printf("[kora] Created %s and %s\n", envPath, exPath)
		} else {
			fmt.Printf("[kora] Preserved existing %s; updated %s\n", envPath, exPath)
		}
		return nil
	case "check":
		entries := env.Check(homeDir, cwd)
		fmt.Print(env.FormatCheckTable(entries))
		return nil
	case "export":
		fs := flag.NewFlagSet("env export", flag.ContinueOnError)
		shellFlag := fs.String("shell", "", "Target shell syntax (ps|bash)")
		rawFlag := fs.Bool("raw", false, "Output raw unmasked values for shell evaluation")
		if err := fs.Parse(normalizeBoolFlagArgs(rest)); err != nil {
			return err
		}
		out, err := env.Export(homeDir, cwd, *shellFlag, *rawFlag)
		if err != nil {
			return err
		}
		if out != "" {
			fmt.Print(out)
		}
		return nil
	default:
		return fmt.Errorf("unknown env subcommand %q (expected init|check|export)", sub)
	}
}

// Retro runs a retrospective over .kora/events.jsonl and optional findings, updating LESSONS.md,
// promoting SOUL.md scars, and updating ~/.kora/reputation.json.
func Retro(args []string) error {
	fs := flag.NewFlagSet("retro", flag.ContinueOnError)
	autoFlag := fs.Bool("auto", false, "Auto-analyze events.jsonl (no-op if no actionable events)")
	agentID := fs.String("agent", "", "Target agent ID or name")
	problem := fs.String("problem", "", "Problem description")
	actions := fs.String("actions", "", "Step-by-step actions taken")
	outcome := fs.String("outcome", "", "Final outcome")
	learned := fs.String("learned", "", "What was learned")
	scar := fs.String("scar", "", "Reusable NEVER AGAIN scar rule to promote to SOUL.md")
	delta := fs.Int("delta", 0, "Explicit reputation score delta")
	notesFile := fs.String("notes", "", "Path to markdown/text notes file")
	editedBy := fs.String("edited-by", "", "Author attribution for LESSONS.md")
	roleOnly := fs.Bool("role-only", false, "Render Role-Titles Only when writing lessons and soul injections")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	homeDir, _ := os.UserHomeDir()
	prof, _ := profile.LoadGlobalProfile()
	agents, _ := LoadAgents(cwd)
	useRoleOnly := *roleOnly || (prof != nil && prof.RoleOnlyMode) || isRoleOnlyRoster(agents)

	res, err := retro.RunRetro(cwd, homeDir, retro.RetroOptions{
		Auto:      *autoFlag,
		AgentID:   *agentID,
		Problem:   *problem,
		Actions:   *actions,
		Outcome:   *outcome,
		Learned:   *learned,
		Scar:      *scar,
		Delta:     *delta,
		NotesFile: *notesFile,
		EditedBy:  *editedBy,
		RoleOnly:  useRoleOnly,
	})
	if err != nil {
		return err
	}
	if res.NoOp {
		fmt.Printf("[kora] Retro no-op: analyzed %d event(s), 0 actionable findings.\n", res.AnalyzedEvents)
		return nil
	}
	fmt.Printf("[kora] Retro complete: %d lesson(s) -> %s | scars_promoted=%d | reputation_updates=%d\n",
		res.LessonsWritten, res.LessonsPath, len(res.ScarsPromoted), len(res.ReputationUpdates))
	if len(res.ReputationUpdates) > 0 {
		ids := make([]string, 0, len(res.ReputationUpdates))
		for id := range res.ReputationUpdates {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			ar := res.ReputationUpdates[id]
			if ar.HeavyModelRequired {
				fmt.Printf("  [ESCALATED] %s score=%d tier=%s (KORA_HEAVY_MODEL + mandatory_verify_loop)\n", id, ar.Score, ar.Tier)
			} else {
				fmt.Printf("  [REP] %s score=%d tier=%s\n", id, ar.Score, ar.Tier)
			}
		}
	}
	return nil
}

// MCP starts the stdio JSON-RPC 2.0 MCP server (`kora mcp [--workspace <path>] [--port <N>]`).
func MCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "Workspace directory (defaults to current working directory)")
	port := fs.Int("port", 0, "Override dashboard HTTP port (defaults to .kora/.env or 4173)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ws := strings.TrimSpace(*workspace)
	if ws == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		ws = wd
	} else {
		abs, err := filepath.Abs(ws)
		if err != nil {
			return err
		}
		ws = abs
	}
	return mcp.ServeStdio(context.Background(), mcp.Config{Workspace: ws, Port: *port}, os.Stdin, os.Stdout)
}

// ToolsCmd handles `kora tools <sync|doctor|disable>`.
func ToolsCmd(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: kora tools <sync|doctor|disable>")
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "doctor":
		fs := flag.NewFlagSet("tools doctor", flag.ContinueOnError)
		phase := fs.Int("phase", 0, "Optional SDLC phase (0..7) for phase-aware sub-diagnostics")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		entries, err := tools.DoctorWithProbe(cwd, *phase, nil)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.Status == "FALLBACK" {
				fmt.Printf("  %-18s %-15s fallback: %s\n", e.Name, e.Status, e.Fallback)
				continue
			}
			detail := e.Detail
			if detail == "" {
				detail = e.Fallback
			}
			fmt.Printf("  %-18s %-15s %s\n", e.Name, e.Status, detail)
			if e.Status == "UNCONFIGURED" && e.InstallHint != "" {
				fmt.Printf("  %-18s %-15s hint: %s\n", "", "", e.InstallHint)
			}
		}
		return nil
	case "sync":
		fs := flag.NewFlagSet("tools sync", flag.ContinueOnError)
		harness := fs.String("harness", "all", "antigravity|claude|cursor|codex|opencode|all")
		dryRun := fs.Bool("dry-run", false, "Preview allowlisted tool installs without executing")
		if err := fs.Parse(normalizeBoolFlagArgs(rest)); err != nil {
			return err
		}
		res, err := tools.SyncWithOptions(cwd, *harness, *dryRun, nil)
		if err != nil {
			return err
		}
		fmt.Printf("[kora] Synced %s MCPs: enabled=%v disabled=%v\n", res.Harness, res.EnabledMCPs, res.DisabledMCPs)
		if len(res.PlannedInstalls) > 0 {
			fmt.Printf("[kora] Planned allowlisted installs (dry-run): %v\n", res.PlannedInstalls)
		}
		if len(res.Installed) > 0 {
			fmt.Printf("[kora] Installed allowlisted tools: %v\n", res.Installed)
		}
		if len(res.ConfigFiles) > 0 {
			fmt.Printf("[kora] Wrote Stitch MCP configs: %v\n", res.ConfigFiles)
		}
		return nil
	case "disable":
		if len(rest) < 1 {
			return fmt.Errorf("usage: kora tools disable <mcp>")
		}
		if err := tools.Disable(cwd, rest[0]); err != nil {
			return err
		}
		fmt.Printf("[kora] Disabled %q in .kora/tools.registry.json\n", rest[0])
		return nil
	default:
		return fmt.Errorf("unknown tools subcommand %q (expected sync|doctor|disable)", sub)
	}
}

// Add registers a project path in ~/.kora/projects.json.
func Add(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: kora add <path>")
	}
	abs, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	if err := RegisterProject(abs); err != nil {
		return err
	}
	fmt.Printf("[kora] Registered project: %s\n", abs)
	return nil
}

// Projects lists all registered workspaces in ~/.kora/projects.json.
func Projects() error {
	reg, err := LoadRegistry()
	if err != nil {
		return err
	}
	if len(reg.Projects) == 0 {
		fmt.Println("[kora] No projects registered. Run `kora init` or `kora add <path>`.")
		return nil
	}
	for _, p := range reg.Projects {
		marker := " "
		if p.Path == reg.ActivePath {
			marker = "*"
		}
		fmt.Printf(" %s %-24s %s\n", marker, p.Name, p.Path)
	}
	return nil
}

// DefaultEnvContent returns the default .kora/.env configuration file.
func DefaultEnvContent(mode string) string {
	if !isValidMode(mode) {
		mode = "mvp"
	}
	return fmt.Sprintf(`# ==============================================================================
# kora Studio Configuration (.kora/.env)
# Git-ignored local config controlling the Virtual Agent Office & SDLC behavior.
# ==============================================================================

# --- Virtual Agent Office Dashboard ---
# Automatically boot the local Virtual Agent Office web server at session start (true|false).
KORA_AUTO_DASHBOARD=true
# Local HTTP/WebSocket port for ` + "`kora up`" + ` (e.g., http://localhost:4173).
KORA_DASHBOARD_PORT=4173
# Automatically open the dashboard URL in your default browser on ` + "`kora up`" + ` (true|false).
KORA_OPEN_BROWSER=true

# --- SDLC Orchestration & Agent Behavior ---
# Default project mode when initializing or hydrating: hackathon | mvp | bootstrap | prod.
# hackathon ($0, Harsh active, skips Sarth) | mvp ($0-$20/mo) | bootstrap ($20-$200/mo) | prod (full scale).
KORA_DEFAULT_MODE=%s
# Stop at the end of every SDLC phase (1->7) and ask a Next-Step MCQ before advancing (true|false).
KORA_REQUIRE_PHASE_GATES=true
# Autonomous post-roundtable execution per PROJECT_MODE (toggled via 'kora auto on|off' or '/kora auto-on|off').
KORA_AUTO_MODE=false
# Check required CLIs/SDKs/MCPs before each phase; prompt to auto-install or manual install if missing (true|false).
KORA_TOOL_PREFLIGHT=true
# Enforce subagent delegation so Rit allocates tasks in vdocs/TASKS.md instead of coding inline (true|false).
KORA_DELEGATE_SUBAGENTS=true
# Display personal agent names (e.g. Rit, Susu, Isha, Prash) in chat, vdocs/, and .kora/ (true|false).
# Note: Public docs/*.md always stay Role-Title-only regardless of this setting.
KORA_SHOW_AGENT_NAMES_IN_CHAT=true

# --- Token Minimization & Output Quality ---
# Default caveman level for chat, harness/subagent calling, handoffs & logs: off | lite | full | ultra.
# 'full' (Recommended) maximizes token savings in chat & harness calls while keeping technical accuracy.
KORA_CAVEMAN_MODE=full
# Caveman level for commits, code-review (/ponytail-review), and PRs: off | lite | full | ultra.
# 'lite' (Recommended) keeps commit messages, PR descriptions & review comments readable.
KORA_CAVEMAN_REVIEW_MODE=lite
# Use cavecrew-style compressed subagent summaries to keep main context lean (true|false).
KORA_CAVECREW_SUBAGENTS=true
# Enforce ponytail & karpathy-guidelines (smallest complete diff, /ponytail-review) to avoid code bloat (true|false).
KORA_PONTAIL_QUALITY=true
# Anchor tasks to verifiable acceptance criteria (goal-loop-me) to prevent wasted iterations (true|false).
KORA_GOAL_LOOP=true

# --- Tiered Model & Reasoning Effort Routing (Cross-Harness Token Saver) ---
# Enable automatic model/effort routing by task complexity across Antigravity, Claude Code, Codex, Cursor (true|false).
KORA_MODEL_ROUTING=true
# Heavy tier (complex planning, ADRs, major bug fixes, security/ponytail-audit): pro | opus | inherit | <custom>
KORA_HEAVY_MODEL=pro
# Reasoning effort for heavy tasks: medium | high | max
KORA_HEAVY_EFFORT=high
# Standard tier (feature implementation, UI/UX, PRD/SPEC, full QA): inherit | sonnet | pro | flash | <custom>
KORA_STANDARD_MODEL=inherit
# Reasoning effort for standard tasks: low | medium | high
KORA_STANDARD_EFFORT=medium
# Light tier (docs, quick review, small tests, minor 1-2 file edits, GTM copy): flash | flash_lite | haiku | mini | <custom>
KORA_LIGHT_MODEL=flash
# Reasoning effort for light tasks: low | medium
KORA_LIGHT_EFFORT=low

# --- Design Inspirations, Google Stitch MCP & Cross-Platform UI ---
# Git-ignored local reference assets directory (images, recordings, brand kits).
KORA_REF_DIR=./ref
# Git-ignored local inspirations root (moodboards, competitor captures, user flows).
KORA_INSPIRATIONS_DIR=./.kora/inspirations
# Live competitor screenshots captured by Isha via Firecrawl/Playwright.
KORA_COMPETITOR_SHOTS_DIR=./.kora/inspirations/competitors
# Design staging platform: stitch | html | none
KORA_DESIGN_STAGING=stitch
# UI library router preference: auto | base-ui | heroui | custom | swiftui | compose | flutter | shadcn
KORA_UI_LIBRARY=auto
# Google Stitch MCP API key (stored locally in .kora/.env; never commit to Git).
STITCH_API_KEY=
`, mode)
}

func inspirationsReadmeContent() string {
	return `# .kora/inspirations (Git-Ignored Heavy Media Assets)

Drop heavy design references, screen recordings, and competitor captures here—this directory is git-ignored so binary media never bloats or leaks into remote Git repositories.

- **moodboards/**: Reference screenshots, Mobbin/Dribbble inspiration boards, color/type studies.
- **competitors/**: Live competitor desktop (` + "`1440x900`" + `) and mobile (` + "`390x844`" + `) captures taken via Firecrawl/Playwright.
- **flows/**: User flow recordings (` + "`.mp4`" + `, ` + "`.mov`" + `) and interaction captures.

Configure custom paths in ` + "`.kora/.env`" + ` via ` + "`KORA_REF_DIR`" + `, ` + "`KORA_INSPIRATIONS_DIR`" + `, and ` + "`KORA_COMPETITOR_SHOTS_DIR`" + `.
`
}

// LoadEnvConfig reads key=value pairs from .kora/.env if present (falling back read-only to .varena/.env).
func LoadEnvConfig(cwd string) map[string]string {
	cfg := map[string]string{}
	raw, err := os.ReadFile(filepath.Join(models.ResolveReadStateDir(cwd), ".env"))
	if err != nil {
		return cfg
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" {
			cfg[k] = v
		}
	}
	return cfg
}

// --- Shared Helpers ---

func RegistryPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".kora")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, "projects.json"), nil
}

func LoadRegistry() (models.ProjectRegistry, error) {
	var reg models.ProjectRegistry
	p, err := RegistryPath()
	if err != nil {
		return reg, err
	}
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		if home, herr := os.UserHomeDir(); herr == nil {
			legacyDir := models.ResolveReadStateDir(home)
			if filepath.Base(legacyDir) == models.LegacyStateDirName {
				if lraw, lerr := os.ReadFile(filepath.Join(legacyDir, "projects.json")); lerr == nil {
					raw = lraw
					err = nil
				}
			}
		}
	}
	if os.IsNotExist(err) {
		return reg, nil
	}
	if err != nil {
		return reg, err
	}
	_ = json.Unmarshal(raw, &reg)
	return reg, nil
}

func SaveRegistry(reg models.ProjectRegistry) error {
	p, err := RegistryPath()
	if err != nil {
		return err
	}
	return writeJSONFile(p, reg)
}

func RegisterProject(absPath string) error {
	reg, err := LoadRegistry()
	if err != nil {
		return err
	}
	found := false
	for _, p := range reg.Projects {
		if p.Path == absPath {
			found = true
			break
		}
	}
	if !found {
		reg.Projects = append(reg.Projects, models.ProjectEntry{
			Name: filepath.Base(absPath),
			Path: absPath,
		})
	}
	if reg.ActivePath == "" {
		reg.ActivePath = absPath
	}
	return SaveRegistry(reg)
}

func LoadAgents(projectRoot string) ([]models.AgentConfig, error) {
	p := filepath.Join(models.ResolveReadStateDir(projectRoot), "agents.config.json")
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return models.DefaultAgents(), nil
	}
	if err != nil {
		return nil, err
	}
	var agents []models.AgentConfig
	if err := json.Unmarshal(raw, &agents); err != nil {
		return nil, err
	}
	return agents, nil
}

func AppendEvent(projectRoot string, ev models.Event) error {
	_, err := state.AppendEvent(projectRoot, ev)
	return err
}

func isValidMode(m string) bool {
	return m == "hackathon" || m == "mvp" || m == "bootstrap" || m == "prod"
}

func writeJSONIfMissing(path string, v any) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return writeJSONFile(path, v)
}

func writeJSONFile(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func writeTextIfMissing(path, body string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	return os.WriteFile(path, []byte(body), 0o644)
}

func ensureGitignore(path string, entries []string) error {
	existing := ""
	if raw, err := os.ReadFile(path); err == nil {
		existing = string(raw)
	}
	lines := strings.Split(existing, "\n")
	set := map[string]bool{}
	for _, l := range lines {
		set[strings.TrimSpace(l)] = true
	}
	var toAdd []string
	for _, e := range entries {
		if !set[e] {
			toAdd = append(toAdd, e)
		}
	}
	if len(toAdd) == 0 {
		return nil
	}
	if existing != "" && !strings.HasSuffix(existing, "\n") {
		existing += "\n"
	}
	existing += "\n# kora local studio data\n" + strings.Join(toAdd, "\n") + "\n"
	return os.WriteFile(path, []byte(existing), 0o644)
}

func installPrePushHookIfMissing(cwd string) error {
	hooksDir := filepath.Join(cwd, ".git", "hooks")
	if info, err := os.Stat(hooksDir); err != nil || !info.IsDir() {
		return nil
	}
	hookPath := filepath.Join(hooksDir, "pre-push")
	if _, err := os.Stat(hookPath); err == nil {
		return nil
	}
	_, err := installPrePushHook(cwd)
	return err
}

func installPrePushHook(cwd string) (string, error) {
	hooksDir := filepath.Join(cwd, ".git", "hooks")
	if err := os.MkdirAll(hooksDir, 0o755); err != nil {
		return "", err
	}
	hookPath := filepath.Join(hooksDir, "pre-push")
	script := `#!/bin/sh
if command -v kora >/dev/null 2>&1; then
  kora scrub || exit 1
fi
`
	if err := os.WriteFile(hookPath, []byte(script), 0o755); err != nil {
		return "", err
	}
	return hookPath, nil
}

func syncWorkspaceSouls(cwd string) {
	agents, err := LoadAgents(cwd)
	if err != nil {
		return
	}
	prof, _ := profile.LoadGlobalProfile()
	roleOnly := (prof != nil && prof.RoleOnlyMode) || isRoleOnlyRoster(agents)
	homeDir, _ := os.UserHomeDir()
	_ = soul.SyncLocalSouls(cwd, homeDir, agents)
	rep, _ := retro.LoadReputation(homeDir)
	_ = soul.InjectSoulsIntoWorkspace(cwd, agents, rep, roleOnly)
}

func isRoleOnlyRoster(agents []models.AgentConfig) bool {
	for _, a := range agents {
		if a.Core && a.Name != "" && a.Role != "" && a.Name == a.Role {
			return true
		}
	}
	return false
}

func normalizeBoolFlagArgs(args []string) []string {
	var flags, pos []string
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
		} else {
			pos = append(pos, a)
		}
	}
	return append(flags, pos...)
}

func modeOrderIndex(mode string) int {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "roundtable":
		return 1
	case "tinkering":
		return 2
	case "evaluation":
		return 3
	case "launch":
		return 4
	default:
		return 0
	}
}

func runBestEffortAutoRetro(cwd string) {
	homeDir, _ := os.UserHomeDir()
	prof, _ := profile.LoadGlobalProfile()
	agents, _ := LoadAgents(cwd)
	useRoleOnly := (prof != nil && prof.RoleOnlyMode) || isRoleOnlyRoster(agents)
	rRes, err := retro.RunRetro(cwd, homeDir, retro.RetroOptions{
		Auto:     true,
		RoleOnly: useRoleOnly,
	})
	if err == nil && rRes != nil && rRes.LessonsWritten > 0 {
		fmt.Printf("[kora] Retro synced: %d lesson(s) -> %s (scars=%d)\n",
			rRes.LessonsWritten, rRes.LessonsPath, len(rRes.ScarsPromoted))
	}
}

func parseHRAddArgs(args []string) (pkg string, skillName string, autoConfirm bool, err error) {
	var flagTokens []string
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--skill" || a == "-skill":
			flagTokens = append(flagTokens, a)
			if i+1 < len(args) {
				i++
				flagTokens = append(flagTokens, args[i])
			}
		case strings.HasPrefix(a, "--skill=") || strings.HasPrefix(a, "-skill="):
			flagTokens = append(flagTokens, a)
		case a == "-y":
			flagTokens = append(flagTokens, "--yes")
		case strings.HasPrefix(a, "-"):
			flagTokens = append(flagTokens, a)
		default:
			pos = append(pos, a)
		}
	}
	fs := flag.NewFlagSet("hr add", flag.ContinueOnError)
	skill := fs.String("skill", "", "Optional specific skill name within package")
	yes := fs.Bool("yes", false, "Auto-confirm external skill installation")
	if err := fs.Parse(append(flagTokens, pos...)); err != nil {
		return "", "", false, err
	}
	rest := fs.Args()
	if len(rest) < 1 || strings.TrimSpace(rest[0]) == "" {
		return "", "", false, fmt.Errorf("usage: kora hr add <pkg> [--skill <name>] [--yes]")
	}
	return rest[0], *skill, *yes, nil
}
