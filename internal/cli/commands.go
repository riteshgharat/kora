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

	"varena/internal/hr"
	"varena/internal/mcp"
	"varena/internal/models"
	"varena/internal/profile"
	"varena/internal/retro"
	"varena/internal/soul"
	"varena/internal/state"
	"varena/internal/tools"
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
	"Active_Context.md": "# Active Context\n\n- **Studio**: `varena`\n- **Active Lead**: Rit (CEO)\n- **Current Phase**: Phase 1 — Discovery\n",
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

// Init scaffolds .varena/, docs/, vdocs/, varena.manifest.json, links Core 7 + Disha, and updates .gitignore.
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
		".varena", ".varena/vdocs", ".varena/avatars", ".varena/recordings",
		".varena/inspirations", ".varena/inspirations/moodboards", ".varena/inspirations/competitors", ".varena/inspirations/flows",
		"docs",
	}
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(cwd, d), 0o755); err != nil {
			return err
		}
	}
	if err := writeTextIfMissing(filepath.Join(cwd, ".varena", "inspirations", "README.md"), inspirationsReadmeContent()); err != nil {
		return err
	}

	// 2. Write .varena/agents.config.json (20-agent roster: 7 Core + Disha hired, 12 in vault)
	defaults := models.DefaultAgents()
	agents := profile.ApplyProfile(defaults, prof)
	useRoleOnly := *shared || (prof != nil && prof.RoleOnlyMode)
	if err := writeJSONIfMissing(filepath.Join(cwd, ".varena", "agents.config.json"), agents); err != nil {
		return err
	}

	// 2b. Write .varena/routing.json and .varena/tools.registry.json
	if err := writeJSONIfMissing(filepath.Join(cwd, ".varena", "routing.json"), models.DefaultRoutingConfig()); err != nil {
		return err
	}
	if err := writeJSONIfMissing(filepath.Join(cwd, ".varena", "tools.registry.json"), tools.DefaultRegistry()); err != nil {
		return err
	}

	// 3. Write .varena/PROJECT_STATE.json
	st := models.ProjectState{
		Studio:        "varena",
		ProjectName:   projectName,
		ProjectMode:   *mode,
		ActiveMode:    "roundtable",
		CurrentPhase:  1,
		EstMonthlyUSD: 0,
		BudgetCap:     models.ModeBudgetCap(*mode),
		UpdatedAt:     time.Now().UTC(),
	}
	if err := writeJSONFile(filepath.Join(cwd, ".varena", "PROJECT_STATE.json"), st); err != nil {
		return err
	}

	// 3b. Sync installed CLIs in .varena/tools.registry.json based on PROJECT_MODE
	_, _ = tools.SyncInstalledTools(cwd, nil)

	// 4. Touch .varena/events.jsonl
	eventsPath := filepath.Join(cwd, ".varena", "events.jsonl")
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
			Msg:      fmt.Sprintf("Initialized varena v2.0 (%s mode, roundtable). Core 7 + Disha active.", *mode),
		}
		b, _ := json.Marshal(seed)
		if err := os.WriteFile(eventsPath, append(b, '\n'), 0o644); err != nil {
			return err
		}
	}

	// 4b. Write .varena/.env (runtime & dashboard config)
	if err := writeTextIfMissing(filepath.Join(cwd, ".varena", ".env"), DefaultEnvContent(*mode)); err != nil {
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
		if err := writeTextIfMissing(filepath.Join(cwd, ".varena", "vdocs", name), rendered); err != nil {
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

	// 7. Write varena.manifest.json
	manifest := models.Manifest{
		SchemaVersion: "2.0",
		Studio:        "varena",
		DefaultMode:   *mode,
		PublicDocs:    pubList,
		PrivateVDocs:  privList,
		VarenaDirs: []string{
			".varena", ".varena/vdocs", ".varena/avatars", ".varena/recordings",
			".varena/inspirations", ".varena/inspirations/moodboards", ".varena/inspirations/competitors", ".varena/inspirations/flows",
		},
	}
	if err := writeJSONFile(filepath.Join(cwd, "varena.manifest.json"), manifest); err != nil {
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

	// 9. Register workspace in ~/.varena/projects.json
	_ = RegisterProject(cwd)

	fmt.Printf("[varena] Initialized %q in %s mode (Core 7 + HR Provisioner, %d core skills linked, %d local rule files, 7 docs/, 11 .varena/vdocs/).\n", projectName, *mode, linked, docsInstalled)
	fmt.Println("[varena] Run `varena up` to launch the Virtual Agent Office.")
	return nil
}

// Hydrate reads varena.manifest.json and recreates missing vdocs/ and .varena/ without touching docs/.
func Hydrate() error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(cwd, "varena.manifest.json"))
	if err != nil {
		return fmt.Errorf("varena.manifest.json not found (run `varena init` first): %w", err)
	}
	var m models.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}

	created := 0
	extraDirs := []string{
		filepath.Join(".varena", "vdocs"),
		filepath.Join(".varena", "inspirations"),
		filepath.Join(".varena", "inspirations", "moodboards"),
		filepath.Join(".varena", "inspirations", "competitors"),
		filepath.Join(".varena", "inspirations", "flows"),
	}
	for _, d := range append(m.VarenaDirs, extraDirs...) {
		if err := os.MkdirAll(filepath.Join(cwd, d), 0o755); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(cwd, ".varena", "inspirations", "README.md")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(cwd, ".varena", "inspirations", "README.md"), []byte(inspirationsReadmeContent()), 0o644); err != nil {
			return err
		}
		created++
	}
	prof, _ := profile.LoadGlobalProfile()
	defaults := models.DefaultAgents()
	activeAgents := profile.ApplyProfile(defaults, prof)
	useRoleOnly := prof != nil && prof.RoleOnlyMode

	if _, err := os.Stat(filepath.Join(cwd, ".varena", "agents.config.json")); os.IsNotExist(err) {
		if err := writeJSONFile(filepath.Join(cwd, ".varena", "agents.config.json"), activeAgents); err != nil {
			return err
		}
		created++
	}
	if _, err := os.Stat(filepath.Join(cwd, ".varena", "PROJECT_STATE.json")); os.IsNotExist(err) {
		mode := m.DefaultMode
		if !isValidMode(mode) {
			mode = "mvp"
		}
		st := models.ProjectState{
			Studio: "varena", ProjectName: filepath.Base(cwd), ProjectMode: mode,
			CurrentPhase: 1, BudgetCap: models.ModeBudgetCap(mode), UpdatedAt: time.Now().UTC(),
		}
		if err := writeJSONFile(filepath.Join(cwd, ".varena", "PROJECT_STATE.json"), st); err != nil {
			return err
		}
		created++
	}
	if err := writeJSONIfMissing(filepath.Join(cwd, ".varena", "routing.json"), models.DefaultRoutingConfig()); err != nil {
		return err
	}
	if err := writeJSONIfMissing(filepath.Join(cwd, ".varena", "tools.registry.json"), tools.DefaultRegistry()); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(cwd, ".varena", "events.jsonl")); os.IsNotExist(err) {
		if err := os.WriteFile(filepath.Join(cwd, ".varena", "events.jsonl"), []byte{}, 0o644); err != nil {
			return err
		}
		created++
	}
	if _, err := os.Stat(filepath.Join(cwd, ".varena", ".env")); os.IsNotExist(err) {
		mode := m.DefaultMode
		if !isValidMode(mode) {
			mode = "mvp"
		}
		if err := os.WriteFile(filepath.Join(cwd, ".varena", ".env"), []byte(DefaultEnvContent(mode)), 0o644); err != nil {
			return err
		}
		created++
	}
	for _, name := range m.PrivateVDocs {
		target := filepath.Join(cwd, ".varena", "vdocs", name)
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
	fmt.Printf("[varena] Hydrated %d missing local file(s). Existing docs/*.md untouched.\n", created)
	return nil
}

