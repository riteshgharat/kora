package soul

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"varena/internal/models"
)

func TestEnsureGlobalSoulsAndSyncLocalMergesDeduplicated(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	agents := models.DefaultAgents()

	if err := EnsureGlobalSouls(home, agents); err != nil {
		t.Fatalf("EnsureGlobalSouls: %v", err)
	}

	globalIsha := filepath.Join(GlobalSoulsDir(home), "isha.md")
	raw, err := os.ReadFile(globalIsha)
	if err != nil {
		t.Fatalf("read global soul: %v", err)
	}
	if !strings.Contains(string(raw), "# Soul: Isha (Product Designer (UI/UX))") {
		t.Fatalf("unexpected soul header: %s", string(raw))
	}
	if !strings.Contains(string(raw), "## Promoted Scars (NEVER AGAIN)") {
		t.Fatalf("missing promoted scars section: %s", string(raw))
	}

	// Add a global scar and a local scar (plus a case-variant duplicate).
	if err := AppendScar("", home, "isha", "Lock layout & nav rules before calling design tools"); err != nil {
		t.Fatalf("AppendScar global: %v", err)
	}
	// Re-running EnsureGlobalSouls must preserve existing scars.
	if err := EnsureGlobalSouls(home, agents); err != nil {
		t.Fatalf("EnsureGlobalSouls rerun: %v", err)
	}

	localDir := LocalSoulsDir(cwd)
	if err := os.MkdirAll(localDir, 0o755); err != nil {
		t.Fatal(err)
	}
	localContent := `# Soul: Isha (Product Designer (UI/UX))
- **ID:** isha
- **Non-Negotiables:** Custom local craft rule.

## Promoted Scars (NEVER AGAIN)
- NEVER AGAIN: lock layout & nav rules before calling design tools
- NEVER AGAIN: Always inspect mobile & desktop viewports
`
	if err := os.WriteFile(filepath.Join(localDir, "isha.md"), []byte(localContent), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := SyncLocalSouls(cwd, home, agents); err != nil {
		t.Fatalf("SyncLocalSouls: %v", err)
	}

	mergedRaw, err := os.ReadFile(filepath.Join(localDir, "isha.md"))
	if err != nil {
		t.Fatal(err)
	}
	merged := string(mergedRaw)
	if count := strings.Count(strings.ToLower(merged), "lock layout & nav rules before calling design tools"); count != 1 {
		t.Fatalf("expected deduplicated scar count=1, got %d in:\n%s", count, merged)
	}
	if !strings.Contains(merged, "Always inspect mobile & desktop viewports") {
		t.Fatalf("expected local scar preserved after merge:\n%s", merged)
	}
	if !strings.Contains(merged, "Custom local craft rule.") {
		t.Fatalf("expected local non-negotiable preserved:\n%s", merged)
	}
}

func TestAppendScarIdempotentAcrossTiers(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()

	if err := AppendScar(cwd, home, "ayush", "NEVER AGAIN: Never pre-fill fake onboarding seed data"); err != nil {
		t.Fatalf("AppendScar first: %v", err)
	}
	if err := AppendScar(cwd, home, "ayush", "- NEVER AGAIN: never pre-fill fake onboarding seed data"); err != nil {
		t.Fatalf("AppendScar dup: %v", err)
	}

	for _, p := range []string{
		filepath.Join(GlobalSoulsDir(home), "ayush.md"),
		filepath.Join(LocalSoulsDir(cwd), "ayush.md"),
	} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		text := string(raw)
		if strings.Contains(text, "NEVER AGAIN: NEVER AGAIN:") {
			t.Fatalf("double NEVER AGAIN prefix in %s:\n%s", p, text)
		}
		if count := strings.Count(text, "- NEVER AGAIN:"); count != 1 {
			t.Fatalf("expected 1 scar in %s, got %d:\n%s", p, count, text)
		}
	}
}

