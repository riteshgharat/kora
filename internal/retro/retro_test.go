package retro

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"varena/internal/models"
	"varena/internal/soul"
)

func setupRetroWorkspace(t *testing.T) (cwd, home string) {
	t.Helper()
	cwd = t.TempDir()
	home = t.TempDir()

	for _, d := range []string{
		".varena",
		filepath.Join(".varena", "vdocs"),
		filepath.Join(".agents", "personas"),
		filepath.Join(".claude", "agents"),
	} {
		if err := os.MkdirAll(filepath.Join(cwd, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	agents := models.DefaultAgents()
	b, _ := json.MarshalIndent(agents, "", "  ")
	if err := os.WriteFile(filepath.Join(cwd, ".varena", "agents.config.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(cwd, ".agents", "personas", "ayush.md"), []byte("# Persona: Ayush\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".claude", "agents", "ayush.md"), []byte("---\nname: ayush\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".agents", "personas", "vicky.md"), []byte("# Persona: Vicky\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return cwd, home
}

func writeEventsFile(t *testing.T, cwd string, events []models.Event) {
	t.Helper()
	var b strings.Builder
	for _, ev := range events {
		line, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(cwd, ".varena", "events.jsonl"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRunRetroAutoNoOpOnEmptyOrRoutineEvents(t *testing.T) {
	cwd, home := setupRetroWorkspace(t)

	// 1. Empty workspace (no events.jsonl) -> Auto no-op
	res, err := RunRetro(cwd, home, RetroOptions{Auto: true})
	if err != nil {
		t.Fatalf("RunRetro empty auto: %v", err)
	}
	if !res.NoOp {
		t.Fatalf("expected NoOp=true on empty workspace")
	}
	if _, err := os.Stat(filepath.Join(cwd, ".varena", "vdocs", "LESSONS.md")); !os.IsNotExist(err) {
		t.Fatalf("expected LESSONS.md not created on auto no-op")
	}
	if _, err := os.Stat(filepath.Join(home, ".varena", "reputation.json")); !os.IsNotExist(err) {
		t.Fatalf("expected reputation.json not created on auto no-op")
	}

	// 2. Routine dispatch/mode_changed events only -> Auto no-op
	writeEventsFile(t, cwd, []models.Event{
		{TS: time.Now().UTC(), Agent: "Rit", Role: "CEO", Status: "active", Kind: "mode_changed", Msg: "roundtable -> tinkering"},
		{TS: time.Now().UTC(), Agent: "Ayush", Role: "Web Frontend Engineer", Status: "idle", Kind: "dispatch", Msg: "Built component"},
	})
	res, err = RunRetro(cwd, home, RetroOptions{Auto: true})
	if err != nil {
		t.Fatalf("RunRetro routine auto: %v", err)
	}
	if !res.NoOp || res.AnalyzedEvents != 2 {
		t.Fatalf("expected NoOp=true with AnalyzedEvents=2, got %+v", res)
	}
}

func TestRunRetroStructuredLessonsAndScarPromotion(t *testing.T) {
	cwd, home := setupRetroWorkspace(t)

	res, err := RunRetro(cwd, home, RetroOptions{
		AgentID:  "ayush",
		EditedBy: "Rit (CEO & Orchestrator)",
		Problem:  "Pre-filled fake onboarding seed data on first open.",
		Actions:  "1. Emptied seed.ts\n2. Wired empty-state onboarding card.",
		Outcome:  "Clean zero-data first open verified.",
		Learned:  "Never seed fake user-owned onboarding data.",
		Scar:     "Never pre-fill fake user-owned onboarding data",
		Delta:    -15,
	})
	if err != nil {
		t.Fatalf("RunRetro: %v", err)
	}
	if res.NoOp || res.LessonsWritten != 1 || len(res.ScarsPromoted) != 1 {
		t.Fatalf("unexpected retro result: %+v", res)
	}

	lessonsRaw, err := os.ReadFile(filepath.Join(cwd, ".varena", "vdocs", "LESSONS.md"))
	if err != nil {
		t.Fatal(err)
	}
	lessons := string(lessonsRaw)
	for _, reqField := range []string{
		"**Edited By:**",
		"**Date:**",
		"**Problem:**",
		"**Step-by-Step Actions:**",
		"**Final Outcome:**",
		"**What We Learned:**",
		"Pre-filled fake onboarding seed data on first open.",
	} {
		if !strings.Contains(lessons, reqField) {
			t.Fatalf("LESSONS.md missing %q:\n%s", reqField, lessons)
		}
	}

	// Verify scar promoted to both global & local SOUL.md and injected into persona & .claude/agents.
	for _, p := range []string{
		filepath.Join(soul.GlobalSoulsDir(home), "ayush.md"),
		filepath.Join(soul.LocalSoulsDir(cwd), "ayush.md"),
		filepath.Join(cwd, ".agents", "personas", "ayush.md"),
		filepath.Join(cwd, ".claude", "agents", "ayush.md"),
	} {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		if !strings.Contains(string(raw), "- NEVER AGAIN: Never pre-fill fake user-owned onboarding data") {
			t.Fatalf("expected scar in %s:\n%s", p, string(raw))
		}
	}
}

func TestRunRetroDeterministicReputationEscalationAndRecovery(t *testing.T) {
	cwd, home := setupRetroWorkspace(t)

	// Step 1: Veto on ayush (-20 -> score 80 < 90) + clean signoff on vicky (+10 -> score 110 >= 105)
	// + ayush also has a signoff in the same session, which MUST NOT award +10 because of the veto.
	writeEventsFile(t, cwd, []models.Event{
		{TS: time.Now().UTC(), Agent: "Shardy", From: "Shardy", To: "Ayush", Kind: "veto", Status: "blocked", Msg: "Unchecked XSS in markdown preview"},
		{TS: time.Now().UTC(), Agent: "Shardy", From: "Shardy", To: "Ayush", Kind: "signoff", Status: "idle", Msg: "Fixed later"},
		{TS: time.Now().UTC(), Agent: "Vicky", Kind: "signoff", Status: "idle", Msg: "All Alpha E2E assertions green"},
	})

	res, err := RunRetro(cwd, home, RetroOptions{Auto: true})
	if err != nil {
		t.Fatalf("RunRetro step 1: %v", err)
	}
	if res.NoOp {
		t.Fatalf("expected actionable retro, got NoOp")
	}

	rep, err := LoadReputation(home)
	if err != nil {
		t.Fatal(err)
	}
	ayushRep := rep.Agents["ayush"]
	if ayushRep.Score != 80 || ayushRep.Tier != "escalated" || !ayushRep.HeavyModelRequired || !ayushRep.MandatoryVerifyLoop {
		t.Fatalf("unexpected ayush reputation after veto: %+v", ayushRep)
	}
	vickyRep := rep.Agents["vicky"]
	if vickyRep.Score != 110 || vickyRep.Tier != "high_trust" || vickyRep.HeavyModelRequired || vickyRep.MandatoryVerifyLoop {
		t.Fatalf("unexpected vicky reputation after clean signoff: %+v", vickyRep)
	}

	// Verify workspace agents.config.json and persona reflect escalation.
	cfgRaw, _ := os.ReadFile(filepath.Join(cwd, ".varena", "agents.config.json"))
	var cfgAgents []models.AgentConfig
	_ = json.Unmarshal(cfgRaw, &cfgAgents)
	ayushCfg, _ := models.FindAgentByID(cfgAgents, "ayush")
	if ayushCfg.Profile["model_tier"] != "heavy" || ayushCfg.Profile["mandatory_verify_loop"] != "true" {
		t.Fatalf("expected ayush config escalated, got: %+v", ayushCfg.Profile)
	}
	personaRaw, _ := os.ReadFile(filepath.Join(cwd, ".agents", "personas", "ayush.md"))
	if !strings.Contains(string(personaRaw), "[ESCALATED: VARENA_HEAVY_MODEL + Mandatory Verify Loop]") {
		t.Fatalf("expected escalation banner in ayush persona:\n%s", string(personaRaw))
	}

	// Step 2: Partial improvement (+10 -> 90 < 95): remains escalated because recovery requires >= 95.
	writeEventsFile(t, cwd, []models.Event{
		{TS: time.Now().UTC(), Agent: "Ayush", Kind: "signoff", Status: "idle", Msg: "Clean sprint 2"},
	})
	if _, err := RunRetro(cwd, home, RetroOptions{Auto: true}); err != nil {
		t.Fatalf("RunRetro step 2: %v", err)
	}
	rep, _ = LoadReputation(home)
	ayushRep = rep.Agents["ayush"]
	if ayushRep.Score != 90 || ayushRep.Tier != "escalated" || !ayushRep.HeavyModelRequired {
		t.Fatalf("expected ayush to stay escalated at 90 (<95), got: %+v", ayushRep)
	}

	// Step 3: Another clean signoff (+10 -> 100 >= 95): recovers to standard.
	if _, err := RunRetro(cwd, home, RetroOptions{Auto: true}); err != nil {
		t.Fatalf("RunRetro step 3: %v", err)
	}
	rep, _ = LoadReputation(home)
	ayushRep = rep.Agents["ayush"]
	if ayushRep.Score != 100 || ayushRep.Tier != "standard" || ayushRep.HeavyModelRequired || ayushRep.MandatoryVerifyLoop {
		t.Fatalf("expected ayush recovery at score 100, got: %+v", ayushRep)
	}

	cfgRaw, _ = os.ReadFile(filepath.Join(cwd, ".varena", "agents.config.json"))
	_ = json.Unmarshal(cfgRaw, &cfgAgents)
	ayushCfg, _ = models.FindAgentByID(cfgAgents, "ayush")
	if ayushCfg.Profile["model_tier"] != "standard" || ayushCfg.Profile["mandatory_verify_loop"] != "false" {
		t.Fatalf("expected ayush config recovered to standard, got: %+v", ayushCfg.Profile)
	}
}

func TestRunRetroToolBlockedEscalationDeltaAndRepeatedBlockers(t *testing.T) {
	cwd, home := setupRetroWorkspace(t)

	// One tool_blocked (-10 -> score 90, Delta <= -10 -> escalated!) on isha,
	// plus repeated blocker detection on isha and escalation on chetas (-10 -> escalated!).
	writeEventsFile(t, cwd, []models.Event{
		{TS: time.Now().UTC(), Agent: "Isha", Kind: "tool_blocked", Status: "blocked", Tool: "stitch", Msg: "Missing layout check"},
		{TS: time.Now().UTC(), Agent: "Isha", Kind: "tool_blocked", Status: "blocked", Tool: "stitch", Msg: "Missing layout check"},
		{TS: time.Now().UTC(), Agent: "Chetas", From: "Chetas", To: "Prash", Kind: "escalation", Status: "active", Msg: "DB migration conflict"},
	})

	res, err := RunRetro(cwd, home, RetroOptions{Auto: true})
	if err != nil {
		t.Fatalf("RunRetro: %v", err)
	}
	if len(res.RepeatedBlockers) != 1 {
		t.Fatalf("expected 1 repeated blocker, got: %+v", res.RepeatedBlockers)
	}
	rep, err := LoadReputation(home)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Agents["isha"].Score != 80 || !rep.Agents["isha"].HeavyModelRequired {
		t.Fatalf("unexpected isha rep: %+v", rep.Agents["isha"])
	}
	if rep.Agents["chetas"].Score != 90 || rep.Agents["chetas"].Tier != "escalated" || !rep.Agents["chetas"].HeavyModelRequired {
		t.Fatalf("expected chetas escalated on -10 delta (score 90), got: %+v", rep.Agents["chetas"])
	}
}

func TestRunRetroNotesFileAndRoleOnly(t *testing.T) {
	cwd, home := setupRetroWorkspace(t)

	notesPath := filepath.Join(cwd, "notes.txt")
	notes := `Agent: isha
Problem: Isha called generate_screen_from_text instead of edit_screens for Rit.
Actions: Switched to edit_screens with selectedScreenIds.
Outcome: Clean canvas preserved.
Learned: Always use edit_screens when tweaking an existing Stitch screen.
Scar: Always use edit_screens instead of generate_screen_from_text for screen tweaks
`
	if err := os.WriteFile(notesPath, []byte(notes), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(cwd, ".agents", "personas", "isha.md"), []byte("# Persona: Product Designer (UI/UX)\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := RunRetro(cwd, home, RetroOptions{
		NotesFile: notesPath,
		RoleOnly:  true,
	})
	if err != nil {
		t.Fatalf("RunRetro notes: %v", err)
	}
	if res.LessonsWritten != 1 || len(res.ScarsPromoted) != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}

	lessonsRaw, _ := os.ReadFile(res.LessonsPath)
	lessons := string(lessonsRaw)
	for _, personal := range []string{"Isha", "Rit"} {
		if strings.Contains(lessons, personal) {
			t.Fatalf("RoleOnly leaked personal name %q in LESSONS.md:\n%s", personal, lessons)
		}
	}
	if !strings.Contains(lessons, "Product Designer (UI/UX)") {
		t.Fatalf("expected Role Title in LESSONS.md:\n%s", lessons)
	}
}