// Scrub scans docs/*.md and tracked instruction files for personal names, blocks AUDIT.md in docs/ or Git,
// and flags unmasked secrets.
func Scrub(args ...string) error {
	fsFlags := flag.NewFlagSet("scrub", flag.ContinueOnError)
	fixInstructions := fsFlags.Bool("fix-instructions", false, "Strip personal agent names from AGENTS.md, CLAUDE.md, Rules.md (Role-Titles Only)")
	installHook := fsFlags.Bool("install-hook", false, "Install .git/hooks/pre-push to run varena scrub before pushing")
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
		fmt.Printf("[varena] Installed pre-push scrub hook -> %s\n", hookPath)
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
		fmt.Printf("[varena] Stripped personal names (Role-Titles Only) across %d instruction file(s).\n", fixed)
	}

	res, err := state.Scrub(cwd, agents)
	if err != nil {
		return err
	}
	if res.NamesReplaced == 0 {
		fmt.Println("[varena] Privacy check passed: 0 personal agent names found in docs/*.md.")
	} else {
		fmt.Printf("[varena] Scrubbed %d personal name(s) across %d file(s) in docs/.\n", res.NamesReplaced, res.FilesModified)
	}
	for _, s := range res.SecretsFound {
		fmt.Fprintf(os.Stderr, "[varena BLOCK] Unmasked secret in %s:%d (%s)\n", s.File, s.Line, s.Masked)
	}
	for _, mf := range res.MediaFiles {
		fmt.Fprintf(os.Stderr, "[varena BLOCK] Binary media file in docs/: %s (move to .varena/inspirations/ or ref/)\n", mf)
	}
	for _, leak := range res.InstructionLeaks {
		fmt.Fprintf(os.Stderr, "[varena BLOCK] Tracked/staged instruction file contains personal agent names: %s\n", leak)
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
		return fmt.Errorf("scrub blocked: %d tracked instruction file(s) contain personal names (add to .gitignore or run `varena scrub --fix-instructions`)", len(res.InstructionLeaks))
	}
	return nil
}

