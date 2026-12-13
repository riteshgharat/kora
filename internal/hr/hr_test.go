package hr

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"varena/internal/models"
)

func mockVaultSourceFS() fstest.MapFS {
	m := fstest.MapFS{
		"skills/find-skills/SKILL.md":           {Data: []byte("# find-skills\n")},
		"skills/findskills/SKILL.md":            {Data: []byte("# dup\n")},
		"skills/goal-loop-me/SKILL.md":          {Data: []byte("# goal-loop-me\n")},
		"skills/loop-me/SKILL.md":               {Data: []byte("# dup\n")},
		"skills/karpathy-guidelines/SKILL.md":   {Data: []byte("# karpathy\n")},
		"skills/andrej-karpathy-skills/SKILL.md": {Data: []byte("# dup\n")},
		"skills/caveman/SKILL.md":               {Data: []byte("# caveman\n")},
		"skills/cavecrew/SKILL.md":              {Data: []byte("# cavecrew\n")},
		"skills/ponytail-review/SKILL.md":       {Data: []byte("# ponytail-review\n")},
		"skills/explain-before-acting/SKILL.md": {Data: []byte("# explain\n")},
		"skills/roundtable-conference/SKILL.md": {Data: []byte("# roundtable\n")},
		"skills/vibe-architect/SKILL.md":        {Data: []byte("# vibe\n")},
		"skills/ceo-rit/SKILL.md":               {Data: []byte("# rit\n")},
		"skills/hr-disha/SKILL.md":              {Data: []byte("# disha\n")},
		"skills/aiml-tejas/SKILL.md":            {Data: []byte("# tejas\n")},
		"skills/media-sumedh/SKILL.md":          {Data: []byte("# sumedh\n")},
		"skills/pptx/SKILL.md":                  {Data: []byte("# pptx\n")},
		"skills/pdf/SKILL.md":                   {Data: []byte("# pdf\n")},
		"skills/make-pdf/SKILL.md":              {Data: []byte("# dup\n")},
		"personas/rit.md":                       {Data: []byte("# Rit\n")},
		"personas/tejas.md":                     {Data: []byte("# Tejas\n")},
		"personas/sumedh.md":                    {Data: []byte("# Sumedh\n")},
	}
	return m
}

func TestExtractVaultDeduplicatesAliases(t *testing.T) {
	vault := t.TempDir()
	skills, personas, err := ExtractVault(mockVaultSourceFS(), vault)
	if err != nil {
		t.Fatalf("ExtractVault failed: %v", err)
	}
	if personas != 3 {
		t.Errorf("expected 3 personas, got %d", personas)
	}
	if skills != 16 {
		t.Errorf("expected 16 deduplicated skills (retaining loop-me), got %d", skills)
	}
	if _, err := os.Stat(filepath.Join(vault, "skills", "loop-me", "SKILL.md")); err != nil {
		t.Errorf("expected distinct skill loop-me to be extracted into vault: %v", err)
	}
	for _, dup := range []string{"findskills", "andrej-karpathy-skills", "make-pdf"} {
		if _, err := os.Stat(filepath.Join(vault, "skills", dup)); !os.IsNotExist(err) {
			t.Errorf("expected duplicate alias %s to be skipped", dup)
		}
	}
}