func TestInjectSoulsIntoWorkspaceIdempotentAndConfigUpdate(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()

	agents := []models.AgentConfig{
		{
			ID: "ayush", Name: "Ayush", Role: "Web Frontend Engineer",
			Profile: map[string]any{"custom_tag": "keep-me"},
		},
		{
			ID: "vicky", Name: "Vicky", Role: "Alpha QA & Test Architect",
		},
	}

	if err := os.MkdirAll(filepath.Join(cwd, ".agents", "personas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cwd, ".claude", "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cwd, ".varena"), 0o755); err != nil {
		t.Fatal(err)
	}

	personaDoc := "# Persona: Ayush\n\n## Pet Peeves\nFake seed data.\n\n## Trailing Section\nKeep this intact.\n"
	claudeDoc := "---\nname: ayush\n---\n\nYou are Ayush.\n"
	if err := os.WriteFile(filepath.Join(cwd, ".agents", "personas", "ayush.md"), []byte(personaDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".claude", "agents", "ayush.md"), []byte(claudeDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	// Note: vicky.md is intentionally absent to verify missing files are skipped gracefully.

	cfgBytes, _ := json.MarshalIndent(agents, "", "  ")
	if err := os.WriteFile(filepath.Join(cwd, ".varena", "agents.config.json"), cfgBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := AppendScar(cwd, home, "ayush", "Always inspect rendered UI at mobile and desktop viewports"); err != nil {
		t.Fatal(err)
	}

	rep := &ReputationLedger{
		SchemaVersion: "1.0",
		Agents: map[string]AgentReputation{
			"ayush": {
				ID:                  "ayush",
				Score:               80,
				Tier:                "escalated",
				HeavyModelRequired:  true,
				MandatoryVerifyLoop: true,
			},
			"vicky": {
				ID:                  "vicky",
				Score:               110,
				Tier:                "high_trust",
				HeavyModelRequired:  false,
				MandatoryVerifyLoop: false,
			},
		},
	}

	// Inject twice to prove idempotency.
	if err := InjectSoulsIntoWorkspace(cwd, agents, rep, false); err != nil {
		t.Fatalf("InjectSoulsIntoWorkspace 1: %v", err)
	}
	if err := InjectSoulsIntoWorkspace(cwd, agents, rep, false); err != nil {
		t.Fatalf("InjectSoulsIntoWorkspace 2: %v", err)
	}

	for _, p := range []string{
		filepath.Join(cwd, ".agents", "personas", "ayush.md"),
		filepath.Join(cwd, ".claude", "agents", "ayush.md"),
	} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if count := strings.Count(text, soulMemoryHeader); count != 1 {
			t.Fatalf("expected exactly 1 Soul Memory section in %s, got %d:\n%s", p, count, text)
		}
		if !strings.Contains(text, "[ESCALATED: VARENA_HEAVY_MODEL + Mandatory Verify Loop]") {
			t.Fatalf("expected escalation banner in %s:\n%s", p, text)
		}
		if !strings.Contains(text, "- NEVER AGAIN: Always inspect rendered UI at mobile and desktop viewports") {
			t.Fatalf("expected scar in %s:\n%s", p, text)
		}
	}

	// Verify trailing section in persona file remained intact.
	pRaw, _ := os.ReadFile(filepath.Join(cwd, ".agents", "personas", "ayush.md"))
	if !strings.Contains(string(pRaw), "## Trailing Section\nKeep this intact.") {
		t.Fatalf("trailing section clobbered:\n%s", string(pRaw))
	}

	// Verify agents.config.json profile updates & preservation.
	cfgUpdatedRaw, err := os.ReadFile(filepath.Join(cwd, ".varena", "agents.config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var updated []models.AgentConfig
	if err := json.Unmarshal(cfgUpdatedRaw, &updated); err != nil {
		t.Fatal(err)
	}
	ayush, _ := models.FindAgentByID(updated, "ayush")
	if ayush.Profile["custom_tag"] != "keep-me" {
		t.Fatalf("lost existing Profile field: %+v", ayush.Profile)
	}
	if ayush.Profile["model_tier"] != "heavy" || ayush.Profile["mandatory_verify_loop"] != "true" {
		t.Fatalf("expected ayush escalated profile flags, got: %+v", ayush.Profile)
	}
	vicky, _ := models.FindAgentByID(updated, "vicky")
	if vicky.Profile["model_tier"] != "standard" || vicky.Profile["mandatory_verify_loop"] != "false" {
		t.Fatalf("expected vicky standard profile flags, got: %+v", vicky.Profile)
	}
}

func TestInjectSoulsRoleOnlyHidesPersonalNames(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	agents := models.DefaultAgents()

	if err := os.MkdirAll(filepath.Join(cwd, ".agents", "personas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cwd, ".claude", "agents"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(cwd, ".agents", "personas", "rit.md"), []byte("# Persona: CEO & Orchestrator\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".claude", "agents", "rit.md"), []byte("# CEO & Orchestrator\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := AppendScar(cwd, home, "rit", "Rit must delegate logo assets to Sumedh instead of Ayush"); err != nil {
		t.Fatal(err)
	}

	if err := InjectSoulsIntoWorkspace(cwd, agents, nil, true); err != nil {
		t.Fatalf("InjectSoulsIntoWorkspace roleOnly: %v", err)
	}

	for _, p := range []string{
		filepath.Join(cwd, ".agents", "personas", "rit.md"),
		filepath.Join(cwd, ".claude", "agents", "rit.md"),
	} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, leaked := range []string{"Rit", "Sumedh", "Ayush"} {
			if strings.Contains(text, leaked) {
				t.Fatalf("roleOnly leaked personal name %q in %s:\n%s", leaked, p, text)
			}
		}
		if !strings.Contains(text, "Media, Assets & Document Specialist") {
			t.Fatalf("expected role title replacement in %s:\n%s", p, text)
		}
	}
}

func TestInjectSoulsMinimalFixtureMissingFilesGraceful(t *testing.T) {
	cwd := t.TempDir()
	if err := InjectSoulsIntoWorkspace(cwd, models.DefaultAgents(), nil, false); err != nil {
		t.Fatalf("expected graceful skip on empty workspace, got: %v", err)
	}
}