// Auto toggles autonomous post-roundtable execution (`varena auto on|off|status`).
func Auto(args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	envPath := filepath.Join(cwd, ".varena", ".env")
	if _, err := os.Stat(envPath); os.IsNotExist(err) {
		return fmt.Errorf(".varena/.env not found (run `varena init` first)")
	}
	cfg := LoadEnvConfig(cwd)
	action := "status"
	if len(args) > 0 {
		action = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch action {
	case "status":
		fmt.Printf("[varena] AutoMode=%s (VARENA_REQUIRE_PHASE_GATES=%s)\n", cfg["VARENA_AUTO_MODE"], cfg["VARENA_REQUIRE_PHASE_GATES"])
		return nil
	case "on":
		if err := state.CheckExitGate(cwd, "roundtable"); err != nil {
			fmt.Printf("[varena warning] Roundtable is not signed off yet (%v). Auto-pilot will engage after Roundtable sign-off.\n", err)
		}
		if err := saveEnvKey(envPath, "VARENA_AUTO_MODE", "true"); err != nil {
			return err
		}
		if err := saveEnvKey(envPath, "VARENA_REQUIRE_PHASE_GATES", "false"); err != nil {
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
			Tool:     "varena",
			ToolType: "skill",
			Msg:      "Autopilot ON: autonomous post-roundtable execution enabled",
		})
		fmt.Println("[varena] Autopilot ON (VARENA_AUTO_MODE=true, VARENA_REQUIRE_PHASE_GATES=false).")
		return nil
	case "off":
		if err := saveEnvKey(envPath, "VARENA_AUTO_MODE", "false"); err != nil {
			return err
		}
		if err := saveEnvKey(envPath, "VARENA_REQUIRE_PHASE_GATES", "true"); err != nil {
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
			Tool:     "varena",
			ToolType: "skill",
			Msg:      "Autopilot OFF: manual phase-gate checkpoints restored",
		})
		fmt.Println("[varena] Autopilot OFF (VARENA_AUTO_MODE=false, VARENA_REQUIRE_PHASE_GATES=true).")
		return nil
	default:
		return fmt.Errorf("usage: varena auto <on|off|status>")
	}
}

// Emit appends a timestamped event to .varena/events.jsonl (< 2ms) and notifies a running server if up.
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
	port := fs.Int("port", 4173, "Optional running varena server port")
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
	fmt.Println("Run `varena hire <agent|stack>` to provision from ~/.varena/vault/.")
	return nil
}