func TestLinkCoreInitAndHireFire(t *testing.T) {
	vault := t.TempDir()
	if _, _, err := ExtractVault(mockVaultSourceFS(), vault); err != nil {
		t.Fatal(err)
	}

	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".varena"), 0o755); err != nil {
		t.Fatal(err)
	}
	agents := models.DefaultAgents()
	b, _ := json.MarshalIndent(agents, "", "  ")
	if err := os.WriteFile(filepath.Join(proj, ".varena", "agents.config.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. LinkCoreInit links core skills only, NOT vault-only aiml-tejas or media-sumedh
	if _, err := LinkCoreInit(vault, proj, agents); err != nil {
		t.Fatalf("LinkCoreInit failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".agents", "skills", "ceo-rit")); err != nil {
		t.Errorf("expected ceo-rit to be linked on init: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".agents", "skills", "aiml-tejas")); !os.IsNotExist(err) {
		t.Errorf("expected aiml-tejas NOT to be linked on init")
	}

	// 2. Hire aiml-tejas and media-sumedh
	res, err := Hire(proj, vault, "aiml-tejas")
	if err != nil {
		t.Fatalf("Hire aiml-tejas failed: %v", err)
	}
	if len(res.HiredAgents) != 1 || res.HiredAgents[0] != "Tejas" {
		t.Errorf("expected Tejas hired, got %+v", res)
	}
	if _, err := os.Stat(filepath.Join(proj, ".agents", "skills", "aiml-tejas")); err != nil {
		t.Errorf("expected aiml-tejas skill linked after hire: %v", err)
	}

	if _, err := Hire(proj, vault, "media-sumedh"); err != nil {
		t.Fatalf("Hire media-sumedh failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".agents", "skills", "pptx")); err != nil {
		t.Errorf("expected pptx skill linked for Sumedh: %v", err)
	}

	// 3. Fire aiml-tejas
	fres, err := Fire(proj, "aiml-tejas")
	if err != nil {
		t.Fatalf("Fire aiml-tejas failed: %v", err)
	}
	if len(fres.FiredAgents) != 1 || fres.FiredAgents[0] != "Tejas" {
		t.Errorf("expected Tejas fired, got %+v", fres)
	}
	if _, err := os.Lstat(filepath.Join(proj, ".agents", "skills", "aiml-tejas")); !os.IsNotExist(err) {
		t.Errorf("expected aiml-tejas unlinked after fire")
	}

	// 4. HireCustom registers a new specialist and activates them
	cres, err := HireCustom(proj, vault, CustomHireSpec{
		Name:   "Kiran",
		Role:   "Payments Integrator",
		Region: "maker_lab",
		Skills: []string{"karpathy-guidelines"},
	})
	if err != nil {
		t.Fatalf("HireCustom failed: %v", err)
	}
	if len(cres.HiredAgents) != 1 || cres.HiredAgents[0] != "Kiran" {
		t.Errorf("expected Kiran hired, got %+v", cres)
	}
	loaded, err := loadAgents(proj)
	if err != nil {
		t.Fatal(err)
	}
	foundKiran := false
	for _, a := range loaded {
		if a.Name == "Kiran" && a.Hired && a.Status == "active" && a.Region == "maker_lab" {
			foundKiran = true
		}
	}
	if !foundKiran {
		t.Errorf("expected custom specialist Kiran to be saved as hired and active")
	}
}

func TestCoreProtocolSkillsComplete(t *testing.T) {
	required := []string{
		"varena",
		"ponytail-audit",
		"ponytail-review",
		"caveman",
		"caveman-commit",
		"caveman-review",
		"context-save",
		"context-restore",
		"loop-me",
		"goal-loop-me",
		"explain-before-acting",
		"find-skills",
		"mcp-builder",
		"sub-skill-builder",
		"roundtable-conference",
		"vibe-architect",
		"karpathy-guidelines",
		"cavecrew",
	}
	if len(CoreProtocolSkills) != len(required) {
		t.Fatalf("expected %d CoreProtocolSkills, got %d: %v", len(required), len(CoreProtocolSkills), CoreProtocolSkills)
	}
	have := map[string]bool{}
	for _, s := range CoreProtocolSkills {
		if have[s] {
			t.Fatalf("duplicate CoreProtocolSkills entry %q", s)
		}
		have[s] = true
	}
	for _, req := range required {
		if !have[req] {
			t.Errorf("missing required CoreProtocolSkills entry %q", req)
		}
	}
}

func TestParseAndResolveDeepReferencedSkills(t *testing.T) {
	md := "# Persona\n- **Deep Referenced Skills:** `skill-a`, **skill-b** (helper), `none`, `n/a`, `skill-a`.\n"
	parsed := ParseDeepReferencedSkills(md)
	wantParsed := []string{"skill-a", "skill-b"}
	if !reflect.DeepEqual(parsed, wantParsed) {
		t.Fatalf("ParseDeepReferencedSkills got %v, want %v", parsed, wantParsed)
	}

	vault := t.TempDir()
	proj := t.TempDir()

	writeSkill := func(baseDir, name, content string) {
		t.Helper()
		dir := filepath.Join(baseDir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Vault has skill-a -> skill-b, skill-c; skill-c -> skill-a (cycle) + skill-d (local project)
	writeSkill(filepath.Join(vault, "skills"), "skill-a", "# A\nDeep Referenced Skills: skill-b, skill-c\n")
	writeSkill(filepath.Join(vault, "skills"), "skill-b", "# B\nDeep Referenced Skills: none\n")
	writeSkill(filepath.Join(vault, "skills"), "skill-c", "# C\nDeep Referenced Skills: skill-a, skill-d\n")
	writeSkill(filepath.Join(proj, ".agents", "skills"), "skill-d", "# D\nDeep Referenced Skills: skill-b\n")

	resolved := ResolveSkillDependencies(vault, proj, []string{"skill-a", "skill-a"})
	wantResolved := []string{"skill-a", "skill-b", "skill-c", "skill-d"}
	if !reflect.DeepEqual(resolved, wantResolved) {
		t.Fatalf("ResolveSkillDependencies got %v, want %v", resolved, wantResolved)
	}
}

func TestTransitiveLinkingAndRoleOnlyMode(t *testing.T) {
	vault := t.TempDir()
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".varena"), 0o755); err != nil {
		t.Fatal(err)
	}

	writeVaultSkill := func(name, md string) {
		t.Helper()
		p := filepath.Join(vault, "skills", name)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "SKILL.md"), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeVaultPersona := func(id, md string) {
		t.Helper()
		p := filepath.Join(vault, "personas")
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, id+".md"), []byte(md), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Core persona rit references transitive-core-a -> transitive-core-b
	writeVaultPersona("rit", "# Rit — CEO & Orchestrator\nRit coordinates Susu and Disha.\nDeep Referenced Skills: `transitive-core-a`\n")
	writeVaultSkill("ceo-rit", "# CEO\nDeep Referenced Skills: `varena`\n")
	writeVaultSkill("varena", "# Varena\n")
	writeVaultSkill("transitive-core-a", "# Core A\nDeep Referenced Skills: `transitive-core-b`\n")
	writeVaultSkill("transitive-core-b", "# Core B\n")

	// Non-core specialist tejas references transitive-ai-a -> transitive-ai-b
	writeVaultPersona("tejas", "# Tejas\nTejas reports to Prash.\nDeep Referenced Skills: `transitive-ai-a`\n")
	writeVaultSkill("aiml-tejas", "# Tejas Skill\n")
	writeVaultSkill("transitive-ai-a", "# AI A\nDeep Referenced Skills: `transitive-ai-b`\n")
	writeVaultSkill("transitive-ai-b", "# AI B\n")

	// Custom skill chain: custom-root -> custom-leaf
	writeVaultSkill("custom-root", "# Custom Root\nDeep Referenced Skills: `custom-leaf`\n")
	writeVaultSkill("custom-leaf", "# Custom Leaf\n")

	agents := models.DefaultAgents()
	// Mark roster as role-only so Hire / HireCustom also preserve roleOnly=true.
	for i := range agents {
		if agents[i].Core && agents[i].Role != "" {
			agents[i].Name = agents[i].Role
		}
	}
	b, _ := json.MarshalIndent(agents, "", "  ")
	if err := os.WriteFile(filepath.Join(proj, ".varena", "agents.config.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := LinkCoreInitWithOptions(vault, proj, agents, true); err != nil {
		t.Fatalf("LinkCoreInitWithOptions failed: %v", err)
	}

	// Verify transitive core skills linked into both .agents/skills and .claude/skills
	for _, s := range []string{"transitive-core-a", "transitive-core-b"} {
		if _, err := os.Stat(filepath.Join(proj, ".agents", "skills", s, "SKILL.md")); err != nil {
			t.Errorf("expected .agents/skills/%s to be linked: %v", s, err)
		}
		if _, err := os.Stat(filepath.Join(proj, ".claude", "skills", s, "SKILL.md")); err != nil {
			t.Errorf("expected .claude/skills/%s to be mirrored: %v", s, err)
		}
	}

	// Verify roleOnly stripped personal names in .agents/personas/rit.md and .claude/agents/rit.md
	personaBytes, err := os.ReadFile(filepath.Join(proj, ".agents", "personas", "rit.md"))
	if err != nil {
		t.Fatalf("read .agents/personas/rit.md: %v", err)
	}
	personaText := string(personaBytes)
	for _, personal := range []string{"Rit", "Susu", "Disha"} {
		if strings.Contains(personaText, personal) {
			t.Errorf("expected personal name %q stripped from .agents/personas/rit.md in roleOnly mode, got:\n%s", personal, personaText)
		}
	}
	claudeAgentBytes, err := os.ReadFile(filepath.Join(proj, ".claude", "agents", "rit.md"))
	if err != nil {
		t.Fatalf("read .claude/agents/rit.md: %v", err)
	}
	claudeAgentText := string(claudeAgentBytes)
	for _, personal := range []string{"Rit", "Disha"} {
		if strings.Contains(claudeAgentText, personal) {
			t.Errorf("expected personal name %q stripped from .claude/agents/rit.md in roleOnly mode, got:\n%s", personal, claudeAgentText)
		}
	}

	// Hire tejas and verify transitive AI skills + roleOnly persona stripping
	hres, err := Hire(proj, vault, "tejas")
	if err != nil {
		t.Fatalf("Hire tejas failed: %v", err)
	}
	for _, s := range []string{"aiml-tejas", "transitive-ai-a", "transitive-ai-b"} {
		if !containsString(hres.LinkedSkills, s) {
			t.Errorf("expected %q in Hire LinkedSkills, got %v", s, hres.LinkedSkills)
		}
		if _, err := os.Stat(filepath.Join(proj, ".claude", "skills", s, "SKILL.md")); err != nil {
			t.Errorf("expected .claude/skills/%s after Hire: %v", s, err)
		}
	}
	tejasPersona, err := os.ReadFile(filepath.Join(proj, ".agents", "personas", "tejas.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(tejasPersona), "Tejas") || strings.Contains(string(tejasPersona), "Prash") {
		t.Errorf("expected personal names stripped in tejas.md when roleOnly=true, got:\n%s", string(tejasPersona))
	}

	// HireCustom with custom-root should transitively link custom-leaf into .agents and .claude
	cres, err := HireCustom(proj, vault, CustomHireSpec{
		Name:   "SecurityBot",
		Role:   "Compliance Reviewer",
		Skills: []string{"custom-root"},
	})
	if err != nil {
		t.Fatalf("HireCustom failed: %v", err)
	}
	for _, s := range []string{"custom-root", "custom-leaf"} {
		if !containsString(cres.LinkedSkills, s) {
			t.Errorf("expected %q in HireCustom LinkedSkills, got %v", s, cres.LinkedSkills)
		}
		if _, err := os.Stat(filepath.Join(proj, ".agents", "skills", s, "SKILL.md")); err != nil {
			t.Errorf("expected .agents/skills/%s after HireCustom: %v", s, err)
		}
		if _, err := os.Stat(filepath.Join(proj, ".claude", "skills", s, "SKILL.md")); err != nil {
			t.Errorf("expected .claude/skills/%s after HireCustom: %v", s, err)
		}
	}
}

func TestClaudeHarnessAndFireCleanup(t *testing.T) {
	vault := t.TempDir()
	if _, _, err := ExtractVault(mockVaultSourceFS(), vault); err != nil {
		t.Fatal(err)
	}
	proj := t.TempDir()
	if err := os.MkdirAll(filepath.Join(proj, ".varena", "souls"), 0o755); err != nil {
		t.Fatal(err)
	}
	agents := models.DefaultAgents()
	b, _ := json.MarshalIndent(agents, "", "  ")
	if err := os.WriteFile(filepath.Join(proj, ".varena", "agents.config.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	// Pre-populate local soul scar for rit and existing .claude/agents/rit.md soul block
	if err := os.WriteFile(filepath.Join(proj, ".varena", "souls", "rit.md"), []byte("# Soul: Rit\n\n## Promoted Scars (NEVER AGAIN)\n- NEVER AGAIN: Skip qa signoff before release.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(proj, ".claude", "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	existingClaudeRit := "---\nname: rit\n---\nold\n\n## Soul & Scar Memory (NEVER AGAIN)\n- NEVER AGAIN: Inline specialist code directly.\n"
	if err := os.WriteFile(filepath.Join(proj, ".claude", "agents", "rit.md"), []byte(existingClaudeRit), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := LinkCoreInit(vault, proj, agents); err != nil {
		t.Fatalf("LinkCoreInit failed: %v", err)
	}

	// 1. Verify .claude/agents/<id>.md generated for hired core agents, NOT unhired vault agents
	ritClaude, err := os.ReadFile(filepath.Join(proj, ".claude", "agents", "rit.md"))
	if err != nil {
		t.Fatalf("expected .claude/agents/rit.md: %v", err)
	}
	ritStr := string(ritClaude)
	if !strings.Contains(ritStr, "## Soul & Scar Memory (NEVER AGAIN)") ||
		!strings.Contains(ritStr, "Inline specialist code directly.") ||
		!strings.Contains(ritStr, "Skip qa signoff before release.") {
		t.Errorf("expected preserved + merged soul scars in .claude/agents/rit.md, got:\n%s", ritStr)
	}
	if _, err := os.Stat(filepath.Join(proj, ".claude", "agents", "tejas.md")); !os.IsNotExist(err) {
		t.Errorf("expected unhired agent tejas NOT to have .claude/agents/tejas.md on init")
	}

	// 2. Verify .claude/commands/*.md wrappers
	for _, cmd := range []string{"varena", "ponytail-audit", "ponytail-review", "caveman", "roundtable-conference", "context-save", "context-restore", "retro"} {
		if _, err := os.Stat(filepath.Join(proj, ".claude", "commands", cmd+".md")); err != nil {
			t.Errorf("expected .claude/commands/%s.md: %v", cmd, err)
		}
	}

	// 3. Verify .claude/skills/<name>/ mirrored
	if _, err := os.Stat(filepath.Join(proj, ".claude", "skills", "ceo-rit", "SKILL.md")); err != nil {
		t.Errorf("expected .claude/skills/ceo-rit/SKILL.md mirrored: %v", err)
	}

	// 4. Hire tejas then Fire tejas -> verify .claude/agents/tejas.md & exclusive .claude/skills/aiml-tejas removed
	if _, err := Hire(proj, vault, "tejas"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".claude", "agents", "tejas.md")); err != nil {
		t.Errorf("expected .claude/agents/tejas.md after hire: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".claude", "skills", "aiml-tejas", "SKILL.md")); err != nil {
		t.Errorf("expected .claude/skills/aiml-tejas after hire: %v", err)
	}

	if _, err := Fire(proj, "tejas"); err != nil {
		t.Fatalf("Fire tejas failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj, ".claude", "agents", "tejas.md")); !os.IsNotExist(err) {
		t.Errorf("expected .claude/agents/tejas.md removed after Fire")
	}
	if _, err := os.Lstat(filepath.Join(proj, ".claude", "skills", "aiml-tejas")); !os.IsNotExist(err) {
		t.Errorf("expected exclusive .claude/skills/aiml-tejas removed after Fire")
	}
	// Protected core skills must remain
	if _, err := os.Stat(filepath.Join(proj, ".claude", "skills", "ceo-rit", "SKILL.md")); err != nil {
		t.Errorf("expected protected .claude/skills/ceo-rit to remain after firing tejas: %v", err)
	}
}

type mockSkillRunner struct {
	calls []string
	fn    func(cwd, name string, args ...string) (string, error)
}

func (m *mockSkillRunner) Run(cwd string, name string, args ...string) (string, error) {
	m.calls = append(m.calls, name+" "+strings.Join(args, " "))
	if m.fn != nil {
		return m.fn(cwd, name, args...)
	}
	return "", nil
}

func TestFindSkill(t *testing.T) {
	proj := t.TempDir()
	vault := t.TempDir()

	// Empty query error
	if _, err := FindSkill(&mockSkillRunner{}, proj, vault, "   "); err == nil {
		t.Errorf("expected error for empty query")
	}

	// 1. Local match
	if err := os.MkdirAll(filepath.Join(proj, ".agents", "skills", "stripe-billing"), 0o755); err != nil {
		t.Fatal(err)
	}
	runner := &mockSkillRunner{}
	res, err := FindSkill(runner, proj, vault, "stripe")
	if err != nil {
		t.Fatalf("FindSkill local failed: %v", err)
	}
	if res.Source != "local" || !reflect.DeepEqual(res.LocalMatches, []string{"stripe-billing"}) {
		t.Errorf("unexpected local FindSkill result: %+v", res)
	}
	if len(runner.calls) != 0 {
		t.Errorf("expected no npx invocation on local hit, got %v", runner.calls)
	}

	// 2. Vault match
	if err := os.MkdirAll(filepath.Join(vault, "skills", "supabase-auth"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err = FindSkill(runner, proj, vault, "supabase")
	if err != nil {
		t.Fatalf("FindSkill vault failed: %v", err)
	}
	if res.Source != "vault" || !reflect.DeepEqual(res.VaultMatches, []string{"supabase-auth"}) {
		t.Errorf("unexpected vault FindSkill result: %+v", res)
	}
	if len(runner.calls) != 0 {
		t.Errorf("expected no npx invocation on vault hit, got %v", runner.calls)
	}

	// 3. Remote match via mock SkillRunner
	runner = &mockSkillRunner{
		fn: func(cwd, name string, args ...string) (string, error) {
			return "vercel-labs/agent-skills@react-best-practices", nil
		},
	}
	res, err = FindSkill(runner, proj, vault, "react")
	if err != nil {
		t.Fatalf("FindSkill remote failed: %v", err)
	}
	if res.Source != "remote" || !strings.Contains(res.RemoteOutput, "react-best-practices") {
		t.Errorf("unexpected remote FindSkill result: %+v", res)
	}
	if len(runner.calls) != 1 || runner.calls[0] != "npx skills find react" {
		t.Errorf("unexpected runner calls: %v", runner.calls)
	}

	// 4. Remote error propagation
	errRunner := &mockSkillRunner{
		fn: func(cwd, name string, args ...string) (string, error) {
			return "network down", errors.New("exit status 1")
		},
	}
	if _, err := FindSkill(errRunner, proj, vault, "unknown-xyz"); err == nil {
		t.Errorf("expected error when remote npx skills find fails")
	}
}

func TestInstallExternalSkill(t *testing.T) {
	setupProject := func(t *testing.T) (string, string) {
		t.Helper()
		proj := t.TempDir()
		vault := t.TempDir()
		if err := os.MkdirAll(filepath.Join(proj, ".varena"), 0o755); err != nil {
			t.Fatal(err)
		}
		agents := models.DefaultAgents()
		b, _ := json.MarshalIndent(agents, "", "  ")
		if err := os.WriteFile(filepath.Join(proj, ".varena", "agents.config.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
		return proj, vault
	}

	// 1. Confirmation prompt when !autoConfirm && !VARENA_AUTO_MODE
	t.Setenv("VARENA_AUTO_MODE", "")
	proj1, vault1 := setupProject(t)
	runner1 := &mockSkillRunner{}
	res1, err := InstallExternalSkill(runner1, proj1, vault1, "org/repo", "awesome-skill", false)
	if err != nil {
		t.Fatalf("InstallExternalSkill confirmation failed: %v", err)
	}
	if !res1.NeedsConfirmation || res1.Installed {
		t.Errorf("expected NeedsConfirmation=true and Installed=false, got %+v", res1)
	}
	if res1.ConfirmCommand != "npx skills add org/repo --skill awesome-skill -y" {
		t.Errorf("unexpected ConfirmCommand: %q", res1.ConfirmCommand)
	}
	if len(runner1.calls) != 0 {
		t.Errorf("expected runner not invoked when confirmation is needed, got %v", runner1.calls)
	}

	// 2. Auto-install when autoConfirm=true
	proj2, vault2 := setupProject(t)
	runner2 := &mockSkillRunner{
		fn: func(cwd, name string, args ...string) (string, error) {
			skillDir := filepath.Join(cwd, ".agents", "skills", "awesome-skill")
			if err := os.MkdirAll(skillDir, 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# Awesome Skill\n"), 0o644); err != nil {
				return "", err
			}
			return "Installed awesome-skill", nil
		},
	}
	res2, err := InstallExternalSkill(runner2, proj2, vault2, "org/repo", "awesome-skill", true)
	if err != nil {
		t.Fatalf("InstallExternalSkill autoConfirm failed: %v", err)
	}
	if !res2.Installed || res2.NeedsConfirmation {
		t.Errorf("expected Installed=true, got %+v", res2)
	}
	if len(runner2.calls) != 1 || runner2.calls[0] != "npx skills add org/repo --skill awesome-skill -y" {
		t.Errorf("unexpected runner calls: %v", runner2.calls)
	}
	// Cached in vaultDir/skills/
	if _, err := os.Stat(filepath.Join(vault2, "skills", "awesome-skill", "SKILL.md")); err != nil {
		t.Errorf("expected skill cached in vault: %v", err)
	}
	// Mirrored to .claude/skills/
	if _, err := os.Stat(filepath.Join(proj2, ".claude", "skills", "awesome-skill", "SKILL.md")); err != nil {
		t.Errorf("expected skill mirrored to .claude/skills: %v", err)
	}
	// Micro-Roundtable sync in .varena/vdocs/ROUNDTABLE_LOG.md
	logBytes, err := os.ReadFile(filepath.Join(proj2, ".varena", "vdocs", "ROUNDTABLE_LOG.md"))
	if err != nil {
		t.Fatalf("expected ROUNDTABLE_LOG.md: %v", err)
	}
	if !strings.Contains(string(logBytes), "Micro-Roundtable Sync") || !strings.Contains(string(logBytes), "awesome-skill") {
		t.Errorf("expected Micro-Roundtable sync entry in ROUNDTABLE_LOG.md, got:\n%s", string(logBytes))
	}
	// Handoff event in .varena/events.jsonl
	evBytes, err := os.ReadFile(filepath.Join(proj2, ".varena", "events.jsonl"))
	if err != nil {
		t.Fatalf("expected events.jsonl: %v", err)
	}
	var ev models.Event
	lines := strings.Split(strings.TrimSpace(string(evBytes)), "\n")
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &ev); err != nil {
		t.Fatalf("unmarshal event: %v", err)
	}
	if ev.Kind != "handoff" || ev.From != "Disha" || ev.To != "Rit" {
		t.Errorf("expected handoff event from Disha to Rit, got %+v", ev)
	}

	// 3. Auto-install when VARENA_AUTO_MODE=true (with autoConfirm=false)
	t.Setenv("VARENA_AUTO_MODE", "true")
	proj3, vault3 := setupProject(t)
	runner3 := &mockSkillRunner{
		fn: func(cwd, name string, args ...string) (string, error) {
			skillDir := filepath.Join(cwd, ".agents", "skills", "derived-skill")
			if err := os.MkdirAll(skillDir, 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# Derived Skill\n"), 0o644); err != nil {
				return "", err
			}
			return "Installed derived-skill", nil
		},
	}
	res3, err := InstallExternalSkill(runner3, proj3, vault3, "org/derived-skill", "", false)
	if err != nil {
		t.Fatalf("InstallExternalSkill VARENA_AUTO_MODE failed: %v", err)
	}
	if !res3.Installed || !reflect.DeepEqual(res3.SkillNames, []string{"derived-skill"}) {
		t.Errorf("expected auto-installed derived-skill via VARENA_AUTO_MODE, got %+v", res3)
	}
	if _, err := os.Stat(filepath.Join(vault3, "skills", "derived-skill", "SKILL.md")); err != nil {
		t.Errorf("expected derived-skill cached in vault: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proj3, ".claude", "skills", "derived-skill", "SKILL.md")); err != nil {
		t.Errorf("expected derived-skill mirrored to .claude/skills: %v", err)
	}

	// 4. Auto-install when VARENA_AUTO_MODE=true is set in .varena/.env (with env var unset)
	t.Setenv("VARENA_AUTO_MODE", "")
	proj4, vault4 := setupProject(t)
	if err := os.WriteFile(filepath.Join(proj4, ".varena", ".env"), []byte("# studio config\nVARENA_AUTO_MODE=true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runner4 := &mockSkillRunner{
		fn: func(cwd, name string, args ...string) (string, error) {
			skillDir := filepath.Join(cwd, ".agents", "skills", "env-skill")
			if err := os.MkdirAll(skillDir, 0o755); err != nil {
				return "", err
			}
			if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# Env Skill\n"), 0o644); err != nil {
				return "", err
			}
			return "Installed env-skill", nil
		},
	}
	res4, err := InstallExternalSkill(runner4, proj4, vault4, "org/repo", "env-skill", false)
	if err != nil {
		t.Fatalf("InstallExternalSkill .varena/.env VARENA_AUTO_MODE failed: %v", err)
	}
	if !res4.Installed || res4.NeedsConfirmation {
		t.Errorf("expected auto-install via .varena/.env VARENA_AUTO_MODE=true, got %+v", res4)
	}
}

func TestStaffPlanAssetTagsProposesSumedh(t *testing.T) {
	for _, tag := range []string{"icon", "logo", "assets", "branding", "background"} {
		t.Run(tag, func(t *testing.T) {
			proj := t.TempDir()
			if err := os.MkdirAll(filepath.Join(proj, ".varena"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(proj, "docs"), 0o755); err != nil {
				t.Fatal(err)
			}
			agents := models.DefaultAgents()
			b, _ := json.MarshalIndent(agents, "", "  ")
			if err := os.WriteFile(filepath.Join(proj, ".varena", "agents.config.json"), b, 0o644); err != nil {
				t.Fatal(err)
			}
			prd := "# Product Requirements\nNeeds custom " + tag + " deliverables.\n"
			if err := os.WriteFile(filepath.Join(proj, "docs", "PRD.md"), []byte(prd), 0o644); err != nil {
				t.Fatal(err)
			}

			prop, err := StaffPlan(proj)
			if err != nil {
				t.Fatalf("StaffPlan(%s) failed: %v", tag, err)
			}
			if !containsString(prop.MatchedTags, tag) {
				t.Errorf("expected matched tag %q, got %v", tag, prop.MatchedTags)
			}
			if !containsString(prop.Agents, "sumedh") {
				t.Errorf("expected sumedh proposed for tag %q, got %v", tag, prop.Agents)
			}
			if !containsString(prop.Skills, "media-sumedh") {
				t.Errorf("expected media-sumedh in skills for tag %q, got %v", tag, prop.Skills)
			}
		})
	}
}