// Hire provisions an agent or stack from ~/.varena/vault/ into .agents/skills/.
func Hire(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: varena hire <agent|stack>")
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

// HRCmd handles `varena hr <staff|hire|fire|find|add>` (Disha's HR provisioning & custom specialist hiring).
func HRCmd(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: varena hr <staff|hire|fire|find|add> ...")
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
			return fmt.Errorf("usage: varena hr find <query>")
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
			fmt.Printf("  vault (~/.varena/vault/skills): %v\n", res.VaultMatches)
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
		fmt.Println("[HR] Micro-Roundtable sync logged to .varena/vdocs/ROUNDTABLE_LOG.md.")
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
		return fmt.Errorf("usage: varena fire <agent|skill>")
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

// Phase shows the current phase or atomically sets phase 1..7 (`varena phase <1..7> [--force] [--no-retro]`).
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
		raw, err := os.ReadFile(filepath.Join(cwd, ".varena", "PROJECT_STATE.json"))
		if err != nil {
			return err
		}
		var st models.ProjectState
		if err := json.Unmarshal(raw, &st); err != nil {
			return err
		}
		if spec, ok := state.PhaseSpecFor(st.CurrentPhase); ok {
			fmt.Printf("[varena] CurrentPhase=%d (%s) ActiveMode=%s (PROJECT_MODE=%s, lead=%s)\n", st.CurrentPhase, spec.Name, st.ActiveMode, st.ProjectMode, spec.Lead)
		} else {
			fmt.Printf("[varena] CurrentPhase=%d ActiveMode=%s (PROJECT_MODE=%s)\n", st.CurrentPhase, st.ActiveMode, st.ProjectMode)
		}
		return nil
	}
	phaseNum, err := strconv.Atoi(strings.TrimSpace(rest[0]))
	if err != nil {
		return fmt.Errorf("invalid phase %q (expected 1..7)", rest[0])
	}
	res, err := state.SetPhase(cwd, phaseNum, *force)
	if err != nil {
		return err
	}
	fmt.Printf("[varena] Phase set: Phase %d (%s) | mode=%s -> %s | lead=%s | region=%s\n",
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
		raw, err := os.ReadFile(filepath.Join(cwd, ".varena", "PROJECT_STATE.json"))
		if err != nil {
			return err
		}
		var st models.ProjectState
		if err := json.Unmarshal(raw, &st); err != nil {
			return err
		}
		fmt.Printf("[varena] ActiveMode=%s (PROJECT_MODE=%s)\n", st.ActiveMode, st.ProjectMode)
		return nil
	}
	res, err := state.TransitionMode(cwd, rest[0], *force)
	if err != nil {
		return err
	}
	fmt.Printf("[varena] Mode transitioned: %s -> %s (region: %s)\n", res.FromMode, res.ToMode, res.Region)
	if !*noRetro && modeOrderIndex(res.ToMode) > modeOrderIndex(res.FromMode) {
		runBestEffortAutoRetro(cwd)
	}
	return nil
}

// Retro runs a retrospective over .varena/events.jsonl and optional findings, updating LESSONS.md,
// promoting SOUL.md scars, and updating ~/.varena/reputation.json.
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
		fmt.Printf("[varena] Retro no-op: analyzed %d event(s), 0 actionable findings.\n", res.AnalyzedEvents)
		return nil
	}
	fmt.Printf("[varena] Retro complete: %d lesson(s) -> %s | scars_promoted=%d | reputation_updates=%d\n",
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
				fmt.Printf("  [ESCALATED] %s score=%d tier=%s (VARENA_HEAVY_MODEL + mandatory_verify_loop)\n", id, ar.Score, ar.Tier)
			} else {
				fmt.Printf("  [REP] %s score=%d tier=%s\n", id, ar.Score, ar.Tier)
			}
		}
	}
	return nil
}

// MCP starts the stdio JSON-RPC 2.0 MCP server (`varena mcp [--workspace <path>] [--port <N>]`).
func MCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	workspace := fs.String("workspace", "", "Workspace directory (defaults to current working directory)")
	port := fs.Int("port", 0, "Override dashboard HTTP port (defaults to .varena/.env or 4173)")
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

// ToolsCmd handles `varena tools <sync|doctor|disable>`.
func ToolsCmd(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: varena tools <sync|doctor|disable>")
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
		if err := fs.Parse(rest); err != nil {
			return err
		}
		res, err := tools.Sync(cwd, *harness)
		if err != nil {
			return err
		}
		fmt.Printf("[varena] Synced %s MCPs: enabled=%v disabled=%v\n", res.Harness, res.EnabledMCPs, res.DisabledMCPs)
		if len(res.ConfigFiles) > 0 {
			fmt.Printf("[varena] Wrote Stitch MCP configs: %v\n", res.ConfigFiles)
		}
		return nil
	case "disable":
		if len(rest) < 1 {
			return fmt.Errorf("usage: varena tools disable <mcp>")
		}
		if err := tools.Disable(cwd, rest[0]); err != nil {
			return err
		}
		fmt.Printf("[varena] Disabled %q in .varena/tools.registry.json\n", rest[0])
		return nil
	default:
		return fmt.Errorf("unknown tools subcommand %q (expected sync|doctor|disable)", sub)
	}
}

// Add registers a project path in ~/.varena/projects.json.
func Add(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: varena add <path>")
	}
	abs, err := filepath.Abs(args[0])
	if err != nil {
		return err
	}
	if err := RegisterProject(abs); err != nil {
		return err
	}
	fmt.Printf("[varena] Registered project: %s\n", abs)
	return nil
}

// Projects lists all registered workspaces in ~/.varena/projects.json.
func Projects() error {
	reg, err := LoadRegistry()
	if err != nil {
		return err
	}
	if len(reg.Projects) == 0 {
		fmt.Println("[varena] No projects registered. Run `varena init` or `varena add <path>`.")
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

// DefaultEnvContent returns the default .varena/.env configuration file.
func DefaultEnvContent(mode string) string {
	if !isValidMode(mode) {
		mode = "mvp"
	}
	return fmt.Sprintf(`# ==============================================================================
# varena Studio Configuration (.varena/.env)
# Git-ignored local config controlling the Virtual Agent Office & SDLC behavior.
# ==============================================================================

# --- Virtual Agent Office Dashboard ---
# Automatically boot the local Virtual Agent Office web server at session start (true|false).
VARENA_AUTO_DASHBOARD=true
# Local HTTP/WebSocket port for ` + "`varena up`" + ` (e.g., http://localhost:4173).
VARENA_DASHBOARD_PORT=4173
# Automatically open the dashboard URL in your default browser on ` + "`varena up`" + ` (true|false).
VARENA_OPEN_BROWSER=true

# --- SDLC Orchestration & Agent Behavior ---
# Default project mode when initializing or hydrating: hackathon | mvp | bootstrap | prod.
# hackathon ($0, Harsh active, skips Sarth) | mvp ($0-$20/mo) | bootstrap ($20-$200/mo) | prod (full scale).
VARENA_DEFAULT_MODE=%s
# Stop at the end of every SDLC phase (1->7) and ask a Next-Step MCQ before advancing (true|false).
VARENA_REQUIRE_PHASE_GATES=true
# Autonomous post-roundtable execution per PROJECT_MODE (toggled via 'varena auto on|off' or '/varena auto-on|off').
VARENA_AUTO_MODE=false
# Check required CLIs/SDKs/MCPs before each phase; prompt to auto-install or manual install if missing (true|false).
VARENA_TOOL_PREFLIGHT=true
# Enforce subagent delegation so Rit allocates tasks in vdocs/TASKS.md instead of coding inline (true|false).
VARENA_DELEGATE_SUBAGENTS=true
# Display personal agent names (e.g. Rit, Susu, Isha, Prash) in chat, vdocs/, and .varena/ (true|false).
# Note: Public docs/*.md always stay Role-Title-only regardless of this setting.
VARENA_SHOW_AGENT_NAMES_IN_CHAT=true

# --- Token Minimization & Output Quality ---
# Default caveman level for chat, harness/subagent calling, handoffs & logs: off | lite | full | ultra.
# 'full' (Recommended) maximizes token savings in chat & harness calls while keeping technical accuracy.
VARENA_CAVEMAN_MODE=full
# Caveman level for commits, code-review (/ponytail-review), and PRs: off | lite | full | ultra.
# 'lite' (Recommended) keeps commit messages, PR descriptions & review comments readable.
VARENA_CAVEMAN_REVIEW_MODE=lite
# Use cavecrew-style compressed subagent summaries to keep main context lean (true|false).
VARENA_CAVECREW_SUBAGENTS=true
# Enforce ponytail & karpathy-guidelines (smallest complete diff, /ponytail-review) to avoid code bloat (true|false).
VARENA_PONTAIL_QUALITY=true
# Anchor tasks to verifiable acceptance criteria (goal-loop-me) to prevent wasted iterations (true|false).
VARENA_GOAL_LOOP=true

# --- Tiered Model & Reasoning Effort Routing (Cross-Harness Token Saver) ---
# Enable automatic model/effort routing by task complexity across Antigravity, Claude Code, Codex, Cursor (true|false).
VARENA_MODEL_ROUTING=true
# Heavy tier (complex planning, ADRs, major bug fixes, security/ponytail-audit): pro | opus | inherit | <custom>
VARENA_HEAVY_MODEL=pro
# Reasoning effort for heavy tasks: medium | high | max
VARENA_HEAVY_EFFORT=high
# Standard tier (feature implementation, UI/UX, PRD/SPEC, full QA): inherit | sonnet | pro | flash | <custom>
VARENA_STANDARD_MODEL=inherit
# Reasoning effort for standard tasks: low | medium | high
VARENA_STANDARD_EFFORT=medium
# Light tier (docs, quick review, small tests, minor 1-2 file edits, GTM copy): flash | flash_lite | haiku | mini | <custom>
VARENA_LIGHT_MODEL=flash
# Reasoning effort for light tasks: low | medium
VARENA_LIGHT_EFFORT=low

# --- Design Inspirations, Google Stitch MCP & Cross-Platform UI ---
# Git-ignored local reference assets directory (images, recordings, brand kits).
VARENA_REF_DIR=./ref
# Git-ignored local inspirations root (moodboards, competitor captures, user flows).
VARENA_INSPIRATIONS_DIR=./.varena/inspirations
# Live competitor screenshots captured by Isha via Firecrawl/Playwright.
VARENA_COMPETITOR_SHOTS_DIR=./.varena/inspirations/competitors
# Design staging platform: stitch | html | none
VARENA_DESIGN_STAGING=stitch
# UI library router preference: auto | base-ui | heroui | custom | swiftui | compose | flutter | shadcn
VARENA_UI_LIBRARY=auto
# Google Stitch MCP API key (stored locally in .varena/.env; never commit to Git).
STITCH_API_KEY=
`, mode)
}

func inspirationsReadmeContent() string {
	return `# .varena/inspirations (Git-Ignored Heavy Media Assets)

Drop heavy design references, screen recordings, and competitor captures here—this directory is git-ignored so binary media never bloats or leaks into remote Git repositories.

- **moodboards/**: Reference screenshots, Mobbin/Dribbble inspiration boards, color/type studies.
- **competitors/**: Live competitor desktop (` + "`1440x900`" + `) and mobile (` + "`390x844`" + `) captures taken via Firecrawl/Playwright.
- **flows/**: User flow recordings (` + "`.mp4`" + `, ` + "`.mov`" + `) and interaction captures.

Configure custom paths in ` + "`.varena/.env`" + ` via ` + "`VARENA_REF_DIR`" + `, ` + "`VARENA_INSPIRATIONS_DIR`" + `, and ` + "`VARENA_COMPETITOR_SHOTS_DIR`" + `.
`
}

// LoadEnvConfig reads key=value pairs from .varena/.env if present.
func LoadEnvConfig(cwd string) map[string]string {
	cfg := map[string]string{}
	raw, err := os.ReadFile(filepath.Join(cwd, ".varena", ".env"))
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
	dir := filepath.Join(home, ".varena")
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
	p := filepath.Join(projectRoot, ".varena", "agents.config.json")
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
	p := filepath.Join(projectRoot, ".varena", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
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
	existing += "\n# varena local studio data\n" + strings.Join(toAdd, "\n") + "\n"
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
if command -v varena >/dev/null 2>&1; then
  varena scrub || exit 1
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
		fmt.Printf("[varena] Retro synced: %d lesson(s) -> %s (scars=%d)\n",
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
		return "", "", false, fmt.Errorf("usage: varena hr add <pkg> [--skill <name>] [--yes]")
	}
	return rest[0], *skill, *yes, nil
}
